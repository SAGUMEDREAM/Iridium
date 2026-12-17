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

// errFourthHop refuses forwarding onto a fourth Iridium node (#135, #169, #176).
var errFourthHop = &access.Denied{
	What: "going on to a fourth Iridium",
	Need: access.NeedRule,
	Rule: "exceeds 3-node hop limit; connect directly with public auth",
}

// appendUnique appends s to dst when non-empty and not already present.
func appendUnique(dst []string, s string) []string {
	if s == "" || slices.Contains(dst, s) {
		return dst
	}
	return append(dst, s)
}

// joinHops encodes traversed node IDs as a canonical comma-separated header value.
func joinHops(hops []string) string {
	return strings.Join(hops, ",")
}

// parseHops splits a comma-separated Iridium-Link-Hops header into unique, trimmed node IDs.
func parseHops(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		p := strings.TrimSpace(part)
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// effectiveHops returns the unique Link nodes already traversed before reaching this server.
// An old peer omitting Iridium-Link-Hops still counts as one hop via its peer app ID (#176).
func (s *Server) effectiveHops(c caller) []string {
	hops := parseHops(c.hops)
	if s != nil {
		if s.self != "" {
			hops = slices.DeleteFunc(hops, func(h string) bool { return h == s.self })
		}
		if s.viaLink(c) && c.via != s.self {
			hops = appendUnique(hops, c.via)
		}
		if s.isLinkCaller(c) && c.App != "" && c.App != s.self {
			hops = appendUnique(hops, c.App)
		}
		if ir := s.calledAt(c); ir != "" {
			if app := s.callerApp(ir); app != "" && app != s.self {
				hops = appendUnique(hops, app)
			}
		}
	}
	return hops
}

// nextHops returns the hop list to attach when forwarding caller c onward from this server.
func (s *Server) nextHops(c caller) []string {
	hops := s.effectiveHops(c)
	if s != nil && s.self != "" {
		hops = appendUnique(hops, s.self)
	}
	return hops
}

// checkHop enforces the 3-Iridium-node (2 Link hop) limit (#135, #169, #176).
// Computers / Lite Bash attached to a node are not separate Iridiums and do not count as a hop.
func (s *Server) checkHop(c caller, targetNode string) error {
	if s == nil || targetNode == "" || targetNode == s.self {
		return nil
	}
	hops := s.effectiveHops(c)
	if len(hops) >= 2 && !slices.Contains(hops, targetNode) {
		return errFourthHop
	}
	return nil
}

// logWatchdogDeny emits one structured line whenever a permission check denies a request (#169).
func (s *Server) logWatchdogDeny(c caller, what string, err error) {
	if s == nil || err == nil {
		return
	}
	id, _ := s.turnIdentity(c)
	s.logf("watchdog: deny what=%q user=%s agent=%s via=%s input=%s hops=%v err=%q",
		what, id.ID(), c.session, c.via, s.turnInputID(c.session), s.effectiveHops(c), err.Error())
}

// copyPrincipal is the stable person/caller identifier for folder.Copies deduplication.
func (s *Server) copyPrincipal(c caller) string {
	if id, ok := s.turnIdentity(c); ok && id.ID() != "" {
		return id.ID()
	}
	return c.ID()
}

// isMasterCaller reports whether c is the local machine entry or the host's Master login (#206).
func (s *Server) isMasterCaller(c caller) bool {
	return c.Host() || s.hostMaster(c.ID())
}

// isMasterOnlyGuild reports whether workspace id is hidden completely from everyone except Master.
func (s *Server) isMasterOnlyGuild(id int64) bool {
	if s == nil || s.st == nil || id <= 0 {
		return false
	}
	w, err := s.st.Workspace(id)
	return err == nil && w.MasterOnly
}

// linkSharesGuild reports whether link l shares guild g and g is not hidden by the host Master.
func (s *Server) linkSharesGuild(l serverlink.Link, g int64) bool {
	return l.Shares(g) && !s.isMasterOnlyGuild(g)
}

// nonMasterOnlyGuildIDs returns gs without any MasterOnly guild IDs.
func (s *Server) nonMasterOnlyGuildIDs(gs []int64) []int64 {
	if len(gs) == 0 {
		return gs
	}
	var out []int64
	for _, g := range gs {
		if !s.isMasterOnlyGuild(g) {
			out = append(out, g)
		}
	}
	return out
}

// visibleGuildIDs strips MasterOnly guild IDs unless c is the host Master.
func (s *Server) visibleGuildIDs(c caller, gs []int64) []int64 {
	if s.isMasterCaller(c) {
		return gs
	}
	return s.nonMasterOnlyGuildIDs(gs)
}

// checkVisibleGroups rejects any MasterOnly group ID when c is not the host Master.
func (s *Server) checkVisibleGroups(c caller, gs []int64) error {
	if s.isMasterCaller(c) {
		return nil
	}
	for _, g := range gs {
		if s.isMasterOnlyGuild(g) {
			return &access.Denied{What: "sharing a hidden group", Need: access.NeedRule, Rule: "only the Master can share a Master-only group"}
		}
	}
	return nil
}

// checkMachine enforces live machine authorization for caller c on machine ("" or "host" for this
// Iridium's own host, else a personal Computer's ID or name). Shared folder groups never confer
// machine or file access (#112, #121, #204, #208); Admin (merged with Bash) grants full access.
func (s *Server) checkMachine(c caller, machine string) error {
	id, valid := s.turnIdentity(c)
	l, _, linked := s.turnLink(c)
	if machine == "" || machine == store.Host {
		if linked {
			if !l.On {
				return &access.Denied{What: "using this Iridium", Rule: "the Link is off"}
			}
			if valid && s.linkGrant(l, id, !c.Limited).Bash {
				return nil
			}
			return &access.Denied{What: "using this Iridium", Need: access.NeedBash}
		}
		if valid && s.can(id, store.Host).Bash {
			return nil
		}
		return errNonGuestOnly
	}
	info, ok := s.computerInfo(machine)
	if !ok {
		return s.needNonGuest(c)
	}
	if valid && (!linked || l.On) && s.can(id, info.ID).Bash {
		return nil
	}
	if linked && !l.On {
		return &access.Denied{What: "using this computer", Rule: "the Link is off"}
	}
	if c.bare() {
		return errComputerPerson
	}
	if info.Owner == "" {
		return errNotOwner.Because(info.Name + " has no owner. Reconnect it from the intended login")
	}
	if id.Login == unknownOrigin {
		return errNotOwner.Because("this turn is no one's")
	}
	who := cmp.Or(id.Name, c.Name, id.ID())
	if o, ok := s.gate().Endpoint(info.Owner); ok && s.seesUser(c, s.personID(o.ID)) {
		return errNotOwner.Because(info.Name + " is " + o.Name + "'s, not shared with " + who)
	}
	return errNotOwner.Because(info.Name + " is not shared with " + who)
}

func (s *Server) usesWhole(c caller, machine string) bool {
	return s.checkMachine(c, machine) == nil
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

// boundLocalCaller resolves a non-limited Link/called turn caller whose unwrapped turn person is
// bound to a local login on this node, carrying c's effective hops (#257). Nested commands running
// inside a forwarded Link terminal (linkCommand) do not carry incoming hop headers and stay
// excluded.
func (s *Server) boundLocalCaller(c caller) (caller, bool) {
	if s == nil || c.Limited || c.Web() || c.Host() || c.linkCommand != nil {
		return caller{}, false
	}
	id, ok := s.turnIdentity(c)
	if !ok || !id.Node || id.App == "" || id.Login == "" || id.Limited {
		return caller{}, false
	}
	there := ident.PersonOf(id.App, id.Login)
	b, bound := s.boundOf(there)
	if !bound || b.There != there || b.Peer != id.App {
		return caller{}, false
	}
	_, here, ok := ident.Login(b.Here)
	if !ok || here == "" {
		return caller{}, false
	}
	local := caller{Identity: s.webWho(here, ""), hops: joinHops(s.effectiveHops(c))}
	if !local.Web() {
		return caller{}, false
	}
	return local, true
}

// directCalledNode reports whether c, in a turn called by another Iridium, can reach direct peer
// node (and comp on it, "" or "host" for the peer host) directly via its bound local login with
// Admin access, within the 3-node hop limit (#257). Unbound or non-Admin callers return false so
// routing stays with the calling node (#129 triangle and #257 unbound/User isolation).
func (s *Server) directCalledNode(c caller, node, comp string) bool {
	if node == "" || s.checkHop(c, node) != nil {
		return false
	}
	local, ok := s.boundLocalCaller(c)
	if !ok || s.receivedNodeAdmin(local, node) != nil {
		return false
	}
	if comp != "" && !strings.EqualFold(comp, place.Host) {
		_, ok = s.pairPlace(local, node, comp)
		return ok
	}
	return true
}

// receivedNodeAdmin reports whether c has cached Admin (full machine) access at peer node app,
// for prompt and UI display. Actual requests are always authorized live by the peer.
func (s *Server) receivedNodeAdmin(c caller, app string) error {
	if err := s.readsShared(c, app); err != nil {
		return err
	}
	if local, ok := s.boundLocalCaller(c); ok {
		c = local
	}
	v, ok := s.receivedAccess.Load(app)
	if !ok {
		if s.hasAll(c) {
			return nil
		}
		return errNonGuestOnly
	}
	a := v.(api.LinkAccess)
	if !a.On {
		return &access.Denied{What: "using " + s.nodeName(app), Rule: "the Link is off"}
	}
	grant, _ := s.receivedGrant(c, app)
	if grant.Admin || grant.Bash {
		return nil
	}
	return &access.Denied{What: "using " + s.nodeName(app), Need: access.NeedBash}
}
