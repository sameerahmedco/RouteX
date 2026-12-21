//go:build windows

package main

import "testing"

// Read-only smoke test for the actual Win32 enumeration path. No application
// is closed by this test. Run on an interactive Windows 10/11 session.
func TestNativeWindowEnumeration(t *testing.T) {
	apps, err := backgroundApps()
	if err != nil {
		t.Fatal(err)
	}
	if apps == nil {
		t.Fatal("expected an empty or populated list, not null")
	}
	for _, a := range apps {
		if _, ok := backgroundNames[a.Name]; !ok || a.Windows < 1 {
			t.Fatalf("invalid app: %+v", a)
		}
	}
	if err := closeBackground("explorer"); err == nil {
		t.Fatal("system process must be refused")
	}
}
