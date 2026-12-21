//go:build !windows

package main

import (
	"context"
	"errors"
)

func warpPath() string { return "" }
func warpStatus(context.Context) (string, error) {
	return "unknown", errors.New("WARP integration requires Windows")
}
func warpChange(context.Context, string) error {
	return errors.New("WARP integration requires Windows")
}
func verifyWarp(context.Context) (string, error) {
	return "", errors.New("WARP integration requires Windows")
}
