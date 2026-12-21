package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestQoSStatus(t *testing.T) {
	for _, tt := range []struct {
		name, raw         string
		active, conflicts int
		rate              uint64
	}{
		{"empty", `[]`, 0, 0, 0},
		{"one", `[{"Name":"RouteX-Managed-OneDrive.exe","Owner":"PowerShell / WMI","AppPathName":"OneDrive.exe","ThrottleRateAction":5000000}]`, 1, 0, 5},
		{"mixed", `[{"Name":"RouteX-Managed-OneDrive.exe","Owner":"PowerShell / WMI","AppPathName":"OneDrive.exe","ThrottleRateAction":5000000},{"Name":"RouteX-Managed-Dropbox.exe","Owner":"PowerShell / WMI","AppPathName":"Dropbox.exe","ThrottleRateAction":2000000}]`, 2, 0, 0},
		{"foreign owner", `[{"Name":"RouteX-Managed-OneDrive.exe","Owner":"Group Policy (Machine)","AppPathName":"OneDrive.exe","ThrottleRateAction":5000000}]`, 0, 1, 0},
		{"wrong app", `[{"Name":"RouteX-Managed-OneDrive.exe","Owner":"PowerShell / WMI","AppPathName":"other.exe","ThrottleRateAction":5000000}]`, 0, 1, 0},
		{"invalid rate", `[{"Name":"RouteX-Managed-OneDrive.exe","Owner":"PowerShell / WMI","AppPathName":"OneDrive.exe","ThrottleRateAction":0}]`, 0, 1, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, e := qosReportFromJSON([]byte(tt.raw))
			if e != nil || len(r.Groups) != 3 || r.Groups[0].Active != tt.active || r.Groups[0].Conflicts != tt.conflicts || r.Groups[0].Rate != tt.rate || r.Groups[0].Total != 3 {
				t.Fatalf("%+v %v", r, e)
			}
			if (tt.active+tt.conflicts == 0) != (r.Policies == "No RouteX policies listed") {
				t.Fatal(r.Policies)
			}
		})
	}
	p := qosPolicy{"RouteX-Managed-OneDrive.exe", "PowerShell / WMI", "OneDrive.exe", 5000000}
	b, _ := json.Marshal([]qosPolicy{p, p})
	r, e := qosReportFromJSON(b)
	if e != nil || r.Groups[0].Conflicts != 1 || r.Groups[0].Active != 0 {
		t.Fatal(r, e)
	}
	for _, raw := range []string{"null", "{}", "oops", `[{"ThrottleRateAction":-1}]`} {
		if _, e := qosReportFromJSON([]byte(raw)); e == nil {
			t.Fatal("accepted", raw)
		}
	}
}
func TestQoSScopedChanges(t *testing.T) {
	s, e := qosScript("release", "sync", "")
	if e != nil || !strings.Contains(s, "OneDrive.exe") || strings.Contains(s, "chrome.exe") || !strings.Contains(s, "$rate=[uint64]0") {
		t.Fatal(s, e)
	}
	s, e = qosScript("clear", "", "")
	if e != nil || !strings.Contains(s, "chrome.exe") || !strings.Contains(s, "OneDrive.exe") || strings.Contains(s, "-like") {
		t.Fatal(s, e)
	}
	s, e = qosScript("apply", "browser", "7")
	if e != nil || strings.Contains(s, "OneDrive.exe") || !strings.Contains(s, "7000000") || !strings.Contains(s, "Set-NetQosPolicy") || !strings.Contains(s, "exit 23") || !strings.Contains(s, "Policy readback mismatch") {
		t.Fatal(s, e)
	}
	for _, v := range [][3]string{{"release", "unknown", ""}, {"release", "sync", "3"}, {"clear", "sync", ""}, {"clear", "", "1"}, {"apply", "sync", "0"}, {"apply", "sync", "101"}, {"unknown", "sync", "5"}} {
		if _, e := qosScript(v[0], v[1], v[2]); e == nil {
			t.Fatal(v)
		}
	}
}

func TestQoSMeasurementConflict(t *testing.T) {
	n := testEngine()
	n.route.Lock()
	defer n.route.Unlock()
	for _, op := range []string{"qos/apply", "qos/release", "qos/clear"} {
		code, b := safeDispatch(n, nativeRequest{1, op, json.RawMessage(`{}`)})
		if code == 200 || !strings.Contains(string(b), "network measurement is running") {
			t.Fatalf("%s %d %s", op, code, b)
		}
	}
}
