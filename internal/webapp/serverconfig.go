package webapp

import (
	"os"
	"path/filepath"
	"strings"
)

// WebServerTargets is operator configuration. It contains origins only,
// never desktop cookies or device keys.
func WebServerTargets() string {
	if value, set := os.LookupEnv("IRIDIUM_WEB_SERVERS"); set {
		return value
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, "Iridium", "web-servers.txt"))
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(string(data)), ",")
}
