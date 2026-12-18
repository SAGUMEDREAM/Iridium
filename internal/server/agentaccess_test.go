package server

import (
	"net/http"
	"slices"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/store"
)

// An agent kind's roster (agent:<kind>, kumo #335): every login here uses it at first; Link,
// offering it to another Iridium, is the Master's to give; a Link's offers already made stay.
func TestAgentRoster(t *testing.T) {
	t.Parallel()
	l := start(t)
	peer := start(t)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	master := l.addGuest("master")
	admin := l.addGuest("admin")
	l.want(200, "socket", "PUT", "/v1/internal/machines/host/master", api.SetMaster{Who: l.s.personID(master)}, nil)
	if err := l.s.setHostAccess(admin, store.Access{Admin: true}); err != nil {
		t.Fatal(err)
	}
	as := func(login, method, path string, body, out any) int {
		t.Helper()
		return l.asLogin(l.s.webToken, login, method, path, body, out)
	}
	grant := func(by, kind, who string, g *api.MachineGrant) int {
		t.Helper()
		if g == nil {
			return as(by, http.MethodDelete, grantPath("agent:"+kind, who), nil, nil)
		}
		return as(by, http.MethodPut, grantPath("agent:"+kind, who), *g, nil)
	}
	canLink := func(login string, kind api.Agent) bool {
		t.Helper()
		var list []api.AgentInfo
		if code := as(login, "GET", "/v1/internal/agents", nil, &list); code != 200 {
			t.Fatalf("agents: %d", code)
		}
		i := slices.IndexFunc(list, func(a api.AgentInfo) bool { return a.Agent == kind })
		return i >= 0 && list[i].CanLink
	}
	everyone := l.s.self + "/*"

	// Seeded: everyone here uses each kind; its Master is the host's.
	for _, k := range []string{"claude", "codex", "pi", "dsh", "agy"} {
		m, err := l.s.st.AccessList(store.AgentMachine(k))
		if err != nil || m.Master != l.s.personID(master) || !m.Users[everyone].Bash || m.Users[everyone].Admin {
			t.Fatalf("%s seeded: %+v %v", k, m, err)
		}
	}
	if !canLink(master, api.AgentClaude) || canLink(admin, api.AgentClaude) {
		t.Fatal("canLink: the Master's alone at first")
	}
	if code := as(master, "PUT", "/v1/internal/machines/agent:claude/master", api.SetMaster{Who: l.s.personID(admin)}, nil); code != 400 {
		t.Fatalf("its Master given away: %d, want 400", code)
	}
	if code := as(admin, "GET", "/v1/internal/machines/agent:nope/access", nil, nil); code != 422 {
		t.Fatalf("an unknown kind: %d, want 422", code)
	}

	// Link: the Master's to give; an Admin here gives Use alone, never to everyone as Link.
	linkG, useG := &api.MachineGrant{Admin: true}, &api.MachineGrant{Bash: true}
	if code := grant(admin, "claude", l.s.personID(admin), linkG); code != 403 {
		t.Fatalf("an Admin gives itself Link: %d, want 403", code)
	}
	if code := grant(master, "claude", everyone, linkG); code != 403 {
		t.Fatalf("Link to everyone: %d, want 403", code)
	}
	newLink := func(by string, kinds ...api.Agent) (serverlink.View, int) {
		var v serverlink.View
		var offered []serverlink.OfferState
		for _, k := range kinds {
			offered = append(offered, serverlink.OfferState{Login: string(k), Agent: k})
		}
		code := as(by, "POST", "/v1/internal/serverlinks", serverlink.NewLink{Name: "Hub", URL: peer.base, As: "spoke", Offered: offered}, &v)
		return v, code
	}
	if _, code := newLink(admin, api.AgentClaude); code != 403 {
		t.Fatalf("an Admin offers claude without Link: %d, want 403", code)
	}
	if code := grant(master, "claude", l.s.personID(admin), linkG); code != 200 {
		t.Fatalf("the Master gives Link: %d", code)
	}
	if !canLink(admin, api.AgentClaude) {
		t.Fatal("canLink after Link given")
	}
	if code := grant(admin, "claude", l.s.personID(admin), useG); code != 403 {
		t.Fatalf("an Admin takes a Link row down: %d, want 403", code)
	}
	v, code := newLink(admin, api.AgentClaude)
	if code != 200 {
		t.Fatalf("an Admin with Link offers claude: %d", code)
	}

	// PATCH: what it offers already stays; a kind added needs Link.
	patch := func(kinds ...api.Agent) int {
		offered := []api.ServerLinkOffer{}
		for _, k := range kinds {
			offered = append(offered, api.ServerLinkOffer{Login: string(k), Agent: k})
		}
		return as(admin, "PATCH", "/v1/internal/serverlinks/"+v.ID, api.ServerLinkPatch{Offered: &offered}, nil)
	}
	if code := grant(master, "claude", l.s.personID(admin), nil); code != 200 {
		t.Fatalf("Link taken: %d", code)
	}
	if code := patch(api.AgentClaude); code != 200 {
		t.Fatalf("an offer made kept: %d", code)
	}
	if code := patch(api.AgentClaude, api.AgentCodex); code != 403 {
		t.Fatalf("codex added without Link: %d, want 403", code)
	}
	if code := patch(); code != 200 {
		t.Fatalf("offers taken off: %d", code)
	}

	// Use: everyone here by the seeded row, which the Master alone takes; taken, only the Master
	// starts one or calls one.
	ch := l.create(200, "socket", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)})
	call := func(login string) int {
		t.Helper()
		return l.satAs(login, "message.create", map[string]any{"channel_id": ch, "content": `<at name="claude"/> hi`}, nil)
	}
	if code := call(admin); code != 200 {
		t.Fatalf("called with Use: %d", code)
	}
	if code := grant(admin, "claude", everyone, nil); code != 403 {
		t.Fatalf("an Admin takes everyone's Use: %d, want 403", code)
	}
	if code := grant(master, "claude", everyone, nil); code != 200 {
		t.Fatalf("the Master takes everyone's Use: %d", code)
	}
	if code := l.satAs(admin, "channel.create", createBody(api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)}), nil); code != 403 {
		t.Fatalf("started without Use: %d, want 403", code)
	}
	if code := call(admin); code != 403 {
		t.Fatalf("called without Use: %d, want 403", code)
	}
	if code := call(master); code != 200 {
		t.Fatalf("the Master calls it: %d", code)
	}
	if code := grant(admin, "claude", l.s.personID(admin), useG); code != 403 {
		t.Fatalf("an Admin without Use gives Use: %d, want 403", code)
	}
	if code := l.satAs(master, "channel.create", createBody(api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)}), nil); code != 200 {
		t.Fatalf("the Master starts it: %d", code)
	}
	if code := grant(master, "claude", l.s.personID(admin), useG); code != 200 {
		t.Fatalf("the Master gives Use: %d", code)
	}
	if code := l.satAs(admin, "channel.create", createBody(api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)}), nil); code != 200 {
		t.Fatalf("started with Use: %d", code)
	}
	// A roster emptied stays so: seeded once.
	l.s.seedAgentAccess()
	if m, _ := l.s.st.AccessList("agent:claude"); hasKey(m.Users, everyone) {
		t.Fatal("seeded again")
	}
}
