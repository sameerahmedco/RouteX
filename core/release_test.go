package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBoundedProfileRead(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	p, e := settingsPath()
	if e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.Truncate(1 << 30); e != nil {
		f.Close()
		t.Fatal(e)
	}
	f.Close()
	if _, e = loadProfiles(); e == nil {
		t.Fatal("oversize profile accepted")
	}
	if e = os.Remove(p); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(p, []byte("[]"), 0600); e != nil {
		t.Fatal(e)
	}
	if v, e := loadProfiles(); e != nil || len(v) != 0 {
		t.Fatal(v, e)
	}
}
func TestBoundedFileRejectsLink(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "file")
	l := filepath.Join(d, "link")
	if e := os.WriteFile(p, []byte("hello"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(p, l); e != nil {
		t.Skip("symlink unavailable")
	}
	if _, e := readBoundedFile(l, 32); e == nil {
		t.Fatal("link accepted")
	}
	if _, e := readBoundedFile(p, 4); e == nil {
		t.Fatal("oversize accepted")
	}
	if b, e := readBoundedFile(p, 5); e != nil || string(b) != "hello" {
		t.Fatal(string(b), e)
	}
}
func TestExclusiveShutdown(t *testing.T) {
	n := testEngine()
	n.app.settingsMu.Lock()
	locked := true
	defer func() {
		if locked {
			n.app.settingsMu.Unlock()
		}
	}()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	defer inW.Close()
	defer outR.Close()
	done := make(chan struct{})
	go func() { serveNative(n, bufio.NewScanner(inR), outW); outW.Close(); close(done) }()
	replies := make(chan nativeResponse, 4)
	go func() {
		d := json.NewDecoder(outR)
		for {
			var r nativeResponse
			if d.Decode(&r) != nil {
				return
			}
			replies <- r
		}
	}()
	fmt.Fprintln(inW, `{"id":1,"op":"profiles","data":{}}`)
	fmt.Fprintln(inW, `{"id":2,"op":"quit","data":{}}`)
	select {
	case r := <-replies:
		if r.ID != 2 || r.Status != 429 {
			t.Fatal(r)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown was not rejected promptly")
	}
	n.app.settingsMu.Unlock()
	locked = false
	select {
	case r := <-replies:
		if r.ID != 1 {
			t.Fatal(r)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not finish")
	}
	inW.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("pipe did not close")
	}
}
