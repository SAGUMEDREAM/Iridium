package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/deliver"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// The built-in names: about a thousand, each a valid nick, each once (any case).
func TestBuiltinNames(t *testing.T) {
	t.Parallel()
	if len(builtinNames) < 950 {
		t.Fatalf("%d built-in names", len(builtinNames))
	}
	seen := map[string]bool{}
	for _, n := range builtinNames {
		if !deliver.ValidNick(n) || strings.ContainsAny(n, "-_ ") {
			t.Errorf("invalid built-in name %q", n)
		}
		if seen[gate.NameKey(n)] {
			t.Errorf("built-in name %q twice", n)
		}
		seen[gate.NameKey(n)] = true
	}
}

// reserveAllBut gives every built-in name but keep to a role card's agentName.
func reserveAllBut(t *testing.T, st *Store, keep ...string) {
	t.Helper()
	must(t, st.Tx(func(tx *sql.Tx) error {
		for i, n := range builtinNames {
			if slices.Contains(keep, n) {
				continue
			}
			if _, err := tx.Exec(`INSERT INTO roles (id, name, agent_name, agent, created_at) VALUES (?, 'Card', ?, '', ?)`, n, n, i); err != nil {
				return err
			}
		}
		return nil
	}))
}

// A draw gives a free name: none an active agent goes by, none a role card reserves; none free,
// no name. A nick or a role's agentName another goes by is refused, never suffixed.
func TestPoolDraw(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	reserveAllBut(t, st, "Sakura", "Hina")
	added, err := st.AddNamePool([]string{"Tomori", "Sakura"})
	must(t, err)
	if added != 1 {
		t.Fatalf("added %d, want 1 (Sakura is built in)", added)
	}
	draw := func(id string, req NameRequest) (PoolDraw, error) {
		t.Helper()
		_, err := st.Show("claude", id)
		must(t, err)
		req.Session = id
		return st.AssignPoolName(req)
	}
	var got []string
	for i, id := range []string{"s1", "s2", "s3"} {
		d, err := draw(id, NameRequest{})
		if err != nil || !d.Auto || d.Remaining != 2-i {
			t.Fatalf("draw %d: %+v %v", i, d, err)
		}
		got = append(got, d.Name)
	}
	slices.Sort(got)
	if strings.Join(got, " ") != "Hina Sakura Tomori" {
		t.Fatalf("drawn %v", got)
	}
	if d, err := draw("s4", NameRequest{}); err != nil || d.Name != "" || !d.Auto {
		t.Fatalf("empty pool: %+v %v", d, err)
	}
	if _, err := draw("s5", NameRequest{Nick: "hina"}); !errors.Is(err, ErrNickTaken) {
		t.Fatalf("taken nick: %v", err)
	}
	if _, err := draw("s5", NameRequest{Preferred: "Tomori"}); !errors.Is(err, ErrNickTaken) {
		t.Fatalf("taken agentName: %v", err)
	}
	if d, err := draw("s5", NameRequest{Preferred: "Aika"}); err != nil || d.Name != "Aika" || d.Auto {
		t.Fatalf("reserved agentName for its role: %+v %v", d, err)
	}
	// Cosmetic decor card names auto-suffix -2, -3 instead of failing when taken (#191, #197).
	if d, err := draw("s6", NameRequest{Nick: "Aika", SuffixOnTaken: true}); err != nil || d.Name != "Aika-2" {
		t.Fatalf("decor suffix -2: %+v %v", d, err)
	}
	if d, err := draw("s7", NameRequest{Preferred: "aika", SuffixOnTaken: true}); err != nil || d.Name != "aika-3" {
		t.Fatalf("decor suffix -3: %+v %v", d, err)
	}
	if got := NumberedNick(strings.Repeat("美", 32), 2); len([]rune(got)) != 32 || !strings.HasSuffix(got, "-2") {
		t.Fatalf("long numbered nick: %q (len=%d)", got, len([]rune(got)))
	}

	pool, err := st.NamePool()
	must(t, err)
	i := slices.IndexFunc(pool, func(e api.NamePoolEntry) bool { return e.Name == "Tomori" })
	if i < 0 || pool[i].Builtin || !pool[i].UsedEver || pool[i].Reserved != "" {
		t.Fatalf("Tomori: %+v", pool)
	}
	removed, builtin, err := st.RemoveNamePool([]string{"tomori", "Sakura"})
	must(t, err)
	if removed != 1 || strings.Join(builtin, " ") != "Sakura" {
		t.Fatalf("remove: %d %v", removed, builtin)
	}
}

// Migration 94 takes away the names 90 seeded (built in now) and keeps the ones added; 95 lets
// role names repeat and keeps agentNames apart.
func TestMigrateNamePool(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "iridium.db")
	db := openAt(t, path, 93)
	for _, q := range []string{
		`INSERT INTO name_pool (name, scopes, created_at, used_ever) VALUES ('Sakura', '[]', 1, 1), ('Tomori', '["claude"]', 2, 0)`,
		`INSERT INTO name_pool_groups (name, mode) VALUES ('Band', 'pick')`,
		`INSERT INTO name_pool_avatars (name, image, version) VALUES ('Tomori', x'00', 'v')`,
		`INSERT INTO roles (id, name, agent_name, agent, created_at) VALUES ('r1', 'Coder', 'Kaze', 'claude', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()
	st, err := Open(path)
	must(t, err)
	t.Cleanup(func() { st.Close() })
	names, err := strs(st.db, `SELECT name FROM name_pool`)
	must(t, err)
	if strings.Join(names, " ") != "Tomori" {
		t.Fatalf("name_pool after migration: %v", names)
	}
	must(t, st.PutRole(Role{ID: "r2", Name: "coder", Agent: "codex"}))
	if err := st.PutRole(Role{ID: "r3", Name: "Other", AgentName: "kaze"}); !errors.Is(err, ErrAgentName) {
		t.Fatalf("agentName twice: %v", err)
	}
	must(t, st.PutRole(Role{ID: "r3", Name: "Other", AgentName: "Kaze2"}))
}
