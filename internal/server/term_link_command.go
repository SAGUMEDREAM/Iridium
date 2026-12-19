package server

import (
	"cmp"
	"net/http"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/term"
)

type linkCallback struct {
	peerApp string
	session string
	origin  gate.Identity
	termID  string
	created time.Time
	release func()
}

func (s *Server) registerLinkCallback(peerApp, session string, origin gate.Identity) string {
	tok := randHex(16)
	now := time.Now()
	release, err := s.admit(caller{Identity: origin}, store.Host, access.NeedBash, func() {
		s.linkCbMu.Lock()
		delete(s.linkCallbacks, tok)
		s.linkCbMu.Unlock()
	})
	if err != nil {
		return ""
	}
	s.linkCbMu.Lock()
	if s.linkCallbacks == nil {
		s.linkCallbacks = map[string]linkCallback{}
	}
	var expired []func()
	for k, v := range s.linkCallbacks {
		limit := 24 * time.Hour
		if v.termID == "" {
			limit = 2 * time.Minute
		}
		if now.Sub(v.created) > limit {
			if v.release != nil {
				expired = append(expired, v.release)
			}
			delete(s.linkCallbacks, k)
		}
	}
	s.linkCallbacks[tok] = linkCallback{peerApp: peerApp, session: session, origin: origin, created: now, release: release}
	s.linkCbMu.Unlock()
	for _, rel := range expired {
		rel()
	}
	return tok
}

func (s *Server) finishLinkRunCallback(tok, termID string, keep bool) {
	if tok == "" {
		return
	}
	var rel func()
	s.linkCbMu.Lock()
	cb, ok := s.linkCallbacks[tok]
	if ok {
		if !keep || termID == "" {
			rel = cb.release
			delete(s.linkCallbacks, tok)
		} else {
			cb.termID = termID
			s.linkCallbacks[tok] = cb
		}
	}
	s.linkCbMu.Unlock()
	if rel != nil {
		rel()
	}
}

func (s *Server) dropLinkTermCallback(termID string) {
	if termID == "" {
		return
	}
	var rels []func()
	s.linkCbMu.Lock()
	for k, v := range s.linkCallbacks {
		if v.termID == termID {
			if v.release != nil {
				rels = append(rels, v.release)
			}
			delete(s.linkCallbacks, k)
		}
	}
	s.linkCbMu.Unlock()
	for _, rel := range rels {
		rel()
	}
}

func (s *Server) lookupLinkCallback(peerApp, session, tok string) (gate.Identity, bool) {
	if peerApp == "" || session == "" || tok == "" {
		return gate.Identity{}, false
	}
	var rel func()
	s.linkCbMu.Lock()
	cb, ok := s.linkCallbacks[tok]
	if ok {
		limit := 24 * time.Hour
		if cb.termID == "" {
			limit = 2 * time.Minute
		}
		if time.Since(cb.created) > limit {
			rel = cb.release
			delete(s.linkCallbacks, tok)
			ok = false
		}
	}
	s.linkCbMu.Unlock()
	if rel != nil {
		rel()
	}
	if !ok || cb.peerApp != peerApp || cb.session != session || !s.isRealInitiator(cb.origin) {
		return gate.Identity{}, false
	}
	return cb.origin, true
}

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
	return &term.LinkCommand{App: c.App, Agent: c.Login, For: c.linkFor, Holders: c.linkHolders, HoldersSet: c.linkHoldersSet, Session: id, Callback: c.linkCallback}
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
	peer := caller{Identity: s.identity(b.App, b.Agent, login.Name), linkFor: b.For, linkHolders: b.Holders, linkHoldersSet: b.HoldersSet}
	peer.Limited = t.Limited
	if s.checkMachine(peer, store.Host) != nil {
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
		linkFor: b.For, linkHolders: b.Holders, linkHoldersSet: b.HoldersSet, ownTerm: true, commandSocket: true, commandTerm: t.ID, linkCommand: b}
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
