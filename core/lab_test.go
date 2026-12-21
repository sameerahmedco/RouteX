package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLabHost(t *testing.T) {
	for _, v := range []string{"example.com", " EXAMPLE.NET ", ""} {
		if _, e := labHost(v); e != nil {
			t.Fatal(v, e)
		}
	}
	for _, v := range []string{"https://example.com", "example.com/a", "example.com?token=x", "user@example.com", "1.2.3.4", "[::1]", "example.com:443", "localhost", "-bad.com", "example.com\nfoo", "x%20.example.com"} {
		if _, e := labHost(v); e == nil {
			t.Fatal("accepted", v)
		}
	}
}
func TestLabRanking(t *testing.T) {
	calls := map[string]int{}
	// Each path is serial, but distinct paths run concurrently; use a channel
	// to protect the test counter while exercising concurrency in compareHTTPS.
	lock := make(chan struct{}, 1)
	lock <- struct{}{}
	r := compareHTTPS(context.Background(), "example.com", []string{"http://fast.example:8080", "socks5://partial.example:1080", "http://dead.example:8080", "http://tie.example:8080"}, func(ctx context.Context, u *url.URL, d string) (webSample, error) {
		if d != "https://example.com/" {
			return webSample{}, errors.New("incorrect destination")
		}
		k := "direct"
		if u != nil {
			k = u.Hostname()
		}
		<-lock
		calls[k]++
		n := calls[k]
		lock <- struct{}{}
		switch k {
		case "fast.example":
			return webSample{Total: float64(n * 10)}, nil
		case "partial.example":
			if n == 2 {
				return webSample{}, errors.New("failed")
			}
			return webSample{Total: 1}, nil
		case "dead.example":
			return webSample{}, errors.New("failed")
		}
		return webSample{Total: float64(n * 20)}, nil
	})
	if len(r.Rows) != 5 || r.Rows[0].Path != "http://fast.example:8080" || r.Rows[0].Median != 20 || r.Rows[0].Worst != 30 || r.Rows[1].Path != "Current network (no HTTP proxy)" || r.Rows[3].Replies != 2 || r.Rows[4].Median != -1 || r.Rows[4].Replies != 0 {
		t.Fatalf("%+v", r)
	}
	for k, n := range calls {
		if n != 3 {
			t.Fatal(k, n)
		}
	}
}
func TestLabCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := compareHTTPS(ctx, "example.com", nil, func(context.Context, *url.URL, string) (webSample, error) {
		t.Error("called after cancel")
		return webSample{}, nil
	})
	if r.Rows[0].Replies != 0 || r.Rows[0].Median != -1 {
		t.Fatal(r)
	}
}
func TestLabHistoryAndExport(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	n := testEngine()
	for i := 0; i < labHistoryLimit+3; i++ {
		if e := saveLabRun(labRun{At: time.Now().Format(time.RFC3339), Host: "example.com", Rows: []labRow{{Path: "=danger", Replies: 0, Attempts: 3, Median: -1, Worst: -1}}}); e != nil {
			t.Fatal(e)
		}
	}
	code, b := n.dispatch(nativeRequest{1, "lab/history", json.RawMessage(`{}`)})
	var v []labRun
	if code != 200 || json.Unmarshal(b, &v) != nil || len(v) != labHistoryLimit {
		t.Fatal(code, string(b))
	}
	code, b = n.dispatch(nativeRequest{2, "lab/export", json.RawMessage(`{}`)})
	var report map[string]string
	if code != 200 || json.Unmarshal(b, &report) != nil {
		t.Fatal(code, string(b))
	}
	f, e := os.Open(report["path"])
	if e != nil {
		t.Fatal(e)
	}
	rows, e := csv.NewReader(f).ReadAll()
	f.Close()
	if e != nil || len(rows) != labHistoryLimit+1 || rows[1][2] != "'=danger" || rows[1][5] != "" || filepath.Ext(report["path"]) != ".csv" {
		t.Fatal(rows, e)
	}
	code, _ = n.dispatch(nativeRequest{3, "lab/clear", json.RawMessage(`{}`)})
	v, e = labHistory()
	if code != 200 || e != nil || len(v) != 0 {
		t.Fatal(code, v, e)
	}
	if _, e = os.Stat(report["path"]); e != nil {
		t.Fatal("clear deleted export", e)
	}
}
func TestLabRouteLock(t *testing.T) {
	n := testEngine()
	n.route.Lock()
	defer n.route.Unlock()
	code, b := n.dispatch(nativeRequest{1, "lab/run", json.RawMessage(`{"target":"example.com"}`)})
	if code == 200 || !strings.Contains(string(b), "current route operation") {
		t.Fatal(code, string(b))
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	code, _ = n.dispatch(nativeRequest{2, "lab/history", json.RawMessage(`{}`)})
	if code != 200 {
		t.Fatal("history unnecessarily blocked", code)
	}
}
