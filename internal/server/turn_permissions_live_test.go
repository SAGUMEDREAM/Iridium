package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
)

// Watch the same session state the work key sees, including its first snapshot on reconnect.
func (l *live) watchTurn(id string) <-chan satori.State {
	l.t.Helper()
	return watchStates(l.t, l.base, http.Header{"Cookie": {pageCookie(l.s)}}, "session:"+id)
}

func wantRunningHolders(t *testing.T, stream <-chan satori.State, who ...string) []api.TurnHolder {
	t.Helper()
	var last api.SessionState
	for deadline := time.After(5 * time.Second); ; {
		select {
		case st, ok := <-stream:
			if !ok {
				t.Fatal("session stream disconnected")
			}
			if st.Type != "state" {
				continue
			}
			var ev struct {
				Value   api.SessionState
				Ignored string
			}
			if err := json.Unmarshal(st.Data, &ev); err != nil || ev.Ignored != "" {
				t.Fatalf("reading session stream: %v, ignored=%q", err, ev.Ignored)
			}
			last = ev.Value
			if last.Status == api.StatusRunning && last.TurnRevoked == (len(who) == 0) &&
				slices.EqualFunc(last.TurnHolders, who, func(h api.TurnHolder, w string) bool { return h.Who == w }) {
				return last.TurnHolders
			}
		case <-deadline:
			t.Fatalf("want running with %q; last state %s holders=%+v revoked=%t", who, last.Status, last.TurnHolders, last.TurnRevoked)
		}
	}
}

func (l *live) speakTo(login, ch, id, text string) {
	l.t.Helper()
	body := map[string]string{"channel_id": ch, "content": "@" + l.s.ch.ShownIn(ch, id) + " " + text}
	if code := l.satAs(login, "message.create", body, nil); code != 200 {
		l.t.Fatalf("speaking as %s: %d", login, code)
	}
}

func (l *live) withdraw(login, id string, changed, revoked bool) {
	l.t.Helper()
	var reply struct{ OK, Changed, TurnRevoked bool }
	code := asWeb(l, login, "DELETE", "/v1/internal/sessions/"+url.PathEscape(id)+"/turn/permission", nil, &reply)
	if code != 200 || !reply.OK || reply.Changed != changed || reply.TurnRevoked != revoked {
		l.t.Fatalf("withdraw as %s: %d %+v, want changed=%t revoked=%t", login, code, reply, changed, revoked)
	}
}

func (l *live) turnFiles(id string, want int) {
	l.t.Helper()
	l.want(want, "agent-in:"+id, "GET", "/v1/internal/files?path="+url.QueryEscape(atHost(l.work)), nil, nil)
}

func TestTurnPermissionsWhileSpeaking(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)})
	id := l.agentOf(ch)
	guest, alice, bob := l.addGuest("visitor"), l.addPanel("Alice"), l.addPanel("Bob")
	l.nameLogin(ch, guest)
	g, a, b := l.s.personID(guest), l.s.personID(alice), l.s.personID(bob)
	states := l.watchTurn(id)
	l.speakTo(guest, ch, id, "please review BUSY")
	first := wantRunningHolders(t, states, g)
	if !first[0].Initiator || first[0].Role != "restricted" {
		t.Fatalf("initiator: %+v", first)
	}
	l.turnFiles(id, 403)
	l.speakTo(alice, ch, id, "check my folder")
	two := wantRunningHolders(t, states, g, a)
	if two[1].Initiator || two[1].Role != "member" {
		t.Fatalf("joining member: %+v", two)
	}
	l.turnFiles(id, 200)
	l.speakTo(guest, ch, id, "include the notes")
	if got := l.givenWith(id, "include the notes"); !strings.Contains(got, "Alice") || !strings.Contains(got, "restricted") {
		t.Error("no holder guidance on restricted interjection")
	}
	// Two browsers speak while Alice withdraws in a third. Her follow-up must
	// neither re-grant permission nor overwrite Bob's grant in this turn.
	t.Run("overlap", func(t *testing.T) {
		for _, action := range []string{"withdraw", "follow-up", "join"} {
			t.Run(action, func(t *testing.T) {
				t.Parallel()
				client := *l
				client.t = t
				switch action {
				case "withdraw":
					client.withdraw(alice, id, true, false)
				case "follow-up":
					client.speakTo(alice, ch, id, "also check the notes")
				case "join":
					client.speakTo(bob, ch, id, "I can help too")
				}
			})
		}
	})
	wantRunningHolders(t, states, g, b)
	l.turnFiles(id, 200)
	l.withdraw(alice, id, false, false)
	l.withdraw(bob, id, true, false)
	wantRunningHolders(t, states, g)
	l.turnFiles(id, 403)
	l.withdraw(guest, id, true, true)
	wantRunningHolders(t, states)
	wantRunningHolders(t, l.watchTurn(id))
	l.turnFiles(id, 403)
	l.want(200, "web", "POST", "/v1/internal/sessions/"+id+"/interrupt", nil, nil)
	l.idle(id)
	l.speakTo(alice, ch, id, "a fresh turn BUSY")
	wantRunningHolders(t, states, a)
	l.turnFiles(id, 200)
}

func TestTurnPermissionsAfterRestart(t *testing.T) {
	t.Parallel()
	rig := newRestartRig(t)
	rig.cfg.Public.Origin = ""
	l, stop := rig.up()
	alice := l.addPanel("Alice")
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)})
	id := l.agentOf(ch)
	l.speakTo(alice, ch, id, "stay here BUSY")
	l.running(id)
	states := l.watchTurn(id)
	wantRunningHolders(t, states, l.s.personID(alice))
	l.turnFiles(id, 200)
	l.withdraw(alice, id, true, true)
	wantRunningHolders(t, states)
	l.turnFiles(id, 403)
	stop()
	l, _ = rig.up()
	l.running(id)
	l.turnFiles(id, 403)
	wantRunningHolders(t, l.watchTurn(id))
}

// B opens a shared channel at A and withdraws from a turn there.
func TestTurnPermissionsSharedChannel(t *testing.T) {
	t.Parallel()
	a, b := start(t), start(t)
	node, room, _ := remoteRoom(t, a, b)
	a.want(200, "web", "POST", "/v1/internal/channels/"+room+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "Mio"}, nil)
	id := a.agentOf(room)
	b.wantSat(200, "web", "message.create", map[string]string{"channel_id": node + "/" + room, "content": "@Mio keep working BUSY"}, nil)
	a.running(id)
	who := b.s.personID(b.s.meID())
	wantRunningHolders(t, a.watchTurn(id), who)
	rec := node + "/" + id
	var st api.SessionState
	b.want(200, "web", "GET", "/v1/internal/sessions/"+url.PathEscape(rec), nil, &st)
	if len(st.TurnHolders) != 1 || st.TurnHolders[0].Who != who {
		t.Fatalf("remote holders: %+v", st.TurnHolders)
	}
	b.withdraw(b.s.meID(), rec, true, true)
	wantRunningHolders(t, a.watchTurn(id))
	a.turnFiles(id, 403)

	// A new turn started locally can be withdrawn from its bound counterpart.
	a.want(200, "web", "POST", "/v1/internal/sessions/"+id+"/interrupt", nil, nil)
	a.idle(id)
	bindLogins(t, a, a.s.meID(), b, b.s.meID())
	a.speakTo(a.s.meID(), room, id, "new work BUSY")
	wantRunningHolders(t, a.watchTurn(id), a.s.personID(a.s.meID()))
	b.withdraw(b.s.meID(), rec, true, true)
	wantRunningHolders(t, a.watchTurn(id))
	a.turnFiles(id, 403)
}

// B hosts a channel with an agent running on A. Compare what B's page reports
// with the machine operations performed at the executor.
func TestTurnPermissionsFarAgent(t *testing.T) {
	t.Parallel()
	rig := newRestartRig(t)
	a, stop := rig.up()
	defer func() { stop() }()
	r := newFarRigAt(t, a)
	r.b.speakTo(r.kumo, r.ch, r.far, "start BUSY")
	r.waitTurn()
	states := r.b.watchTurn(r.far)
	wantRunningHolders(t, states, r.b.s.personID(r.kumo))
	r.a.turnFiles(r.far, 200)
	r.b.withdraw(r.kumo, r.far, true, true)
	wantRunningHolders(t, states)
	check := func(phase string) {
		t.Helper()
		if code := r.a.do("agent-in:"+r.far, "GET", "/v1/internal/files?path="+url.QueryEscape(atHost(r.a.work)), nil, nil); code != 403 {
			t.Errorf("%s: executor directory read after full withdrawal returned %d, want 403", phase, code)
		}
	}
	check("before restart")
	stop()
	r.a, stop = rig.up()
	r.a.running(r.far)
	waitLinkOnline(t, r.a, r.b)
	wantRunningHolders(t, r.b.watchTurn(r.far))
	check("after restart and reconnect")
}

// Removing the joining member leaves the initiator's turn up. The viewer who
// kept the channel open must see the change without reloading or sending a word.
func TestTurnPermissionsAfterRemoval(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)})
	id := l.agentOf(ch)
	guest, alice := l.addGuest("visitor"), l.addPanel("Alice")
	l.nameLogin(ch, guest)
	g, a := l.s.personID(guest), l.s.personID(alice)
	states := l.watchTurn(id)
	l.speakTo(guest, ch, id, "stay BUSY")
	wantRunningHolders(t, states, g)
	l.speakTo(alice, ch, id, "check the folder")
	wantRunningHolders(t, states, g, a)
	l.turnFiles(id, 200)
	l.want(200, "socket", "DELETE", "/v1/internal/apps/"+l.s.self+"/logins/"+alice, nil, nil)
	l.turnFiles(id, 403)
	wantRunningHolders(t, states, g)
	wantRunningHolders(t, l.watchTurn(id), g)
}

// The driver can accept input before announcing its turn. An input tagged
// for the next turn must not lend its member's rights to the running one.
func TestTurnPermissionsEarlyInputs(t *testing.T) {
	t.Parallel()
	l := start(t)
	s := l.s
	const id = "ordered-session"
	guest, alice, bob := l.addGuest("visitor"), l.addPanel("Alice"), l.addPanel("Bob")
	first, next := session.NewTurnID(), session.NewTurnID()
	take := func(login, turn string) string {
		input := session.NewInputID()
		s.noteInput(id, input, s.webWho(login, ""))
		s.originNotice(session.Notice{Kind: session.NoticeTaken, Session: id, Turn: turn, Text: input})
		return input
	}
	queued := take(bob, next)
	joined := take(alice, first)
	initial := take(guest, first)
	s.originNotice(session.Notice{Kind: session.NoticeTaken, Session: id, Turn: first, Text: joined})
	s.originNotice(session.Notice{Kind: session.NoticeTurnStart, Session: id, Turn: first, Input: initial})
	holders, revoked := s.turnHolderInfos(id)
	if revoked || len(holders) != 2 || holders[0].Who != s.personID(guest) || !holders[0].Initiator || holders[1].Who != s.personID(alice) {
		t.Fatalf("early, duplicate and queued inputs: %+v revoked=%t", holders, revoked)
	}
	s.originNotice(session.Notice{Kind: session.NoticeTurnEnd, Session: id, Turn: first, Waiting: []string{queued}})
	s.originNotice(session.Notice{Kind: session.NoticeTurnStart, Session: id, Turn: next})
	holders, revoked = s.turnHolderInfos(id)
	if revoked || len(holders) != 1 || holders[0].Who != s.personID(bob) || !holders[0].Initiator {
		t.Fatalf("next turn: %+v revoked=%t", holders, revoked)
	}
	s.originNotice(session.Notice{Kind: session.NoticeTurnEnd, Session: id, Turn: next})
}
