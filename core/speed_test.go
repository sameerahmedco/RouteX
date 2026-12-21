package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSpeedTransfers(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("bytes") != "1024" {
			t.Error("incorrect size parameter")
		}
		if r.URL.Path == "/__up" {
			n, e := io.Copy(io.Discard, r.Body)
			if n != 1024 || e != nil {
				t.Errorf("upload: %d %v", n, e)
			}
			w.WriteHeader(200)
			return
		}
		if r.URL.Path != "/__down" {
			t.Error("bad path")
		}
		io.WriteString(w, strings.Repeat("a", 1024))
	}))
	defer s.Close()
	for _, up := range []bool{false, true} {
		r := speedTransfer(context.Background(), s.Client(), s.URL, up, 1024)
		if r.Mbps <= 0 || r.Bytes != 1024 || r.Error != "" {
			t.Fatalf("unexpected result: %+v", r)
		}
	}
}
func TestSpeedRejectsUnexpectedTransfers(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{{"short", 200, "x"}, {"long", 200, strings.Repeat("a", 1025)}, {"blocked", 403, "denied"}, {"redirect", 302, ""}} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.code); io.WriteString(w, tc.body) }))
			defer s.Close()
			v := speedTransfer(context.Background(), s.Client(), s.URL, false, 1024)
			if v.Error == "" || v.Mbps != -1 {
				t.Fatalf("false reading %+v", v)
			}
		})
	}
}
func TestSpeedCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	v := runSpeed(ctx, &http.Client{}, "https://example.invalid")
	if !v.Cancelled || v.Upload.Mbps != -1 || v.Upload.Error == "" || v.Download.Mbps != -1 {
		t.Fatalf("bad cancellation %+v", v)
	}
}
func TestSpeedRouteLock(t *testing.T) {
	n := &nativeEngine{}
	n.route.Lock()
	defer n.route.Unlock()
	for _, op := range []string{"speed/run", "dashboard/sample"} {
		code, _ := safeDispatch(n, nativeRequest{1, op, json.RawMessage(`{}`)})
		if code == 200 {
			t.Fatal("overlapping route operation accepted")
		}
	}
}
