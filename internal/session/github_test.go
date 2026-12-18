package session

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestManagerGithubEnv(t *testing.T) {
	t.Parallel()
	m := &Manager{}
	m.ghOnce.Do(func() {})
	m.ghExe = filepath.Join(t.TempDir(), "iridium")
	m.ghShim = filepath.Join(t.TempDir(), "bin")

	env := m.GithubEnv([]string{"PATH=/usr/bin", "KEEP=1"})
	got := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			got[k] = v
		}
	}
	if got["KEEP"] != "1" {
		t.Fatalf("lost unrelated env: %v", env)
	}
	if got["GIT_CONFIG_COUNT"] != "2" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 2", got["GIT_CONFIG_COUNT"])
	}
	if got["GIT_CONFIG_KEY_0"] != "credential.https://github.com.helper" || got["GIT_CONFIG_VALUE_0"] != "" {
		t.Fatalf("first helper entry = (%q, %q)", got["GIT_CONFIG_KEY_0"], got["GIT_CONFIG_VALUE_0"])
	}
	if !strings.Contains(got["GIT_CONFIG_VALUE_1"], "ir github credential") {
		t.Fatalf("second helper entry = %q", got["GIT_CONFIG_VALUE_1"])
	}
	if got["IR_GH_SHIM"] != m.ghShim {
		t.Fatalf("IR_GH_SHIM = %q, want %q", got["IR_GH_SHIM"], m.ghShim)
	}
	if !strings.HasPrefix(got["PATH"], m.ghShim) {
		t.Fatalf("PATH = %q, want prefix %q", got["PATH"], m.ghShim)
	}
}
