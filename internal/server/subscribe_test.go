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

	// Two agents listing each other: kept, each as set (an agent wakes another only by its status
	// tag's target, where that one lists it).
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
