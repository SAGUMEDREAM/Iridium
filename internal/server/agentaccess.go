package server

import (
	"slices"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

// An agent kind is a resource as a computer or a credential is (kumo #335, #338): its roster
// (agent:<kind>) says who of this node uses it (a row) and who may offer it to another Iridium
// over a Link (admin, "Link"). Its Master is this Iridium's; every login of this node uses each
// kind until its Master says otherwise (seedAgentAccess).

func (s *Server) seedAgentAccess() {
	if s.st == nil {
		return
	}
	var kinds []string
	for _, a := range api.Agents {
		kinds = append(kinds, string(a))
	}
	if err := s.st.SeedAgentAccess(kinds); err != nil {
		s.logf("server: agent rosters: %v", err)
	}
}

// agentRights: c may use kind here, and offer it over a Link. The host, and one not a person of
// this node (an app, another Iridium through its Link: its own Perms and Link say), use it; an
// agent in a turn as its turn's people may.
func (s *Server) agentRights(c caller, kind api.Agent) (use, link bool) {
	m := store.AgentMachine(string(kind))
	of := func(h caller) store.Access {
		if h.Host() {
			return store.Access{Admin: true, Bash: true}
		}
		if !h.Web() {
			return store.Access{Bash: true}
		}
		return s.can(h.Identity, m)
	}
	if _, err, governed, allRev := s.turnMay(c, func(h caller) error {
		if of(h).Bash {
			return nil
		}
		return errNonGuestOnly
	}); governed {
		if allRev {
			return false, false
		}
		_, lerr, _, _ := s.turnMay(c, func(h caller) error {
			if a := of(h); a.Admin && h.Web() || h.Host() {
				return nil
			}
			return errNonGuestOnly
		})
		return err == nil, lerr == nil
	}
	a := of(c)
	return a.Bash, a.Admin && (c.Web() || c.Host())
}

// mayStart is nil when c may start a session of kind here.
func (s *Server) mayStart(c caller, kind api.Agent) error {
	if kind == "" {
		return nil
	}
	if use, _ := s.agentRights(c, kind); !use {
		return &access.Denied{What: "starting " + string(kind) + " on " + s.ownName(), Need: access.NeedRule, Rule: "it needs Use of " + string(kind) + " on " + s.ownName() + " (Settings › Harness)"}
	}
	return nil
}

// mayWakeKind is nil when c may wake session t's agent, one of this node's (its kind's Use).
func (s *Server) mayWakeKind(c caller, t string) error {
	if _, _, remote := s.remoteID(t); remote {
		return nil
	}
	st, err := s.ss.State(t)
	if err != nil || st.Channel {
		return nil
	}
	return s.mayStart(c, st.Session.Agent)
}

// mayOffer is nil when c may offer each kind of offers over a Link: those offered already (was)
// stay as they are.
func (s *Server) mayOffer(c caller, offers, was []api.Agent) error {
	for _, k := range offers {
		if k == "" || slices.Contains(was, k) {
			continue
		}
		if _, link := s.agentRights(c, k); !link {
			return &access.Denied{What: "offering " + string(k) + " over a Link", Need: access.NeedRule, Rule: "it needs Link of " + string(k) + " on " + s.ownName() + ", which its Master gives (Settings › Harness)"}
		}
	}
	return nil
}
