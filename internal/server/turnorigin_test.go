package server

import (
	"fmt"

	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/session"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A turn an agent begins itself is whose input it was given last, after a restart too (kept, not
// its opener's: #1164, another Iridium's agent here became that Iridium's own).
func TestSelfBegunKept(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "first"}) // opened by one person
	l.waitReply("web", ch, "ok: first")
	id := l.agentOf(ch)
	other := l.s.webWho(l.addPanel("other"), "other")
	l.s.noteInput(id, "", other) // given input by another, last
	l.s.turns.mu.Lock()
	delete(l.s.turns.last, id) // as after a restart
	l.s.turns.mu.Unlock()
	if o, ok := l.s.selfBegun(id); !ok || o.App != other.App || o.Login != other.Login {
		t.Fatalf("its own turn after a restart: %+v, not %+v", o, other)
	}
}

// A turn it begins itself (a background task's end) goes on with the turn before it: whose that
// one was, not whose words only joined it (StarFreedomX, 2026-12-14), after a restart too; a turn
// another one began is that one's, and so is the one it begins itself after.
func TestSelfBegunGoesOnWithTheTurn(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "first"})
	l.waitReply("web", ch, "ok: first")
	id := l.agentOf(ch)
	s := l.s
	a := s.webWho(l.addPanel("alice"), "alice")
	b := s.webWho(l.addGuest("bob"), "bob")
	n := 0
	give := func(o gate.Identity) string {
		n++
		in := fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
		s.noteInput(id, in, o)
		s.originNotice(session.Notice{Session: id, Kind: session.NoticeTaken, Text: in})
		return in
	}
	begin := func(input string) {
		s.originNotice(session.Notice{Session: id, Kind: session.NoticeTurnStart, Input: input})
	}
	end := func() { s.originNotice(session.Notice{Session: id, Kind: session.NoticeTurnEnd}) }
	is := func(what string, o gate.Identity, ok bool, want gate.Identity) {
		t.Helper()
		if !ok || o.App != want.App || o.Login != want.Login {
			t.Fatalf("%s: %+v %v, want %s", what, o, ok, want.Login)
		}
	}

	begin(give(a))
	give(b)
	o, ok := s.originOf(id)
	is("a's turn, b's words joining it", o, ok, a)
	end()
	o, ok = s.selfBegun(id)
	is("the turn it begins itself after", o, ok, a)
	s.turns.mu.Lock()
	delete(s.turns.last, id) // as after a restart
	s.turns.mu.Unlock()
	o, ok = s.selfBegun(id)
	is("…after a restart", o, ok, a)

	begin(give(b))
	end()
	o, ok = s.selfBegun(id)
	is("after b's own turn", o, ok, b)

	// A privileged caller's queued or rejected input must not lend its permissions
	// to background work that continues the guest's turn.
	queued := session.NewInputID()
	s.noteInput(id, queued, a)
	begin("")
	o, ok = s.actsAs(id)
	is("background turn while another input is queued", o, ok, b)
	// A credential every login with host bash uses: alice's, not bob's.
	l.want(200, "socket", "PUT", "/v1/internal/secrets/LENT", api.SetSecret{Value: "lent-fixture-value"}, nil)
	l.want(200, "socket", "PUT", grantPath("secret:LENT", s.self+"/*"), api.MachineGrant{}, nil)
	var listed api.Secrets
	l.want(200, "agent-in:"+id, "GET", "/v1/internal/secrets", nil, &listed)
	if len(listed.Secrets) != 0 {
		t.Fatalf("a guest's turn lent another's credentials: %+v", listed.Secrets)
	}
	s.unnoteInput(queued)
	end()
	o, ok = s.selfBegun(id)
	is("after the new input is rejected", o, ok, b)
}
