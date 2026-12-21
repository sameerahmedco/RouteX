package main

import (
	"strings"
	"testing"
)

func TestPublicIPResponse(t *testing.T) {
	for _, tt := range []struct {
		s      string
		family int
		ok     bool
	}{{"8.8.8.8\n", 4, true}, {"2606:4700:4700::1111", 6, true}, {"127.0.0.1", 4, false}, {"192.168.0.1", 4, false}, {"8.8.8.8", 6, false}, {"::ffff:8.8.8.8", 6, false}, {"2001:4860:4860::8888%eth0", 6, false}, {"<html>", 4, false}, {strings.Repeat("x", 129), 4, false}} {
		_, e := readIPResponse(strings.NewReader(tt.s), tt.family)
		if (e == nil) != tt.ok {
			t.Fatalf("%q family %d: %v", tt.s, tt.family, e)
		}
	}
}
