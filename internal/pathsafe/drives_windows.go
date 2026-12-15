package pathsafe

import (
	"os"
	"strings"

	"github.com/kumoSleeping/iridium/internal/place"
	"golang.org/x/sys/windows"
)

// BrowserDrives returns place path components ("C" for C:\). A restricted
// drive is visible only through a readable directory on that drive.
func BrowserDrives(roots []string, readable func(string) (string, error)) ([]string, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	var out []string
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		letter := string(rune('A' + i))
		candidates := roots
		if len(candidates) == 0 {
			candidates = []string{letter + ":\\"}
		}
		for _, root := range candidates {
			if !place.IsDrive(root) || !strings.EqualFold(root[:1], letter) {
				continue
			}
			real, err := readable(root)
			if err != nil {
				continue
			}
			if info, err := os.Stat(real); err == nil && info.IsDir() {
				out = append(out, letter)
				break
			}
		}
	}
	return out, nil
}
