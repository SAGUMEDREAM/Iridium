package server

import (
	"encoding/base64"
	"image"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

func TestNamePoolRoutesAndLowWaterAlert(t *testing.T) {
	l := start(t)

	// Initial seeded pool is served via GET /v1/internal/utils/names.
	var pool api.NamePool
	l.want(200, "socket", "GET", "/v1/internal/utils/names", nil, &pool)
	if pool.Total < 50 || pool.Free < 50 || pool.Node == "" {
		t.Fatalf("initial pool: node=%q total=%d free=%d", pool.Node, pool.Total, pool.Free)
	}

	// Remove all seeded names and add 2 scoped names so drawing triggers low-water warning.
	all := make([]string, len(pool.Entries))
	for i, e := range pool.Entries {
		all[i] = e.Name
	}
	var rm api.NamePoolRemoveResult
	l.want(200, "socket", "DELETE", "/v1/internal/utils/names", api.NamePoolRemove{Names: all}, &rm)
	if rm.Total != 0 || rm.Node != pool.Node {
		t.Fatalf("after clear: %+v", rm)
	}

	var added api.NamePoolAddResult
	l.want(200, "socket", "POST", "/v1/internal/utils/names", api.NamePoolAdd{
		Groups: map[string][]string{
			"*":            {"FallbackStar"},
			"claude/haiku": {"HaikuOnly"},
		},
	}, &added)
	if added.Added != 2 || added.Total != 2 || added.Free != 2 || added.Node != pool.Node {
		t.Fatalf("add groups: %+v", added)
	}

	// Creating a channel agent draws the model-specific name first and queues a low-pool note.
	l.s.assignPoolNameAndColor("sess-auto", api.NewSession{Agent: api.AgentClaude, Model: "claude-haiku-4-5", ForChannel: true}, "")
	if got := l.s.ch.Name("sess-auto"); got != "HaikuOnly" {
		t.Fatalf("expected model-specific name HaikuOnly, got %q", got)
	}
	if got := l.s.st.Overlay("sess-auto").Color; got == "" {
		t.Fatalf("expected auto-assigned color")
	}
	led, ok := l.s.st.SessionLedger("sess-auto")
	if !ok || !slices.ContainsFunc(led.Notes, func(s string) bool {
		return strings.Contains(s, "Name pool") && strings.Contains(s, "is low") &&
			strings.Contains(s, "style or theme") && strings.Contains(s, "--node "+pool.Node) &&
			!strings.Contains(s, "PATCH internal/self")
	}) {
		t.Fatalf("expected low-pool note on session ledger, got: ok=%v notes=%v", ok, led.Notes)
	}

	// Clear the remaining names so the pool is completely empty:
	// the new agent gets no pool name and receives the empty-pool self-naming fallback note.
	l.want(200, "socket", "DELETE", "/v1/internal/utils/names", api.NamePoolRemove{Names: []string{"FallbackStar", "HaikuOnly"}}, &rm)
	if rm.Total != 0 {
		t.Fatalf("after second clear: %+v", rm)
	}
	l.s.assignPoolNameAndColor("sess-empty", api.NewSession{Agent: api.AgentClaude, Model: "claude-haiku-4-5", ForChannel: true}, "")
	if got := l.s.ch.Name("sess-empty"); got != "" {
		t.Fatalf("expected empty pool to leave agent unnamed for self-naming, got %q", got)
	}
	ledEmpty, ok := l.s.st.SessionLedger("sess-empty")
	if !ok || !slices.ContainsFunc(ledEmpty.Notes, func(s string) bool {
		return strings.Contains(s, "is empty") &&
			strings.Contains(s, "PATCH internal/self name=<name>") &&
			strings.Contains(s, "style or theme") &&
			strings.Contains(s, "--node "+pool.Node)
	}) {
		t.Fatalf("expected empty-pool self-naming note on session ledger, got: ok=%v notes=%v", ok, ledEmpty.Notes)
	}
}

// A template's preference only applies to a new agent. A role change on a live agent
// updates the prompt while preserving the chosen name, colour, and the pool card.
func TestRolePoolIdentity(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.s.ch.GiveName = nil
	const names = "/v1/internal/utils/names"
	const roles = "/v1/internal/roles"
	l.want(200, "web", "POST", names+"/groups", api.NamePoolGroup{Mode: "off"}, nil)
	l.want(200, "web", "POST", names+"/groups", api.NamePoolGroup{Name: "Band", Mode: "pick"}, nil)
	l.want(200, "web", "POST", names, api.NamePoolAdd{Entries: []api.NamePoolItem{
		{Name: "Tomori", Group: new("Band"), Color: new(api.Color("#7BD"))},
		{Name: "Fallback", Group: new("Work"), Scopes: []string{"claude"}},
	}}, nil)
	l.want(200, "web", "POST", names, api.NamePoolAdd{Names: []string{"Fallback"}, Color: new(api.Color("rgb(23, 45, 67)"))}, nil)
	var role api.Role
	l.want(200, "web", "POST", roles, api.NewRole{Role: api.Role{Name: "Review", Agent: api.AgentClaude, AgentName: "Tomori", Persona: "review changes"}}, &role)
	first := l.agentOf(l.create(200, "web", api.NewSession{Cwd: atHost(l.work), Role: role.ID}))
	second := l.agentOf(l.create(200, "web", api.NewSession{Cwd: atHost(l.work), Role: role.ID}))
	a, b := l.s.selfText(first), l.s.selfText(second)
	if a.Name != "Tomori" || a.Color != "#77bbdd" || !regexp.MustCompile(`^Tomori-[0-9a-f]{4}$`).MatchString(b.Name) || b.Color != "#77bbdd" {
		t.Fatalf("template and duplicate: %+v, %+v", a, b)
	}
	if !strings.Contains(a.Section("self"), `name="Tomori" color="#77bbdd" role="Review"`) ||
		!strings.Contains(a.Section("role"), "<role name=\"Review\">\nreview changes\n</role>") {
		t.Fatalf("initial prompt: %s %s", a.Section("self"), a.Section("role"))
	}
	// A manual name stays available on subsequent launches. An automatic launch skips it.
	drawn := l.agentOf(l.create(200, "web", api.NewSession{Cwd: atHost(l.work), Agent: api.AgentClaude}))
	if got := l.s.selfText(drawn); got.Name != "Fallback" || got.Color != "#172d43" {
		t.Fatalf("draw: %+v", got)
	}
	ch := l.create(200, "web", api.NewSession{Cwd: atHost(l.work)})
	members := "/v1/internal/channels/" + ch + "/members"
	l.want(200, "web", "POST", members, api.NewMember{Role: role.ID, Nick: "Tomori", Color: "#FEc", Avatar: "🧪"}, nil)
	third := l.agentOf(ch)
	c := l.s.selfText(third)
	if c.Name == b.Name || !strings.HasPrefix(c.Name, "Tomori-") || len(c.Name) != len("Tomori-0000") || c.Color != "#ffeecc" {
		t.Fatalf("explicit choice: %+v", c)
	}
	// Switching to a different template does not import its agent name or colour.
	ref := "Write"
	var other api.Role
	l.want(200, "web", "POST", roles, api.NewRole{Role: api.Role{Name: ref, Agent: api.AgentClaude, AgentName: "Other", Color: "purple", Persona: "write docs"}}, &other)
	l.want(200, "agent-in:"+first, "PATCH", roles+"/"+other.ID, api.RolePatch{Color: new(api.Color("#F0A"))}, &other)
	if other.Color != "#ff00aa" || other.AgentName != "Other" {
		t.Fatalf("edited role: %+v", other)
	}
	l.want(200, "web", "PATCH", "/v1/internal/members/"+third, api.ProfilePatch{Role: &ref}, nil)
	if now := l.s.selfText(third); now.Role != ref || now.Persona != "write docs" || now.Name != c.Name || now.Color != c.Color {
		t.Fatalf("after role change: %+v", now)
	}
	l.want(200, "agent-in:"+first, "DELETE", roles+"/"+other.ID, nil, nil)
	if err := l.s.ss.Archive(t.Context(), drawn, true); err != nil {
		t.Fatal(err)
	}
	var pool api.NamePool
	l.want(200, "web", "GET", names, nil, &pool)
	i := slices.IndexFunc(pool.Entries, func(e api.NamePoolEntry) bool { return e.Name == "Fallback" })
	if i < 0 {
		t.Fatal("missing fallback")
	}
	if e := pool.Entries[i]; e.Active || !e.UsedEver || e.Group != "Work" || !slices.Equal(e.Scopes, []string{"claude"}) || e.Color != "#172d43" {
		t.Fatalf("released card: %+v", e)
	}
}

// The library owns its compressed images. Starts copy them so later edits cannot
// change the identity of a running session, even if the entry is renamed or removed.
func TestPoolPortraitAndManualChoice(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.s.ch.GiveName = nil
	const path = "/v1/internal/utils/names"
	l.want(200, "web", "POST", path+"/groups", api.NamePoolGroup{Mode: "off"}, nil)
	_, _, png := attachedFiles(t, l.work)
	avatar := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	l.want(200, "web", "POST", path, api.NamePoolAdd{Names: []string{"Solo"}, Group: new("Cast"), Avatar: &avatar, Random: new(false)}, nil)
	l.want(200, "web", "POST", path, api.NamePoolAdd{Entries: []api.NamePoolItem{{PreviousName: "Solo", Name: "Soloist", Color: new(api.ColorBlue)}}}, nil)
	var view api.NamePool
	l.want(200, "web", "POST", path+"/groups", api.NamePoolGroup{PreviousName: "Cast", Name: "Music"}, &view)
	i := slices.IndexFunc(view.Entries, func(e api.NamePoolEntry) bool { return e.Name == "Soloist" })
	if i < 0 || view.Entries[i].Group != "Music" || view.Entries[i].Random || view.Entries[i].Avatar == "" {
		t.Fatal("entry lost on rename")
	}
	var imageData string
	uri := view.Entries[i].Avatar
	if code := l.do("web", "GET", uri, nil, &imageData); code != 200 {
		t.Fatalf("avatar status: %d", code)
	}
	cfg, _, err := image.DecodeConfig(strings.NewReader(imageData))
	if err != nil || cfg.Width != 128 || cfg.Height != 128 {
		t.Fatalf("portrait: %+v %v", cfg, err)
	}
	auto := l.agentOf(l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)}))
	if got := l.s.ch.Name(auto); got != "" {
		t.Fatalf("automatic selection of manual-only card %q", got)
	}
	manual := l.agentOf(l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Nick: "Soloist"}))
	l.want(200, "web", "DELETE", path, api.NamePoolRemove{Names: []string{"Soloist"}}, nil)
	l.want(404, "web", "GET", uri, nil, nil)
	if img, _, ok := l.s.face("c:"+manual, ""); !ok || string(img) != imageData {
		t.Fatal("session did not retain its portrait")
	}
}

// TestNamePoolCrossNodeRouting verifies that a cross-node agent running on A in a turn called by B:
//   - routes `internal/utils/names` without `?node=` to the calling node B (reusing toCaller), and
//   - routes `?node=<A>` via B's Link chain (`nodeSend`) back to A when B's caller has Link Bash.
func TestNamePoolCrossNodeRouting(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	_ = a.s.st.Keep(serverNameKey, "NodeA")
	wantB := b.s.ownName()
	rm, nodeA := pairBoth(t, a, b)

	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work), Text: "first"})
	b.waitReply("web", ch, "ok: first")
	own := b.agentOf(ch)

	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Node: rm.App, Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session != "" && m.Session != own })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	far, nick := ms.Members[i].Session, ms.Members[i].Shown

	// Start a turn on A called by B's non-guest web user and wait until A holds the live turn.
	b.send("web", ch, api.Send{Text: "@" + nick + " please ASK"})
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var ap api.Approvals
		b.want(200, "web", "GET", "/v1/internal/approvals", nil, &ap)
		if len(ap.Pending) > 0 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("timed out waiting for cross-node turn on A")
		}
	}

	hasName := func(l *live, target string) bool {
		var p api.NamePool
		l.want(200, "socket", "GET", "/v1/internal/utils/names", nil, &p)
		return slices.ContainsFunc(p.Entries, func(e api.NamePoolEntry) bool { return e.Name == target })
	}

	// The group and its entries must reach the same node.
	var groups api.NamePool
	a.want(200, "agent-in:"+far, "POST", "/v1/internal/utils/names/groups", api.NamePoolGroup{Name: "Band", Mode: "pick"}, &groups)
	if groups.Node != wantB || !slices.ContainsFunc(groups.Groups, func(g api.NamePoolGroup) bool { return g.Name == "Band" && g.Mode == "pick" }) {
		t.Fatalf("group at calling node: %+v", groups.Groups)
	}

	// 1. Default (no ?node=): agent on A adds to calling node B (no 403!).
	var addB api.NamePoolAddResult
	a.want(200, "agent-in:"+far, "POST", "/v1/internal/utils/names", api.NamePoolAdd{Names: []string{"HarukaB"}, Group: new("Band")}, &addB)
	if addB.Node != wantB || addB.Added != 1 {
		t.Fatalf("default cross-node add: %+v (want node %q)", addB, wantB)
	}
	if !hasName(b, "HarukaB") || hasName(a, "HarukaB") {
		t.Fatalf("expected HarukaB only on B: onB=%v onA=%v", hasName(b, "HarukaB"), hasName(a, "HarukaB"))
	}

	// 2. Explicit ?node=<A>: routes A -> B (toCaller) -> A (nodeSend) and adds to A's pool.
	qA := "?node=" + url.QueryEscape(b.s.nodeName(nodeA))
	var addA api.NamePoolAddResult
	a.want(200, "agent-in:"+far, "POST", "/v1/internal/utils/names"+qA, api.NamePoolAdd{Names: []string{"ChihayaA"}, Avatar: new("🐬")}, &addA)
	if addA.Node != "NodeA" || addA.Added != 1 {
		t.Fatalf("targeted cross-node add: %+v", addA)
	}
	if !hasName(a, "ChihayaA") || hasName(b, "ChihayaA") {
		t.Fatalf("expected ChihayaA only on A: onA=%v onB=%v", hasName(a, "ChihayaA"), hasName(b, "ChihayaA"))
	}

	// 3. Direct ?node=<A> from B's own web caller reads A's pool.
	var viewA api.NamePool
	b.want(200, "web", "GET", "/v1/internal/utils/names"+qA, nil, &viewA)
	if viewA.Node != "NodeA" || !slices.ContainsFunc(viewA.Entries, func(e api.NamePoolEntry) bool { return e.Name == "ChihayaA" }) {
		t.Fatalf("web ?node=A read: node=%q len=%d", viewA.Node, len(viewA.Entries))
	}

	for _, e := range viewA.Entries {
		if e.Name == "ChihayaA" && (e.Avatar == "" || b.do("web", "GET", e.Avatar, nil, nil) != 200) {
			t.Fatalf("linked portrait not accessible: %q", e.Avatar)
		}
	}

	// 4. Targeted DELETE via ?node=<A> removes from A's pool.
	var rmA api.NamePoolRemoveResult
	a.want(200, "agent-in:"+far, "DELETE", "/v1/internal/utils/names"+qA, api.NamePoolRemove{Names: []string{"ChihayaA"}}, &rmA)
	if rmA.Node != "NodeA" || rmA.Removed != 1 || hasName(a, "ChihayaA") {
		t.Fatalf("targeted cross-node remove: %+v onA=%v", rmA, hasName(a, "ChihayaA"))
	}

	// 5. Unknown ?node= returns 422.
	if code := b.do("web", "GET", "/v1/internal/utils/names?node=NoSuchNode", nil, nil); code != 422 {
		t.Fatalf("unknown node status = %d, want 422", code)
	}
}

// TestPeerCloseReleasesNamePoolAndResumeRestores verifies #172:
// releasing a peer-started session via linkPeer.Close archives it on the hosting node so its
// name is returned to name_pool, and resuming it via droveKey unarchives safely via restoreNames.
func TestPeerCloseReleasesNamePoolAndResumeRestores(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	a.s.ch.GiveName = nil // use production name_pool auto-assignment on A

	// Replace A's seeded pool with a single known name.
	var pool api.NamePool
	a.want(200, "socket", "GET", "/v1/internal/utils/names", nil, &pool)
	all := make([]string, len(pool.Entries))
	for i, e := range pool.Entries {
		all[i] = e.Name
	}
	a.want(200, "socket", "DELETE", "/v1/internal/utils/names", api.NamePoolRemove{Names: all}, nil)
	a.want(200, "socket", "POST", "/v1/internal/utils/names", api.NamePoolAdd{Names: []string{"SolePeerName"}}, nil)

	rm, _ := pairBoth(t, a, b)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work), Text: "first"})
	b.waitReply("web", ch, "ok: first")
	own := b.agentOf(ch)

	// Pull first remote agent from A; it draws SolePeerName from A's pool.
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Node: rm.App}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session != "" && m.Session != own })
	if i < 0 {
		t.Fatalf("members after first add: %+v", ms.Members)
	}
	far1 := ms.Members[i].Session
	if got := a.s.ch.Name(far1); got != "SolePeerName" {
		t.Fatalf("far1 name on A = %q, want SolePeerName", got)
	}
	a.want(200, "socket", "GET", "/v1/internal/utils/names", nil, &pool)
	if pool.Active != 1 || pool.Free != 0 {
		t.Fatalf("pool while far1 active: %+v", pool)
	}

	// Remove far1 from B's last channel: linkPeer.Close must archive far1 on A and free SolePeerName.
	b.want(200, "web", "DELETE", "/v1/internal/channels/"+ch+"/members/"+url.PathEscape(ident.AgentOf(b.s.self, far1)), nil, nil)
	st1, err := a.s.m.State(far1)
	if err != nil || !st1.Archived {
		t.Fatalf("far1 on A after Close: archived=%v err=%v", st1.Archived, err)
	}
	a.want(200, "socket", "GET", "/v1/internal/utils/names", nil, &pool)
	if pool.Active != 0 || pool.Free != 1 {
		t.Fatalf("pool after far1 closed: active=%d free=%d", pool.Active, pool.Free)
	}

	// Pull a second remote agent from A: it must be able to reuse SolePeerName.
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Node: rm.App}, &ms)
	j := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session != "" && m.Session != own && m.Session != far1 })
	if j < 0 {
		t.Fatalf("members after second add: %+v", ms.Members)
	}
	far2 := ms.Members[j].Session
	if got := a.s.ch.Name(far2); got != "SolePeerName" {
		t.Fatalf("far2 name on A = %q, want SolePeerName", got)
	}

	// Resume far1 via droveKey: must unarchive far1 and clear its conflicting SolePeerName via restoreNames.
	resumed, err := rm.Open(t.Context(), sessions.Open{Resume: far1, Login: string(api.AgentClaude)})
	if err != nil || resumed != far1 {
		t.Fatalf("resume far1: resumed=%q err=%v", resumed, err)
	}
	st1, err = a.s.m.State(far1)
	if err != nil || st1.Archived {
		t.Fatalf("far1 on A after resume: archived=%v err=%v", st1.Archived, err)
	}
	if got := a.s.ch.Name(far2); got != "SolePeerName" {
		t.Fatalf("far2 should keep SolePeerName, got %q", got)
	}
	if got := a.s.ch.Name(far1); got == "SolePeerName" {
		t.Fatalf("resumed far1 should not duplicate active name SolePeerName")
	}
}

// TestUpgradeArchiveReleasedPeerSessions verifies the one-shot upgrade step for #172 archives
// already-leaked drove-only peer sessions while leaving held or local-channel sessions untouched.
func TestUpgradeArchiveReleasedPeerSessions(t *testing.T) {
	t.Parallel()
	l := start(t)

	// 1. Leaked peer session: droveKey set, no heldKey, no local channel, shown=1, holds a name.
	if _, err := l.s.st.Show(string(api.AgentClaude), "peer-leaked"); err != nil {
		t.Fatal(err)
	}
	if err := l.s.ch.SetName("peer-leaked", "LeakedPoolName"); err != nil {
		t.Fatal(err)
	}
	if err := l.s.st.Keep(droveKey("peer-leaked", "peerB"), "1"); err != nil {
		t.Fatal(err)
	}

	// 2. Still-held peer session: droveKey + heldKey set, must stay shown=1.
	if _, err := l.s.st.Show(string(api.AgentClaude), "peer-held"); err != nil {
		t.Fatal(err)
	}
	if err := l.s.ch.SetName("peer-held", "HeldPoolName"); err != nil {
		t.Fatal(err)
	}
	if err := l.s.st.Keep(droveKey("peer-held", "peerB"), "1"); err != nil {
		t.Fatal(err)
	}
	if err := l.s.st.Keep(heldKey("peer-held", "peerC"), session.HeldPeer); err != nil {
		t.Fatal(err)
	}

	if err := l.s.upgradeArchiveReleasedPeerSessions(); err != nil {
		t.Fatalf("upgradeArchiveReleasedPeerSessions: %v", err)
	}

	active, err := l.s.st.ActiveNames()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range active {
		names = append(names, a.Name)
	}
	if slices.Contains(names, "LeakedPoolName") {
		t.Fatalf("expected LeakedPoolName to be freed, active=%v", names)
	}
	if !slices.Contains(names, "HeldPoolName") {
		t.Fatalf("expected HeldPoolName to remain active, active=%v", names)
	}
	// Idempotent on second run.
	if err := l.s.upgradeArchiveReleasedPeerSessions(); err != nil {
		t.Fatalf("second upgradeArchiveReleasedPeerSessions: %v", err)
	}
}
