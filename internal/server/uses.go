package server

import (
	"cmp"
	"slices"
	"strings"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/store"
)

// machineUse is the live scope caller c may use on a machine: Whole allows commands, terminals,
// ICU and unrestricted file access; Roots restricts file access to shared directories when Whole
// is false.
type machineUse struct {
	Whole bool
	Roots []string
}

// turnIdentity unwraps a Link agent caller's c.linkFor envelope to the person c's turn represents.
// It returns false when a Link agent speaks for a node other than its peer or is Limited without
// a peer person. Non-Link callers return c.Identity, true.
func (s *Server) turnIdentity(c caller) (gate.Identity, bool) {
	p := c.Identity
	peerApp := ""
	if l, lp, ok := s.turnLink(c); ok {
		p = lp.Identity
		peerApp = l.App
	} else if !c.Web() && !c.Host() && c.App != "" && s.isNodeApp(c.App) {
		peerApp = c.App
	} else {
		return p, true
	}
	if strings.HasPrefix(p.Login, ident.AgentPrefix) {
		if node, login, ok := ident.Login(c.linkFor); ok && node == peerApp {
			p.Login = login
		} else if c.Limited {
			return p, false
		} else {
			p.Login = gate.HostID
		}
	}
	return p, true
}

// copyPrincipal is the stable person/caller identifier for folder.Copies deduplication.
func (s *Server) copyPrincipal(c caller) string {
	if id, ok := s.turnIdentity(c); ok && id.ID() != "" {
		return id.ID()
	}
	return c.ID()
}

// uses reports the live scope c may use on machine ("" or "host" for this Iridium's own host, or
// a personal Computer's ID or name).
func (s *Server) uses(c caller, machine string) (machineUse, error) {
	if c.linkCommand != nil && c.commandTerm != "" && s.terms != nil {
		t := s.terms.Get(c.commandTerm)
		if t == nil {
			return machineUse{}, &access.Denied{What: "using this machine", Rule: "the Link command ended"}
		}
		if ended, _, _ := t.Ended(); ended {
			return machineUse{}, &access.Denied{What: "using this machine", Rule: "the Link command ended"}
		}
	}
	id, valid := s.turnIdentity(c)
	l, _, linked := s.turnLink(c)
	if machine == "" || machine == store.Host {
		if linked {
			if !l.On {
				return machineUse{}, &access.Denied{What: "using this Iridium", Rule: "the Link is off"}
			}
			if !valid {
				return machineUse{}, &access.Denied{What: "using this Iridium", Need: access.NeedBash}
			}
			rights := s.linkGrant(l, id, !c.Limited)
			if rights.Bash {
				return machineUse{Whole: true}, nil
			}
			if roots := s.linkMachineRoots(l, rights, ""); len(roots) > 0 {
				return machineUse{Roots: roots}, nil
			}
			return machineUse{}, &access.Denied{What: "using this Iridium", Need: access.NeedBash}
		}
		if valid && s.can(id, store.Host).Bash {
			return machineUse{Whole: true}, nil
		}
		return machineUse{}, errNonGuestOnly
	}
	info, ok := s.computerInfo(machine)
	if !ok {
		return machineUse{}, s.needNonGuest(c)
	}
	if valid && (!linked || l.On) && s.can(id, info.ID).Bash {
		return machineUse{Whole: true}, nil
	}
	if linked {
		if !l.On {
			return machineUse{}, &access.Denied{What: "using this computer", Rule: "the Link is off"}
		}
		if valid {
			rights := s.linkGrant(l, id, !c.Limited)
			if roots := s.linkMachineRoots(l, rights, info.ID); len(roots) > 0 {
				return machineUse{Roots: roots}, nil
			}
		}
	}
	if c.bare() {
		return machineUse{}, errComputerPerson
	}
	if info.Owner == "" {
		return machineUse{}, errNotOwner.Because(info.Name + " has no owner. Reconnect it from the intended login")
	}
	if id.Login == unknownOrigin {
		return machineUse{}, errNotOwner.Because("this turn is no one's")
	}
	who := cmp.Or(id.Name, c.Name, id.ID())
	if o, ok := s.gate().Endpoint(info.Owner); ok && s.seesUser(c, s.personID(o.ID)) {
		return machineUse{}, errNotOwner.Because(info.Name + " is " + o.Name + "'s, not shared with " + who)
	}
	return machineUse{}, errNotOwner.Because(info.Name + " is not shared with " + who)
}

func (s *Server) usesWhole(c caller, machine string) bool {
	u, err := s.uses(c, machine)
	return err == nil && u.Whole
}

// isBoundLinkCaller reports whether c is a Link caller whose unwrapped turn person is bound to a
// local login here.
func (s *Server) isBoundLinkCaller(c caller) bool {
	if !s.isLinkCaller(c) {
		return false
	}
	id, ok := s.turnIdentity(c)
	if !ok || id.App == "" || id.Login == "" {
		return false
	}
	_, bound := s.boundOf(ident.PersonOf(id.App, id.Login))
	return bound
}

// linkMachineRoots returns the native absolute directory paths on local machine app ("" for this
// host, else a personal Computer ID) shared by Link l and permitted to rights.
func (s *Server) linkMachineRoots(l serverlink.Link, rights store.Access, app string) []string {
	if !l.On || s.st == nil || (!rights.All && len(rights.Guilds) == 0) {
		return nil
	}
	ws, err := s.st.Workspaces()
	if err != nil {
		return nil
	}
	var raw []string
	for _, w := range ws {
		if !l.Shares(w.ID) || !rights.Allows(w.ID) {
			continue
		}
		p := place.FromKey(w.Path)
		if p.App == app && p.Path != "" {
			raw = append(raw, p.Path)
		}
	}
	if len(raw) == 0 {
		return nil
	}
	fold, err := s.localFolder(app)
	if err != nil {
		return raw
	}
	var out []string
	for _, d := range raw {
		if d := fold.Native(d); fold.IsAbs(d) && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// receivedNodeUse summarizes c's cached Link scope at peer node app for prompt and hint display.
// Actual requests are always authorized live by the peer's own uses().
func (s *Server) receivedNodeUse(c caller, app string) (machineUse, error) {
	if err := s.readsShared(c, app); err != nil {
		return machineUse{}, err
	}
	v, ok := s.receivedAccess.Load(app)
	if !ok {
		if s.hasAll(c) {
			return machineUse{Whole: true}, nil
		}
		return machineUse{}, errNonGuestOnly
	}
	a := v.(api.LinkAccess)
	if !a.On {
		return machineUse{}, &access.Denied{What: "using " + s.nodeName(app), Rule: "the Link is off"}
	}
	grant, _ := s.receivedGrant(c, app)
	if grant.Bash {
		return machineUse{Whole: true}, nil
	}
	if !grant.All && len(grant.Guilds) == 0 {
		return machineUse{}, &access.Denied{What: "using " + s.nodeName(app), Need: access.NeedBash}
	}
	var roots []string
	for _, g := range a.Folders {
		if !g.NoFolder && grant.Allows(g.ID) {
			roots = append(roots, g.Name)
		}
	}
	if len(roots) == 0 {
		return machineUse{}, &access.Denied{What: "using " + s.nodeName(app), Need: access.NeedBash}
	}
	return machineUse{Roots: roots}, nil
}

func (s *Server) receivedNodeUseQuiet(c caller, app string) machineUse {
	u, _ := s.receivedNodeUse(c, app)
	return u
}
