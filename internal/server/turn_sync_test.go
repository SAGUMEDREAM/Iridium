package server

import (
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/session"
)

func checkRoster(t *testing.T, l *live, id string, ids ...string) {
	t.Helper()
	hs, rev := l.s.turnHolderInfos(id)
	if rev != (len(ids) == 0) || !slices.EqualFunc(hs, ids, func(h api.TurnHolder, id string) bool { return h.Who == id }) {
		t.Errorf("roster at %s: %+v revoked=%t, want %q", l.s.ownName(), hs, rev, ids)
	}
}

// Restart the channel server on the same random address, leaving its peer and agent running.
func TestTurnChannelRestart(t *testing.T) {
	t.Parallel()
	rig := newRestartRig(t)
	rig.cfg.Public.Origin = ""
	b, stop := rig.up()
	rig.cfg.Listen = strings.TrimPrefix(b.base, "http://")
	a := start(t)
	rm, _ := pairBoth(t, a, b)
	ch := b.create(200, "web", api.NewSession{Cwd: atHost(b.work)})
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: rm.App, Agent: "claude", Nick: "helper"}, &ms)
	idx := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == rm.App })
	if idx < 0 {
		t.Fatal("no hosted agent")
	}
	id := ms.Members[idx].Session
	first, second := b.s.meID(), b.addPanel("helper-user")
	f, s := b.s.personID(first), b.s.personID(second)
	link, _ := a.s.links.Of(b.s.self)
	a.want(200, "socket", "PUT", grantPath("link:"+link, s), api.MachineGrant{Admin: true, Bash: true}, nil)
	b.speakTo(first, ch, id, "review BUSY")
	states := b.watchTurn(id)
	wantRunningHolders(t, states, f)
	b.speakTo(second, ch, id, "also check this")
	wantRunningHolders(t, states, f, s)
	checkRoster(t, a, id, f, s)
	b.withdraw(first, id, true, false)
	wantRunningHolders(t, states, s)
	checkRoster(t, a, id, s)
	stop()
	b, _ = rig.up()
	waitLinkOnline(t, a, b)
	states = b.watchTurn(id)
	wantRunningHolders(t, states, s)
	checkRoster(t, a, id, s)
	b.withdraw(second, id, true, true)
	wantRunningHolders(t, states)
	checkRoster(t, a, id)
}

func TestTurnOriginAndQuestionsWhileSpeaking(t *testing.T) {
	t.Parallel()
	l := start(t)
	s := l.s
	starter, member := l.addGuest("starter"), l.addPanel("member")
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)})
	l.nameLogin(ch, starter)
	id := l.agentOf(ch)
	first, second := s.personID(starter), s.personID(member)
	states := l.watchTurn(id)
	l.speakTo(starter, ch, id, "review BUSY")
	wantRunningHolders(t, states, first)
	l.speakTo(member, ch, id, "also check this")
	wantRunningHolders(t, states, first, second)
	if o, ok := s.actsAs(id); !ok || o.ID() != second {
		t.Fatal("missing active member")
	}
	s.originNotice(session.Notice{Kind: session.NoticeAsk, Session: id, Ask: &api.Ask{RequestID: "question"}})
	check := func() {
		t.Helper()
		if got, via := s.Owner(id); got != first || via != "" {
			t.Errorf("usage: %s via %s, want %s", got, via, first)
		}
		if got, ok := s.askOriginOf(id, "question"); !ok || got.ID() != first {
			t.Errorf("ask: %s, want %s", got.ID(), first)
		}
		if got, ok := s.selfBegun(id); !ok || got.ID() != first {
			t.Errorf("selfBegun: %s, want %s", got.ID(), first)
		}
	}
	check()
	l.withdraw(starter, id, true, false)
	check()
	l.withdraw(member, id, true, true)
	check()
	l.want(200, "web", "POST", "/v1/internal/sessions/"+id+"/interrupt", nil, nil)
	l.idle(id)
	if got, ok := s.selfBegun(id); !ok || got.ID() != first {
		t.Errorf("next turn: %s, want %s", got.ID(), first)
	}
}
