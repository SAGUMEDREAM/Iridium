package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kumoSleeping/iridium/internal/platform"
)

// systemd's user units where systemd runs the machine and its user manager is there; else (a
// container) supervised holders of their own, in state/units.
func TestLauncher(t *testing.T) {
	oldRuns, oldUser := systemdRuns, userManager
	t.Cleanup(func() { systemdRuns, userManager = oldRuns, oldUser })
	dir := t.TempDir()
	runs, sock := filepath.Join(dir, "system"), filepath.Join(dir, "private")
	state := filepath.Join(dir, "state")
	userManager = func() string { return sock }
	detached := func(l platform.Launcher) bool {
		d, ok := l.(*platform.Detached)
		return ok && d.Dir == filepath.Join(state, "units")
	}

	systemdRuns = runs
	if l := launcher(state); !detached(l) {
		t.Fatalf("no systemd: %#v", l)
	}
	os.Mkdir(runs, 0o755)
	if l := launcher(state); !detached(l) {
		t.Fatalf("systemd, no user manager: %#v", l)
	}
	os.WriteFile(sock, nil, 0o600)
	if l := launcher(state); l != (platform.Systemd{}) {
		t.Fatalf("systemd and its user manager: %#v", l)
	}
}
