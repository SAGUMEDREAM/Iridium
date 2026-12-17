package relay

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/ctx/ledger"
	"github.com/kumoSleeping/iridium/internal/route"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

func TestQuotaRetry(t *testing.T) {
	for _, mode := range []string{"asking", "send-error", "offline"} {
		t.Run(mode, func(t *testing.T) {
			g := newRig(t)
			g.channel("c1", 1, "a")
			g.withFacts("a")
			g.r.putLedger("a", ledger.Session{Back: &ledger.Back{Channel: "c1", Seq: 1, Input: "orig", At: 1}})
			if l, _ := g.r.ledger.SessionLedger("a"); l.Back == nil {
				t.Fatal("missing fixture")
			}
			g.ss.mu.Lock()
			g.ss.states["a"].Status = api.StatusIdle
			g.ss.states["a"].Offline = mode == "offline"
			if mode == "asking" {
				g.ss.states["a"].Status = api.StatusWaiting
				g.ss.states["a"].Asks = []api.Ask{{RequestID: "q"}}
			}
			if mode == "send-error" {
				g.ss.fail["a"] = context.DeadlineExceeded
			}
			g.ss.mu.Unlock()
			g.r.quotaBack("a")
			l, _ := g.r.ledger.SessionLedger("a")
			if l.Back == nil || l.Back.ResumeInput == "" || len(g.ss.given("a")) != 0 || len(g.rt.Open("a")) != 0 {
				t.Fatal("continuation lost or delivered too soon")
			}
			g.ss.mu.Lock()
			g.ss.states["a"].Offline = false
			g.ss.states["a"].Status = api.StatusIdle
			g.ss.states["a"].Asks = nil
			delete(g.ss.fail, "a")
			g.ss.mu.Unlock()
			g.r.quotaBack("a")
			g.r.quotaBack("a")
			if got := g.ss.given("a"); len(got) != 1 || got[0].input != l.Back.ResumeInput {
				t.Fatal("retry not delivered exactly once with the saved ID")
			}
			if cur, _ := g.r.ledger.SessionLedger("a"); cur.Back != nil {
				t.Error("acknowledged input still pending")
			}
		})
	}
}

func TestOfflineSweep(t *testing.T) {
	for _, offline := range []bool{true, false} {
		g := newRig(t)
		g.channel("c1", 1, "a")
		if _, err := g.rt.Add(route.Call{Session: "a", Input: "orig", Channel: "c1", Turn: "t1", Seq: 1, Held: true, Tasks: []string{"job"}}); err != nil {
			t.Fatal(err)
		}
		if !g.rt.Lapsed("a", nil) {
			t.Fatal("no pending sweep")
		}
		g.ss.mu.Lock()
		g.ss.states["a"].Offline = offline
		g.ss.states["a"].Status = api.StatusIdle
		g.ss.mu.Unlock()
		g.r.sweepHeld("a")
		t.Logf("offline=%v open=%d", offline, len(g.rt.Open("a")))
		if offline != g.rt.Holds("a") {
			t.Error("lost pending report while offline")
		}
	}
}

// A second interrupted task must survive both an interjection and delivery
// of the first. Use the database ledger as on restart; drive retries by hand.
func TestContinuationReceipts(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 2, "a")
	g.withFacts("a")
	g.r.backs.close()
	g.r.ledger = g.st
	for _, c := range []route.Call{
		{Session: "a", Input: "first", Turn: "t1", Channel: "c1", Seq: 1},
		{Session: "a", Input: "aside", Turn: "t1", Channel: "c1", Seq: 2},
		{Session: "a", Input: "next", Turn: "t2", Channel: "c1", Seq: 3},
	} {
		if _, err := g.rt.Add(c); err != nil {
			t.Fatal(err)
		}
	}
	for _, turn := range []string{"t1", "t1", "t2"} {
		g.r.quotaNotice(session.Notice{Session: "a", Turn: turn, Resets: time.Now().Add(-time.Hour).UnixMilli()})
	}
	l, _ := g.st.SessionLedger("a")
	if b := l.Back; b == nil || b.Input != "first" || b.Seq != 2 || b.Next == nil || b.Next.Input != "next" || b.Next.Next != nil {
		t.Fatalf("lost or duplicate task: %+v", b)
	}
	if err := g.st.AddInput(store.Input{Session: "a", ID: l.Back.ResumeInput, State: "sent", Terminal: api.SystemID}); err != nil {
		t.Fatal(err)
	}
	g.r.quotaBack("a")
	if len(g.ss.given("a")) != 0 {
		t.Fatal("already accepted input replayed")
	}
	g.r.quotaBack("a")
	if got := g.ss.given("a"); len(got) != 1 || got[0].input != l.Back.Next.ResumeInput {
		t.Fatal("wrong successor")
	}
	if len(g.st.Backs()) != 0 {
		t.Fatal("pending after receipt")
	}
}

func TestUnmarkedBackgroundWork(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 0, "a")
	g.r.RequireTurnMark = true
	g.call("c1", "a", "build")
	g.notice("a", "t1", session.Notice{Kind: session.NoticeTurnStart})
	g.notice("a", "t1", session.Notice{Kind: session.NoticeTaken, Text: g.ss.given("a")[0].input})
	g.notice("a", "t1", session.Notice{Kind: session.NoticeTool, Tool: "Agent"})
	g.notice("a", "t1", session.Notice{Kind: session.NoticeMessage, Text: "Running tests."})
	g.ss.mu.Lock()
	g.ss.states["a"].Tasks = []api.Task{{ID: "job"}}
	g.ss.states["a"].Status = api.StatusIdle
	g.ss.mu.Unlock()
	g.notice("a", "t1", session.Notice{Kind: session.NoticeTurnEnd})
	g.r.Settled(2 * time.Second)
	if g.h.goingOn("a") != "c1" || len(g.ss.given("a")) != 1 {
		t.Fatal("unmarked task lost its work channel or got a second input")
	}
	g.h.GoesOn("a", "")
	g.r.startup.Store("a", true)
	st, _ := g.ss.State("a")
	g.r.ObserveState(*st)
	if g.h.goingOn("a") != "c1" {
		t.Fatal("lost task after restart")
	}
	g.ss.mu.Lock()
	g.ss.states["a"].Tasks = nil
	g.ss.mu.Unlock()
	g.rt.Lapsed("a", nil)
	g.r.sweepHeld("a")
	if g.h.goingOn("a") != "" || g.rt.Holds("a") {
		t.Fatal("completed task still shown as running")
	}
}

func TestApprovalAndTerminalContinuations(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 2, "a")
	g.withFacts("a")
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.GrantEvent = func(string, string, string) string { return "granted" }
	g.r.TermEvent = func(string, string) string { return "ended" }
	g.r.EndGrants = func(string, string, string, int64) {}
	g.r.GrantCanResume = func(id, turn, grant, outcome string) bool {
		return id == "a" && turn == "t1" && grant == "allowed"
	}
	mayResume := true
	g.r.MayResumeGrant = func(id string, b ledger.Back) (bool, bool) {
		if id != "a" || b.Input != "first" || b.Turn != "t1" || b.Computer != "box" || !b.GrantShell {
			t.Fatal("approval changed its task or executor")
		}
		return mayResume, false
	}
	done := false
	g.r.CheckTerminal = func(id string, b ledger.Back) TerminalState {
		if id != "a" || b.Input != "first" || b.Terminal != "t-1234" || b.TermStarted != 123 {
			t.Fatal("terminal changed its source input")
		}
		if done {
			return TerminalExited
		}
		return TerminalRunning
	}
	c := route.Call{Session: "a", Turn: "t1", Input: "first", Channel: "c1", Seq: 1}
	g.rt.Watch(session.Notice{Session: "a", Turn: "t1", Kind: session.NoticeTurnStart})
	if _, err := g.rt.Add(c); err != nil {
		t.Fatal(err)
	}
	g.r.enqueueBack("a", g.r.continuationLedger("a"), c, time.Now().Add(2*time.Hour).UnixMilli(), false)
	g.r.WaitTerminal(c, "t-1234", 123)
	grant := api.Need{ID: "canceled", Session: "a", Computer: "box", Shell: true, GrantTurn: "t1", GrantInput: "first"}
	g.r.GrantResolved(grant, "allowed")
	grant.ID = "allowed"
	g.r.GrantResolved(grant, "allowed")
	g.r.GrantResolved(grant, "allowed")
	g.r.quotaBack("a")
	g.r.quotaBack("a")
	g.r.quotaBack("a")
	if got := g.ss.given("a"); len(got) != 1 || got[0].steer {
		t.Fatal("only the active approval should start a turn while the terminal is running")
	}
	g.r.GrantResolved(grant, "allowed")
	mayResume = false
	done = true
	l, _ := g.st.SessionLedger("a")
	for b := l.Back; b != nil; b = b.Next {
		if b.Terminal != "" {
			b.CheckAt = 1
		}
	}
	if err := g.st.PutSessionLedger("a", l); err != nil {
		t.Fatal(err)
	}
	g.r.quotaBack("a")
	g.r.quotaBack("a")
	if got := g.ss.given("a"); len(got) != 2 || got[1].steer {
		t.Fatal("terminal should start one turn and the revoked approval should be retired")
	}
	g.r.WaitTerminal(c, "t-1234", 123)
	g.r.CancelContinuations("a", "unrelated")
	if l, _ := g.st.SessionLedger("a"); l.Back == nil {
		t.Fatal("canceling another task removed the terminal")
	}
	g.r.CancelContinuations("a", "t1")
	g.r.quotaBack("a")
	if len(g.ss.given("a")) != 2 || len(g.st.Backs()) != 0 {
		t.Fatal("canceled task still scheduled")
	}
}

func TestTerminalContinuationWaitAcrossRestart(t *testing.T) {
	g := newRig(t)
	g.channel("room", 1, "agent")
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.TermEvent = func(string, string) string {
		t.Fatal("a terminal with no exit result woke the agent")
		return ""
	}
	state := TerminalUnreachable
	g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return state }
	if err := g.st.PutSessionLedger("agent", ledger.Session{Back: &ledger.Back{
		Channel: "room", Seq: 1, Terminal: "peer/t-1234", ResumeInput: session.NewInputID(),
	}}); err != nil {
		t.Fatal(err)
	}
	g.r.WaitBacks()
	if g.h.goingOn("agent") != "room" {
		t.Fatal("waiting on a remote terminal was not shown after restart")
	}

	g.r.quotaBack("agent")
	l, _ := g.st.SessionLedger("agent")
	if l.Back == nil || l.Back.OfflineSince == 0 {
		t.Fatal("temporary outage did not preserve a continuation and its offline budget")
	}
	makeDue := func() {
		t.Helper()
		l.Back.CheckAt = 1
		l.Back.OfflineSince = time.Now().Add(-backOfflineLimit).UnixMilli()
		if err := g.st.PutSessionLedger("agent", l); err != nil {
			t.Fatal(err)
		}
	}

	// A reachable command can still be running after an outage. Its runtime
	// does not count against the next outage's polling budget.
	makeDue()
	state = TerminalRunning
	g.r.quotaBack("agent")
	l, _ = g.st.SessionLedger("agent")
	if l.Back == nil || l.Back.OfflineSince != 0 || g.h.goingOn("agent") != "room" {
		t.Fatal("a reachable running command was treated as timed out")
	}

	makeDue()
	state = TerminalUnreachable
	first := g.ev.count()
	g.r.quotaBack("agent")
	g.r.quotaBack("agent")
	if l, _ := g.st.SessionLedger("agent"); l.Back != nil || g.h.goingOn("agent") != "" {
		t.Fatal("terminal still scheduled or shown as running after a continuous outage")
	}
	if got := g.ev.since(first); len(got) != 1 || got[0].what != "failed" || got[0].m.Channel != "room" {
		t.Fatalf("expected one failure in the original channel, got %+v", got)
	}
}

// A chain can wake repeatedly across turns, up to its own limit. New human
// input starts with a fresh budget, and a duplicate receipt uses no budget.
func TestContinuationReceiptBudget(t *testing.T) {
	g := newRig(t)
	g.channel("room", 1, "agent")
	g.withFacts("agent")
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.ApprovalEvent = func(api.NeedKind, string, string) string { return "approved" }

	addCall := func(input, turn string) {
		t.Helper()
		if _, err := g.rt.Add(route.Call{Session: "agent", Channel: "room", Seq: 1, Input: input, Turn: turn}); err != nil {
			t.Fatal(err)
		}
	}
	addCall("first", "original-turn")
	c := ContinuationResult{Session: "agent", Input: "first", Kind: string(api.NeedSecretSet), Outcome: "allowed"}
	for range maxTaskResumes {
		c.ID = session.NewInputID()
		if !g.r.AcceptContinuation(c, "peer") {
			t.Fatal("could not accept the receipt")
		}
		g.r.quotaBack("agent")
		if !g.r.AcceptContinuation(c, "peer") {
			t.Fatal("could not acknowledge the duplicate")
		}
		g.r.quotaBack("agent")
		g.rt.Take("agent", c.ID, c.ID)
		c.Input = c.ID
	}

	before := g.ev.count()
	for range 2 {
		c.ID = session.NewInputID()
		g.r.AcceptContinuation(c, "peer")
		g.r.quotaBack("agent")
	}
	if got := g.ev.since(before); len(got) != 1 || got[0].what != "failed" || got[0].m.Channel != "room" {
		t.Fatalf("expected one limit notice in the original channel, got %+v", got)
	}
	if n := len(g.ss.given("agent")); n != maxTaskResumes {
		t.Fatalf("delivered %d automatic inputs, expected %d", n, maxTaskResumes)
	}
	addCall("new-task", "new-turn")
	c.Input, c.ID = "new-task", session.NewInputID()
	g.r.AcceptContinuation(c, "peer")
	g.r.quotaBack("agent")
	if got := g.ss.given("agent"); len(got) != maxTaskResumes+1 || got[len(got)-1].input != c.ID {
		t.Fatal("the next human task did not receive its own budget")
	}
	g.r.CancelContinuations("agent", "")
	c.ID = session.NewInputID()
	g.r.AcceptContinuation(c, "peer")
	g.r.quotaBack("agent")
	if len(g.ss.given("agent")) != maxTaskResumes+1 {
		t.Fatal("a receipt woke the session after an explicit stop")
	}
}

func TestTerminalExitSurvivesUndeliveredReceipt(t *testing.T) {
	g := newRig(t)
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.TermEvent = func(string, string) string { return "ended" }
	state := TerminalExited
	g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return state }
	c := route.Call{Session: "agent", Channel: "peer-room", Seq: 1, Ir: "link", Input: "original", Turn: "peer-turn"}
	g.rt.Watch(session.Notice{Kind: session.NoticeTurnStart, Session: c.Session, Turn: c.Turn})
	if _, err := g.rt.Add(c); err != nil {
		t.Fatal(err)
	}
	var attempts []ContinuationResult
	g.r.ReturnResult = func(_ context.Context, link string, result ContinuationResult) bool {
		if link != c.Ir || result.Session != c.Session || result.Input != c.Input || result.Terminal != "t-1234" ||
			result.Kind != TerminalContinuation || result.Outcome != "exited" {
			t.Fatalf("wrong completion: %s %+v", link, result)
		}
		attempts = append(attempts, result)
		return len(attempts) > 1
	}
	g.r.WaitTerminal(c, "t-1234", 123)
	g.r.quotaBack(c.Session)
	l, _ := g.st.SessionLedger(c.Session)
	if l.Back == nil || l.Back.GrantOutcome != "exited" || len(attempts) != 1 {
		t.Fatal("an undelivered exit result was not kept")
	}

	state = TerminalGone
	l.Back.CheckAt = 1
	if err := g.st.PutSessionLedger(c.Session, l); err != nil {
		t.Fatal(err)
	}
	g.r.WaitBacks()
	g.r.quotaBack(c.Session)
	if len(attempts) != 2 || attempts[0] != attempts[1] || len(g.st.Backs()) != 0 {
		t.Fatal("the same completion should be delivered after the screen is gone")
	}
}

// Finishing a streamed reply, replaying a missed one, and posting a
// controls-only reply must all deliver the same native credential request.
func TestCredentialRequestsSurviveReplyDelivery(t *testing.T) {
	const ch, id, turn = "room", "agent", "first-turn"
	const button = "<button type=\"secret\" name=\"TASK_KEY\">Supply the key</button>"
	const reply = "A credential is needed.\n" + button
	for _, tc := range []struct {
		name string
		run  func(*testing.T, *rig)
	}{
		{"streamed reply", func(t *testing.T, g *rig) {
			g.notice(id, turn, session.Notice{Kind: session.NoticeTurnStart})
			g.notice(id, turn, session.Notice{Kind: session.NoticeWriting, Text: reply})
			g.notice(id, turn, session.Notice{Kind: session.NoticeTurnEnd})
		}},
		{"recovered reply", func(t *testing.T, g *rig) {
			g.ss.mu.Lock()
			g.ss.blocks[id] = []api.Block{{At: "0.0", Kind: api.BlockKindAssistant, Text: reply}}
			g.ss.states[id].End = 1
			g.ss.mu.Unlock()
			call, ok := g.rt.Of(id, turn)
			if !ok || !g.r.recoverReply(call, 1) || !g.r.recoverReply(call, 1) {
				t.Fatal("could not recover the reply")
			}
		}},
		{"controls only", func(t *testing.T, g *rig) {
			g.notice(id, turn, session.Notice{Kind: session.NoticeTurnStart})
			p := person(ch, button+"\n<iridium:working/>")
			p.Session = id
			if _, err := g.r.Post(t.Context(), p); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRig(t)
			g.channel(ch, 1, id)
			g.called(id, turn, ch, 1)
			g.r.Settled(time.Second)
			requests := make(chan [4]string, 4)
			g.r.RequestSecret = func(id, turn, channel, name, _ string) {
				requests <- [4]string{id, turn, channel, name}
			}

			tc.run(t, g)
			select {
			case got := <-requests:
				if got != [4]string{id, turn, ch, "TASK_KEY"} {
					t.Fatalf("wrong credential request: %v", got)
				}
			default:
				t.Fatal("the native credential card was not requested")
			}
			select {
			case duplicate := <-requests:
				t.Fatalf("duplicate credential request: %v", duplicate)
			default:
			}
		})
	}
}

func TestContinuationReturnTimesOut(t *testing.T) {
	g := newRig(t)
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.TermEvent = func(string, string) string { return "ended" }
	g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return TerminalUnreachable }
	c := route.Call{Session: "agent", Channel: "peer-room", Seq: 1, Ir: "link", Input: "original", Turn: "peer-turn"}
	g.rt.Watch(session.Notice{Kind: session.NoticeTurnStart, Session: c.Session, Turn: c.Turn})
	if _, err := g.rt.Add(c); err != nil {
		t.Fatal(err)
	}
	returns := 0
	g.r.ReturnResult = func(_ context.Context, link string, result ContinuationResult) bool {
		if link != c.Ir || result.Kind != TerminalContinuation || result.Outcome != "timed_out" {
			t.Fatalf("wrong timeout receipt: %s %+v", link, result)
		}
		returns++
		return false
	}
	g.r.WaitTerminal(c, "t-1234", 123)
	g.r.quotaBack(c.Session)
	l, _ := g.st.SessionLedger(c.Session)
	if l.Back == nil || l.Back.OfflineSince == 0 {
		t.Fatal("executor outage was not tracked")
	}
	makeDue := func() {
		t.Helper()
		l.Back.CheckAt = 1
		if err := g.st.PutSessionLedger(c.Session, l); err != nil {
			t.Fatal(err)
		}
	}
	l.Back.OfflineSince = time.Now().Add(-backOfflineLimit).UnixMilli()
	makeDue()
	g.r.quotaBack(c.Session)
	l, _ = g.st.SessionLedger(c.Session)
	if l.Back == nil || l.Back.GrantOutcome != "timed_out" || l.Back.OfflineSince != 0 || l.Back.Attempts != 0 || returns != 0 {
		t.Fatal("executor timeout did not leave a receipt ready for its own delivery window")
	}

	g.r.quotaBack(c.Session)
	l, _ = g.st.SessionLedger(c.Session)
	if l.Back == nil || l.Back.ReturnOfflineSince == 0 || l.Back.CheckAt <= l.Back.ReturnOfflineSince || returns != 1 {
		t.Fatal("the first failed return must schedule a retry with a fresh deadline")
	}
	l.Back.ReturnOfflineSince = time.Now().Add(-backOfflineLimit).UnixMilli()
	makeDue()
	g.r.WaitBacks()
	g.r.quotaBack(c.Session)
	g.r.quotaBack(c.Session)
	if returns != 2 || len(g.st.Backs()) != 0 {
		t.Fatalf("the overdue receipt must retire after the failed return: %d attempts, pending %v", returns, g.st.Backs())
	}
}

func TestUnansweredPostReconcilesAndSameInputRetryKeepsPriorState(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 0, "a")
	g.h.far = map[string]bool{"a": true}

	// 1. Post hitting sessions.ErrUnanswered counts as sent (no error returned, message & state kept),
	// and ObserveState cleans it up and writes "未送达" when the peer reports idle with empty Queue.
	g.ss.mu.Lock()
	g.ss.fail["a"] = sessions.ErrUnanswered
	g.ss.mu.Unlock()

	alice := web("alice")
	rep, err := g.r.Post(context.Background(), Post{
		Channel: "c1",
		Text:    "@a hello",
		Given:   "@a hello",
		From:    session.From(testNode, "Alice"),
		User:    satori.User{ID: alice.ID(), Name: "Alice"},
		Member:  alice.ID(),
		By:      alice.ID(),
		Origin:  alice,
		May:     func(string) error { return nil },
	})
	if err != nil || !rep.Queued || rep.Seq == 0 {
		t.Fatalf("Post on ErrUnanswered = %+v, %v; want queued without error", rep, err)
	}
	open := g.rt.Open("a")
	if len(open) != 1 {
		t.Fatalf("open calls after ErrUnanswered = %+v, want 1", open)
	}
	inID := open[0].Input
	g.h.mu.Lock()
	_, hadOrigin := g.h.noted[inID]
	g.h.mu.Unlock()
	_, hadInj := g.st.InjectionOf("a", inID)
	if !hadOrigin || !hadInj {
		t.Fatalf("origin=%t injection=%t, want both preserved", hadOrigin, hadInj)
	}

	// While peer reports "pending" (e.g. SendAs received, blocked before queueing), an idle
	// snapshot must NOT drop the call, injection, or post "未送达" (#116).
	checked := make(chan struct{}, 2)
	g.h.mu.Lock()
	g.h.inputState = func(string, string) (string, error) {
		checked <- struct{}{}
		return "pending", nil
	}
	g.h.mu.Unlock()
	g.r.ObserveState(api.SessionState{ID: "a", Status: api.StatusIdle})
	select {
	case <-checked:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for InputState pending check")
	}
	g.wait("checking cleared", func() bool {
		g.r.unansweredMu.Lock()
		defer g.r.unansweredMu.Unlock()
		return len(g.r.unanswered["a"]) == 1 && !g.r.unanswered["a"][0].checking
	})
	if rem := g.rt.Open("a"); len(rem) != 1 {
		t.Fatalf("open calls after pending InputState = %+v, want 1", rem)
	}
	if _, hadInj = g.st.InjectionOf("a", inID); !hadInj {
		t.Fatal("injection must remain while InputState is pending")
	}
	if slices.ContainsFunc(g.ev.since(0), func(x told) bool { return strings.Contains(x.m.Text, "未送达") }) {
		t.Fatal("unexpected 未送达 while InputState is pending")
	}

	// Once peer explicitly confirms "absent", call & injection are cleaned up and "未送达" is posted,
	// while per-UUID input origin stays intact so a late turn never falls back to the previous user.
	g.h.mu.Lock()
	g.h.inputState = func(string, string) (string, error) { return "absent", nil }
	g.h.mu.Unlock()
	g.r.ObserveState(api.SessionState{ID: "a", Status: api.StatusIdle})
	g.wait("open call dropped after absent", func() bool { return len(g.rt.Open("a")) == 0 })
	g.h.mu.Lock()
	_, hadOrigin = g.h.noted[inID]
	g.h.mu.Unlock()
	_, hadInj = g.st.InjectionOf("a", inID)
	if !hadOrigin || hadInj {
		t.Fatalf("after idle ObserveState: origin=%t (want true) injection=%t (want false)", hadOrigin, hadInj)
	}
	if _, ok := g.log.Get("c1", rep.Seq); !ok {
		t.Fatal("user's channel message should remain in channel log")
	}
	g.wait("未送达 event", func() bool {
		return slices.ContainsFunc(g.ev.since(0), func(x told) bool { return strings.Contains(x.m.Text, "未送达") })
	})

	// 2. Same-input tellLocked retry: a definite failure on retry must NOT delete the call,
	// origin, or injection left by a previous ErrUnanswered attempt for the same input ID.
	baseMsg, _, err := g.log.Say(channel.Message{ChannelMessage: store.ChannelMessage{
		Channel: "c1", Author: alice.ID(), Name: "Alice", Kind: channel.KindUser, Text: "continue",
	}})
	if err != nil {
		t.Fatal(err)
	}
	retryID := session.NewInputID()
	call := route.Call{Session: "a", Input: retryID, Channel: "c1", Seq: baseMsg.Seq}
	if err := g.r.tellLocked(context.Background(), "a", &call, "", "", false, "wake-event"); !errors.Is(err, sessions.ErrUnanswered) {
		t.Fatalf("first tellLocked err = %v, want ErrUnanswered", err)
	}
	g.ss.mu.Lock()
	g.ss.fail["a"] = sessions.ErrOffline
	g.ss.mu.Unlock()
	callRetry := route.Call{Session: "a", Input: retryID, Channel: "c1", Seq: baseMsg.Seq}
	if err := g.r.tellLocked(context.Background(), "a", &callRetry, "", "", false, "wake-event"); !errors.Is(err, sessions.ErrOffline) {
		t.Fatalf("retry tellLocked err = %v, want ErrOffline", err)
	}
	if _, ok := g.rt.OpenInput("a", retryID); !ok {
		t.Fatal("same-input retry deleted prior unanswered route.Call")
	}
	g.h.mu.Lock()
	_, hadOrigin = g.h.noted[retryID]
	g.h.mu.Unlock()
	_, hadInj = g.st.InjectionOf("a", retryID)
	if !hadOrigin || !hadInj {
		t.Fatalf("same-input retry deleted prior unanswered state: origin=%t injection=%t", hadOrigin, hadInj)
	}
}
