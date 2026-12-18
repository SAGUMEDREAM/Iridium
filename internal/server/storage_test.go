package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestStorageRepair(t *testing.T) {
	l := start(t)
	s := l.s
	// Never look at real home directories.
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("DSH_HOME", t.TempDir())
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", t.TempDir())
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "one"})
	l.waitReply("web", ch, "ok: one")
	id := l.agentOf(ch)
	if err := s.m.Stop(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		st, err := s.ss.State(id)
		if err != nil || time.Now().After(end) {
			t.Fatal("holder exit", err)
		}
		if !st.Live {
			break
		}
	}
	if err := s.m.ArchiveBatch(t.Context(), []string{ch}, true); err != nil {
		t.Fatal(err)
	}
	path := "/v1/internal/storage"
	await := func() spaceReport {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			var row spaceReport
			l.want(200, "web", "GET", path, nil, &row)
			if row.Error != "" || time.Now().After(end) {
				t.Fatal(row.Error, row.Running)
			}
			if row.Running == "" {
				return row
			}
		}
	}
	l.want(202, "web", "POST", path, spaceRequest{Action: "scan"}, nil)
	row := await()
	if len(row.Residual) != 1 || row.Residual[0] != id || row.Plan == "" {
		t.Fatalf("residuals: %v", row.Residual)
	}
	l.want(400, "web", "POST", path, spaceRequest{Action: "purge", Plan: row.Plan}, nil)
	req := spaceRequest{Action: "repair", Plan: row.Plan}
	l.want(202, "web", "POST", path, req, nil)
	if got := await(); len(got.Residual) != 0 || s.ch.In(ch, id) {
		t.Fatal("repair incomplete")
	}
	l.want(409, "web", "POST", path, req, nil)
}

func TestStorageQueueApply(t *testing.T) {
	l := start(t)
	s := l.s
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("DSH_HOME", t.TempDir())
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", t.TempDir())

	state := s.cfg.StatePath()
	legacyBak := filepath.Join(state, "iridium.db.greeted.bak")
	if err := os.WriteFile(legacyBak, []byte("oldbak"), 0600); err != nil {
		t.Fatal(err)
	}
	relFile := filepath.Join(state, "released", "old-id", "proc.json")
	if err := os.MkdirAll(filepath.Dir(relFile), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(relFile, []byte("rel"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.st.Post("satori", "s1", "login-updated", `{"ev":{"type":"login-updated"}}`); err != nil {
		t.Fatal(err)
	}

	path := "/v1/internal/storage"
	await := func() spaceReport {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			var row spaceReport
			l.want(200, "web", "GET", path, nil, &row)
			if row.Error != "" || time.Now().After(end) {
				t.Fatal(row.Error, row.Running)
			}
			if row.Running == "" {
				return row
			}
		}
	}

	l.want(202, "web", "POST", path, spaceRequest{Action: "scan"}, nil)
	row := await()
	find := func(r spaceReport, id string) CleanupQueueItem {
		for _, it := range r.Queue {
			if it.ID == id {
				return it
			}
		}
		t.Fatalf("missing queue item %s", id)
		return CleanupQueueItem{}
	}
	if find(row, queueBackupsLegacy).Count != 1 || find(row, queueReleased).Count != 1 || find(row, queueTransientLegacyDB).Count < 1 {
		t.Fatalf("unexpected queue counts: %+v", row.Queue)
	}

	l.want(202, "web", "POST", path, spaceRequest{
		Action:      "apply",
		Plan:        row.Plan,
		ItemIDs:     []string{queueBackupsLegacy, queueReleased, queueTransientLegacyDB},
		VacuumAfter: true,
	}, nil)
	after := await()
	if find(after, queueBackupsLegacy).Count != 0 || find(after, queueReleased).Count != 0 || find(after, queueTransientLegacyDB).Count != 0 {
		t.Fatalf("queue items not cleaned: %+v", after.Queue)
	}
	if _, err := os.Stat(legacyBak); !os.IsNotExist(err) {
		t.Fatalf("legacy backup still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(relFile)); !os.IsNotExist(err) {
		t.Fatalf("released dir still exists: %v", err)
	}
}
