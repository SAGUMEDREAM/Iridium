package server

import (
	"net/http/httptest"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/term"
)

// A command belongs to the member that opened it. A later contributor may
// continue the task without inheriting the earlier member's terminal.
func TestTurnCommandOwnership(t *testing.T) {
	t.Parallel()
	l := start(t)
	s := l.s
	alice, bob := l.addPanel("alice"), l.addPanel("bob")
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)})
	id := l.agentOf(ch)
	states := l.watchTurn(id)
	l.speakTo(alice, ch, id, "review BUSY")
	wantRunningHolders(t, states, s.personID(alice))
	turn := s.route.Now(id)
	if turn == "" {
		t.Fatal("no turn")
	}
	original := term.Info{Session: id, Turn: turn, ID: s.terms.NewID(), Opener: s.personID(alice), Agent: true}
	cmd := s.terms.Add(original, term.AgentCols, term.AgentRows)
	defer s.terms.Drop(original.ID)
	check := func(want bool) {
		t.Helper()
		c := caller{socket: true, agent: true, session: id}
		got := s.localCommandCaller(httptest.NewRequest("GET", "/", nil), &c, cmd, turn)
		if got != want || got && c.ID() != original.Opener {
			t.Errorf("original command: %v, opener %q, want %v for %q", got, c.ID(), want, original.Opener)
		}
	}
	check(true)
	l.speakTo(bob, ch, id, "additional work")
	wantRunningHolders(t, states, s.personID(alice), s.personID(bob))
	check(true)
	l.withdraw(alice, id, true, false)
	wantRunningHolders(t, states, s.personID(bob))
	check(false)
}
