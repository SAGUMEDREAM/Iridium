package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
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
	// A credential alice uses, bob does not.
	l.want(200, "socket", "PUT", "/v1/internal/secrets/LENT", api.SetSecret{Value: "lent-fixture-value"}, nil)
	l.want(200, "socket", "PUT", grantPath("secret:LENT", a.ID()), api.MachineGrant{}, nil)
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

// Verifies Step 3b (#253, #277, #320): interjecting Members add permissions as a union, Restricted
// interjections add no permission and produce a soft-constraint line, self-revoke removes only the
// caller's own permission (others cannot revoke someone else), agents cannot call revoke, and
// revoking the last holder blocks machine access with 403 without stopping the turn.
func TestTurnPermissionUnionAndSelfRevoke(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "hello"})
	l.waitReply("web", ch, "ok: hello")
	sid := l.agentOf(ch)
	s := l.s

	aliceLogin := l.addPanel("alice")
	bobLogin := l.addPanel("bob")
	carolLogin := l.addPanel("carol")
	guestLogin := l.addGuest("guest")
	if err := s.setHostAccess(guestLogin, store.Access{All: true}); err != nil {
		t.Fatal(err)
	}
	alice := s.webWho(aliceLogin, "alice")
	bob := s.webWho(bobLogin, "bob")
	guest := s.webWho(guestLogin, "guest")

	take := func(o gate.Identity) string {
		in := session.NewInputID()
		s.noteInput(sid, in, o)
		s.originNotice(session.Notice{Session: sid, Kind: session.NoticeTaken, Turn: "t1", Text: in})
		return in
	}

	// 1. Guest starts a turn -> cannot touch host; alice (Member) interjects -> union grants host access.
	inG := take(guest)
	s.originNotice(session.Notice{Session: sid, Kind: session.NoticeTurnStart, Turn: "t1", Input: inG})
	agentCaller := caller{Identity: guest, agent: true, session: sid}
	if err := s.checkMachine(agentCaller, store.Host); err == nil {
		t.Fatal("guest-only turn unexpectedly allowed host access")
	}
	if line := s.turnPermLine(sid, guest); line != "" {
		t.Fatalf("expected no perm line on guest-only turn, got %q", line)
	}
	take(alice)
	holders, rev := s.turnHolderInfos(sid)
	if rev || len(holders) != 2 || holders[0].Who != guest.ID() || !holders[0].Initiator || holders[1].Who != alice.ID() {
		t.Fatalf("holders after alice interject = %+v rev=%v", holders, rev)
	}
	if err := s.checkMachine(agentCaller, store.Host); err != nil {
		t.Fatalf("turn with interjecting Member denied host access: %v", err)
	}
	// Restricted interjection line names active holders when a Member is present.
	if line := s.turnPermLine(sid, guest); !strings.Contains(line, "alice") || !strings.Contains(line, "restricted") {
		t.Fatalf("unexpected turnPermLine: %q", line)
	}
	// Bob also joins; carol (not a holder) cannot revoke anyone; agent itself gets 403.
	take(bob)
	l.want(403, "agent-in:"+sid, "DELETE", "/v1/internal/sessions/"+sid+"/turn/permission", nil, nil)
	var resp struct {
		OK          bool             `json:"ok"`
		Changed     bool             `json:"changed"`
		TurnHolders []api.TurnHolder `json:"turnHolders"`
		TurnRevoked bool             `json:"turnRevoked"`
	}
	if code := l.asLogin(s.webToken, carolLogin, "DELETE", "/v1/internal/sessions/"+sid+"/turn/permission", nil, &resp); code != 200 || resp.Changed || len(resp.TurnHolders) != 3 {
		t.Fatalf("non-holder revoke = %d %+v", code, resp)
	}
	// Alice revokes -> bob remains; bob revokes -> only guest (restricted) remains -> host denied.
	if code := l.asLogin(s.webToken, aliceLogin, "DELETE", "/v1/internal/sessions/"+sid+"/turn/permission", nil, &resp); code != 200 || !resp.Changed || len(resp.TurnHolders) != 2 || resp.TurnRevoked {
		t.Fatalf("alice revoke = %d %+v", code, resp)
	}
	if err := s.checkMachine(agentCaller, store.Host); err != nil {
		t.Fatalf("turn with bob remaining denied host access: %v", err)
	}
	if code := l.asLogin(s.webToken, bobLogin, "DELETE", "/v1/internal/sessions/"+sid+"/turn/permission", nil, &resp); code != 200 || !resp.Changed || len(resp.TurnHolders) != 1 || resp.TurnRevoked {
		t.Fatalf("bob revoke = %d %+v", code, resp)
	}
	if err := s.checkMachine(agentCaller, store.Host); err == nil {
		t.Fatal("host access remained after both Members revoked")
	}
	// Guest revokes last holder -> TurnRevoked=true, turn stays alive (not deleted), machine denied with revocation reason.
	if code := l.asLogin(s.webToken, guestLogin, "DELETE", "/v1/internal/sessions/"+sid+"/turn/permission", nil, &resp); code != 200 || !resp.Changed || len(resp.TurnHolders) != 0 || !resp.TurnRevoked {
		t.Fatalf("guest revoke = %d %+v", code, resp)
	}
	if err := s.checkMachine(agentCaller, store.Host); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("expected revoked error, got %v", err)
	}
	s.turns.mu.Lock()
	_, stillLive := s.turns.turn[sid]
	s.turns.mu.Unlock()
	if !stillLive {
		t.Fatal("turn was dropped instead of continuing with no permission")
	}
	s.originNotice(session.Notice{Session: sid, Kind: session.NoticeTurnEnd, Turn: "t1"})

	// 2. Member starts a turn; Restricted interjection is NOT added to holders.
	inA := session.NewInputID()
	s.noteInput(sid, inA, alice)
	s.originNotice(session.Notice{Session: sid, Kind: session.NoticeTurnStart, Turn: "t2", Input: inA})
	inG2 := session.NewInputID()
	s.noteInput(sid, inG2, guest)
	s.originNotice(session.Notice{Session: sid, Kind: session.NoticeTaken, Turn: "t2", Text: inG2})
	holders, rev = s.turnHolderInfos(sid)
	if rev || len(holders) != 1 || holders[0].Who != alice.ID() {
		t.Fatalf("restricted interjection leaked into holders: %+v rev=%v", holders, rev)
	}
	// Once alice revokes, turnRevoked=true (guest was not a holder) and actsAs returns unknownOrigin.
	if code := l.asLogin(s.webToken, aliceLogin, "DELETE", "/v1/internal/sessions/"+sid+"/turn/permission", nil, &resp); code != 200 || !resp.TurnRevoked || len(resp.TurnHolders) != 0 {
		t.Fatalf("alice-only revoke = %d %+v", code, resp)
	}
	if o, ok := s.actsAs(sid); !ok || o.Login != unknownOrigin {
		t.Fatalf("actsAs after full revoke = %+v %v, want unknownOrigin", o, ok)
	}
	s.originNotice(session.Notice{Session: sid, Kind: session.NoticeTurnEnd, Turn: "t2"})
}
