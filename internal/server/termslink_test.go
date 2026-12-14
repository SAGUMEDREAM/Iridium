package server

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/access"
)

// An agent of a turn of another Iridium's (its person's, or its own) uses this host's terminals as
// that Iridium's people do (#1164: told host@<this> among its computers, refused it); one of a
// guest's turn does not.
func TestTermsLinkTurn(t *testing.T) {
	t.Parallel()
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	info, ok := b.s.gate().Endpoint(a.s.self)
	if !ok {
		t.Fatal("A no app at B")
	}
	theirs := b.s.gate().IdentityOf(info)
	if err := b.s.termsAt(caller{Identity: theirs, agent: true, session: "s1"}, ""); err != nil {
		t.Fatalf("an agent of A's turn: %v", err)
	}
	guest := b.s.webWho(b.addGuest("visitor"), "visitor")
	if err := b.s.termsAt(caller{Identity: guest, agent: true, session: "s1"}, ""); !access.IsDenied(err) {
		t.Fatalf("an agent of a guest's turn: %v", err)
	}
}
