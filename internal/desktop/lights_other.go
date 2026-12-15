//go:build !darwin

package desktop

// showLights, placeLights: a Mac's own buttons alone are the system's (lights_darwin.go).
func showLights(uintptr, int) {}

func placeLights(uintptr, float64, bool) {}

func lightsSpan(uintptr) float32 { return 0 }
