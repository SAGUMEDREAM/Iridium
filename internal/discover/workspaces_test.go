package discover

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/store/storetest"
)

// A folder at another computer gets a group by hand alone (kumo, 2026-12-08): a session there in
// no group made there stays in none, and no look or new session makes one; one a group made
// there holds goes in it, the deepest; one in a group already (another computer's too) stays.
// A drive's root there holds only its own, as / here does.
func TestNoAutoGroupAtComputer(t *testing.T) {
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})
	add := func(id, cwd string) {
		x.entries[id] = &entry{onDisk: onDisk{id: id, agent: api.AgentDsh}, glimpse: glimpse{cwd: cwd}, mtime: time.Now(), machine: "m"}
		if _, err := st.Show(string(api.AgentDsh), id); err != nil {
			t.Fatal(err)
		}
	}
	old, err := st.AddWorkspace("Starmod", "old:C:/Code/Starmod")
	if err != nil {
		t.Fatal(err)
	}
	add("kept", `C:\Code\Starmod`)
	if _, err := st.AssignAuto("kept", old); err != nil {
		t.Fatal(err)
	}
	add("loose", `C:\Code\Starmod`)
	add("deep", `C:\x`)
	for range 2 {
		x.classify()
	}
	if ws, _ := st.Workspaces(); len(ws) != 1 {
		t.Errorf("groups made by a look at another computer: %+v", ws)
	}
	got := pathsOf(t, st)
	if got["kept"] != "old:C:/Code/Starmod" || got["loose"] != "" || got["deep"] != "" {
		t.Errorf("where: %v", got)
	}
	if w := x.GroupFor("m:C:/Code/Starmod/x"); w != 0 {
		t.Errorf("GroupFor at m: %d, want none", w)
	}
	if ws, _ := st.Workspaces(); len(ws) != 1 {
		t.Errorf("a group made by a new session at another computer: %+v", ws)
	}

	// Made by hand: it holds what is in its folder there; a drive's root only its own.
	star, err := x.CreateWorkspace("m:C:/Code/Starmod", "")
	if err != nil {
		t.Fatal(err)
	}
	if star.Name != "Starmod" || star.Computer != "m" || star.Folder != "C:/Code/Starmod" || star.Path != "m:C:/Code/Starmod" {
		t.Errorf("made: %+v", star)
	}
	drive, err := x.CreateWorkspace("m:C:/", "")
	if err != nil {
		t.Fatal(err)
	}
	x.classify()
	got = pathsOf(t, st)
	if got["loose"] != "m:C:/Code/Starmod" || got["kept"] != "old:C:/Code/Starmod" || got["deep"] != "" {
		t.Errorf("with groups made by hand: %v", got)
	}
	if w := x.GroupFor("m:C:/Code/Starmod/x"); w != star.ID {
		t.Errorf("GroupFor at m: %d, want %d", w, star.ID)
	}
	if w := x.GroupFor("m:C:/"); w != drive.ID {
		t.Errorf("GroupFor m:C:/: %d, want %d", w, drive.ID)
	}

	// Its computer named: the group says it (SetNames).
	x.SetNames(func(id string) string {
		if id == "m" {
			return "kumo-pc"
		}
		return ""
	})
	ws, err := x.Workspaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range ws {
		if w.ID == star.ID && (w.ComputerName != "kumo-pc" || w.Computer != "m" || w.Folder != "C:/Code/Starmod") {
			t.Errorf("listed: %+v", w)
		}
	}
}

// A dsh session in none of DSH Desktop's workspaces (its 未分组) stays in none, not grouped, nor
// listed; one filed under a workspace there is listed, in none too while no group was made there
// by hand. One put in a group before stays.
func TestLooseRemote(t *testing.T) {
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})
	chats, err := st.AddWorkspace("新聊天", "m:C:/Users/o/Documents/DSH/2026-11-02/新聊天")
	if err != nil {
		t.Fatal(err)
	}
	add := func(id, cwd string, at time.Time) {
		x.entries[id] = &entry{onDisk: onDisk{id: id, agent: api.AgentDsh}, glimpse: glimpse{cwd: cwd}, mtime: at, machine: "m"}
		if _, err := st.Show(string(api.AgentDsh), id); err != nil {
			t.Fatal(err)
		}
	}
	quiet := time.Now().Add(-time.Hour)
	add("old", `C:\Users\o\Documents\DSH\2026-11-02\新聊天`, quiet)
	add("new", `C:\Users\o\Documents\DSH\2026-11-03\新聊天`, quiet)
	add("filed", `C:\Code\Starmod`, quiet)
	if _, err := st.AssignAuto("old", chats); err != nil {
		t.Fatal(err)
	}
	x.filed["m"] = map[string]bool{"filed": true}
	x.classify()
	a, _ := st.Assignments()
	if a["old"].Workspace != chats {
		t.Errorf("old: %+v, want left in %d", a["old"], chats)
	}
	if got, ok := a["new"]; ok && got.Workspace != 0 {
		t.Errorf("new: %+v, want in none", got)
	}
	if a["filed"].Workspace != 0 {
		t.Errorf("filed: %+v, want in none", a["filed"])
	}
	x.mu.Lock()
	loose := x.loose(x.entries["new"])
	x.mu.Unlock()
	if !loose {
		t.Error("new: its row not loose")
	}
}

// A session made is put in the deepest group holding its folder, its machine's: one at another
// machine in a group made there by hand, else none; a group here never holds it.
func TestGroupForAcrossMachines(t *testing.T) {
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})
	remoteGroup, _ := st.AddWorkspace("Starmod", "m:C:/Code/Starmod")
	localGroup, _ := st.AddWorkspace("ir", "/home/u/ir")
	webGroup, _ := st.AddWorkspace("web", "/home/u/ir/web")
	if got := x.GroupFor("/home/u/ir/docs"); got != localGroup {
		t.Errorf("here: %d, want %d", got, localGroup)
	}
	if got := x.GroupFor("/home/u/ir/web/src"); got != webGroup {
		t.Errorf("here, in a group inside another: %d, want the deepest, %d", got, webGroup)
	}
	if got := x.GroupFor("m:C:/Code/Starmod/x"); got != remoteGroup {
		t.Errorf("at m: %d, want %d", got, remoteGroup)
	}
	if got := x.GroupFor("pc:/home/u/ir/x"); got != 0 {
		t.Errorf("at m, at a path a group here has: %d, want none", got)
	}
	if got := x.GroupFor("/srv/other"); got == localGroup || got == 0 {
		t.Errorf("here, elsewhere: %d", got)
	}
	// A new folder inside a group's makes no group of its own: the group holding it takes it
	// (kumo, 2026-12-01: groups are one level, the folders in one drawn in it).
	before, _ := st.Workspaces()
	if got := x.GroupFor("/home/u/ir/new/deep"); got != localGroup {
		t.Errorf("a new folder in a group's: %d, want %d", got, localGroup)
	}
	if after, _ := st.Workspaces(); len(after) != len(before) {
		t.Errorf("a group made inside another's: %d groups, were %d", len(after), len(before))
	}
}

// nestRig is an index of a store of its own, and a way to show it sessions at machine ("" this
// one; oldest first, as added; put in group ws, if not 0).
func nestRig(t *testing.T, machine string) (*Index, *store.Store, func(id, cwd string, ws int64)) {
	t.Helper()
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})
	x.filed["m"] = map[string]bool{}
	at := time.Now().Add(-time.Hour)
	add := func(id, cwd string, ws int64) {
		at = at.Add(time.Second)
		x.entries[id] = &entry{onDisk: onDisk{id: id, agent: api.AgentDsh}, glimpse: glimpse{cwd: cwd}, mtime: at, machine: machine}
		x.filed["m"][id] = true
		if _, err := st.Show(string(api.AgentDsh), id); err != nil {
			t.Fatal(err)
		}
		if ws != 0 {
			if _, err := st.AssignAuto(id, ws); err != nil {
				t.Fatal(err)
			}
		}
	}
	return x, st, add
}

// pathsOf is where each session is, by its group's folder.
func pathsOf(t *testing.T, st *store.Store) map[string]string {
	t.Helper()
	a, err := st.Assignments()
	if err != nil {
		t.Fatal(err)
	}
	ws, _ := st.Workspaces()
	path := map[int64]string{}
	for _, w := range ws {
		path[w.ID] = w.Path
	}
	out := map[string]string{}
	for id, x := range a {
		out[id] = path[x.Workspace]
	}
	return out
}

// Groups made before (by an older Iridium, or one after another) are left as they are, those in
// another's folder too: nothing moved, none dropped. Sessions seen at once make one group of the
// outermost folder of theirs holding the others, not one a subfolder; a home folder's group holds
// only its own.
func TestNoNestKept(t *testing.T) {
	x, st, add := nestRig(t, "m")
	group := func(path string) int64 {
		id, err := st.AddWorkspace(filepath.Base(path), path)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	uc := group("m:C:/Code/Ds_Benchmark/UC")
	hy4 := group("m:C:/Code/Ds_Benchmark/hy4")
	bench := group("m:C:/Code/Ds_Benchmark")
	add("uc", `C:\Code\Ds_Benchmark\UC`, uc)
	add("hy4", `C:\Code\Ds_Benchmark\hy4`, hy4)
	add("bench", `C:\Code\Ds_Benchmark`, bench)
	add("fresh", `C:\Code\Ds_Benchmark\UC\y`, 0)
	x.classify()
	got := pathsOf(t, st)
	for id, p := range map[string]string{"uc": "m:C:/Code/Ds_Benchmark/UC", "hy4": "m:C:/Code/Ds_Benchmark/hy4", "bench": "m:C:/Code/Ds_Benchmark", "fresh": "m:C:/Code/Ds_Benchmark/UC"} {
		if got[id] != p {
			t.Errorf("%s: in %q, want %q", id, got[id], p)
		}
	}
	for _, id := range []int64{uc, hy4, bench} {
		if _, err := st.Workspace(id); err != nil {
			t.Errorf("group %d: %v, want kept", id, err)
		}
	}

	// Seen at once: the subfolders' oldest, their parent's last.
	x, st, add = nestRig(t, "")
	add("x", "/w/proj/a/x", 0)
	add("a", "/w/proj/a", 0)
	add("b", "/w/proj/b", 0)
	add("proj", "/w/proj", 0)
	add("home", "/home/u", 0)
	add("docs", "/home/u/Documents/a", 0)
	x.classify()
	got = pathsOf(t, st)
	for id, p := range map[string]string{"x": "/w/proj", "a": "/w/proj", "b": "/w/proj", "proj": "/w/proj", "home": "/home/u", "docs": "/home/u/Documents/a"} {
		if got[id] != p {
			t.Errorf("at once, %s: in %q, want %q", id, got[id], p)
		}
	}
}

// A group split at its folder (按子文件夹拆开, gone 2026-12-01; those split before are kept so)
// keeps only the sessions right in it; those in its subfolders are grouped again by their
// folders, a subfolder's in its parent's, and the split group swallows them no more. One you put
// in a group stays where you put it; a session in that group's folder goes in it, the deepest.
func TestSplitAndFollow(t *testing.T) {
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})
	filed := map[string]bool{}
	add := func(id, cwd, machine string, agent api.Agent) {
		x.entries[id] = &entry{onDisk: onDisk{id: id, agent: agent}, glimpse: glimpse{cwd: cwd}, mtime: time.Now(), machine: machine}
		if _, err := st.Show(string(agent), id); err != nil {
			t.Fatal(err)
		}
		filed[id] = true
	}
	otc, _ := st.AddWorkspace("otc", "/c/Code/otc")
	add("root", "/c/Code", "", api.AgentClaude)
	add("otc", "/c/Code/otc", "", api.AgentClaude)
	add("bench", "/c/Code/Ds_Benchmark", "", api.AgentClaude)
	add("hy4", "/c/Code/Ds_Benchmark/hy4", "", api.AgentClaude)
	add("coord", "/home/u", "", api.AgentClaude)
	x.filed["m"] = filed
	if err := st.Move("coord", otc); err != nil {
		t.Fatal(err)
	}
	x.classify()
	a, _ := st.Assignments()
	code := a["root"].Workspace
	for _, id := range []string{"bench", "hy4"} {
		if a[id].Workspace != code || a[id].Manual {
			t.Errorf("%s: %+v, want in Code's group %d", id, a[id], code)
		}
	}
	if a["otc"].Workspace != otc || a["otc"].Manual {
		t.Errorf("otc: %+v, want in its folder's group %d", a["otc"], otc)
	}
	if a["coord"].Workspace != otc || !a["coord"].Manual {
		t.Errorf("coord: %+v, want left in %d", a["coord"], otc)
	}

	// Split as it was (the store's flag, the sessions in its subfolders given back to discovery).
	if err := st.SplitWorkspace(code, []string{"bench", "hy4"}); err != nil {
		t.Fatal(err)
	}
	x.classify()
	a, _ = st.Assignments()
	ws, _ := st.Workspaces()
	path := map[int64]string{}
	for _, w := range ws {
		path[w.ID] = w.Path
	}
	for id, want := range map[string]string{"root": "/c/Code", "otc": "/c/Code/otc", "bench": "/c/Code/Ds_Benchmark", "hy4": "/c/Code/Ds_Benchmark"} {
		if got := path[a[id].Workspace]; got != want {
			t.Errorf("%s in %q, want %q", id, got, want)
		}
	}
}

// A subagent goes with its parent, put by hand in a group of another machine, and stays there:
// not taken for one put there by discovery, regrouped (and published) on every look.
func TestSubagentNotStray(t *testing.T) {
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})
	there, _ := st.AddWorkspace("Starmod", "m:C:/Code/Starmod")
	for _, e := range []*entry{
		{onDisk: onDisk{id: "p", agent: api.AgentClaude}, glimpse: glimpse{cwd: "/home/u/ir"}, mtime: time.Now()},
		{onDisk: onDisk{id: "s", agent: api.AgentClaude}, glimpse: glimpse{cwd: "/home/u/ir", sub: true, parent: "p"}, mtime: time.Now()},
	} {
		x.entries[e.id] = e
		if _, err := st.Show(string(e.agent), e.id); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Move("p", there); err != nil {
		t.Fatal(err)
	}
	x.classify()
	for i := range 3 {
		x.mu.Lock()
		clear(x.changed)
		x.mu.Unlock()
		x.classify()
		a, _ := st.Assignments()
		x.mu.Lock()
		changed := x.changed["s"]
		x.mu.Unlock()
		if a["s"].Workspace != there || a["s"].Manual || changed {
			t.Errorf("look %d: s %+v, changed %v; want left with its parent in %d", i, a["s"], changed, there)
		}
	}
}

// A group says whether it holds only its own folder (Workspace.only: /, the home folder, a drive's
// root or a home at another machine, one split), so the page finds the group a place is in as
// this groups.
func TestWorkspacesOnly(t *testing.T) {
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})
	want := map[string]bool{"/": true, "/home/u": true, "/home/u/ir": false, "m:C:/": true, "m:C:/Users/o": true, "m:C:/Code": false, "/srv/split": true}
	for p := range want {
		if _, err := st.AddWorkspace(filepath.Base(p), p); err != nil {
			t.Fatal(err)
		}
	}
	ws, _ := st.Workspaces()
	for _, w := range ws {
		if w.Path == "/srv/split" {
			if err := st.SplitWorkspace(w.ID, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := x.Workspaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range got {
		if w.Only != want[w.Path] {
			t.Errorf("%s: only %v, want %v", w.Path, w.Only, want[w.Path])
		}
	}
}

// A group removed stays gone (otae, kumo, 2026-12-08): its sessions stay in none, and its folder
// and those below it get no group again, made by a look or by a new session, till one is made
// there by hand; other folders are grouped as ever. A home's group removed marks the home alone.
func TestRemovedGroupStaysGone(t *testing.T) {
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})
	at := time.Now().Add(-time.Hour)
	add := func(id, cwd string) {
		at = at.Add(time.Second)
		x.entries[id] = &entry{onDisk: onDisk{id: id, agent: api.AgentClaude}, glimpse: glimpse{cwd: cwd}, mtime: at}
		if _, err := st.Show(string(api.AgentClaude), id); err != nil {
			t.Fatal(err)
		}
	}
	groups := func() map[string]int64 {
		ws, err := st.Workspaces()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int64{}
		for _, w := range ws {
			out[w.Path] = w.ID
		}
		return out
	}
	in := func(id string) int64 {
		a, _ := st.Assignments()
		return a[id].Workspace
	}
	add("a", "/home/u/proj")
	add("b", "/home/u/proj/sub")
	add("o", "/home/u/other")
	add("h", "/home/u")
	x.classify()
	g := groups()
	proj, home := g["/home/u/proj"], g["/home/u"]
	if proj == 0 || in("a") != proj || in("b") != proj || in("o") != g["/home/u/other"] || home == 0 || in("h") != home {
		t.Fatalf("grouped: %v; a %d, b %d, o %d, h %d", g, in("a"), in("b"), in("o"), in("h"))
	}

	if err := x.DeleteWorkspace(proj); err != nil {
		t.Fatal(err)
	}
	if err := x.DeleteWorkspace(home); err != nil {
		t.Fatal(err)
	}
	add("c", "/home/u/proj/deep")
	add("n", "/home/u/new")
	add("h2", "/home/u")
	x.classify()
	x.classify()
	g = groups()
	for _, p := range []string{"/home/u/proj", "/home/u/proj/sub", "/home/u/proj/deep", "/home/u"} {
		if g[p] != 0 {
			t.Errorf("a group of %s again: %v", p, g)
		}
	}
	a, _ := st.Assignments()
	for _, id := range []string{"a", "b", "h"} {
		if a[id].Workspace != 0 || !a[id].Manual {
			t.Errorf("%s, its group removed: %+v, want in none by hand", id, a[id])
		}
	}
	for _, id := range []string{"c", "h2"} {
		if in(id) != 0 {
			t.Errorf("%s, in a folder whose group was removed: in %d", id, in(id))
		}
	}
	if in("n") == 0 || in("n") != g["/home/u/new"] || in("o") != g["/home/u/other"] {
		t.Errorf("other folders: n %d, o %d, groups %v", in("n"), in("o"), g)
	}
	if id := x.GroupFor("/home/u/proj/x"); id != 0 {
		t.Errorf("a new session below a removed group's folder: group %d", id)
	}
	if id := x.GroupFor("/home/u/third"); id == 0 || id != groups()["/home/u/third"] {
		t.Errorf("a new session in another folder: group %d", id)
	}

	// Made by hand again: grouped there again; those removed with it stay in none.
	w, err := x.CreateWorkspace("/home/u/proj", "")
	if err != nil {
		t.Fatal(err)
	}
	if u, _ := st.Ungrouped(); len(u) != 1 || u[0].Path != "/home/u" || !u[0].Only {
		t.Errorf("marks after made by hand: %+v", u)
	}
	add("d", "/home/u/proj/later")
	x.classify()
	if in("d") != w.ID || in("c") != w.ID {
		t.Errorf("in the group made by hand: d %d, c %d, want %d", in("d"), in("c"), w.ID)
	}
	if in("a") != 0 || in("b") != 0 {
		t.Errorf("those removed with it: a %d, b %d", in("a"), in("b"))
	}
	if id := x.GroupFor("/home/u/proj/y"); id != w.ID {
		t.Errorf("a new session there: group %d, want %d", id, w.ID)
	}
}

// Multiple groups may share one working folder: discovery, GroupFor and HolderOf all pick the
// first group in store order (ORDER BY sort, id) deterministically, and a flat flag on one group
// never prevents a non-flat sibling on the same path from holding subfolders.
func TestSharedFolderGroups(t *testing.T) {
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})
	first, err := st.AddWorkspace("frontend", "/home/u/repo")
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.AddWorkspace("release", "/home/u/repo")
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		if got := x.GroupFor("/home/u/repo/pkg"); got != first {
			t.Fatalf("GroupFor = %d, want deterministic first %d", got, first)
		}
		if got := x.HolderOf("/home/u/repo/pkg"); got != first {
			t.Fatalf("HolderOf = %d, want deterministic first %d", got, first)
		}
	}
	x.entries["s1"] = &entry{onDisk: onDisk{id: "s1", agent: api.AgentClaude}, glimpse: glimpse{cwd: "/home/u/repo/pkg"}, mtime: time.Now()}
	if _, err := st.Show(string(api.AgentClaude), "s1"); err != nil {
		t.Fatal(err)
	}
	x.classify()
	if a, _ := st.Assignments(); a["s1"].Workspace != first {
		t.Fatalf("classify assigned s1 to %d, want %d", a["s1"].Workspace, first)
	}

	// Splitting first only marks first as flat: second still holds subfolders of /home/u/repo.
	if err := st.SplitWorkspace(first, nil); err != nil {
		t.Fatal(err)
	}
	if got := x.GroupFor("/home/u/repo/sub"); got != second {
		t.Fatalf("GroupFor subfolder after splitting first = %d, want non-flat sibling %d", got, second)
	}
	if got := x.HolderOf("/home/u/repo"); got != first {
		t.Fatalf("HolderOf exact path after splitting first = %d, want %d", got, first)
	}
}

// Color sync preserves exact bidirectional sync when a directory has a single group, and decouples
// group colors from the shared folder mark once multiple groups bind the same directory.
func TestSharedFolderColorSync(t *testing.T) {
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := New(Options{Store: st, Home: "/home/u", Logf: t.Logf})

	folderColor := func(path string) string {
		marks, err := x.Marks()
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range marks {
			if m.Path == path {
				return string(m.Color)
			}
		}
		return ""
	}
	wsColor := func(id int64) string {
		w, err := st.Workspace(id)
		if err != nil {
			t.Fatal(err)
		}
		return w.Color
	}

	// Single group on /home/u/solo: full bidirectional sync preserved.
	solo, err := x.CreateWorkspace("/home/u/solo", "solo", api.Color("green"))
	if err != nil {
		t.Fatal(err)
	}
	if got := folderColor("/home/u/solo"); got != "green" {
		t.Fatalf("single CreateWorkspace folder color = %q, want green", got)
	}
	if err := x.SetWorkspaceColor(solo.ID, api.Color("blue")); err != nil {
		t.Fatal(err)
	}
	if got := folderColor("/home/u/solo"); got != "blue" {
		t.Fatalf("single SetWorkspaceColor folder color = %q, want blue", got)
	}
	red := api.Color("red")
	if err := x.MarkFolder("/home/u/solo", api.FolderPatch{Color: &red}); err != nil {
		t.Fatal(err)
	}
	if got := wsColor(solo.ID); got != "red" {
		t.Fatalf("single MarkFolder group color = %q, want red", got)
	}

	// Multiple groups on /home/u/shared: first syncs folder, second+ stay decoupled.
	g1, err := x.CreateWorkspace("/home/u/shared", "frontend", api.Color("green"))
	if err != nil {
		t.Fatal(err)
	}
	if got := folderColor("/home/u/shared"); got != "green" {
		t.Fatalf("first group folder color = %q, want green", got)
	}
	g2, err := x.CreateWorkspace("/home/u/shared", "release", api.Color("purple"))
	if err != nil {
		t.Fatal(err)
	}
	if got := folderColor("/home/u/shared"); got != "green" {
		t.Fatalf("second group CreateWorkspace clobbered folder color = %q, want green", got)
	}
	if err := x.SetWorkspaceColor(g2.ID, api.Color("blue")); err != nil {
		t.Fatal(err)
	}
	if got := folderColor("/home/u/shared"); got != "green" {
		t.Fatalf("multi-group SetWorkspaceColor clobbered folder color = %q, want green", got)
	}
	orange := api.Color("red")
	if err := x.MarkFolder("/home/u/shared", api.FolderPatch{Color: &orange}); err != nil {
		t.Fatal(err)
	}
	if got := folderColor("/home/u/shared"); got != "red" {
		t.Fatalf("multi-group MarkFolder folder color = %q, want red", got)
	}
	if wsColor(g1.ID) != "green" || wsColor(g2.ID) != "blue" {
		t.Fatalf("multi-group MarkFolder clobbered group colors: g1=%q g2=%q, want green/blue", wsColor(g1.ID), wsColor(g2.ID))
	}
}

