package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var qosGroups = []string{"sync", "launchers", "browser"}
var qosApps = map[string][]string{"sync": {"OneDrive.exe", "Dropbox.exe", "GoogleDriveFS.exe"}, "launchers": {"EpicGamesLauncher.exe", "Battle.net.exe"}, "browser": {"chrome.exe", "msedge.exe", "firefox.exe"}}

const qosPrefix = "RouteX-Managed-"

type qosPolicy struct {
	Name               string
	Owner              string
	AppPathName        string
	ThrottleRateAction uint64
}
type qosGroupStatus struct {
	ID        string `json:"id"`
	Active    int    `json:"active"`
	Total     int    `json:"total"`
	Conflicts int    `json:"conflicts"`
	Rate      uint64 `json:"rate_mbps"` // 0 means mixed/absent/non-integral rates
}
type qosReport struct {
	Policies string           `json:"policies"`
	Groups   []qosGroupStatus `json:"groups"`
}

func qosOwned(p qosPolicy, app string) bool {
	return strings.EqualFold(p.Name, qosPrefix+app) && strings.EqualFold(p.Owner, "PowerShell / WMI") && strings.EqualFold(p.AppPathName, app) && p.ThrottleRateAction >= 1000000 && p.ThrottleRateAction <= 100000000
}
func qosReportFromJSON(raw []byte) (qosReport, error) {
	var policies []qosPolicy
	if err := json.Unmarshal(raw, &policies); err != nil || policies == nil || len(policies) > 512 {
		return qosReport{}, errors.New("Invalid Windows bandwidth policy response; refresh status")
	}
	r := qosReport{Groups: make([]qosGroupStatus, 0, 3)}
	var lines []string
	for _, group := range qosGroups {
		apps := qosApps[group]
		g := qosGroupStatus{ID: group, Total: len(apps)}
		var rate uint64
		mixed := false
		for _, app := range apps {
			var matches []qosPolicy
			for _, p := range policies {
				if strings.EqualFold(p.Name, qosPrefix+app) {
					matches = append(matches, p)
				}
			}
			if len(matches) == 0 {
				continue
			}
			if len(matches) != 1 || !qosOwned(matches[0], app) {
				g.Conflicts++
				lines = append(lines, app+": policy conflict; not managed")
				continue
			}
			v := matches[0].ThrottleRateAction
			if g.Active == 0 {
				rate = v
			} else if v != rate {
				mixed = true
			}
			g.Active++
			lines = append(lines, fmt.Sprintf("%s: %.2f Mbps upload cap", app, float64(v)/1e6))
		}
		if !mixed && rate%1000000 == 0 {
			g.Rate = rate / 1000000
		}
		r.Groups = append(r.Groups, g)
	}
	if len(lines) == 0 {
		r.Policies = "No RouteX policies listed"
	} else {
		r.Policies = strings.Join(lines, "\n")
	}
	return r, nil
}

// ActiveStore can contain policies from other administrators. Only exact known
// names with the expected application, owner and rate are eligible for mutation.
// A same-name collision is refused rather than deleted/replaced. Update existing
// rates in place; attempt rollback of only this transaction's changes on failure.
func qosScript(action, group, rate string) (string, error) {
	var apps []string
	switch action {
	case "clear":
		if group != "" {
			return "", errors.New("Clear all does not accept an app group")
		}
		for _, g := range qosGroups {
			apps = append(apps, qosApps[g]...)
		}
	case "apply", "release":
		apps = qosApps[group]
		if len(apps) == 0 {
			return "", errors.New("Unknown background app group")
		}
	default:
		return "", errors.New("Unknown bandwidth operation")
	}
	mb := 0
	if action == "apply" {
		var e error
		mb, e = strconv.Atoi(rate)
		if e != nil || mb < 1 || mb > 100 {
			return "", errors.New("Select 1-100 Mbps per background executable")
		}
	} else if rate != "" {
		return "", errors.New("Removal does not accept a rate")
	}
	var quoted []string
	for _, a := range apps {
		quoted = append(quoted, "'"+a+"'")
	}
	pre := fmt.Sprintf(`$ErrorActionPreference='Stop'; $apps=@(%s); $action='%s'; $rate=[uint64]%d; $old=@{}; $changed=@(); `, strings.Join(quoted, ","), action, mb*1000000)
	// Query all policies so access/query errors cannot be mistaken for absence.
	// Use the unformatted ThrottleRateAction property (bits/second).
	return pre + `function ReadPolicy($app) { $name='RouteX-Managed-'+$app; $found=@(Get-NetQosPolicy -PolicyStore ActiveStore | Where-Object { $_.Name -eq $name }); if ($found.Count -gt 1) { throw 'Ambiguous policy' }; if ($found.Count -eq 1) { $p=$found[0]; if ($p.Owner -ne 'PowerShell / WMI' -or $p.AppPathName -ne $app -or [uint64]$p.ThrottleRateAction -lt 1000000 -or [uint64]$p.ThrottleRateAction -gt 100000000) { throw 'Policy conflict' }; return [uint64]$p.ThrottleRateAction }; return [uint64]0 }; function PutPolicy($app,$value,$before) { $name='RouteX-Managed-'+$app; if ((ReadPolicy $app) -ne $before) { throw 'Policy changed externally' }; if ($value -eq $before) { return }; if ($value -eq 0) { Remove-NetQosPolicy -Name $name -PolicyStore ActiveStore -Confirm:$false | Out-Null } elseif ($before -eq 0) { New-NetQosPolicy -Name $name -AppPathNameMatchCondition $app -ThrottleRateActionBitsPerSecond $value -PolicyStore ActiveStore | Out-Null } else { Set-NetQosPolicy -Name $name -ThrottleRateActionBitsPerSecond $value -PolicyStore ActiveStore | Out-Null }; if ((ReadPolicy $app) -ne $value) { throw 'Policy readback mismatch' } }; try { foreach ($app in $apps) { $old[$app]=ReadPolicy $app } } catch { exit 21 }; try { foreach ($app in $apps) { if ($old[$app] -ne $rate) { if ((ReadPolicy $app) -ne $old[$app]) { throw 'Policy changed externally' }; $changed+=@($app); PutPolicy $app $rate $old[$app] } }; foreach ($app in $apps) { if ((ReadPolicy $app) -ne $rate) { throw 'Policy verification failed' } }; exit 0 } catch { $failed=$false; for ($i=$changed.Count-1;$i -ge 0;$i--) { $app=$changed[$i]; try { $current=ReadPolicy $app; if ($current -eq $old[$app]) { continue }; if ($current -ne $rate) { throw 'External change' }; PutPolicy $app $old[$app] $rate } catch { $failed=$true } }; if ($failed) { exit 23 }; exit 22 }`, nil
}
