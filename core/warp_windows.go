//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func warpPath() string {
	root := os.Getenv("ProgramFiles")
	if root == "" {
		root = `C:\Program Files`
	}
	path := filepath.Join(root, "Cloudflare", "Cloudflare WARP", "warp-cli.exe")
	if f, e := os.Stat(path); e == nil && f.Mode().IsRegular() {
		return path
	}
	return ""
}
func warpCommand(parent context.Context, arg string) (string, error) {
	switch arg {
	case "status", "connect", "disconnect":
	default:
		return "", errors.New("Unsupported WARP command")
	}
	p := warpPath()
	if p == "" {
		return "", errors.New("Official WARP CLI not found. Install and initialize Cloudflare WARP for Windows")
	}
	ctx, cancel := context.WithTimeout(parent, 7*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, arg)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.CombinedOutput()
	if e != nil {
		return "", fmt.Errorf("WARP %s failed; use the official client to check registration, permissions or connectivity", arg)
	}
	return string(b), nil
}
func warpStatus(ctx context.Context) (string, error) {
	out, e := warpCommand(ctx, "status")
	if e != nil {
		return "unknown", e
	}
	s := parseWarpStatus(out)
	if s == "unknown" {
		return s, errors.New("WARP state not recognized; use the official app and verify personal WARP is disconnected")
	}
	return s, nil
}
func warpChange(ctx context.Context, arg string) error { _, e := warpCommand(ctx, arg); return e }
func verifyWarp(parent context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	defer t.CloseIdleConnections()
	client := &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("Unexpected redirect") }}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://www.cloudflare.com/cdn-cgi/trace", nil)
	if e != nil {
		return "", e
	}
	res, e := client.Do(req)
	if e != nil {
		return "", errors.New("Cannot confirm WARP traffic tunnel via Cloudflare")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", errors.New("Cloudflare trace returned an unexpected status")
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 8192))
	if e != nil {
		return "", e
	}
	enabled := false
	colo := ""
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "warp=on" || line == "warp=plus" {
			enabled = true
		}
		if strings.HasPrefix(line, "colo=") {
			v := strings.TrimPrefix(line, "colo=")
			if len(v) == 3 && strings.IndexFunc(v, func(r rune) bool { return r < 'A' || r > 'Z' }) < 0 {
				colo = v
			}
		}
	}
	if !enabled {
		return "", errors.New("WARP traffic tunnel not verified. Select Traffic and DNS / WARP mode, not DNS-only")
	}
	return colo, nil
}
