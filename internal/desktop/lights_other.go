//go:build !darwin

package desktop

import "github.com/egoist/mygo"

// showLights: a Mac's own buttons alone are the system's (lights_darwin.go).
func showLights(*mygo.Window, int) {}
