//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func runDoHScript(script string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, powershellPath(), "-NoProfile", "-NonInteractive", "-Command", `$ErrorActionPreference='Stop'; $OutputEncoding=[Console]::OutputEncoding=[Text.UTF8Encoding]::new(); `+script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return nil, errors.New("Windows encrypted DNS command timed out; check recovery status")
	}
	if e != nil {
		detail := strings.TrimSpace(string(b))
		if len(detail) > 500 {
			detail = detail[:500]
		}
		return nil, fmt.Errorf("Windows encrypted DNS command failed: %s", detail)
	}
	return []byte(strings.TrimPrefix(strings.TrimSpace(string(b)), "\ufeff")), nil
}
func checkWindowsDoHPolicy() error {
	// Conservative: no domain PCs, DNS client policy keys, or effective NRPT.
	_, e := runDoHScript(`if ([int](Get-CimInstance Win32_OperatingSystem).BuildNumber -lt 22000) { throw 'Requires Windows 11 or later supported Windows build' }; if ((Get-CimInstance Win32_ComputerSystem).PartOfDomain) { throw 'Domain-managed PCs are not supported' }; if (Test-Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient') { throw 'DNS policy registry key exists; managed DNS is not supported' }; if (@(Get-DnsClientNrptPolicy -Effective | Where-Object {$_}).Count -gt 0) { throw 'Effective NRPT policy exists; managed DNS is not supported' }; Get-Command Get-DnsClientDohServerAddress,Set-DnsClientDohServerAddress -ErrorAction Stop | Out-Null`)
	return e
}
func readWindowsDoH(address string) (dohEntry, error) {
	if _, ok := knownDoH(address); !ok {
		return dohEntry{}, errors.New("Unknown encrypted DNS address")
	}
	b, e := runDoHScript(`$d=@(Get-DnsClientDohServerAddress -ServerAddress '` + address + `'); if($d.Count -ne 1 -or $null -eq $d[0].AutoUpgrade -or $null -eq $d[0].AllowFallbackToUdp) { throw 'Existing Windows DoH entry not found or incomplete' }; $v=$d[0]; [PSCustomObject]@{address=[string]$v.ServerAddress;template=[string]$v.DohTemplate;auto=[bool]$v.AutoUpgrade;fallback=[bool]$v.AllowFallbackToUdp} | ConvertTo-Json -Compress`)
	if e != nil {
		return dohEntry{}, e
	}
	var d dohEntry
	if e = json.Unmarshal(b, &d); e != nil || d.Address != address || !validDohEntry(d) {
		return dohEntry{}, errors.New("Existing Windows encrypted DNS entry or template is not recognized; no change permitted")
	}
	return d, nil
}
func writeWindowsDoH(d dohEntry) error {
	if !validDohEntry(d) || !dnsAdministrator() {
		return errors.New("Invalid encrypted DNS entry or insufficient administrator permission")
	}
	flag := func(b bool) string {
		if b {
			return "$true"
		}
		return "$false"
	}
	// Template is constrained to one of three exact documented URLs; no new
	// servers or global policy changes. Preserve template on update.
	_, e := runDoHScript(`Set-DnsClientDohServerAddress -ServerAddress '` + d.Address + `' -DohTemplate '` + d.Template + `' -AutoUpgrade ` + flag(d.Auto) + ` -AllowFallbackToUdp ` + flag(d.Fallback) + ` -Confirm:$false | Out-Null`)
	return e
}
