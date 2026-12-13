package server

import (
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestNamePoolRoutesAndLowWaterAlert(t *testing.T) {
	l := start(t)

	// Initial seeded pool is served via GET /v1/internal/utils/names.
	var pool api.NamePool
	l.want(200, "socket", "GET", "/v1/internal/utils/names", nil, &pool)
	if pool.Total < 50 || pool.Free < 50 {
		t.Fatalf("initial pool: total=%d free=%d", pool.Total, pool.Free)
	}

	// Remove all seeded names and add 2 scoped names so drawing triggers low-water warning.
	all := make([]string, len(pool.Entries))
	for i, e := range pool.Entries {
		all[i] = e.Name
	}
	var rm api.NamePoolRemoveResult
	l.want(200, "socket", "DELETE", "/v1/internal/utils/names", api.NamePoolRemove{Names: all}, &rm)
	if rm.Total != 0 {
		t.Fatalf("after clear: %+v", rm)
	}

	var added api.NamePoolAddResult
	l.want(200, "socket", "POST", "/v1/internal/utils/names", api.NamePoolAdd{
		Groups: map[string][]string{
			"*":            {"FallbackStar"},
			"claude/haiku": {"HaikuOnly"},
		},
	}, &added)
	if added.Added != 2 || added.Total != 2 || added.Free != 2 {
		t.Fatalf("add groups: %+v", added)
	}

	// Creating a channel agent draws the model-specific name first and queues a low-pool note.
	l.s.assignPoolNameAndColor("sess-auto", api.NewSession{Agent: api.AgentClaude, Model: "claude-haiku-4-5", ForChannel: true})
	if got := l.s.ch.Name("sess-auto"); got != "HaikuOnly" {
		t.Fatalf("expected model-specific name HaikuOnly, got %q", got)
	}
	if got := l.s.st.Overlay("sess-auto").Color; got == "" {
		t.Fatalf("expected auto-assigned color")
	}
	led, ok := l.s.st.SessionLedger("sess-auto")
	if !ok || !slices.ContainsFunc(led.Notes, func(s string) bool { return strings.Contains(s, "Name pool is low") }) {
		t.Fatalf("expected low-pool note on session ledger, got: ok=%v notes=%v", ok, led.Notes)
	}
}
