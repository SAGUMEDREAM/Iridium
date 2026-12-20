package webapp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWebServerTargetsFile(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("HOME", base)
	old, had := os.LookupEnv("IRIDIUM_WEB_SERVERS")
	os.Unsetenv("IRIDIUM_WEB_SERVERS")
	t.Cleanup(func() {
		if had {
			os.Setenv("IRIDIUM_WEB_SERVERS", old)
		} else {
			os.Unsetenv("IRIDIUM_WEB_SERVERS")
		}
	})
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "Iridium")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "web-servers.txt"), []byte("https://a.example\nhttps://b.example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := WebServerTargets(); got != "https://a.example,https://b.example" {
		t.Fatal(got)
	}
	t.Setenv("IRIDIUM_WEB_SERVERS", "")
	if WebServerTargets() != "" {
		t.Fatal("empty explicit environment did not disable file")
	}
}
