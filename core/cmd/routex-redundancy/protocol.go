package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"time"
)

const headerSize = 38 // magic(4), direction(1), path(1), session(16), seq(8), timestamp(8)
const tagSize = 32
const maxPayload = 4096
const replaySize = 2048
const upstream byte = 1
const downstream byte = 2

var magic = []byte{'R', 'X', 'D', '1'}

type packet struct {
	direction, path byte
	session         [16]byte
	seq             uint64
	body            []byte
}

func encode(key []byte, p packet, now time.Time) []byte {
	b := make([]byte, headerSize+len(p.body)+tagSize)
	copy(b, magic)
	b[4] = p.direction
	b[5] = p.path
	copy(b[6:22], p.session[:])
	binary.BigEndian.PutUint64(b[22:30], p.seq)
	binary.BigEndian.PutUint64(b[30:38], uint64(now.Unix()))
	copy(b[headerSize:], p.body)
	h := hmac.New(sha256.New, key)
	h.Write(b[:len(b)-tagSize])
	copy(b[len(b)-tagSize:], h.Sum(nil))
	return b
}
func decode(key, b []byte, now time.Time) (packet, error) {
	var p packet
	if len(b) <= headerSize+tagSize || len(b) > headerSize+tagSize+maxPayload || string(b[:4]) != string(magic) {
		return p, errors.New("invalid datagram")
	}
	h := hmac.New(sha256.New, key)
	h.Write(b[:len(b)-tagSize])
	if !hmac.Equal(h.Sum(nil), b[len(b)-tagSize:]) {
		return p, errors.New("authentication failed")
	}
	ts := int64(binary.BigEndian.Uint64(b[30:38]))
	if ts < now.Unix()-60 || ts > now.Unix()+60 {
		return p, errors.New("timestamp outside 60s window")
	}
	p.direction, p.path = b[4], b[5]
	copy(p.session[:], b[6:22])
	p.seq = binary.BigEndian.Uint64(b[22:30])
	if (p.direction != upstream && p.direction != downstream) || p.path > 1 || p.seq == 0 || p.session == [16]byte{} {
		return p, errors.New("invalid packet header")
	}
	p.body = b[headerSize : len(b)-tagSize]
	return p, nil
}

type replayWindow struct {
	max  uint64
	seen [replaySize]uint64
}

func (w *replayWindow) accept(n uint64) bool {
	if n == 0 || (w.max >= replaySize && n <= w.max-replaySize) || w.seen[n%replaySize] == n {
		return false
	}
	w.seen[n%replaySize] = n
	if n > w.max {
		w.max = n
	}
	return true
}
