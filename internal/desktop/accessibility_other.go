//go:build !darwin

package desktop

// Only the macOS application menu calls this.
func showAccessibility() {}
