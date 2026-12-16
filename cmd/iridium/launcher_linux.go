package main

import (
	"os"
	"path/filepath"

	"github.com/kumoSleeping/iridium/internal/platform"
)

// systemdRuns is where systemd, the machine's init, says it runs (sd_booted); userManager is its
// user manager's socket under XDG_RUNTIME_DIR. Variables for tests.
var (
	systemdRuns = "/run/systemd/system"
	userManager = func() string {
		if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
			return filepath.Join(d, "systemd", "private")
		}
		return ""
	}
)

// launcher starts the holders: systemd user units where systemd runs this machine and a user
// manager is there; else (a container, a machine with another init) each under a supervisor of
// its own as on macOS (platform.Detached), files in state/units, so that a restart or an update of
// the daemon leaves them running and finds them again (2026-12-16: a container had neither
// systemd-run nor systemctl, and no holder started).
func launcher(state string) platform.Launcher {
	if _, err := os.Stat(systemdRuns); err == nil {
		if sock := userManager(); sock != "" {
			if _, err := os.Stat(sock); err == nil {
				return platform.Systemd{}
			}
		}
	}
	return &platform.Detached{Dir: filepath.Join(state, "units")}
}
