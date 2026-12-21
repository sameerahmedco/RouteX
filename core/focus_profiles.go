package main

import (
	"errors"
	"fmt"
)

const focusProfilesFile = "focus-profiles.json"

// Only executable allowlist keys are saved, never process IDs or paths. Loading
// a preference does not change Windows. A later boost still verifies both live identities.
type focusProfiles map[string]string

type focusProfileRequest struct {
	Foreground string `json:"foreground"`
	Background string `json:"background"`
}

func readFocusProfiles() (focusProfiles, error) {
	p := focusProfiles{}
	found, err := readState(focusProfilesFile, &p)
	if err != nil {
		return nil, err
	}
	if !found {
		return p, nil
	}
	if p == nil || len(p) > len(focusApps) {
		return nil, errors.New("Invalid saved workload profiles; preserve the settings file before repair")
	}
	for game, background := range p {
		if focusApps[game] == "" || reliefApps[background] == "" {
			return nil, errors.New("Invalid saved workload profile; no settings changed")
		}
	}
	return p, nil
}

func editFocusProfile(q focusProfileRequest, forget bool) (string, error) {
	if focusApps[q.Foreground] == "" || (!forget && reliefApps[q.Background] == "") {
		return "", errors.New("Select a supported workload and optional background app")
	}
	p, e := readFocusProfiles()
	if e != nil {
		return "", e
	}
	if forget {
		delete(p, q.Foreground)
	} else {
		p[q.Foreground] = q.Background
	}
	if e = writeState(focusProfilesFile, p); e != nil {
		return "", e
	}
	if forget {
		return fmt.Sprintf("Forgot saved pair for %s. No priorities changed.", focusApps[q.Foreground]), nil
	}
	return fmt.Sprintf("Saved %s + %s. No priorities changed; load the pair and confirm a boost when ready.", focusApps[q.Foreground], reliefApps[q.Background]), nil
}
