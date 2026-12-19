//go:build linux || darwin

package server

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/place"
)

func TestAuditNestedAndRevoke(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	alice, bob := b.addPanel("alice"), b.addPanel("bob")
	who := b.s.personID(bob)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, who), api.MachineGrant{Admin: true}, nil)
	waitLinkGrant(t, b, bob, c.s.self)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work)})
	sid := b.agentOf(ch)
	states := b.watchTurn(sid)
	b.speakTo(alice, ch, sid, "alice BUSY")
	wantRunningHolders(t, states, b.s.personID(alice))
	b.speakTo(bob, ch, sid, "join")
	wantRunningHolders(t, states, b.s.personID(alice), who)
	target := place.At("host", b.s.nodeName(c.s.self))
	run := func(line string, wait int) api.TermScreen {
		var sc api.TermScreen
		b.want(200, "agent-in:"+sid, "POST", "/v1/internal/terms/run", api.TermRun{Computer: target, Line: line, Wait: wait}, &sc)
		return sc
	}
	// Ask only for the local identity on the isolated test server, without printing it.
	line := fmt.Sprintf("unset IRIDIUM_URL DSH_IRIDIUM_URL IRIDIUM_TOKEN; HOME=%q %q -test.run='^TestNestedTurnCommand$' -- nested-ir api GET internal/me --json >/dev/null && echo nested-ok", c.work, os.Args[0])
	nested := run(line, 5)
	if nested.Exit == nil || *nested.Exit != 0 || !strings.Contains(nested.Text, "nested-ok") {
		t.Errorf("authorized host operation accepted but its nested ir failed: %.180s", nested.Text)
	}
	held := run("read answer", 1)
	_, tid, ok := strings.Cut(held.Term, "/")
	if !ok || !held.Running {
		t.Fatal("test requires a running terminal")
	}
	x := c.s.terms.Get(tid)
	if x == nil || x.LinkCommand == nil {
		t.Fatal("terminal was not registered")
	}
	defer x.Stop()
	t.Logf("terminal recorded Alice as opener = %v, Bob as opener = %v", x.LinkCommand.For == b.s.personID(alice), x.LinkCommand.For == who)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, who), api.MachineGrant{All: true}, nil)
	b.want(403, "agent-in:"+sid, "POST", "/v1/internal/terms/run", api.TermRun{Computer: target, Line: "echo denied"}, nil)
	if c.s.terms.Get(tid) != nil {
		t.Errorf("new operations denied but terminal retained after sole host grant removed")
	}
}

func TestAuditUnboundSocket(t *testing.T) {
	t.Parallel()
	b := start(t)
	pc := startBoxNamed(t, "desk")
	pc.computer()
	c := pc.l
	pairNamed(t, c, b, "caller", "target")
	user := b.addPanel("viewer")
	who := b.s.personID(user)
	c.want(200, "socket", "PUT", grantPath(pc.id, who), api.MachineGrant{Bash: true}, nil)
	viewer := caller{Identity: c.s.identity(b.s.self, user, "viewer")}
	if !c.s.usesWhole(viewer, pc.id) {
		t.Fatal("fixture grant missing")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release, err := c.s.admit(viewer, pc.id, access.NeedBash, cancel)
	if err != nil {
		t.Fatalf("admit failed: %v", err)
	}
	defer release()
	c.want(200, "socket", "DELETE", grantPath(pc.id, who), nil, nil)
	if c.s.usesWhole(viewer, pc.id) {
		t.Fatal("device grant was not removed")
	}
	if ctx.Err() == nil {
		t.Errorf("device ACL withdrawn, admitted terminal socket context not cancelled")
	}
}

// Genta #1199: open a remote terminal on C, self-revoke the sole initiator on
// B, and verify C drops the terminal and refuses nested ir immediately.
func TestAuditSelfRevokeStopsRemoteTerminal(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	alice := b.addPanel("alice")
	who := b.s.personID(alice)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, who), api.MachineGrant{Admin: true}, nil)
	waitLinkGrant(t, b, alice, c.s.self)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work)})
	sid := b.agentOf(ch)
	states := b.watchTurn(sid)
	b.speakTo(alice, ch, sid, "alice BUSY")
	wantRunningHolders(t, states, who)
	target := place.At("host", b.s.nodeName(c.s.self))
	var held api.TermScreen
	b.want(200, "agent-in:"+sid, "POST", "/v1/internal/terms/run", api.TermRun{Computer: target, Line: "read answer", Wait: 1}, &held)
	_, tid, ok := strings.Cut(held.Term, "/")
	if !ok || !held.Running {
		t.Fatal("test requires a running remote terminal")
	}
	x := c.s.terms.Get(tid)
	if x == nil || x.LinkCommand == nil {
		t.Fatal("remote terminal was not registered")
	}
	defer x.Stop()
	// Initiator self-revokes on B; B pushes empty holders to C and C stops the terminal.
	b.withdraw(alice, sid, true, true)
	if c.s.terms.Get(tid) != nil {
		t.Fatalf("remote terminal %s still running after initiator self-revoked", tid)
	}
	nested := caller{Identity: c.s.identity(b.s.self, alice, "alice"), agent: true, session: sid, via: b.s.self, linkFor: who, linkCommand: x.LinkCommand}
	if err := c.s.checkMachine(nested, ""); err == nil {
		t.Fatalf("nested ir checkMachine still passed after initiator self-revoked")
	}
}

func TestAuditForAttribution(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	alice, bob := b.addPanel("alice"), b.addPanel("bob")
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work)})
	sid := b.agentOf(ch)
	states := b.watchTurn(sid)
	b.speakTo(alice, ch, sid, "alice BUSY")
	wantRunningHolders(t, states, b.s.personID(alice))
	b.speakTo(bob, ch, sid, "join")
	wantRunningHolders(t, states, b.s.personID(alice), b.s.personID(bob))
	b.withdraw(alice, sid, true, false)
	wantRunningHolders(t, states, b.s.personID(bob))
	o, ok := b.s.originOf(sid)
	if !ok || o.ID() != b.s.personID(alice) {
		t.Fatal("turn attribution lost locally")
	}
	next := b.s.linkLogin(caller{Identity: o, agent: true, session: sid}, c.s.self)
	if len(next.Holders) != 1 || next.Holders[0] != b.s.personID(bob) {
		t.Fatal("holder set should contain Bob only")
	}
	if next.For != o.ID() {
		t.Errorf("turn belongs to Alice but For moved to Bob = %t", next.For == b.s.personID(bob))
	}
}
