package desktop

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/kumoSleeping/iridium/internal/api"
)

// A snapshot with no requests omits the field on the wire. It must retire the active
// card and advance to the next server, even when no local button was pressed.
func TestApprovalsQueue(t *testing.T) {
	const a, b = "https://a.example", "https://b.example"
	var q approvalQueue
	s := sideState{sides: map[string]sideAt{}}
	send := func(addr string, side api.Side, muted bool) {
		t.Helper()
		raw, err := json.Marshal(side)
		if err != nil {
			t.Fatal(err)
		}
		var snapshot api.Side
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			t.Fatal(err)
		}
		s.sides[addr] = sideAt{Up: true, Side: snapshot}
		q.note(addr, s.cards(Server{URL: addr}), muted)
	}
	first := api.Side{Requests: []api.SideRequest{{ID: "a1", Allow: "allow", Deny: "deny"}}}
	second := api.Side{Requests: []api.SideRequest{{ID: "b1"}}}
	send(a, first, false)
	send(a, first, false)
	send(b, second, false)
	card, n := q.front()
	if n != 2 || card.key.server != a || !card.Quick {
		t.Fatalf("first: %+v (%d)", card, n)
	}
	send(a, api.Side{}, false)
	q.dismiss(card.key) // delayed click from the retired card
	if next, n := q.front(); n != 1 || next.key.server != b || next.Quick {
		t.Fatalf("next: %+v (%d)", next, n)
	}
	send(b, second, true)
	send(b, second, false)
	if _, n := q.front(); n != 0 {
		t.Fatal("a muted request resurfaced")
	}
}

func TestTargetedChannelNotifications(t *testing.T) {
	const addr = "https://a.example"
	server := Server{URL: addr, Title: "Local alias"}
	var q approvalQueue
	var s sideState
	send := func(rows ...api.SideRow) {
		s.sides = map[string]sideAt{addr: {Up: true, Side: api.Side{NodeName: "Node A", Needs: rows}}}
		q.note(addr, s.cards(server), false)
	}
	old := api.SideRow{ID: "one", Needs: "old", NeedsMe: true}
	send(old)
	other := api.SideRow{ID: "two", Needs: "for someone else", At: "me", Mine: true}
	send(old, other)
	if _, n := q.front(); n != 0 {
		t.Fatal("backlog or someone else's note produced a card")
	}
	mine := api.SideRow{ID: "three", Needs: "reply", NeedsMe: true, Last: &api.LastSaid{Nick: "Hana", Color: api.ColorBlue}}
	send(old, other, mine)
	card, n := q.front()
	if n != 1 || !card.Waiting || card.Node != "Node A" || card.Row.ID != "three" || card.Color != api.ColorBlue || card.Text != "reply" {
		t.Fatalf("card: %+v", card)
	}
	q.dismiss(card.key)
	send(mine)
	if _, n := q.front(); n != 0 {
		t.Fatal("dismissed note repeated")
	}
	send()
	send(mine)
	if _, n := q.front(); n != 1 {
		t.Fatal("a new request with the same words should notify again")
	}
}

func TestApprovalCorner(t *testing.T) {
	wa := mygo.Rectangle{X: 0, Y: 25, Width: 1440, Height: 875}
	if x, y := cornerIn(wa, approveW, approveH, "darwin"); x != 1068 || y != 37 {
		t.Errorf("a Mac's: %d %d", x, y)
	}
	if x, y := cornerIn(mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}, approveW, approveH, "windows"); x != 1548 || y != 816 {
		t.Errorf("Windows': %d %d", x, y)
	}
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	opts := approveWindowOpts(10, 20)
	if !opts.Hidden || !opts.AlwaysOnTop || !opts.DisableResize {
		t.Fatal("a notification must start hidden and stay above other windows")
	}
}
