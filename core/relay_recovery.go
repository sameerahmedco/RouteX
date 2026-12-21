package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// Validate the original configuration and conflicts BEFORE stopping anything.
// Never use a replacement config supplied by the reconnect request.
func validateRestart(old Relay) error {
	name, err := configName(old.Config)
	if err != nil || name != old.Name {
		return errors.New("Invalid owned VPN recovery record")
	}
	ip, err := ipv4(old.Target)
	if err != nil {
		return err
	}
	f, err := openConfig(old.Config)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil || len(b) > 65536 {
		return errors.New("Cannot read saved VPN configuration")
	}
	endpoint, err := validateConfigMode(string(b), ip, old.Mode)
	if err != nil {
		return err
	}
	if old.Endpoint == "" || old.Endpoint != endpoint {
		return errors.New("Saved VPN endpoint changed; disconnect the recovery record and reconnect explicitly")
	}
	owned, err := managedWarp()
	if err != nil || owned {
		return errors.New("Restore the earlier RouteX WARP connection before reconnecting")
	}
	if warpPath() != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		state, err := warpStatus(ctx)
		if err != nil || state != "disconnected" {
			return errors.New("Disconnect WARP in its official client first")
		}
	}
	g, err := detectGames()
	if err != nil || g["valorant"] || g["cs2"] {
		return errors.New("Close detected games before reconnecting; game detection must be available")
	}
	return nil
}

// The on-disk ownership journal is deliberately NOT removed by a restart.
// Service removal/installation failures therefore remain recoverable on relaunch.
func restartTrackedRelay(old Relay, validate func(Relay) error, action func(bool, string) error, wait func(string, string) (string, error)) error {
	if old.Name == "" || old.Config == "" || old.Target == "" || (old.Mode != "full" && old.Mode != "split") {
		return errors.New("No valid owned VPN configuration to reconnect")
	}
	if old.State != "running" && old.State != "stopped" && old.State != "not installed" {
		return fmt.Errorf("Service state %s is not ready; refresh VPN status first", old.State)
	}
	if err := validate(old); err != nil {
		return err
	}
	if old.State != "not installed" {
		if err := action(false, old.Name); err != nil {
			return fmt.Errorf("Could not stop the saved VPN: %w", err)
		}
		if _, err := wait(old.Name, "not installed"); err != nil {
			return err
		}
	}
	if err := action(true, old.Config); err != nil {
		return fmt.Errorf("Could not start the saved VPN: %w", err)
	}
	if _, err := wait(old.Name, "running"); err != nil {
		return err
	}
	return nil
}
