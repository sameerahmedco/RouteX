//go:build windows

package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
)

func fpsCapture(game string) (FPSResult, error) {
	p, e := gameProcess(game)
	if e != nil {
		return FPSResult{}, e
	}
	appDir, e := desktopDir()
	if e != nil {
		return FPSResult{}, e
	}
	tool := filepath.Join(appDir, "PresentMon.exe")
	if s, e := os.Stat(tool); e != nil || !s.Mode().IsRegular() {
		return FPSResult{}, errors.New("Put the official PresentMon console executable beside RouteX.exe, named PresentMon.exe")
	}
	dir, e := os.MkdirTemp("", "routex-fps-")
	if e != nil {
		return FPSResult{}, e
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "frames.csv")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tool, "--process_name", p, "--output_file", out, "--timed", "5", "--terminate_after_timed", "--session_name", "RouteX-ETW", "--no_console_stats", "--v1_metrics")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if e = cmd.Run(); e != nil {
		return FPSResult{}, fmt.Errorf("PresentMon failed (use the official 2.x console build, check ETW permissions): %w", e)
	}
	f, e := os.Open(out)
	if e != nil {
		return FPSResult{}, errors.New("PresentMon returned no frames")
	}
	defer f.Close()
	return frameStats(io.LimitReader(f, 64<<20), p)
}
func powershellPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}
func qosChange(action, group, rate string) error {
	s, e := qosScript(action, group, rate)
	if e != nil {
		return e
	}
	v := utf16.Encode([]rune(s))
	b := make([]byte, len(v)*2)
	for i, n := range v {
		binary.LittleEndian.PutUint16(b[i*2:], n)
	}
	e = runElevated(powershellPath(), "-NoProfile -NonInteractive -EncodedCommand "+base64.StdEncoding.EncodeToString(b))
	if e != nil {
		switch {
		case strings.Contains(e.Error(), "exit code 21."):
			return errors.New("Bandwidth preflight failed: conflicting policy or Windows QoS unavailable. No changes attempted.")
		case strings.Contains(e.Error(), "exit code 22."):
			return errors.New("Bandwidth change failed. Previous rates restored where checked; refresh status.")
		case strings.Contains(e.Error(), "exit code 23."):
			return errors.New("Bandwidth recovery incomplete. Refresh status and release the affected group; check Windows QoS policies.")
		}
	}
	return e
}
func qosList() (qosReport, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, powershellPath(), "-NoProfile", "-NonInteractive", "-Command", `$ErrorActionPreference='Stop'; [Console]::OutputEncoding=[System.Text.Encoding]::UTF8; $rows=@(Get-NetQosPolicy -PolicyStore ActiveStore | Where-Object { $_.Name -like 'RouteX-Managed-*' } | Select-Object Name,Owner,AppPathName,ThrottleRateAction); ConvertTo-Json -InputObject $rows -Compress`)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.Output()
	if ctx.Err() != nil {
		return qosReport{}, errors.New("Windows bandwidth policy query timed out; retry or review Windows networking services")
	}
	if e != nil {
		return qosReport{}, fmt.Errorf("Windows bandwidth policy query failed: %w; check permissions and NetQosPolicy support", e)
	}
	return qosReportFromJSON([]byte(strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))))
}
