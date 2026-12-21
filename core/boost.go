package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const highPerformance = "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c"

var errInstanceBusy = errors.New("RouteX is already running")

var guidRE = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)

type PowerRecord struct {
	Previous string `json:"previous"`
	Applied  string `json:"applied"`
}
type BoostStatus struct {
	Active    string `json:"active"`
	Available bool   `json:"available"`
	Managed   bool   `json:"managed"`
	Previous  string `json:"previous,omitempty"`
	Detail    string `json:"detail"`
}

func validGUID(s string) bool { return len(s) == 36 && guidRE.MatchString(s) }
func powerRecord() (PowerRecord, bool, error) {
	var r PowerRecord
	ok, e := readState("power.json", &r)
	if e == nil && ok && (!validGUID(r.Previous) || r.Applied != highPerformance) {
		e = errors.New("Invalid power recovery record; restore your power plan manually")
	}
	return r, ok, e
}

var powerGet = activePower
var powerAvailable = highPlanAvailable
var powerSet = setPower

func boostStatus() (BoostStatus, error) {
	a, e := powerGet()
	if e != nil {
		return BoostStatus{}, e
	}
	available, e := powerAvailable()
	if e != nil {
		return BoostStatus{}, e
	}
	r, ok, e := powerRecord()
	if e != nil {
		return BoostStatus{}, e
	}
	s := BoostStatus{Active: a, Available: available, Managed: ok, Previous: r.Previous, Detail: "No RouteX performance changes active"}
	if ok {
		if a == r.Applied {
			s.Detail = "High performance plan active; original plan saved"
		} else {
			s.Detail = "Power plan changed outside RouteX; restore will not overwrite the new selection"
		}
	} else if a == highPerformance {
		s.Detail = "High performance is already active (not changed by RouteX)"
	}
	return s, nil
}
func applyBoost() error {
	rs, e := tuneRecords()
	if e != nil {
		return e
	}
	for _, record := range rs {
		if t, _ := lookupTune(record.ID); t.Kind == "plan" {
			return errors.New("Restore the advanced power plan before enabling the legacy performance mode")
		}
	}

	r, ok, e := powerRecord()
	if e != nil {
		return e
	}
	a, e := powerGet()
	if e != nil {
		return e
	}
	if ok {
		if a == r.Applied {
			return nil
		}
		return errors.New("Resolve the previous saved performance session first using Restore")
	}
	if a == highPerformance {
		return nil
	}
	available, e := powerAvailable()
	if e != nil {
		return e
	}
	if !available {
		return errors.New("High performance plan is unavailable; use Windows Power settings instead")
	}
	r = PowerRecord{Previous: a, Applied: highPerformance}
	if e = writeState("power.json", r); e != nil {
		return e
	}
	if e = powerSet(highPerformance); e != nil {
		return fmt.Errorf("Power change failed; use Restore to resolve the saved session: %w", e)
	}
	return nil
}
func restoreBoost() error {
	r, ok, e := powerRecord()
	if e != nil || !ok {
		return e
	}
	a, e := powerGet()
	if e != nil {
		return e
	}
	if a == r.Applied {
		if e = powerSet(r.Previous); e != nil {
			return e
		}
	}
	return removeState("power.json")
}
func firstGUID(s string) (string, error) {
	v := guidRE.FindString(s)
	if v == "" {
		return "", errors.New("Windows did not return a power scheme GUID")
	}
	return strings.ToLower(v), nil
}
