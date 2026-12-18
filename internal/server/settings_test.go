package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
)

// The settings page's fields: read, changed in part, saved to the config file beside what the
// file has of its own, in force at once; only panels change them, channels see none.
func TestSettings(t *testing.T) {
	t.Parallel()
	var path, state string
	l := startWith(t, func(s *Server, cfg config.Config, work string) {
		path, state = filepath.Join(filepath.Dir(cfg.StateDir), "config.json"), cfg.StateDir
		// The file has a field of its own the settings must keep.
		c := cfg
		c.FolderRoots = []string{work}
		if err := c.Save(path); err != nil {
			t.Fatal(err)
		}
		s.ConfigPath = path
	})
	var st api.Settings
	l.want(200, "web", "GET", "/v1/internal/settings", nil, &st)
	if st.IdleReap != "30m" || st.Modes == nil || st.Lang != "" {
		t.Fatalf("defaults: %+v", st)
	}

	reap := "15m"
	fr, zh := "fr", "zh"
	l.want(400, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{Lang: &fr}, nil)
	l.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{IdleReap: &reap, Modes: map[string]string{"claude": "plan", "codex": "untrusted"}, Lang: &zh}, &st)
	if st.IdleReap != "15m" || st.Modes["claude"] != "plan" || st.Modes["codex"] != "untrusted" || st.Lang != "zh" {
		t.Fatalf("after the change: %+v", st)
	}
	if tu := l.s.m.Tuned(); tu.IdleReap != 15*time.Minute || tu.Modes["claude"] != "plan" {
		t.Fatalf("not in force: %+v", tu)
	}
	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.IdleReap.D() != 15*time.Minute || saved.Modes["codex"] != "untrusted" || !slices.Equal(saved.FolderRoots, []string{l.work}) || saved.Lang != "zh" {
		t.Fatalf("file: %+v", saved)
	}

	// A new session starts in the agent's default mode, now plan.
	created := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "hi"})
	l.waitReply("web", created, "ok: hi")
	agent := l.agentOf(created)
	var ss api.SessionState
	l.want(200, "web", "GET", "/v1/internal/sessions/"+agent, nil, &ss)
	if ss.Mode != "plan" {
		t.Errorf("new session's mode %q, want plan", ss.Mode)
	}
	// Its agent is told the user's language.
	if b, err := os.ReadFile(filepath.Join(state, "hold", agent, "system-prompt.md")); err != nil || !strings.Contains(string(b), ` language="Chinese"/>`) {
		t.Errorf("system prompt %q %v", b, err)
	}

	// A mode back to the agent's own.
	st = api.Settings{} // decoding into a map adds to it
	l.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{Modes: map[string]string{"claude": ""}}, &st)
	if _, ok := st.Modes["claude"]; ok {
		t.Fatalf("mode cleared: %+v", st)
	}

	// Refused: a bad duration, a mode the agent has not, an agent there is none of.
	bad := "soon"
	l.want(400, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{IdleReap: &bad}, nil)
	l.want(400, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{Modes: map[string]string{"claude": "yolo"}}, nil)
	l.want(400, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{Modes: map[string]string{"nobody": "plan"}}, nil)
	never := "0"
	l.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{IdleReap: &never}, &st)
	if st.IdleReap != "0" || l.s.m.Tuned().IdleReap != 0 {
		t.Fatalf("never: %+v", st)
	}

	// Beta 更新 (kumo, 2026-12-09): off by default, saved under update.beta, the updater's switch.
	if st.Beta || l.s.Beta() {
		t.Fatalf("beta on by default: %+v", st)
	}
	on, off := true, false
	l.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{Beta: &on}, &st)
	if saved, _ := config.Load(path); !st.Beta || !l.s.Beta() || !saved.Update.Beta {
		t.Fatalf("beta on: %+v, file %+v", st, saved.Update)
	}
	l.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{Beta: &off}, &st)
	if saved, _ := config.Load(path); st.Beta || l.s.Beta() || saved.Update.Beta {
		t.Fatalf("beta off: %+v, file %+v", st, saved.Update)
	}

	// A person's change is use (a beta waits for none, update.Auto); a GET, or an agent's, is not.
	hourAgo := time.Now().Add(-time.Hour).UnixMilli()
	l.s.used.Store(hourAgo)
	l.want(200, "web", "GET", "/v1/internal/settings", nil, nil)
	l.want(403, "agent", "PUT", "/v1/internal/settings", api.SettingsPatch{Beta: &off}, nil)
	if l.s.SinceUse() < 50*time.Minute {
		t.Fatalf("a GET or an agent's PUT taken as use: %s", l.s.SinceUse())
	}
	l.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{Beta: &off}, nil)
	if l.s.SinceUse() > time.Minute {
		t.Fatalf("a person's PUT not taken as use: %s", l.s.SinceUse())
	}

	// A channel sees none of it; an agent's ir reads but does not change it.
	var tok api.Token
	tok = l.newApp("bot")
	l.want(403, tok.Token, "GET", "/v1/internal/settings", nil, nil)
	l.want(403, tok.Token, "PUT", "/v1/internal/settings", api.SettingsPatch{IdleReap: &never}, nil)
	l.want(200, "agent", "GET", "/v1/internal/settings", nil, nil)
	l.want(403, "agent", "PUT", "/v1/internal/settings", api.SettingsPatch{IdleReap: &never}, nil)

	// Changes at once from many pages, and the daemon reading them meanwhile: no race.
	var wg sync.WaitGroup
	reaps := []string{"1h", "15m"}
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l.do("web", "PUT", "/v1/internal/settings", api.SettingsPatch{IdleReap: &reaps[i%2]}, nil)
			_ = l.s.m.Tuned()
		}()
	}
	wg.Wait()
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"folderRoots"`) {
		t.Fatalf("the file lost its own field: %s", b)
	}
}

// LinkOrder persists via PUT /v1/internal/settings, bumps the terminals stream key,
// and orders both linked-Iridium apps and outgoing links in GET /v1/internal/apps.
func TestLinkOrderSettingsAndApps(t *testing.T) {
	t.Parallel()
	b, a1, a2 := start(t), start(t), start(t)
	pairNamed(t, a1, b, "Hub", "Peer1")
	pairNamed(t, a2, b, "Hub", "Peer2")
	n1, n2 := a1.s.self, a2.s.self
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	b.s.ConfigPath = path
	seqBefore := b.s.terminalsSeq.Load()

	// Set order to [n2, n1] with duplicates and blanks to verify normalization.
	wantOrder := []string{n2, n1}
	rawOrder := []string{" " + n2 + " ", "", n1, n2}
	var st api.Settings
	b.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{LinkOrder: &rawOrder}, &st)
	if !slices.Equal(st.LinkOrder, wantOrder) {
		t.Fatalf("settings linkOrder: got %v, want %v", st.LinkOrder, wantOrder)
	}
	if b.s.terminalsSeq.Load() <= seqBefore {
		t.Fatal("terminals sequence did not advance after LinkOrder change")
	}
	if saved, err := config.Load(path); err != nil || !slices.Equal(saved.LinkOrder, wantOrder) {
		t.Fatalf("saved config linkOrder: %v (%v)", saved.LinkOrder, err)
	}

	var apps api.Apps
	b.want(200, "web", "GET", "/v1/internal/apps", nil, &apps)
	var peerIDs []string
	for _, a := range apps.Apps {
		if a.Type == linkAppType {
			peerIDs = append(peerIDs, a.ID)
		}
	}
	if !slices.Equal(peerIDs, wantOrder) {
		t.Fatalf("apps iridium order: got %v, want %v", peerIDs, wantOrder)
	}
	var linkIDs []string
	for _, l := range apps.Links {
		linkIDs = append(linkIDs, l.App)
	}
	if !slices.Equal(linkIDs, wantOrder) {
		t.Fatalf("links order: got %v, want %v", linkIDs, wantOrder)
	}

	// Flip order to [n1, n2] and verify GET /v1/internal/apps reflects it immediately.
	flipped := []string{n1, n2}
	b.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{LinkOrder: &flipped}, &st)
	apps = api.Apps{}
	b.want(200, "web", "GET", "/v1/internal/apps", nil, &apps)
	peerIDs = nil
	for _, a := range apps.Apps {
		if a.Type == linkAppType {
			peerIDs = append(peerIDs, a.ID)
		}
	}
	if !slices.Equal(peerIDs, flipped) {
		t.Fatalf("flipped apps iridium order: got %v, want %v", peerIDs, flipped)
	}
}
