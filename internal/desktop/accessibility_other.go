//go:build !darwin

package desktop

func showAccessibility()         {}
func watchAccessibility() func() { return func() {} }
func tccGranted() bool           { return true }
