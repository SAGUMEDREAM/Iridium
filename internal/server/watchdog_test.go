package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/discover"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/store"
)

func startIndexed(t *testing.T) *live {
	t.Helper()
	return startWith(t, func(s *Server, _ config.Config, _ string) {
		s.Discover = discover.New(discover.Options{Store: s.st, Logf: t.Logf})
	})
}

func TestAdminPeersCannotEditEachOther(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	master := l.addGuest("master")
	a1 := l.addGuest("admin1")
	a2 := l.addGuest("admin2")
	u1 := l.addGuest("user1")
	l.want(200, "socket", "PUT", "/v1/internal/machines/host/master", api.SetMaster{Who: l.s.personID(master)}, nil)

	// Master grants Admin (without Bash flag) -> normalized to Admin+Bash+All.
	var got api.MachineMember
	if code := l.asLogin(l.s.webToken, master, "PUT", grantPath(store.Host, l.s.personID(a1)), api.MachineGrant{Admin: true}, &got); code != 200 {
		t.Fatalf("master grant a1: %d", code)
	}
	if !got.Admin || !got.Bash || !got.All {
		t.Fatalf("a1 grant not normalized: %+v", got)
	}
	if code := l.asLogin(l.s.webToken, master, "PUT", grantPath(store.Host, l.s.personID(a2)), api.MachineGrant{Admin: true}, nil); code != 200 {
		t.Fatalf("master grant a2: %d", code)
	}

	// Admin1 can edit User1's groups, cannot promote User1 to Admin, cannot edit/delete Admin2.
	if code := l.asLogin(l.s.webToken, a1, "PUT", grantPath(store.Host, l.s.personID(u1)), api.MachineGrant{All: true}, nil); code != 200 {
		t.Fatalf("a1 grant u1 all: %d", code)
	}
	if code := l.asLogin(l.s.webToken, a1, "PUT", grantPath(store.Host, l.s.personID(u1)), api.MachineGrant{Admin: true}, nil); code != 403 {
		t.Fatalf("a1 promote u1 to admin: %d, want 403", code)
	}
	if code := l.asLogin(l.s.webToken, a1, "PUT", grantPath(store.Host, l.s.personID(a2)), api.MachineGrant{All: true}, nil); code != 403 {
		t.Fatalf("a1 demote a2: %d, want 403", code)
	}
	if code := l.asLogin(l.s.webToken, a1, "DELETE", grantPath(store.Host, l.s.personID(a2)), nil, nil); code != 403 {
		t.Fatalf("a1 revoke a2: %d, want 403", code)
	}
	if code := l.asLogin(l.s.webToken, a1, "DELETE", "/v1/internal/apps/"+url.PathEscape(a2), nil, nil); code != 403 {
		t.Fatalf("a1 delete a2 login: %d, want 403", code)
	}

	// Outgoing Link: Admin rows are also owned by host Master (inference #216/#224).
	peer, _, err := l.s.gate().CreateApp("east", linkAppType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.links.Add(serverlink.Link{ID: "lk1", Name: "east", URL: "http://127.0.0.1:1", Token: "tok", App: peer.ID}); err != nil {
		t.Fatal(err)
	}
	pAdmin := peer.ID + "/padmin"
	pUser := peer.ID + "/puser"
	if code := l.asLogin(l.s.webToken, master, "PUT", grantPath("link:lk1", pAdmin), api.MachineGrant{Admin: true}, nil); code != 200 {
		t.Fatalf("master grant link admin: %d", code)
	}
	if code := l.asLogin(l.s.webToken, a1, "PUT", grantPath("link:lk1", pUser), api.MachineGrant{Admin: true}, nil); code != 403 {
		t.Fatalf("a1 grant link admin: %d, want 403", code)
	}
	if code := l.asLogin(l.s.webToken, a1, "PUT", grantPath("link:lk1", pAdmin), api.MachineGrant{All: true}, nil); code != 403 {
		t.Fatalf("a1 demote link admin: %d, want 403", code)
	}
	if code := l.asLogin(l.s.webToken, a1, "PUT", grantPath("link:lk1", pUser), api.MachineGrant{All: true}, nil); code != 200 {
		t.Fatalf("a1 grant link user: %d, want 200", code)
	}

	// Master can revoke Admin2 and peer admin.
	if code := l.asLogin(l.s.webToken, master, "DELETE", grantPath(store.Host, l.s.personID(a2)), nil, nil); code != 200 {
		t.Fatalf("master revoke a2: %d", code)
	}
	if code := l.asLogin(l.s.webToken, master, "DELETE", grantPath("link:lk1", pAdmin), nil, nil); code != 200 {
		t.Fatalf("master revoke link admin: %d", code)
	}
}

func TestGuildMasterOnlyAndVisibility(t *testing.T) {
	t.Parallel()
	l := startIndexed(t)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	master := l.addGuest("master")
	admin := l.addGuest("admin")
	user := l.addGuest("user")
	l.want(200, "socket", "PUT", "/v1/internal/machines/host/master", api.SetMaster{Who: l.s.personID(master)}, nil)
	if err := l.s.setHostAccess(admin, store.Access{Admin: true}); err != nil {
		t.Fatal(err)
	}
	if err := l.s.setHostAccess(user, store.Access{All: true}); err != nil {
		t.Fatal(err)
	}

	pubDir := filepath.Join(l.work, "pub")
	secDir := filepath.Join(l.work, "sec")
	_ = os.MkdirAll(pubDir, 0o755)
	_ = os.MkdirAll(secDir, 0o755)
	var pub, sec api.Workspace
	l.want(200, "socket", "POST", "/v1/internal/guilds", api.NewGuild{Name: "pub", Path: atHost(pubDir)}, &pub)
	l.want(200, "socket", "POST", "/v1/internal/guilds", api.NewGuild{Name: "sec", Path: atHost(secDir)}, &sec)

	var secCh, pubCh satori.Channel
	l.wantSat(200, "socket", "channel.create", map[string]any{"data": map[string]any{"name": "secret-room"}, "_data": map[string]any{"cwd": atHost(secDir)}}, &secCh)
	l.wantSat(200, "socket", "channel.create", map[string]any{"data": map[string]any{"name": "pub-room"}, "_data": map[string]any{"cwd": atHost(pubDir)}}, &pubCh)
	if err := l.s.st.Assign(secCh.ID, sec.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := l.s.st.Assign(pubCh.ID, pub.ID, true); err != nil {
		t.Fatal(err)
	}

	peer, _, err := l.s.gate().CreateApp("east", linkAppType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.links.Add(serverlink.Link{ID: "lk1", Name: "east", URL: "http://127.0.0.1:1", Token: "tok", App: peer.ID, All: true}); err != nil {
		t.Fatal(err)
	}

	// Non-Master Admin cannot toggle masterOnly.
	hide := true
	if code := l.asLogin(l.s.webToken, admin, "PATCH", "/v1/internal/guilds/"+strconv.FormatInt(sec.ID, 10), api.GuildPatch{MasterOnly: &hide}, nil); code != 403 {
		t.Fatalf("admin hide guild: %d, want 403", code)
	}
	// Master hides sec.
	if code := l.asLogin(l.s.webToken, master, "PATCH", "/v1/internal/guilds/"+strconv.FormatInt(sec.ID, 10), api.GuildPatch{MasterOnly: &hide}, nil); code != 200 {
		t.Fatalf("master hide guild: %d, want 200", code)
	}

	// Visibility endpoint: Master sees sec and can edit Admin; Admin sees only pub and cannot edit Admin/Master.
	var mv, av api.GuildVisibility
	if code := l.asLogin(l.s.webToken, master, "GET", "/v1/internal/guilds/visibility", nil, &mv); code != 200 {
		t.Fatalf("master visibility: %d", code)
	}
	if !mv.Master || !slices.ContainsFunc(mv.Guilds, func(g api.Workspace) bool { return g.ID == sec.ID && g.MasterOnly }) {
		t.Fatalf("master visibility missing secret guild: %+v", mv.Guilds)
	}
	if code := l.asLogin(l.s.webToken, admin, "GET", "/v1/internal/guilds/visibility", nil, &av); code != 200 {
		t.Fatalf("admin visibility: %d", code)
	}
	if av.Master || slices.ContainsFunc(av.Guilds, func(g api.Workspace) bool { return g.ID == sec.ID }) {
		t.Fatalf("admin visibility leaked secret guild: %+v", av.Guilds)
	}
	for _, m := range av.Members {
		if (m.Master || m.Admin) && m.CanEdit {
			t.Fatalf("admin should not be able to edit %+v", m)
		}
		if m.Who == l.s.personID(user) && !m.CanEdit {
			t.Fatalf("admin should be able to edit user: %+v", m)
		}
	}

	// Admin cannot patch, delete, share via Link, or move a channel into the hidden group.
	name := "nope"
	if code := l.asLogin(l.s.webToken, admin, "PATCH", "/v1/internal/guilds/"+strconv.FormatInt(sec.ID, 10), api.GuildPatch{Name: &name}, nil); code != 422 {
		t.Fatalf("admin patch hidden guild: %d, want 422", code)
	}
	if code := l.asLogin(l.s.webToken, admin, "DELETE", "/v1/internal/guilds/"+strconv.FormatInt(sec.ID, 10), nil, nil); code != 422 {
		t.Fatalf("admin delete hidden guild: %d, want 422", code)
	}
	if code := l.asLogin(l.s.webToken, admin, "PATCH", "/v1/internal/serverlinks/lk1", api.ServerLinkPatch{Groups: &[]int64{sec.ID}}, nil); code != 403 {
		t.Fatalf("admin share hidden guild on link: %d, want 403", code)
	}
	if code := l.asLogin(l.s.webToken, admin, "PATCH", "/v1/internal/sessions/"+pubCh.ID, api.SessionPatch{Workspace: &sec.ID}, nil); code == 200 {
		t.Fatalf("admin moved channel into hidden guild: %d", code)
	}

	// Admin's session list and stateFilter omit sec and secCh.
	var sess []api.Session
	if code := l.asLogin(l.s.webToken, admin, "GET", "/v1/internal/sessions", nil, &sess); code != 200 {
		t.Fatalf("admin sessions: %d", code)
	}
	if slices.ContainsFunc(sess, func(x api.Session) bool { return x.ID == secCh.ID }) {
		t.Fatalf("admin session list leaked hidden channel")
	}
	rawGuilds, _ := json.Marshal(&api.Guilds{Guilds: []api.Workspace{pub, sec}})
	filtered := l.s.stateFilter(caller{Identity: l.s.webWho(admin, "admin")})("guilds", rawGuilds)
	var fg api.Guilds
	if err := json.Unmarshal(filtered, &fg); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(fg.Guilds, func(g api.Workspace) bool { return g.ID == sec.ID }) {
		t.Fatalf("stateFilter leaked hidden guild to admin: %+v", fg.Guilds)
	}

	// Outgoing Link snapshot omits sec even with All: true.
	lk, _ := l.s.links.Get("lk1")
	la, err := l.s.linkAccess(lk)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(la.Folders, func(f api.LinkGroup) bool { return f.ID == sec.ID }) {
		t.Fatalf("linkAccess leaked hidden guild: %+v", la.Folders)
	}
}

func TestLinkCwdAllowsAdminWithoutSharedFolder(t *testing.T) {
	t.Parallel()
	provider, client := start(t), start(t)
	_, node := pairBoth(t, provider, client)
	lid, ok := provider.s.links.Of(client.s.self)
	if !ok {
		t.Fatal("missing provider link")
	}
	// Explicitly share ZERO folder groups on the provider's Link.
	allFalse := false
	empty := []int64{}
	provider.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+lid, api.ServerLinkPatch{All: &allFalse, Groups: &empty}, nil)
	provider.want(200, "socket", "PUT", grantPath("link:"+lid, client.s.personID(client.s.meID())), api.MachineGrant{Admin: true}, nil)

	dir := filepath.Join(provider.work, "unshared")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ch := client.create(200, "web", api.NewSession{Cwd: atHost(client.work)})
	var raw string
	deadline := time.Now().Add(5 * time.Second)
	for {
		code := client.do("web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: node, Agent: api.AgentClaude, Cwd: dir}, &raw)
		if code == 200 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("admin adding remote agent with unshared cwd failed (#99): %d %s", code, raw)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Downgrade to User (even with a shared folder group): remote explicit cwd is refused.
	g, err := provider.s.st.AddWorkspace("shared", dir)
	if err != nil {
		t.Fatal(err)
	}
	provider.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+lid, api.ServerLinkPatch{Groups: &[]int64{g}}, nil)
	provider.want(200, "socket", "PUT", grantPath("link:"+lid, client.s.personID(client.s.meID())), api.MachineGrant{All: true}, nil)
	code := client.do("web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: node, Agent: api.AgentClaude, Cwd: dir}, &raw)
	if code == 200 {
		t.Fatalf("non-admin remote agent with explicit cwd unexpectedly succeeded: %s", raw)
	}
}

func TestForbidLogsWatchdogDenyOnce(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var lines []string
	l := startWith(t, func(s *Server, _ config.Config, _ string) {
		prev := s.logf
		s.logf = func(format string, args ...any) {
			mu.Lock()
			lines = append(lines, fmt.Sprintf(format, args...))
			mu.Unlock()
			prev(format, args...)
		}
	})
	countDeny := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, line := range lines {
			if strings.Contains(line, "watchdog: deny") {
				n++
			}
		}
		return n
	}
	reset := func() {
		mu.Lock()
		lines = nil
		mu.Unlock()
	}

	guest := l.addGuest("guest")
	c := caller{Identity: l.s.webWho(guest, "guest")}
	newReq := func(path string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		return r.WithContext(context.WithValue(r.Context(), callerKey{}, c))
	}

	reset()
	rec := httptest.NewRecorder()
	l.s.forbid(rec, newReq("/v1/internal/plain-check"), errors.New("plain refusal"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("plain forbid status = %d, want 403", rec.Code)
	}
	if n := countDeny(); n != 1 {
		t.Fatalf("plain forbid logged %d watchdog: deny lines, want 1 (%v)", n, lines)
	}

	reset()
	rec = httptest.NewRecorder()
	l.s.forbid(rec, newReq("/v1/internal/denied-check"), &access.Denied{What: "secret op", Need: access.NeedAdmin})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("access.Denied forbid status = %d, want 403", rec.Code)
	}
	if n := countDeny(); n != 1 {
		t.Fatalf("access.Denied forbid logged %d watchdog: deny lines, want 1 (%v)", n, lines)
	}

	reset()
	rec = httptest.NewRecorder()
	told := l.s.deny(c, &access.Denied{What: "already told", Need: access.NeedAdmin})
	l.s.forbid(rec, newReq("/v1/internal/told-check"), told)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("told forbid status = %d, want 403", rec.Code)
	}
	if n := countDeny(); n != 1 {
		t.Fatalf("deny+forbid logged %d watchdog: deny lines, want 1 (%v)", n, lines)
	}
}
