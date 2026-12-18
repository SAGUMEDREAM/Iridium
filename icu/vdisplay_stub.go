//go:build !darwin

package icu

import (
	"context"
	"fmt"
	"runtime"
)

// RunVirtualDisplayDaemon is macOS-only in this build.
func RunVirtualDisplayDaemon(_ context.Context, _, _ int, _, _ bool, _ string) error {
	return fmt.Errorf("virtual display is macOS-only in this build (current OS: %s)", runtime.GOOS)
}
