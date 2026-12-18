package session

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// The list as the pages carry it, in two (LiveKey, ArchivedKey): each part in the list's order.
func TestSplitArchived(t *testing.T) {
	l := []api.Session{{ID: "a"}, {ID: "old", Archived: true}, {ID: "b"}, {ID: "older", Archived: true}}
	live, archived := SplitArchived(l)
	if len(live) != 2 || live[0].ID != "a" || live[1].ID != "b" {
		t.Fatalf("live %v", live)
	}
	if len(archived) != 2 || archived[0].ID != "old" || archived[1].ID != "older" {
		t.Fatalf("archived %v", archived)
	}
	// None archived: an empty part, not null (a page takes null as no list).
	if _, a := SplitArchived(l[:1]); a == nil {
		t.Fatal("archived nil")
	}
}
