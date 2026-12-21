//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func dnsAdministrator() bool { r, _, _ := shell32.NewProc("IsUserAnAdmin").Call(); return r != 0 }
func readDNSAdapter(guid string) (dnsAdapter, error) {
	if guid != "" && !validGUID(guid) {
		return dnsAdapter{}, errors.New("Invalid DNS adapter identity")
	}
	script := `$ErrorActionPreference='Stop'; $OutputEncoding=[Console]::OutputEncoding=[Text.UTF8Encoding]::new(); `
	if guid == "" {
		script += `if ((Get-CimInstance Win32_ComputerSystem).PartOfDomain) { throw 'Domain-managed PCs are not supported' }; $routes=@(Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Where-Object {$_.State -eq 'Alive'} | Select-Object -ExpandProperty InterfaceIndex -Unique); if($routes.Count -ne 1){throw 'Multiple or missing default adapters'}; $a=@(Get-NetAdapter -Physical | Where-Object {$_.ifIndex -eq $routes[0] -and $_.Status -eq 'Up'}); if($a.Count -ne 1){throw 'Physical default adapter required; disconnect VPNs'}; if(@(Get-NetRoute -AddressFamily IPv4 | Where-Object {$_.DestinationPrefix -eq '0.0.0.0/1' -or $_.DestinationPrefix -eq '128.0.0.0/1'}).Count -ne 0){throw 'Split default route detected; disconnect VPNs'}; `
	} else {
		script += `$a=@(Get-NetAdapter -IncludeHidden | Where-Object {([string]$_.InterfaceGuid).Trim('{}') -eq '` + guid + `'}); if($a.Count -ne 1){throw 'Saved adapter not found'}; `
	}
	script += `$a=$a[0]; $g=([string]$a.InterfaceGuid).Trim('{}'); $k='HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\{'+$g+'}'; $p=Get-ItemProperty -LiteralPath $k; $s=[string]$p.NameServer; $eff=(@(Get-DnsClientServerAddress -InterfaceIndex $a.ifIndex -AddressFamily IPv4).ServerAddresses -join ","); [PSCustomObject]@{guid=$g;index=[int]$a.ifIndex;static=$s;name=[string]$a.Name;dhcp=[string]$p.DhcpNameServer;effective=$eff} | ConvertTo-Json -Compress`
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, powershellPath(), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return dnsAdapter{}, errors.New("Windows DNS adapter query timed out")
	}
	if e != nil {
		detail := strings.TrimSpace(string(b))
		if len(detail) > 400 {
			detail = detail[:400]
		}
		return dnsAdapter{}, fmt.Errorf("Windows DNS adapter query failed: %s", detail)
	}
	var a dnsAdapter
	if e = json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSpace(string(b)), "\ufeff")), &a); e != nil || !validGUID(a.Guid) || a.Index < 1 {
		return dnsAdapter{}, errors.New("Could not verify Windows DNS adapter identity")
	}
	return a, nil
}
func writeDNSAdapter(index int, primary, secondary string) error {
	if index < 1 || !dnsAdministrator() {
		return errors.New("DNS change requires administrator permission")
	}
	name := "name=" + strconv.Itoa(index)
	if primary == "" && secondary == "" {
		_, e := systemCommand("netsh.exe", "interface", "ipv4", "set", "dnsservers", name, "source=dhcp")
		return e
	}
	if dnsPairs[primary] == "" || dnsPairs[primary] != secondary {
		return errors.New("Unknown DNS resolver pair")
	}
	if _, e := systemCommand("netsh.exe", "interface", "ipv4", "set", "dnsservers", name, "source=static", "address="+primary, "validate=yes"); e != nil {
		return e
	}
	_, e := systemCommand("netsh.exe", "interface", "ipv4", "add", "dnsservers", name, "address="+secondary, "index=2", "validate=yes")
	return e
}
