package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMonitorSkipsBusyRoute(t *testing.T) {
	n := testEngine()
	n.route.Lock()
	defer n.route.Unlock()
	done := make(chan int, 1)
	go func() {
		code, body := safeDispatch(n, nativeRequest{1, "monitor/sample", json.RawMessage(`{}`)})
		var err map[string]string
		_ = json.Unmarshal(body, &err)
		if err["code"] != "BUSY" {
			done <- 0
			return
		}
		done <- code
	}()
	select {
	case code := <-done:
		if code != 429 {
			t.Fatal(code)
		}
	case <-time.After(time.Second):
		t.Fatal("monitor waited on a routing lock")
	}
}

func TestMonitorRespectsProbeThrottle(t *testing.T) {
	n := testEngine()
	n.app.lastProbe = time.Now()
	code, _ := safeDispatch(n, nativeRequest{1, "monitor/sample", json.RawMessage(`{"target":"127.0.0.1"}`)})
	if code != 429 {
		t.Fatalf("probe throttle bypassed: %d", code)
	}
	if !n.route.TryLock() {
		t.Fatal("monitor leaked routing lock")
	}
	n.route.Unlock()
}
