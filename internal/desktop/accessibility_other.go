//go:build !darwin

package desktop

func showAccessibility()         {}
func watchAccessibility() func() { return func() {} }
