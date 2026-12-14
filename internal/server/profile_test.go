package server

import (
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A role can be saved before the Codex account that will run it has listed its models.
func TestCodexRoleEffort(t *testing.T) {
	t.Parallel()
	l := start(t)
	// This test has no avatar readers. Keep role edits from scheduling an asynchronous
	// face refresh that can outlive the test's store.
	l.s.faceMu.Lock()
	l.s.faceDue = true
	l.s.faceMu.Unlock()

	const path = "/v1/internal/roles"
	var role api.Role
	l.want(200, "web", "POST", path, api.NewRole{Role: api.Role{
		Name: "Astra", Agent: api.AgentCodex, Model: "gpt-6.3-astra", Effort: "persistent", Persona: "far sighted",
	}}, &role)
	if role.Effort != "persistent" {
		t.Fatalf("created role: %+v", role)
	}
	for _, level := range []string{"future-level", "persistent"} {
		l.want(200, "web", "PATCH", path+"/"+role.ID, api.RolePatch{Effort: &level}, nil)
		var roles []api.Role
		l.want(200, "web", "GET", path, nil, &roles)
		if len(roles) != 1 || roles[0].Effort != level {
			t.Fatalf("saved roles: %+v, want effort %q", roles, level)
		}
	}
}

// Recall and roles (docs/channels.md "角色"): channel message search works via POST internal/recall,
// memory routes are gone (404), and a role's persona/avatar card copies cleanly onto sessions
// started from it while remaining independent thereafter.
func TestRecallAndRoles(t *testing.T) {
	t.Parallel()
	l, ch, _ := two(t)
	first := l.memberIDs(ch)[0]

	// Memory routes are removed.
	l.want(404, "agent-in:"+first, "POST", "/v1/internal/remember", map[string]string{"text": "note"}, nil)
	l.want(404, "agent-in:"+first, "GET", "/v1/internal/memory", nil, nil)
	l.want(404, "web", "DELETE", "/v1/internal/memory/1?session="+first, nil, nil)

	// Channel message recall remains intact.
	var hits []api.RecallHit
	l.want(200, "agent-in:"+first, "POST", "/v1/internal/recall", api.Recall{Q: "first"}, &hits)
	if len(hits) == 0 || hits[0].Kind != "message" || hits[0].Channel != ch || !strings.Contains(hits[0].Get, "message.get") {
		t.Errorf("recalled of the channel: %+v", hits)
	}

	// Kept as a role (存为角色): copies of its persona and avatar go onto the card; a session
	// started from it gets copies of them and stays independent (kumo, 2026-12-06).
	l.want(200, "web", "PATCH", "/v1/internal/members/claude", map[string]any{"avatar": "🐟", "persona": "concise reviewer"}, nil)
	var role api.Role
	l.want(200, "agent-in:"+first, "POST", "/v1/internal/roles", api.NewRole{Session: first}, &role)
	if role.Name != "claude" || role.Agent != api.AgentClaude || role.Avatar == "" || role.Persona != "concise reviewer" {
		t.Fatalf("the role: %+v", role)
	}
	var roles []api.Role
	l.want(200, "web", "GET", "/v1/internal/roles", nil, &roles)
	if len(roles) != 1 {
		t.Fatalf("the roles: %+v", roles)
	}
	third := l.agentOf(l.create(200, "web", api.NewSession{Role: "claude", Cwd: atHost(l.work), Text: "hello"}))
	// Its role's name is not its name (kumo, 2026-12-06): the tests give it one (testNames).
	if name := l.s.ch.Name(third); name == "claude" || name == "" {
		t.Errorf("its name %q", name)
	}
	var p api.Self
	l.want(200, "agent-in:"+third, "GET", "/v1/internal/self", nil, &p)
	if p.Persona != "concise reviewer" || !strings.Contains(p.Avatar, "v=g") {
		t.Errorf("a session of the role: %+v", p)
	}
	// System prompt includes <role> persona and no <memory>.
	sys := l.s.selfText(third)
	if !sys.Has("role") || sys.Persona != "concise reviewer" {
		t.Errorf("system prompt persona: %+v", sys)
	}
	// Updating third's persona stays independent of first and role until saved over.
	l.want(200, "web", "PATCH", "/v1/internal/members/"+third, map[string]any{"persona": "updated persona"}, nil)
	l.want(200, "agent-in:"+first, "GET", "/v1/internal/self", nil, &p)
	if p.Persona != "concise reviewer" {
		t.Errorf("first persona changed: %+v", p)
	}
	l.want(404, "web", "POST", "/v1/internal/roles", api.NewRole{Session: third, Over: "nobody"}, nil)
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: third, Over: role.ID}, &role)
	l.want(200, "web", "GET", "/v1/internal/roles", nil, &roles)
	if len(roles) != 1 || role.Name != "claude" || role.Persona != "updated persona" {
		t.Errorf("kept over: %+v; %+v", role, roles)
	}
	// Kept again, new: the same label. A label two cards have names neither; an id or an agentName does.
	var again api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: first}, &again)
	if again.Name != "claude" || again.ID == role.ID {
		t.Errorf("kept again: %+v", again)
	}
	if code := l.createFault(409, "web", api.NewSession{Role: "Claude", Cwd: atHost(l.work)}); code != "role_ambiguous" {
		t.Errorf("an ambiguous label: %q", code)
	}
	var e api.Error
	l.want(409, "web", "PATCH", "/v1/internal/roles/claude", api.RolePatch{Color: new(api.ColorRed)}, &e)
	if e.Code != "role_ambiguous" || !strings.Contains(e.Message, role.ID) || !strings.Contains(e.Message, again.ID) {
		t.Errorf("an ambiguous label: %+v", e)
	}
	l.want(200, "web", "PATCH", "/v1/internal/roles/"+again.ID, api.RolePatch{AgentName: new("Kaze")}, nil)
	l.want(409, "web", "PATCH", "/v1/internal/roles/"+role.ID, api.RolePatch{AgentName: new("kaze")}, &e)
	if e.Code != "agent_name_taken" {
		t.Errorf("an agentName twice: %+v", e)
	}
	l.want(200, "web", "PATCH", "/v1/internal/roles/kaze", api.RolePatch{Color: new(api.ColorRed)}, &again)
	if again.Color != api.ColorRed {
		t.Errorf("by its agentName: %+v", again)
	}
	// The card gone, the sessions keep their own persona.
	l.want(200, "web", "DELETE", "/v1/internal/roles/"+role.ID, nil, nil)
	l.want(200, "web", "PATCH", "/v1/internal/roles/claude", api.RolePatch{Color: new(api.ColorBlue)}, nil)
	l.want(200, "agent-in:"+third, "GET", "/v1/internal/self", nil, &p)
	if p.Persona != "updated persona" {
		t.Errorf("after role delete: %+v", p)
	}
	// No route makes a session a role's, or none's.
	l.want(404, "web", "DELETE", "/v1/internal/sessions/"+third+"/role", nil, nil)
}

// A generic role card (no agent) keeps no model or effort; a start as it names the agent, and takes
// the card's label, persona and agentName. A bound card made generic drops what it ran with.
func TestGenericRole(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.s.ch.GiveName = nil
	const path = "/v1/internal/roles"
	var role api.Role
	l.want(200, "web", "POST", path, api.NewRole{Role: api.Role{Name: "Scout", AgentName: "Kaze", Model: "haiku", Effort: "high", Persona: "look around"}}, &role)
	if role.Agent != "" || role.Model != "" || role.Effort != "" || role.AgentName != "Kaze" {
		t.Fatalf("generic card: %+v", role)
	}
	var e api.Error
	l.wantSat(400, "web", "channel.create", createBody(api.NewSession{Role: role.ID, Cwd: atHost(l.work)}), &e)
	if !strings.Contains(e.Message, "has no agent") {
		t.Fatalf("no agent: %+v", e)
	}
	id := l.agentOf(l.create(200, "web", api.NewSession{Role: "Scout", Agent: api.AgentClaude, Cwd: atHost(l.work)}))
	self := l.s.selfText(id)
	if self.Name != "Kaze" || self.Role != "Scout" || self.Persona != "look around" || self.Agent != string(api.AgentClaude) {
		t.Fatalf("started as the generic card: %+v", self)
	}
	var bound api.Role
	l.want(200, "web", "POST", path, api.NewRole{Role: api.Role{Name: "Coder", Agent: api.AgentCodex, Model: "gpt-6.3-astra", Effort: "high", Persona: "writes code"}}, &bound)
	var generic api.Role
	l.want(200, "web", "PATCH", path+"/"+bound.ID, api.RolePatch{Agent: new(api.Agent("")), Model: new("x")}, &generic)
	if generic.Agent != "" || generic.Model != "" || generic.Effort != "" || generic.Name != "Coder" {
		t.Fatalf("made generic: %+v", generic)
	}
}

// A role's label (its 职位) is free text: one line, at most 32 characters, may be empty; only with
// a persona, the two being the agent's <role> (kumo, 2026-12-15). Clearing the persona clears it;
// a session with no persona kept as a role gets none.
func TestRoleLabel(t *testing.T) {
	t.Parallel()
	l, ch, _ := two(t)
	first := l.memberIDs(ch)[0]
	const path = "/v1/internal/roles"
	for _, name := range []string{"Poppin'Party", "MyGO!!!!!", "Afterglow ・ 夕焼け", strings.Repeat("あ", 32)} {
		var role api.Role
		l.want(200, "web", "POST", path, api.NewRole{Role: api.Role{Name: "  " + name + " ", Persona: "a band"}}, &role)
		if role.Name != name {
			t.Errorf("label %q kept as %q", name, role.Name)
		}
	}
	var blank api.Role
	l.want(200, "web", "POST", path, api.NewRole{Role: api.Role{AgentName: "Kasumi", Agent: api.AgentClaude}}, &blank)
	if blank.Name != "" || blank.AgentName != "Kasumi" {
		t.Errorf("no label: %+v", blank)
	}
	for _, name := range []string{strings.Repeat("x", 33), "two\nlines", "tab\there"} {
		l.want(400, "web", "POST", path, api.NewRole{Role: api.Role{Name: name, Persona: "a band"}}, nil)
		l.want(400, "web", "PATCH", path+"/"+blank.ID, api.RolePatch{Name: new(name), Persona: new("a band")}, nil)
	}
	// A label without a persona: refused, made or changed.
	var e api.Error
	l.want(400, "web", "POST", path, api.NewRole{Role: api.Role{Name: "Poppin'Party", Agent: api.AgentClaude}}, &e)
	if !strings.Contains(e.Message, "persona") {
		t.Errorf("a label alone: %+v", e)
	}
	l.want(400, "web", "PATCH", path+"/"+blank.ID, api.RolePatch{Name: new("Poppin'Party")}, nil)
	var role api.Role
	l.want(200, "web", "PATCH", path+"/"+blank.ID, api.RolePatch{Name: new("Morfonica!"), Persona: new("guitar, vocals")}, &role)
	if role.Name != "Morfonica!" || role.Persona != "guitar, vocals" {
		t.Errorf("label with persona: %+v", role)
	}
	// By its label, the last resort.
	l.want(200, "web", "PATCH", path+"/morfonica!", api.RolePatch{Color: new(api.ColorRed)}, &role)
	if role.ID != blank.ID {
		t.Errorf("by its label: %+v", role)
	}
	l.want(400, "web", "PATCH", path+"/"+blank.ID, api.RolePatch{Name: new("Afterglow"), Persona: new("")}, nil)
	var cleared api.Role
	l.want(200, "web", "PATCH", path+"/"+blank.ID, api.RolePatch{Persona: new("")}, &cleared)
	if cleared.Name != "" || cleared.Persona != "" {
		t.Errorf("persona cleared: %+v", cleared)
	}
	// Kept from a session with no persona: no label; with one, its name.
	var kept api.Role
	l.want(200, "web", "POST", path, api.NewRole{Session: first}, &kept)
	if kept.Name != "" || kept.Agent != api.AgentClaude {
		t.Errorf("kept, no persona: %+v", kept)
	}
	l.want(400, "web", "POST", path, api.NewRole{Session: first, Role: api.Role{Name: "Lead"}}, nil)
	l.want(200, "web", "PATCH", "/v1/internal/members/"+first, map[string]any{"persona": "leads"}, nil)
	var named api.Role
	l.want(200, "web", "POST", path, api.NewRole{Session: first}, &named)
	if named.Name == "" || named.Persona != "leads" {
		t.Errorf("kept, a persona: %+v", named)
	}
}

// A role card's folder: segments split by "/", each trimmed, one line, 1 to 32 characters; two at
// most (kumo, 2026-12-15). GET gives it; "" takes the card out of its folder.
func TestRoleFolder(t *testing.T) {
	t.Parallel()
	l := start(t)
	const path = "/v1/internal/roles"
	var role api.Role
	l.want(200, "web", "POST", path, api.NewRole{Role: api.Role{AgentName: "Kasumi", Folder: " BanG Dream / Poppin'Party "}}, &role)
	if role.Folder != "BanG Dream/Poppin'Party" {
		t.Fatalf("two levels: %+v", role)
	}
	for _, f := range []string{"a/b/c", "a//b", "/a", "a/", " / ", strings.Repeat("x", 33), "two\nlines"} {
		l.want(400, "web", "POST", path, api.NewRole{Role: api.Role{Folder: f}}, nil)
		l.want(400, "web", "PATCH", path+"/"+role.ID, api.RolePatch{Folder: new(f)}, nil)
	}
	l.want(200, "web", "PATCH", path+"/"+role.ID, api.RolePatch{Folder: new("MyGO")}, &role)
	var rs []api.Role
	l.want(200, "web", "GET", path, nil, &rs)
	if len(rs) != 1 || rs[0].Folder != "MyGO" {
		t.Fatalf("GET: %+v", rs)
	}
	var out api.Role
	l.want(200, "web", "PATCH", path+"/"+role.ID, api.RolePatch{Folder: new("")}, &out)
	if out.Folder != "" || out.AgentName != "Kasumi" {
		t.Fatalf("out of its folder: %+v", out)
	}
}
