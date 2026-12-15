//go:build !darwin

package desktop

// showLights: a Mac's own buttons alone are the system's (lights_darwin.go).
func showLights(uintptr, int) {}
