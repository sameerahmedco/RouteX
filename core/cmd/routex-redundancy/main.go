package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type counters struct{ sent, received, duplicates, bad, errors atomic.Uint64 }

func (c *counters) report(ctx context.Context) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			log.Printf("forwarded=%d sentCopies=%d duplicate=%d rejected=%d ioErrors=%d", c.received.Load(), c.sent.Load(), c.duplicates.Load(), c.bad.Load(), c.errors.Load())
		}
	}
}
func keyFile(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 256))
	if e != nil {
		return nil, e
	}
	k, e := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if e != nil || len(k) != 32 {
		return nil, errors.New("key file must contain exactly 32 random bytes, base64 encoded")
	}
	return k, nil
}
func generateKey(path string) error {
	k := make([]byte, 32)
	if _, e := rand.Read(k); e != nil {
		return e
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	_, e = f.WriteString(base64.StdEncoding.EncodeToString(k) + "\n")
	return e
}
func udpAddr(s string, loopback bool) (*net.UDPAddr, error) {
	a, e := net.ResolveUDPAddr("udp4", s)
	if e != nil {
		return nil, e
	}
	if a.Port < 1 || a.Port > 65535 || (loopback && (a.IP == nil || !a.IP.IsLoopback())) {
		return nil, errors.New("invalid UDP address; WireGuard socket must be loopback-only")
	}
	return a, nil
}
func loopbackOnly(s string) (*net.UDPAddr, error) {
	a, e := udpAddr(s, true)
	if e != nil {
		return nil, e
	}
	if a.IP.To4() == nil {
		return nil, errors.New("use IPv4 loopback")
	}
	return a, nil
}
func sourceIP(s string) (net.IP, error) {
	a := net.ParseIP(s)
	if a == nil || a.To4() == nil || a.IsUnspecified() || a.IsMulticast() {
		return nil, errors.New("enter an assigned local IPv4 address")
	}
	return a.To4(), nil
}
func dialPath(ctx context.Context, ip net.IP, remote *net.UDPAddr) (*net.UDPConn, error) {
	d := net.Dialer{LocalAddr: &net.UDPAddr{IP: ip}, Timeout: 3 * time.Second, Control: interfaceControl(ip)}
	c, e := d.DialContext(ctx, "udp4", remote.String())
	if e != nil {
		return nil, e
	}
	u, ok := c.(*net.UDPConn)
	if !ok {
		c.Close()
		return nil, errors.New("unexpected socket type")
	}
	return u, nil
}
func sameAddr(a, b *net.UDPAddr) bool {
	return a != nil && b != nil && a.Port == b.Port && a.IP.Equal(b.IP) && a.Zone == b.Zone
}
func tune(c *net.UDPConn) { _ = c.SetReadBuffer(1 << 20); _ = c.SetWriteBuffer(1 << 20) }
func client(ctx context.Context, key []byte, local *net.UDPConn, paths [2]*net.UDPConn, c *counters) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var session [16]byte
	if _, e := rand.Read(session[:]); e != nil {
		return e
	}
	var mu sync.Mutex
	var peer *net.UDPAddr
	var receive replayWindow
	var seq uint64
	var wg sync.WaitGroup
	queues := [2]chan []byte{make(chan []byte, 128), make(chan []byte, 128)}
	defer func() {
		cancel()
		local.Close()
		for _, p := range paths {
			p.Close()
		}
		wg.Wait()
	}()
	go func() {
		<-ctx.Done()
		local.Close()
		for _, p := range paths {
			p.Close()
		}
	}()
	for i, p := range paths {
		wg.Add(1)
		go func(p *net.UDPConn, q <-chan []byte) {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case b := <-q:
					_ = p.SetWriteDeadline(time.Now().Add(50 * time.Millisecond))
					if _, e := p.Write(b); e != nil {
						c.errors.Add(1)
						if errors.Is(e, net.ErrClosed) {
							return
						}
					} else {
						c.sent.Add(1)
					}
				}
			}
		}(p, queues[i])
		wg.Add(1)
		go func(i int, p *net.UDPConn) {
			defer wg.Done()
			buf := make([]byte, headerSize+tagSize+maxPayload+1)
			for {
				n, e := p.Read(buf)
				if e != nil {
					if ctx.Err() != nil || errors.Is(e, net.ErrClosed) {
						return
					}
					c.errors.Add(1)
					time.Sleep(100 * time.Millisecond)
					continue
				}
				v, e := decode(key, buf[:n], time.Now())
				if e != nil || v.direction != downstream || v.path != byte(i) || v.session != session {
					c.bad.Add(1)
					continue
				}
				mu.Lock()
				a := peer
				ok := receive.accept(v.seq)
				mu.Unlock()
				if !ok {
					c.duplicates.Add(1)
					continue
				}
				if a != nil {
					if _, e = local.WriteToUDP(v.body, a); e != nil {
						c.errors.Add(1)
					} else {
						c.received.Add(1)
					}
				}
			}
		}(i, p)
	}
	buf := make([]byte, maxPayload+1)
	for {
		n, a, e := local.ReadFromUDP(buf)
		if e != nil {
			if ctx.Err() != nil {
				return nil
			}
			return e
		}
		if n == 0 || n > maxPayload || !a.IP.IsLoopback() {
			c.bad.Add(1)
			continue
		}
		mu.Lock()
		if peer == nil {
			peer = a
		}
		allowed := sameAddr(peer, a)
		mu.Unlock()
		if !allowed {
			c.bad.Add(1)
			continue
		}
		seq++
		for i := range paths {
			v := encode(key, packet{direction: upstream, path: byte(i), session: session, seq: seq, body: buf[:n]}, time.Now())
			select {
			case queues[i] <- v:
			default:
				c.errors.Add(1)
			}
		}
	}
}

type serverState struct {
	session    [16]byte
	last       time.Time
	paths      [2]*net.UDPAddr
	pathAt     [2]time.Time
	pathReplay [2]replayWindow
	seen       replayWindow
	seq        uint64
	retired    [16][16]byte
	retireNext int
}

func (s *serverState) admit(p packet, a *net.UDPAddr, now time.Time) (bool, bool) {
	if s.session != p.session {
		if s.session != [16]byte{} && now.Sub(s.last) < 30*time.Second {
			return false, false
		}
		for _, id := range s.retired {
			if id == p.session {
				return false, false
			}
		}
		if s.session != [16]byte{} {
			s.retired[s.retireNext%len(s.retired)] = s.session
			s.retireNext++
		}
		s.session = p.session
		s.paths = [2]*net.UDPAddr{}
		s.pathAt = [2]time.Time{}
		s.pathReplay = [2]replayWindow{}
		s.seen = replayWindow{}
		s.seq = 0
	}
	i := int(p.path)
	if !s.pathReplay[i].accept(p.seq) {
		return false, false
	}
	if p.seq == s.pathReplay[i].max {
		s.paths[i] = a
		s.pathAt[i] = now
	}
	s.last = now
	return true, s.seen.accept(p.seq)
}
func server(ctx context.Context, key []byte, listen, wire *net.UDPConn, c *counters) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	var s serverState
	var wg sync.WaitGroup
	defer func() { cancel(); listen.Close(); wire.Close(); wg.Wait() }()
	go func() { <-ctx.Done(); listen.Close(); wire.Close() }()
	wg.Add(1)
	go func() {
		defer wg.Done()
		buf := make([]byte, maxPayload+1)
		for {
			n, e := wire.Read(buf)
			if e != nil {
				if ctx.Err() != nil || errors.Is(e, net.ErrClosed) {
					return
				}
				c.errors.Add(1)
				time.Sleep(100 * time.Millisecond)
				continue
			}
			if n == 0 || n > maxPayload {
				c.bad.Add(1)
				continue
			}
			now := time.Now()
			mu.Lock()
			s.seq++
			seq, session, paths, times := s.seq, s.session, s.paths, s.pathAt
			mu.Unlock()
			for i, a := range paths {
				if a == nil || now.Sub(times[i]) > 45*time.Second {
					continue
				}
				b := encode(key, packet{direction: downstream, path: byte(i), session: session, seq: seq, body: buf[:n]}, now)
				_ = listen.SetWriteDeadline(time.Now().Add(20 * time.Millisecond))
				if _, e = listen.WriteToUDP(b, a); e != nil {
					c.errors.Add(1)
				} else {
					c.sent.Add(1)
				}
			}
		}
	}()
	buf := make([]byte, headerSize+tagSize+maxPayload+1)
	for {
		n, a, e := listen.ReadFromUDP(buf)
		if e != nil {
			if ctx.Err() != nil {
				return nil
			}
			return e
		}
		now := time.Now()
		p, e := decode(key, buf[:n], now)
		if e != nil || p.direction != upstream {
			c.bad.Add(1)
			continue
		}
		mu.Lock()
		ok, forward := s.admit(p, a, now)
		mu.Unlock()
		if !ok || !forward {
			c.duplicates.Add(1)
			continue
		}
		if _, e = wire.Write(p.body); e != nil {
			c.errors.Add(1)
		} else {
			c.received.Add(1)
		}
	}
}
func run() error {
	mode := flag.String("mode", "", "keygen, client, or server")
	keyPath := flag.String("key", "", "path to a private base64 key file")
	listen := flag.String("listen", "", "local UDP listen address")
	remote := flag.String("remote", "", "remote relay IPv4:port (client)")
	wg := flag.String("wireguard", "127.0.0.1:51820", "local WireGuard endpoint (server)")
	pa := flag.String("path-a", "", "first local IPv4 address (client)")
	pb := flag.String("path-b", "", "second local IPv4 address (client)")
	flag.Parse()
	if *keyPath == "" {
		return errors.New("specify -key with a private key file")
	}
	if *mode == "keygen" {
		return generateKey(*keyPath)
	}
	key, e := keyFile(*keyPath)
	if e != nil {
		return e
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	c := new(counters)
	go c.report(ctx)
	switch *mode {
	case "server":
		if *listen == "" {
			*listen = "0.0.0.0:51822"
		}
		a, e := udpAddr(*listen, false)
		if e != nil {
			return e
		}
		w, e := loopbackOnly(*wg)
		if e != nil {
			return e
		}
		l, e := net.ListenUDP("udp4", a)
		if e != nil {
			return e
		}
		defer l.Close()
		wire, e := net.DialUDP("udp4", nil, w)
		if e != nil {
			return e
		}
		defer wire.Close()
		tune(l)
		tune(wire)
		log.Printf("single-client relay listening on %s, forwarding only to local WireGuard %s", l.LocalAddr(), w)
		return server(ctx, key, l, wire, c)
	case "client":
		if *listen == "" {
			*listen = "127.0.0.1:51821"
		}
		a, e := loopbackOnly(*listen)
		if e != nil {
			return e
		}
		r, e := udpAddr(*remote, false)
		if e != nil || r.IP == nil || r.IP.IsUnspecified() {
			return errors.New("specify relay IPv4:port")
		}
		ipa, e := sourceIP(*pa)
		if e != nil {
			return e
		}
		ipb, e := sourceIP(*pb)
		if e != nil {
			return e
		}
		if ipa.Equal(ipb) {
			return errors.New("choose two different local IPv4 addresses")
		}
		if e = validatePaths(ipa, ipb); e != nil {
			return e
		}
		l, e := net.ListenUDP("udp4", a)
		if e != nil {
			return e
		}
		defer l.Close()
		first, e := dialPath(ctx, ipa, r)
		if e != nil {
			return fmt.Errorf("path A: %w", e)
		}
		defer first.Close()
		second, e := dialPath(ctx, ipb, r)
		if e != nil {
			return fmt.Errorf("path B: %w", e)
		}
		defer second.Close()
		tune(l)
		tune(first)
		tune(second)
		log.Printf("local WireGuard proxy %s -> %s via %s and %s", l.LocalAddr(), r, ipa, ipb)
		return client(ctx, key, l, [2]*net.UDPConn{first, second}, c)
	default:
		return errors.New("select -mode keygen, client or server")
	}
}
func main() {
	if e := run(); e != nil {
		log.Fatal(e)
	}
}
