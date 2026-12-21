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

// Use only supported NetAdapter cmdlets and an exact physical interface GUID.
// Never restart an adapter or modify a registry keyword directly.
func rssScript(guid string) (string, error) {
	if guid != "" && !validGUID(guid) {
		return "", errors.New("Invalid adapter identity")
	}
	s := `$ErrorActionPreference='Stop'; $OutputEncoding=[Console]::OutputEncoding=[Text.UTF8Encoding]::new(); if ((Get-CimInstance Win32_ComputerSystem).PartOfDomain) { throw 'Domain-managed PCs are not supported' }; `
	if guid == "" {
		s += `$routes=@(Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' | Where-Object {$_.State -eq 'Alive'} | Select-Object -ExpandProperty InterfaceIndex -Unique); if($routes.Count -ne 1){throw 'A single active default adapter is required'}; if(@(Get-NetRoute -AddressFamily IPv4 | Where-Object {$_.DestinationPrefix -eq '0.0.0.0/1' -or $_.DestinationPrefix -eq '128.0.0.0/1'}).Count){throw 'Split route detected; disconnect VPNs'}; $a=@(Get-NetAdapter -Physical | Where-Object {$_.ifIndex -eq $routes[0] -and $_.Status -eq 'Up'}); `
	} else {
		s += `$a=@(Get-NetAdapter -Physical | Where-Object {([string]$_.InterfaceGuid).Trim('{}') -eq '` + guid + `'}); `
	}
	s += `if($a.Count -ne 1){throw 'Original physical adapter not found; disconnect VPNs'}; $a=$a[0]; $r=@(Get-NetAdapterRss -ErrorAction Stop | Where-Object {$_.Name -eq $a.Name -and $_.InterfaceDescription -eq $a.InterfaceDescription}); $supported=($r.Count -eq 1 -and $null -ne $r[0].Enabled); `
	return s, nil
}
func runRSS(s string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, powershellPath(), "-NoProfile", "-NonInteractive", "-Command", s)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := c.CombinedOutput()
	if ctx.Err() != nil {
		return nil, errors.New("Windows RSS query or change timed out")
	}
	if e != nil {
		detail := strings.TrimSpace(string(b))
		if len(detail) > 350 {
			detail = detail[:350]
		}
		return nil, fmt.Errorf("Windows RSS: %s", detail)
	}
	return b, nil
}
func readRSSAdapter(guid string) (rssAdapter, error) {
	var a rssAdapter
	s, e := rssScript(guid)
	if e != nil {
		return a, e
	}
	b, e := runRSS(s + `[PSCustomObject]@{guid=([string]$a.InterfaceGuid).Trim('{}'); name=[string]$a.Name; supported=[bool]$supported; enabled=[bool]($supported -and $r[0].Enabled)} | ConvertTo-Json -Compress`)
	if e != nil {
		return a, e
	}
	if e = json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSpace(string(b)), "\ufeff")), &a); e != nil || !validGUID(a.GUID) {
		return rssAdapter{}, errors.New("Could not verify RSS adapter configuration")
	}
	return a, nil
}
func writeRSSAdapter(guid string, enable bool) error {
	if !validGUID(guid) || !dnsAdministrator() {
		return errors.New("RSS change requires an exact adapter identity and administrator permission")
	}
	queryGUID := guid
	if enable {
		queryGUID = ""
	} // Require the same single physical default adapter at write time.
	s, e := rssScript(queryGUID)
	if e != nil {
		return e
	}
	s += `if (([string]$a.InterfaceGuid).Trim('{}') -ne '` + guid + `') { throw 'Adapter identity changed; refresh' }; `
	// Recheck the expected current state immediately before mutation; avoid a wildcard Name.
	s += `if(!$supported){throw 'RSS is not supported'}; `
	if enable {
		s += `if($r[0].Enabled){throw 'RSS state changed; refresh'}; Enable-NetAdapterRss -InputObject $r[0] -NoRestart -Confirm:$false | Out-Null`
	} else {
		s += `if(!$r[0].Enabled){throw 'RSS state changed; refresh'}; Disable-NetAdapterRss -InputObject $r[0] -NoRestart -Confirm:$false | Out-Null`
	}
	_, e = runRSS(s)
	return e
}
