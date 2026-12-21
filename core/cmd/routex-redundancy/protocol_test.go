package main

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"
)

func TestPacketAuth(t *testing.T) {
	k := bytes.Repeat([]byte{9}, 32)
	p := packet{direction: upstream, path: 1, session: [16]byte{3}, seq: 11, body: []byte("encrypted")}
	now := time.Now()
	b := encode(k, p, now)
	v, e := decode(k, b, now)
	if e != nil || v.seq != 11 || !bytes.Equal(v.body, p.body) {
		t.Fatal(v, e)
	}
	b[headerSize] ^= 1
	if _, e = decode(k, b, now); e == nil {
		t.Fatal("tampering accepted")
	}
	if _, e = decode(k, encode(k, p, now), now.Add(61*time.Second)); e == nil {
		t.Fatal("stale accepted")
	}
}
func TestReplay(t *testing.T) {
	var r replayWindow
	for _, n := range []uint64{10, 11, 9, 5000, 4999} {
		if !r.accept(n) {
			t.Fatal(n)
		}
	}
	for _, n := range []uint64{0, 5000, 4999, 9} {
		if r.accept(n) {
			t.Fatal(n)
		}
	}
}
func TestSession(t *testing.T) {
	var s serverState
	now := time.Now()
	p := packet{session: [16]byte{1}, seq: 1, path: 0}
	a := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}
	ok, fwd := s.admit(p, a, now)
	if !ok || !fwd {
		t.Fatal()
	}
	p.path = 1
	ok, fwd = s.admit(p, a, now)
	if !ok || fwd {
		t.Fatal("duplicate not filtered")
	}
	p.session[0] = 2
	ok, _ = s.admit(p, a, now.Add(time.Second))
	if ok {
		t.Fatal("session replaced early")
	}
	ok, _ = s.admit(p, a, now.Add(31*time.Second))
	if !ok {
		t.Fatal("fresh session rejected")
	}
	p.session[0] = 1
	ok, _ = s.admit(p, a, now.Add(62*time.Second))
	if ok {
		t.Fatal("retired session accepted")
	}
}
func listenTest(t *testing.T) *net.UDPConn {
	t.Helper()
	c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	return c
}
func dialTest(t *testing.T, a net.Addr) *net.UDPConn {
	t.Helper()
	c, e := net.DialUDP("udp4", nil, a.(*net.UDPAddr))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	return c
}
func TestTwoPathTransport(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	key := bytes.Repeat([]byte{42}, 32)
	wg := listenTest(t)
	srv := listenTest(t)
	wire := dialTest(t, wg.LocalAddr())
	local := listenTest(t)
	first := dialTest(t, srv.LocalAddr())
	second := dialTest(t, srv.LocalAddr())
	app := dialTest(t, local.LocalAddr())
	cs, ss := new(counters), new(counters)
	done := make(chan error, 2)
	go func() { done <- server(ctx, key, srv, wire, ss) }()
	go func() { done <- client(ctx, key, local, [2]*net.UDPConn{first, second}, cs) }()
	send := func(s string) {
		t.Helper()
		if _, e := app.Write([]byte(s)); e != nil {
			t.Fatal(e)
		}
		b := make([]byte, 100)
		wg.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, a, e := wg.ReadFromUDP(b)
		if e != nil || string(b[:n]) != s {
			t.Fatalf("upstream %q %v", b[:n], e)
		}
		if _, e = wg.WriteToUDP([]byte("reply-"+s), a); e != nil {
			t.Fatal(e)
		}
		app.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, e = app.Read(b)
		if e != nil || string(b[:n]) != "reply-"+s {
			t.Fatalf("downstream %q %v", b[:n], e)
		}
		wg.SetReadDeadline(time.Now().Add(120 * time.Millisecond))
		if n, _, e = wg.ReadFromUDP(b); e == nil {
			t.Fatalf("duplicate at local WireGuard: %q", b[:n])
		}
		app.SetReadDeadline(time.Now().Add(120 * time.Millisecond))
		if n, e = app.Read(b); e == nil {
			t.Fatalf("duplicate at client WireGuard: %q", b[:n])
		}
	}
	send("both")
	if cs.sent.Load() < 2 || ss.duplicates.Load() < 1 {
		t.Fatal("did not exercise both paths")
	}
	first.Close()
	send("one-path-down")
	cancel()
	for i := 0; i < 2; i++ {
		select {
		case e := <-done:
			if e != nil {
				t.Fatal(e)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("shutdown timed out")
		}
	}
}
