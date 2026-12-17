package server

import (
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/ident"
)

// atOnly is a new Claude invited woken by @ alone (on: [], not its maker's words: makerOn).
var atOnly = map[string]any{"agent": api.AgentClaude, "on": []api.Trigger{}}

// On a private, single-login installation the first card explicitly subscribes
// to the inviter. The same sender must be selectable when editing that subscription.
func TestLocalLoginWake(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Cwd: atHost(l.work)})
	base := "/v1/internal/channels/" + ch
	var ms api.ChannelMembers
	l.want(200, "web", "GET", base+"/members", nil, &ms)
	if !ms.Joined || ms.Me == "" || len(ms.Logins) != 1 || ms.Logins[0].Member != ms.Me {
		t.Fatalf("inviter %q missing from channel logins: %+v", ms.Me, ms.Logins)
	}
	on := onFrom(ms.Me)
	l.want(200, "web", "POST", base+"/members", api.NewMember{Agent: api.AgentClaude, On: on}, nil)
	member := base + "/members/" + ident.AgentOf(l.s.self, l.agentOf(ch))
	on[0].Message.Words = []string{"hello"}
	l.want(200, "web", "PATCH", member, api.MemberPatch{On: &on}, nil)

	// A login on the same node but outside the channel cannot be selected.
	l.want(200, "web", "PUT", base+"/people", api.People{People: []string{ms.Me}}, nil)
	other := onFrom(l.s.personID(l.addPanel("other")))
	l.want(422, "web", "PATCH", member, api.MemberPatch{On: &other}, nil)
}

// Subscriptions beside words (docs/channels.md "订阅事件"): an event wakes an agent with the
// words it was given; a time does, said in the channel; two agents may list each other.
func TestSubscriptions(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "first"})
	l.waitReply("web", ch, "ok: first")
	first := l.agentOf(ch)
	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "greeter", On: []api.Trigger{{Event: []string{"join"}, Text: "say hello"}}}, &ms)
	greeter := ms.Members[len(ms.Members)-1].Session
	l.idle(greeter)

	// Another joins: the greeter is woken by it, given its subscription's words.
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "late"}, &ms)
	l.waitSaid("web", ch, "@greeter ", "late", "[woken: a member joins] say hello")

	// A time: a line of the channel, then the agent woken by it.
	tick := []api.Trigger{{Cron: "* * * * *", Text: "tick"}}
	l.want(200, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/"+ident.AgentOf(l.s.self, greeter), api.MemberPatch{On: &tick}, nil)
	l.idle(greeter)
	l.s.cronAgents(time.Now().Truncate(time.Minute))
	l.waitSaid("web", ch, "event:", "定时", "@greeter")
	l.waitSaid("web", ch, "@greeter ", "[woken: at ", "] tick")

	// Listing each other alone does not start a conversation.
	l.idle(greeter)
	l.idle(first)
	on := onFrom(ident.AgentOf(l.s.self, first))
	l.want(200, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/"+ident.AgentOf(l.s.self, greeter), api.MemberPatch{On: &on}, &ms)
	back := onFrom(ident.AgentOf(l.s.self, greeter))
	l.want(200, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/"+ident.AgentOf(l.s.self, first), api.MemberPatch{On: &back}, &ms)
	if len(ms.Warn) != 0 {
		t.Errorf("warned: %v", ms.Warn)
	}
	found := false
	for _, m := range ms.Members {
		if m.Session == first {
			found = strings.Contains(channel.EncodeTriggers(m.On), greeter)
		}
	}
	if !found {
		t.Errorf("the first agent's wake list: %+v", ms.Members)
	}
	l.waitSaid("web", ch, "event:", "唤醒：")
}
