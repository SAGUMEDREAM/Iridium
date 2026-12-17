//go:build !darwin

package cu

import (
	"fmt"
	"runtime"
)

// NewNativeBackend returns an error on platforms whose native backend is not wired yet.
func NewNativeBackend() (Backend, error) {
	return nil, fmt.Errorf("native cu backend is macOS-only in this build (current OS: %s)", runtime.GOOS)
}

// RunPointer is used only by the macOS input backend.
func RunPointer() {}
