package server

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

func accessMember(who string, a store.Access) api.MachineMember {
	return api.MachineMember{Who: who, Admin: a.Admin, Bash: a.Bash, All: a.All, Guilds: a.Guilds}
}

// rosterRole returns whether caller c owns machine (host, credentials, and outgoing links: the
// host Master or local host entry; a computer: its Master) and c's own access grant governing
// machine. Inference for outgoing Links (#216, #224): because Links have no Master of their own,
// the provider's host Master owns Admin rows on the Link so Admins stay peers everywhere.
func (s *Server) rosterRole(c caller, machine string, list store.MachineAccess) (own bool, grant store.Access) {
	who := c.ID()
	if strings.HasPrefix(machine, "link:") || store.IsAgentMachine(machine) {
		return s.isMasterCaller(c), s.can(c.Identity, store.Host)
	}
	host := machine == store.Host || strings.HasPrefix(machine, "secret:")
	return c.Host() && host || list.Master != "" && who == list.Master, s.can(c.Identity, machine)
}

// useRoster: machine is a Computer or a credential, whose rows are use (bash) and, with admin,
// managing its roster.
func useRoster(machine string) bool {
	return machine != store.Host && !strings.HasPrefix(machine, "link:")
}

// canManageAccess reports whether caller c may edit or revoke user's grant on machine.
// Shared by machineAccess and memberAccessOf so roster enforcement and UI affordance stay aligned.
func (s *Server) canManageAccess(c caller, machine, user string, list store.MachineAccess) bool {
	if !s.inPerson(c) || (!c.Host() && !c.Web()) || user == list.Master {
		return false
	}
	own, grant := s.rosterRole(c, machine, list)
	if machine == store.Host && user == c.ID() && !c.Host() {
		return false
	}
	if store.IsAgentMachine(machine) {
		// An Admin here that uses it gives and takes Use of one login; Link, and everyone's row,
		// are the Master's (kumo #335, #307: Members do not change one another's).
		return own || grant.Admin && !list.Users[user].Admin && user != ident.People(s.self) && s.can(c.Identity, machine).Bash
	}
	return own || grant.Admin && (useRoster(machine) || !list.Users[user].Admin)
}

// The roster is always edited on the node giving access. Links have no
// Master; the provider manages each outgoing Link's access roster directly.
type roster struct {
	store.MachineAccess
	machine, node string
	link          *serverlink.Link
}

func (s *Server) machineAccess(w http.ResponseWriter, r *http.Request) {
	c, m := callerOf(r), r.PathValue("m")
	writing := r.Method != http.MethodGet
	setMaster := strings.HasSuffix(r.Pattern, "/master")
	if writing && c.byAgent() {
		s.forbid(w, r, errApprove)
		return
	}
	// Keep authorization and the write together. Never hold the lock across a network hop.
	if writing {
		s.accessMu.Lock()
		defer s.accessMu.Unlock()
	}
	target := roster{machine: m, node: s.self}
	switch {
	case strings.HasPrefix(m, "link:"):
		if !s.panel(c) {
			s.forbid(w, r, access.ErrManage)
			return
		}
		if setMaster {
			fail(w, 400, "a Link has no Master")
			return
		}
		l, ok := s.links.Outgoing(strings.TrimPrefix(m, "link:"))
		if !ok || l.App == "" {
			refuse(w, 422, "no_such_link", "no paired Link")
			return
		}
		target.node, target.link = l.App, &l
	case (writing || m != store.Host) && !c.Host() && !c.Web():
		s.forbid(w, r, access.ErrManage)
		return
	case strings.HasPrefix(m, "secret:"):
		if _, err := s.st.Secret(strings.TrimPrefix(m, "secret:")); err != nil {
			s.gateDone(w, r, err)
			return
		}
	case store.IsAgentMachine(m):
		if !api.Agent(strings.TrimPrefix(m, "agent:")).Known() {
			refuse(w, 422, "no_such_agent", "no such agent (GET internal/agents)")
			return
		}
		if setMaster {
			fail(w, 400, "an agent's Master is this Iridium's")
			return
		}
	case m != store.Host:
		if info, ok := s.gate().Endpoint(m); !ok || !s.isComputer(info) {
			refuse(w, 422, "no_such_computer", "no such computer")
			return
		}
	}
	list, err := s.st.AccessList(target.machine)
	if err != nil {
		s.error(w, r, err)
		return
	}
	target.MachineAccess = list
	if setMaster {
		s.setMaster(w, r, c, target)
		return
	}
	who := c.ID()
	_, member := target.Users[who]
	own, grant := s.rosterRole(c, target.machine, target.MachineAccess)
	if !writing {
		if !own && !grant.Admin && !member {
			s.forbid(w, r, access.ErrManage)
			return
		}
		out := api.MachineAccess{Users: []api.MachineMember{}}
		if own || grant.Admin {
			out.Master = target.Master
		}
		for id, a := range target.Users {
			if own || grant.Admin || id == who {
				a.Guilds = s.visibleGuildIDs(c, a.Guilds)
				out.Users = append(out.Users, accessMember(id, a))
			}
		}
		slices.SortFunc(out.Users, func(a, b api.MachineMember) int { return strings.Compare(a.Who, b.Who) })
		reply(w, 200, out)
		return
	}
	user := r.PathValue("who")
	if !s.canManageAccess(c, target.machine, user, target.MachineAccess) {
		label := s.machineLabel(m)
		d := &access.Denied{What: "changing " + user + "'s role on " + label, Need: access.NeedAdmin}
		switch {
		case user == target.Master:
			d.Need, d.Rule = access.NeedRule, "the Master's role on "+label+" cannot be changed here"
		case m == store.Host && user == who:
			d.Need, d.Rule = access.NeedRule, "ask the Master of "+s.ownName()+" to change your role"
		case grant.Admin && list.Users[user].Admin:
			d.Need, d.Rule = access.NeedRule, "only the Master of "+s.ownName()+" can change another Member's role on "+label
		}
		s.forbid(w, r, d)
		return
	}
	if !s.rosterLogin(target, user, true) && !(r.Method == http.MethodDelete && hasKey(target.Users, user)) {
		refuse(w, 422, "no_such_login", "not a valid login for "+s.machineLabel(m))
		return
	}
	var next *store.Access
	if r.Method == http.MethodPut {
		var a store.Access
		if !readJSON(w, r, &a) {
			return
		}
		switch {
		case useRoster(m) && user == target.node+"/*" && a.Admin:
			s.forbid(w, r, &access.Denied{What: "giving Manage to everyone on " + s.machineLabel(m), Rule: "a wildcard row on a computer or credential gives Use alone"})
			return
		case store.IsAgentMachine(m) && a.Admin && !own:
			s.forbid(w, r, &access.Denied{What: "giving Link on " + s.machineLabel(m), Need: access.NeedRule, Rule: "only the Master of " + s.ownName() + " gives Link"})
			return
		case useRoster(m):
			// A row uses it; admin manages its roster too.
			a = store.Access{Admin: a.Admin, Bash: true}
		case user == target.node+"/*" && (a.Admin || a.Bash):
			s.forbid(w, r, &access.Denied{What: "giving Member to all of an Iridium on " + s.machineLabel(m), Rule: "a wildcard row on a Link gives Restricted access alone"})
			return
		default:
			if err := s.checkGrant(&a, grant, own, target.link); err != nil {
				s.error(w, r, err)
				return
			}
		}
		next = &a
	}
	if err := s.st.ChangeAccess(target.machine, user, target.Master, next); err != nil {
		s.gateDone(w, r, err)
		return
	}
	s.accessUpdated(target.machine, user)
	if next == nil {
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	reply(w, 200, accessMember(user, *next))
}

// Three-tier model: Master > Admin (includes Bash) > User (#206, #208).
// Only the Master may grant Admin or assign MasterOnly groups.
func (s *Server) checkGrant(a *store.Access, by store.Access, master bool, l *serverlink.Link) error {
	if a.Admin || a.Bash {
		a.Admin, a.Bash, a.All = true, true, true
	}
	if !master {
		switch {
		case a.Admin:
			where := s.ownName()
			if l != nil {
				where = "Link " + cmp.Or(s.nodeName(l.App), l.Name, l.ID) + " on " + where
			}
			return &access.Denied{What: "granting Member on " + where, Need: access.NeedRule, Rule: "only the Master of " + s.ownName() + " can grant Member"}
		case a.All && !by.All:
			return &access.Denied{What: "granting all groups on " + s.ownName(), Need: access.NeedUser}
		}
	}
	if a.Admin || a.All {
		a.Guilds = nil
		return nil
	}
	gs, err := serverlink.CheckGroups(a.Guilds)
	if err != nil {
		return fmt.Errorf("%w: %v", session.ErrBadRequest, err)
	}
	for _, g := range gs {
		if !master && (s.isMasterOnlyGuild(g) || !by.Allows(g)) || l != nil && !s.linkSharesGuild(*l, g) {
			return &access.Denied{What: "giving a folder group", Rule: "a group given is one the giver has and, on a Link, one it shares"}
		}
	}
	if err := s.checkGroups(gs); err != nil {
		return fmt.Errorf("%w: %v", session.ErrBadRequest, err)
	}
	a.Guilds = gs
	return nil
}

func hasKey(m map[string]store.Access, k string) bool {
	_, ok := m[k]
	return ok
}

func (s *Server) rosterLogin(t roster, who string, wildcard bool) bool {
	if wildcard && t.machine != store.Host && who == t.node+"/*" {
		return true
	}
	if t.machine == store.Host && wildcard {
		if ident.KindOf(who) == ident.Script {
			return s.actorExists(who)
		}
		if node, app, login, ok := ident.BotLogin(who); ok && node == t.node {
			info, exists := s.gate().Endpoint(app)
			if !exists || !s.appMayManageLogins(info) {
				return false
			}
			l, exists, err := s.st.Login(app, login)
			return err == nil && exists && !l.ApprovedAt.IsZero()
		}
	}
	node, id, ok := ident.Login(who)
	if !ok {
		return false
	}
	validRemote := func() bool {
		return serverlink.ValidLogin(id) && !api.Agent(id).Known() && !strings.HasPrefix(id, ident.AgentPrefix)
	}
	if t.link != nil {
		if node == t.node || (wildcard && ident.ValidNode(node) && node != s.self) {
			return validRemote()
		}
		return false
	}
	if node == t.node {
		e, ok := s.gate().Endpoint(id)
		return ok && e.Kind == gate.KindPanel
	}
	// Personal computers accept explicit remote <node>/<login> entries without account binding (#295, #300).
	if wildcard && t.machine != store.Host && !strings.HasPrefix(t.machine, "secret:") && !store.IsAgentMachine(t.machine) && ident.ValidNode(node) && node != s.self {
		return validRemote()
	}
	return false
}

func (s *Server) setMaster(w http.ResponseWriter, r *http.Request, c caller, t roster) {
	var req api.SetMaster
	if !readJSON(w, r, &req) {
		return
	}
	if t.machine != store.Host {
		s.transferMaster(w, r, c, t, req.Who)
		return
	}
	// Only ir master on the local socket, never a browser on the same machine.
	if !c.machine() {
		s.forbid(w, r, &access.Denied{What: "setting the Master", Need: access.NeedHost, Rule: "run ir master in the local terminal"})
		return
	}
	who := req.Who
	if t.machine == store.Host && !strings.Contains(who, "/") {
		if e, ok := s.gate().Find(who); ok && e.Kind == gate.KindPanel {
			who = s.personID(e.ID)
		}
	}
	if who != "" && !s.rosterLogin(t, who, false) {
		refuse(w, 422, "no_such_login", "name one login on the target node")
		return
	}
	if who == "" {
		fail(w, 400, "name a host login")
		return
	}
	if err := s.st.SetHostMaster(who); err != nil {
		s.error(w, r, err)
		return
	}
	if t.Master != "" {
		s.watching.again(strings.TrimPrefix(t.Master, s.self+"/"))
	}
	s.accessUpdated(t.machine, t.Master)
	reply(w, 200, map[string]bool{"ok": true})
}

// transferMaster gives computer or credential t to another login of this node: only its Master
// in person; its roster is cleared (a computer's by the store's Apply, a credential's with it).
func (s *Server) transferMaster(w http.ResponseWriter, r *http.Request, c caller, t roster, who string) {
	if t.Master == "" || c.ID() != t.Master || !webPerson(c) {
		s.forbid(w, r, &access.Denied{What: "giving it to another login", Need: access.NeedOwner})
		return
	}
	if !strings.Contains(who, "/") {
		if e, ok := s.gate().Find(who); ok && e.Kind == gate.KindPanel {
			who = s.personID(e.ID)
		}
	}
	if !s.rosterLogin(t, who, false) {
		refuse(w, 422, "no_such_login", "name one login of this node")
		return
	}
	var err error
	if name, secret := strings.CutPrefix(t.machine, "secret:"); secret {
		err = s.st.TransferSecret(name, t.Master, who)
	} else {
		_, err = s.gate().SetManualOwner(t.machine, strings.TrimPrefix(t.Master, s.self+"/"), strings.TrimPrefix(who, s.self+"/"))
	}
	if err != nil {
		s.gateDone(w, r, err)
		return
	}
	s.logf("server: %s gave %s to %s", c.Name, t.machine, who)
	s.accessUpdated(t.machine, "")
	reply(w, 200, map[string]bool{"ok": true})
}

func (s *Server) accessUpdated(machine, who string) {
	switch {
	case store.IsAgentMachine(machine):
		// Asked as each starts or offers one: nothing running changes.
		return
	case strings.HasPrefix(machine, "secret:"):
		// What it lets each one use is asked as each uses it; the needs waiting on it change.
		if s.asks != nil {
			s.asks.poke()
		}
		return
	case machine == store.Host:
		if node, app, _, ok := ident.BotLogin(who); ok && node == s.self {
			s.watching.again(app)
		} else {
			s.watching.again(strings.TrimPrefix(who, s.self+"/"))
		}
		s.publishList()
	case strings.HasPrefix(machine, "link:"):
		id := strings.TrimPrefix(machine, "link:")
		s.publishLinkAccess(id)
		l, ok := s.links.Get(id)
		if !ok || l.App == "" {
			s.refreshAllTurnHolders()
			return
		}
		machine = "link:" + l.App
	}
	s.enforce(accessChange{machine: machine, who: who})
	if s.asks != nil {
		s.asks.poke()
	}
	s.terminalsChanged()
}
