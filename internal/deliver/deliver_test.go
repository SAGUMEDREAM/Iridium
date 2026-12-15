package deliver

import (
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// of is one message subscription of from.
func of(from ...string) []api.Trigger {
	return []api.Trigger{{Message: &api.MessageTrigger{From: from}}}
}

// ag is session's agent of node n1, called call, woken by on.
func ag(session, call string, on []api.Trigger) Agent {
	return Agent{Session: session, Member: "n1/agent:" + session, Call: call, On: on}
}

func TestMentions(t *testing.T) {
	nicks := []string{"claude", "claude2", "审稿"}
	for text, want := range map[string]string{
		"@claude look":                          "claude",
		"hi @Claude2, and @claude":              "claude2 claude",
		"@审稿 看一下":                               "审稿",
		"请@审稿看一下":                               "", // inside words: "审稿看一下" is not the nick
		"请 @审稿，看一下 @claude。":                    "审稿 claude",
		"mail me@claude.dev or a@claude":        "",
		"`@claude` and\n```\n@claude2\n```\nno": "",
		"> @claude said\nfine":                  "",
		"@claudette @nobody":                    "",
		"@claude @claude":                       "claude",
		"see https://x.dev/@claude":             "",
	} {
		if got := strings.Join(Mentions(text, nicks), " "); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	// A name has what a nick may not (a space, a dot; an agent's user id, a colon): the longest
	// that fits is named.
	names := []string{"Opus 5.5", "Opus", "agent:s-1"}
	for text, want := range map[string]string{
		"@Opus 5.5 look":       "Opus 5.5",
		"@opus look":           "Opus",
		"@Opus 5.55":           "Opus",
		"ask @agent:s-1, then": "agent:s-1",
		"@agent:s-12":          "",
	} {
		if got := strings.Join(Mentions(text, names), " "); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	for n, ok := range map[string]bool{"claude2": true, "审稿": true, "a b": false, "": false, "a@b": false, "x-y_z": true} {
		if ValidNick(n) != ok {
			t.Errorf("ValidNick(%q) != %v", n, ok)
		}
	}
}

func TestRoute(t *testing.T) {
	agents := []Agent{ag("s1", "claude", of("*")), ag("s2", "codex", nil), ag("s3", "pi", of("n1/kumo", "n1/agent:s1"))}
	wake := func(d Decision) string { return strings.Join(d.Wake, " ") }
	person := From{Member: "n1/kumo"}
	// A person: whoever is named; nobody named, those whose set has them.
	if d := Route("hello", nil, person, agents); wake(d) != "s1 s3" {
		t.Errorf("a person, nobody named: %+v", d)
	}
	if d := Route("hello", nil, From{Member: "n1/qq/123"}, agents); wake(d) != "s1" {
		t.Errorf("another person: %+v", d)
	}
	// Named: only whom it names, not those whose set has the sender too; one not of the channel
	// is no one.
	if d := Route("hello", []string{"s2", "zz"}, person, agents); wake(d) != "s2" || len(d.Named) != 1 {
		t.Errorf("a person naming one: %+v", d)
	}
	// Only explicit targets, even for an agent speaking across a Link.
	for _, from := range []From{{Member: "n1/agent:s1", Session: "s1"}, {Member: "otae/agent:s9"}} {
		if d := Route("done", []string{"s2", "s2", "s3"}, from, agents); wake(d) != "s2 s3" || len(d.Named) != 2 {
			t.Errorf("an agent speaking: %+v", d)
		}
		if d := Route("done", nil, from, agents); len(d.Wake) != 0 {
			t.Errorf("unnamed subscribers woken: %+v", d)
		}
	}
	// Lists: an entry of its own, "agent:*", or a message subscription of no one in particular;
	// one with words only where the words have one of them; its text given back.
	lists := func(a Agent, sender, text string) bool { _, ok := Lists(a, sender, text); return ok }
	if !lists(agents[2], "n1/agent:s1", "done") || lists(agents[0], "n1/agent:s1", "done") || lists(agents[1], "n1/agent:s1", "done") {
		t.Error("Lists")
	}
	if !lists(ag("x", "x", []api.Trigger{{Message: &api.MessageTrigger{From: []string{"agent:*"}}}}), "otae/agent:s9", "done") ||
		!lists(ag("y", "y", []api.Trigger{{Message: &api.MessageTrigger{}}}), "n1/agent:s1", "done") {
		t.Error("Lists agent:* or anyone")
	}
	review := ag("r", "r", []api.Trigger{
		{Message: &api.MessageTrigger{From: []string{"n1/agent:s1"}, Words: []string{"Review"}}, Text: "review it"},
		{Message: &api.MessageTrigger{From: []string{"n1/agent:s1"}, Words: []string{"review"}}, Text: "review it"},
	})
	if texts, ok := Lists(review, "n1/agent:s1", "please REVIEW #3"); !ok || len(texts) != 1 || texts[0].Text != "review it" {
		t.Errorf("Lists with words: %v %+v", ok, texts)
	}
	if lists(review, "n1/agent:s1", "done") || lists(review, "n1/agent:s2", "review") {
		t.Error("Lists: words not said, or another sender")
	}
	if ValidNick("全体成员") || ValidNick("全体AGENT") {
		t.Error("a reserved name taken as a nick")
	}
	for set, want := range map[string]bool{"*": true, "n1/*": true, "n1/kumo": true, "n1/qq/*": false, "n1/agent:s1": false, "agent:*": false} {
		if Receives([]string{set}, "n1/kumo") != want {
			t.Errorf("Receives(%q, n1/kumo) != %v", set, want)
		}
	}
	// A Link whole (唤醒's row of another Iridium): its people speak as "<node>/<login>".
	if !Receives([]string{"otae/*"}, "otae/kumo") || Receives([]string{"otae/*"}, "otae2/kumo") || Receives([]string{"otae/*"}, "n1/agent:s1") {
		t.Error("a Link's <node>/*")
	}
	// Another node's agent is an agent (docs/node.md "身份"): its words reach an entry of its own
	// and "agent:*", never "*" nor its node's people.
	if !Receives([]string{"otae/agent:s9"}, "otae/agent:s9") || !Receives([]string{"agent:*"}, "otae/agent:s9") ||
		Receives([]string{"*", "otae/*"}, "otae/agent:s9") {
		t.Error("another node's agent")
	}
	if Receives([]string{"*", "n1/*"}, "n1/agent:s1") || !Receives([]string{"n1/agent:s1"}, "n1/agent:s1") {
		t.Error("an agent's words: only an entry of its own")
	}
	// "agent:*": every agent's turn's last words, a script's none; never the agent's own.
	if !Receives([]string{"agent:*"}, "n1/agent:s1") || Receives([]string{"agent:*"}, "n1/script:x") {
		t.Error("agent:*")
	}
	anyAgent := []api.Trigger{{Message: &api.MessageTrigger{From: []string{"agent:*"}}}}
	watchers := []Agent{ag("a", "a", anyAgent), ag("b", "b", of("*"))}
	if d := Route("hi", nil, From{Member: "n1/kumo"}, watchers); strings.Join(d.Wake, " ") != "b" {
		t.Errorf("a person's words: %+v", d)
	}
}

// A reaction goes to whom a message that names nobody would: those whose receive set has its
// author; an agent's to none.
func TestReacts(t *testing.T) {
	agents := []Agent{ag("a", "a", of("*")), ag("b", "b", nil), ag("c", "c", of("n1/agent:a", "n1/kumo"))}
	for _, tc := range []struct {
		from From
		want string
	}{
		{From{Member: "n1/kumo"}, "a c"},
		{From{Member: "n1/bob"}, "a"},
		{From{Member: "n1/agent:a", Session: "a"}, ""},
		{From{Member: "n1/agent:c", Session: "c"}, ""},
	} {
		if got := strings.Join(Reacts(tc.from, agents), " "); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.from, got, tc.want)
		}
	}
}

// Words, commands, an event's text: a subscription fires on what it names; each agent is woken
// once, given the words of the subscriptions that woke it.
func TestFires(t *testing.T) {
	words := api.Trigger{Message: &api.MessageTrigger{Words: []string{"XiaoKe"}}, Text: "hi"}
	cmd := api.Trigger{Command: "standup", Text: "standup"}
	agents := []Agent{ag("x", "xiaoke", []api.Trigger{words, words, cmd}), ag("y", "y", of("*"))}
	d := Route("ask xiaoke please", nil, From{Member: "n1/kumo"}, agents)
	if strings.Join(d.Wake, " ") != "x y" || len(d.Texts["x"]) != 1 || d.Texts["x"][0].Text != "hi" {
		t.Fatalf("%+v", d)
	}
	// Named, only whom it names, once: the words naming it set off nothing more.
	if d := Route("@xiaoke look", []string{"x"}, From{Member: "n1/kumo"}, agents); strings.Join(d.Wake, " ") != "x" || d.Texts != nil {
		t.Fatalf("%+v", d)
	}
	if args, ok := Fires(cmd, "n1/kumo", "/standup now"); !ok || args != "now" {
		t.Fatal(args, ok)
	}
	if _, ok := Fires(cmd, "n1/agent:z", "/standup"); ok {
		t.Fatal("an agent's words are no command")
	}
	if MaxHops != 30 || MaxIdle != 4 {
		t.Fatal(MaxHops, MaxIdle)
	}
}

func TestPairedOn(t *testing.T) {
	pair := map[string]string{"me/kumo": "far/kumo", "far/kumo": "me/kumo"}
	if got := Paired([]string{"*", "far/kumo"}, pair); !slices.Equal(got, []string{"*", "far/kumo", "me/kumo"}) {
		t.Fatalf("Paired: %v", got)
	}
	if got := Paired([]string{"me/kumo", "far/kumo"}, pair); len(got) != 2 {
		t.Fatalf("both halves twice: %v", got)
	}
	on := []api.Trigger{{Command: "x"}, {Message: &api.MessageTrigger{From: []string{"me/kumo"}}}}
	got := PairedOn(on, pair)
	if !Receives(got[1].Message.From, "far/kumo") || Receives(on[1].Message.From, "far/kumo") {
		t.Fatalf("PairedOn: %+v, on changed: %+v", got[1].Message, on[1].Message)
	}
	if got := PairedOn(on, nil); &got[0] != &on[0] {
		t.Fatal("no pairs: a copy")
	}
}
