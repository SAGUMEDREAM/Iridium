package session

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/platform"
)

type whereLauncher struct{ platform.Launcher }

func (whereLauncher) Where(name string) string {
	return "supervised holder " + name + " (/state/units/" + name + ".log)"
}

// A holder that never came up: said as no holder, with how it was run and where its output is.
func TestWaitHolderNeverUp(t *testing.T) {
	was := holderWait
	holderWait = 100 * time.Millisecond
	t.Cleanup(func() { holderWait = was })
	dir := t.TempDir()
	err := waitHolder(context.Background(), hold.NewInput(dir), dir, whereLauncher{}, "iridium-hold-x")
	if !errors.Is(err, hold.ErrNoHolder) || !strings.Contains(err.Error(), "/state/units/iridium-hold-x.log") {
		t.Fatalf("%v", err)
	}
}

// One that ended (its exit file): no error here, its exit read after.
func TestWaitHolderEnded(t *testing.T) {
	dir := t.TempDir()
	b, _ := json.Marshal(hold.Exit{From: "holder"})
	if err := os.WriteFile(filepath.Join(dir, hold.FileExit), append(b, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := waitHolder(context.Background(), hold.NewInput(dir), dir, whereLauncher{}, "u"); err != nil {
		t.Fatal(err)
	}
}
