//go:build !darwin && !linux

package cu

import (
	"fmt"
	"runtime"
)

// NewNativeBackend returns an error on platforms whose native backend is not wired yet.
func NewNativeBackend() (Backend, error) {
	return nil, fmt.Errorf("native cu requires macOS or Linux with X11 (current OS: %s)", runtime.GOOS)
}

// RunPointer is used only by the macOS input backend.
func RunPointer() {}
