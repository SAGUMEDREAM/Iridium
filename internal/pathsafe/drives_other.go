//go:build !windows

package pathsafe

// BrowserDrives is only used on Windows.
func BrowserDrives([]string, func(string) (string, error)) ([]string, error) { return nil, ErrRelative }
