package main

import (
	"errors"
	"fmt"
)

const pairFile = "focus-pair.json"

type focusPair struct {
	Foreground focusIdentity `json:"foreground"`
	Background focusIdentity `json:"background"`
}

func pairRecord() (focusPair, bool, error) {
	var p focusPair
	ok, e := readState(pairFile, &p)
	if e == nil && ok && (!validPriority(p.Foreground, false) || !validPriority(p.Background, true) || p.Foreground.PID == p.Background.PID) {
		e = errors.New("Invalid linked priority record; preserve recovery files and review priorities")
	}
	return p, ok, e
}

// Never adopt or restore a pre-existing independent priority session.
func pairRecordsMatch(p focusPair) (bool, bool, error) {
	a, active, e := priorityRecord(false)
	if e != nil {
		return false, false, e
	}
	b, relief, e := priorityRecord(true)
	if e != nil {
		return false, false, e
	}
	if (active && !sameFocus(a, p.Foreground)) || (relief && !sameFocus(b, p.Background)) {
		return active, relief, errors.New("Linked session does not match saved priorities; review manual recovery")
	}
	return active, relief, nil
}

func applyPair(p focusPair) error {
	if !validPriority(p.Foreground, false) || !validPriority(p.Background, true) || p.Foreground.PID == p.Background.PID {
		return errors.New("Select a supported foreground and optional background application")
	}
	if _, ok, e := pairRecord(); e != nil {
		return e
	} else if ok {
		return errors.New("Restore the previous linked session first")
	}
	for _, relief := range []bool{false, true} {
		if _, ok, e := priorityRecord(relief); e != nil {
			return e
		} else if ok {
			return errors.New("Restore existing priorities before starting a linked session")
		}
	}
	// Confirm both identities before writing anything. applyPriority rechecks them.
	for _, i := range []focusIdentity{p.Foreground, p.Background} {
		h, e := focusOpen(i.PID, false)
		if e != nil {
			return e
		}
		same := sameFocus(i, h.identity) && h.identity.Priority == focusNormal
		h.close()
		if !same {
			return errors.New("An application changed or is no longer normal priority; refresh the list")
		}
	}
	if e := writeState(pairFile, p); e != nil {
		return e
	}
	// Foreground first, so an interruption never leaves a background-only change
	// without the journal. Rollback verifies the saved original identity.
	if e := applyPriority(p.Foreground, false); e != nil {
		_, r := restoreAllPriorities()
		return errors.Join(e, r)
	}
	if e := applyPriority(p.Background, true); e != nil {
		_, r := restoreAllPriorities()
		return errors.Join(e, r)
	}
	return nil
}

// Called under boostMu on the existing UI recovery poll. Ambiguous identity or
// permission errors never trigger restoration of an unrelated process.
func reconcilePair() (string, error) {
	p, ok, e := pairRecord()
	if e != nil || !ok {
		return "", e
	}
	active, _, e := pairRecordsMatch(p)
	if e != nil {
		return "", e
	}
	if active {
		h, e := focusOpen(p.Foreground.PID, false)
		if e != nil && !errors.Is(e, errFocusGone) {
			return "", e
		}
		if e == nil {
			same := sameFocus(p.Foreground, h.identity)
			priority := h.identity.Priority
			h.close()
			if same && priority == focusAbove {
				return "", nil
			}
		}
	}
	if _, e := restoreAllPriorities(); e != nil {
		return "", fmt.Errorf("Linked session recovery pending: %w", e)
	}
	return "Linked session ended; saved background priority restored or external changes preserved.", nil
}
