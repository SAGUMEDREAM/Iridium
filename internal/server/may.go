package server

import (
	"cmp"
	"strings"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/store"
)

// holders returns the active callers whose permissions c carries right now
// (never a stale request-start snapshot), and whether all permissions on the
// turn were revoked (docs/may.md).
func (s *Server) holders(c caller) (hs []caller, revoked bool) {
	if s == nil {
		return []caller{c}, false
	}
	// Link nested command or Link agent with an explicit Holders header.
	if c.linkCommand != nil || (s.isLinkCaller(c) && strings.HasPrefix(c.Login, ident.AgentPrefix)) {
		if c.linkHoldersSet {
			if strings.TrimSpace(c.linkHolders) == "" {
				return nil, true
			}
			out := make([]caller, 0, 2)
			for who := range strings.FieldsSeq(c.linkHolders) {
				node, login, ok := ident.Login(who)
				if !ok || node == s.self || !ident.ValidNode(node) || !validLogin(login) {
					continue
				}
				h := c
				h.linkFor = who
				h.linkHolders = ""
				h.linkHoldersSet = false
				out = append(out, h)
			}
			return out, false
		}
		// Nested command without Holders stays with its opener; older Link peers
		// without Holders fall back to [For] (resolved by turnIdentity).
		return []caller{c}, false
	}
	// Local agent turn.
	if c.byAgent() && c.session != "" {
		live, allRev := s.liveTurnHolders(c.session)
		if allRev {
			return nil, true
		}
		if len(live) > 0 {
			out := make([]caller, 0, len(live))
			for _, h := range live {
				alt := c
				if !(h.App == c.App && h.Login == c.Login && h.Limited == c.Limited) {
					alt.Identity = h
					alt.Identity.Session = c.session
					alt.linkFor = ""
				}
				out = append(out, alt)
			}
			return out, false
		}
	}
	// Everything else: person, Bot, script, computer TOKEN, host entry, or ungoverned session.
	return []caller{c}, false
}

// rights returns what a single holder h holds on machine at (""/"host" or a
// personal computer ID/name) and the denial to surface if it does not satisfy
// the requested need. It is the single machine authorization entry that calls
// can and linkGrant (docs/may.md).
func (s *Server) rights(h caller, at string) (store.Access, *access.Denied) {
	id, valid := s.turnIdentity(h)
	l, _, linked := s.turnLink(h)
	own := s.ownName()
	if at == "" || at == store.Host {
		if linked {
			peer := cmp.Or(s.nodeName(l.App), l.Name, l.App)
			if !l.On {
				return store.Access{}, &access.Denied{What: "using " + own, Rule: own + "'s Link to " + peer + " is off"}
			}
			if valid {
				return s.linkGrant(l, id, !h.Limited), &access.Denied{What: "using " + own, Need: access.NeedBash}
			}
			return store.Access{}, &access.Denied{What: "using " + own, Need: access.NeedBash}
		}
		if valid {
			return s.can(id, store.Host), errNonGuestOnly.Doing("using " + own)
		}
		return store.Access{}, errNonGuestOnly.Doing("using " + own)
	}
	info, ok := s.computerInfo(at)
	if !ok {
		err := s.needNonGuest(h)
		if d, is := err.(*access.Denied); is {
			return store.Access{}, d.Doing("using " + at + " on " + own)
		}
		return store.Access{}, &access.Denied{What: "using " + at + " on " + own, Rule: err.Error()}
	}
	comp := cmp.Or(info.Name, info.ID) + " on " + own
	if linked && !l.On {
		peer := cmp.Or(s.nodeName(l.App), l.Name, l.App)
		return store.Access{}, &access.Denied{What: "using " + comp, Rule: own + "'s Link to " + peer + " is off"}
	}
	var got store.Access
	if valid {
		got = s.can(id, info.ID)
	}
	if h.bare() {
		return got, errComputerPerson.Doing("using " + comp)
	}
	if info.Owner == "" {
		return got, errNotOwner.Doing("using " + comp).Because(comp + " has no owner. Reconnect it from the intended login")
	}
	if id.Login == unknownOrigin {
		return got, errNotOwner.Doing("using " + comp).Because("this turn is no one's")
	}
	who := cmp.Or(id.Name, h.Name, id.ID())
	if linked {
		// The transport's name is the Link's alias, not a person's.
		who = cmp.Or(s.peerLoginName(id.App, id.Login, caller{}), id.ID())
	}
	if o, ok := s.gate().Endpoint(info.Owner); ok && s.seesUser(h, s.personID(o.ID)) {
		return got, errNotOwner.Doing("using " + comp).Because(comp + " is " + o.Name + "'s, not shared with " + who)
	}
	return got, errNotOwner.Doing("using " + comp).Because(comp + " is not shared with " + who)
}

func satisfiesNeed(a store.Access, need access.Need) bool {
	switch need {
	case access.NeedBash:
		return a.Bash
	case access.NeedAdmin:
		return a.Admin
	case access.NeedUser:
		return a.All
	default:
		return false
	}
}

// may authorizes c for need on at (""/"host" or a personal computer ID/name).
// It passes when any active holder satisfies need; otherwise it returns the
// first holder's denial (docs/may.md).
func (s *Server) may(c caller, at string, need access.Need) error {
	hs, revoked := s.holders(c)
	if revoked {
		return errNonGuestOnly.Doing("using " + s.machineLabel(at)).Because("all permissions on this turn were revoked")
	}
	if len(hs) == 0 {
		return errNonGuestOnly.Doing("using " + s.machineLabel(at))
	}
	var first error
	for _, h := range hs {
		a, denied := s.rights(h, at)
		if satisfiesNeed(a, need) {
			return nil
		}
		if first == nil {
			first = denied
		}
	}
	return first
}

// checkMachine enforces live machine authorization for c on machine
// (""/"host" or a personal computer ID/name).
func (s *Server) checkMachine(c caller, machine string) error {
	return s.may(c, machine, access.NeedBash)
}

func (s *Server) usesWhole(c caller, machine string) bool {
	return s.may(c, machine, access.NeedBash) == nil
}
