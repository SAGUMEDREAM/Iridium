package server

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Host Harness derives Bash without a separate Bash switch, and 管理成员 need not see every group
// (kumo #766, #810, #930, #935).
func TestHostHarnessDerivesBashWithinGroups(t *testing.T) {
	t.Parallel()
	l := start(t)
	s := l.s
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	mine, err := s.st.AddWorkspace("mine", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := s.st.AddWorkspace("theirs", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for ch, g := range map[string]int64{"in-mine": mine, "in-theirs": theirs} {
		if err := s.ch.Create(store.Channel{ID: ch}); err != nil {
			t.Fatal(err)
		}
		if err := s.st.Assign(ch, g, true); err != nil {
			t.Fatal(err)
		}
	}
	friend, err := s.gate().CreateWebLogin("friend")
	if err != nil {
		t.Fatal(err)
	}
	who := s.personID(friend.ID)
	l.want(200, "socket", "PUT", grantPath(store.Host, who), api.MachineGrant{Guilds: []int64{mine}, Harness: []string{"codex"}}, nil)
	c := caller{Identity: s.gate().IdentityOf(friend)}
	if a := s.can(c.Identity, store.Host); !a.Bash || a.Admin || a.All {
		t.Fatalf("its grant: %+v", a)
	}
	if !s.nonGuestAt(c, "in-mine") || s.nonGuestAt(c, "in-theirs") {
		t.Fatal("Bash where it sees: its groups' channels alone")
	}
	got := s.filterSessions(c, []api.Session{{ID: "in-mine", Workspace: mine}, {ID: "in-theirs", Workspace: theirs}})
	if len(got) != 1 || got[0].ID != "in-mine" {
		t.Fatalf("sessions seen: %+v", got)
	}
	if s.panel(c) {
		t.Fatal("Harness alone manages")
	}
	if use, _ := s.agentRights(c, api.AgentCodex); !use {
		t.Fatal("codex, in its Harness")
	}
	if use, _ := s.agentRights(c, api.AgentClaude); use {
		t.Fatal("claude, out of its Harness")
	}

	// Empty Harness turns the login into a chat-only guest without host Bash.
	l.want(200, "socket", "PUT", grantPath(store.Host, who), map[string]any{"all": false, "guilds": []int64{mine}, "harness": []string{}}, nil)
	if a := s.can(c.Identity, store.Host); a.Bash || a.Admin || a.All || len(a.Harness) != 0 {
		t.Fatalf("empty Harness should drop Bash: %+v", a)
	}
	if s.nonGuest(c) || s.nonGuestAt(c, "in-mine") {
		t.Fatal("chat-only guest should not have Bash")
	}

	// 管理成员 with picked groups keeps its picked groups (not forced to All).
	l.want(200, "socket", "PUT", grantPath(store.Host, who), map[string]any{"admin": true, "all": false, "guilds": []int64{mine}, "harness": []string{"codex"}}, nil)
	if a := s.can(c.Identity, store.Host); !a.Admin || !a.Bash || a.All || len(a.Guilds) != 1 || a.Guilds[0] != mine {
		t.Fatalf("管理成员 with picked groups: %+v", a)
	}
	if !s.panel(c) || !s.nonGuestAt(c, "in-mine") || s.nonGuestAt(c, "in-theirs") {
		t.Fatal("管理成员 should manage while seeing only picked group's sessions")
	}
}
