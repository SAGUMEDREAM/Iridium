package store

import (
	"path/filepath"
	"regexp"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestPoolDrawBeforeSuffix(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	must(t, st.SetPoolGroup(api.NamePoolGroup{Mode: "off"}))
	must(t, st.SetPoolGroup(api.NamePoolGroup{Name: "Cast", Duplicate: "suffix"}))
	must(t, st.SetPoolGroup(api.NamePoolGroup{Name: "Manual", Mode: "pick"}))
	_, _, err := st.AddNamePool([]api.NamePoolItem{
		{Name: "Voice", Group: new("Cast"), Scopes: []string{"claude/opus"}, Color: new(api.ColorRed)},
		{Name: "Other", Group: new("Cast"), Scopes: []string{"claude/opus"}, Color: new(api.ColorBlue)},
		{Name: "Lead", Group: new("Manual"), Scopes: []string{"claude/opus"}},
		{Name: "Any", Group: new("General")},
	})
	must(t, err)
	draw := func(id string) PoolDraw {
		t.Helper()
		_, err := st.Show("claude", id)
		must(t, err)
		d, err := st.AssignPoolName(NameRequest{Session: id, Agent: "claude", Model: "opus", AvoidColors: map[api.Color]bool{"red": true}})
		must(t, err)
		return d
	}
	for i, want := range []string{"Other", "Voice", "Any"} {
		if got := draw(want); got.Name != want || got.Remaining != 2-i {
			t.Fatalf("draw %d = %+v, want %s", i, got, want)
		}
	}
	if got := draw("abcd-start"); !regexp.MustCompile(`^(Voice|Other)-[0-9a-f]{4}$`).MatchString(got.Name) || got.Remaining != 0 {
		t.Fatalf("suffix draw: %+v", got)
	}
}

func TestNamePoolScopedPriority(t *testing.T) {
	t.Parallel()
	st, err := Open(filepath.Join(t.TempDir(), "iridium.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	// Seeded starter names exist.
	all, err := st.NamePool()
	if err != nil || len(all.Entries) < 50 {
		t.Fatalf("seeded pool: len=%d err=%v", len(all.Entries), err)
	}
	// Clear seeded entries to test exact tier behavior deterministically.
	var seeded []string
	for _, e := range all.Entries {
		seeded = append(seeded, e.Name)
	}
	if _, err := st.RemoveNamePool(seeded); err != nil {
		t.Fatal(err)
	}

	added, updated, err := st.AddNamePool([]api.NamePoolItem{
		{Name: "UniOne", Scopes: nil},
		{Name: "AgyOnly", Scopes: []string{"agy"}},
		{Name: "GeminiStar", Scopes: []string{"agy/gemini-*"}},
		{Name: "ClaudeOpus", Scopes: []string{"claude/opus"}},
	})
	if err != nil || added != 4 || updated != 0 {
		t.Fatalf("add: added=%d updated=%d err=%v", added, updated, err)
	}

	draw := func(id, agent, model, want string, remaining int) {
		t.Helper()
		if _, err := st.Show(agent, id); err != nil {
			t.Fatal(err)
		}
		got, err := st.AssignPoolName(NameRequest{Session: id, Agent: agent, Model: model})
		if err != nil || got.Name != want || got.Remaining != remaining {
			t.Fatalf("draw %s/%s = %+v, %v; want %q, %d remaining", agent, model, got, err, want, remaining)
		}
	}
	draw("s1", "agy", "gemini-4-neon", "GeminiStar", 2)
	draw("s2", "agy", "gemini-4-neon", "AgyOnly", 1)
	draw("s3", "agy", "gemini-4-neon", "UniOne", 0)
	draw("s4", "claude", "claude-opus-4-6", "ClaudeOpus", 0)

	// UsedEver is preserved across scope updates.
	added, updated, err = st.AddNamePool([]api.NamePoolItem{{Name: "GeminiStar", Scopes: []string{"agy"}}})
	if err != nil || added != 0 || updated != 1 {
		t.Fatalf("update: added=%d updated=%d err=%v", added, updated, err)
	}
	entries, _ := st.NamePool()
	for _, e := range entries.Entries {
		if e.Name == "GeminiStar" && (!e.UsedEver || len(e.Scopes) != 1 || e.Scopes[0] != "agy") {
			t.Fatalf("expected UsedEver preserved & scope updated: %+v", e)
		}
	}
}
