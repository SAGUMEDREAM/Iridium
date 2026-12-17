package server

import (
	"cmp"
	"net/http"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/term"
)

// linkCommandOf snapshots a Link agent's authenticated opener. Keep this
// separately from Info.Session, which names sessions managed by this node.
func (s *Server) linkCommandOf(c caller) *term.LinkCommand {
	if c.linkCommand != nil {
		return c.linkCommand
	}
	id, agent := strings.CutPrefix(c.Login, ident.AgentPrefix)
	if !agent || id == "" || !s.isLinkCaller(c) {
		return nil
	}
	return &term.LinkCommand{App: c.App, Agent: c.Login, For: c.linkFor, Session: id}
}

func (s *Server) linkedCommandCaller(c *caller, t *term.Terminal, turn string) bool {
	b := t.LinkCommand
	if t.Computer != "" || turn == "" || turn != t.Turn || c.session != b.Session {
		return false
	}
	if ended, _, _ := t.Ended(); ended {
		return false
	}
	login, ok, err := s.st.Login(b.App, b.Agent)
	if err != nil || !ok || login.ApprovedAt.IsZero() {
		return false
	}
	peer := caller{Identity: s.identity(b.App, b.Agent, login.Name), linkFor: b.For}
	peer.Limited = t.Limited
	if !s.linkRights(peer).Bash {
		return false
	}

	// A Link authenticates its own people. A third node's identity requires
	// the existing session route or account binding that vouches for it.
	node, who, named := ident.Login(b.For)
	switch {
	case b.For == gate.HostID && !t.Limited:
		who = gate.HostID
	case !named || node != b.App || !ident.IsPerson(ident.PersonOf(node, who)):
		return false
	}
	o := s.identity(b.App, who, cmp.Or(s.peerLoginName(b.App, who, peer), who))
	o.Session, o.Limited = b.Session, t.Limited
	*c = caller{Identity: o, agent: true, session: b.Session, via: b.App,
		linkFor: b.For, ownTerm: true, commandSocket: true, commandTerm: t.ID, linkCommand: b}
	return true
}

// A retained terminal can finish its credential operation after the agent
// yields. The terminal still acts for the source of the retained call.
func (s *Server) continuedCredentialCaller(r *http.Request, c *caller, t *term.Terminal, turn string) bool {
	if t == nil || t.Computer != "" || t.Session != c.session || t.Turn != turn || s.relay == nil {
		return false
	}
	if ended, _, _ := t.Ended(); ended {
		return false
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/internal/secrets/use":
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/internal/needs/"):
		n, ok := s.asks.lookup(strings.TrimPrefix(r.URL.Path, "/v1/internal/needs/"), false)
		if !ok || n.Kind != api.NeedSecretUse || n.CommandTerm != t.ID {
			return false
		}
	default:
		return false
	}
	b, ok := s.relay.WaitingTerminal(c.session, t.ID, turn)
	if !ok || b.Ir == "" && !s.canContinue(c.session, b) {
		return false
	}
	o, ok := (relayHost{s}).OriginOfInput(c.session, b.Input, turn)
	if !ok || !s.isRealInitiator(o) {
		return false
	}
	o.Session, o.Limited = c.session, o.Limited || t.Limited
	k := caller{Identity: o, agent: true, session: c.session, via: t.Via,
		ownTerm: true, commandSocket: true, commandTerm: t.ID}
	if s.opener(k) != t.Opener || s.termsAt(k, "") != nil {
		return false
	}
	*c = k
	return true
}

func (s *Server) waitForCredentialInCommand(c caller, n api.Need) api.Need {
	n.CommandTerm = c.commandTerm
	t := s.terms.Get(n.CommandTerm)
	if t == nil || t.LinkCommand != nil {
		return n
	}
	if call, ok := s.route.Of(n.Session, t.Turn); ok && call.Turn == t.Turn {
		n = s.bindApprovalTo(n, call)
		n.ResumeID = "" // ir run will consume the approval and finish the tracked terminal.
	}
	return n
}
