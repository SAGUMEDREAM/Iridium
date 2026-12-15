package desktop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo"
	"github.com/kumoSleeping/iridium/internal/api"
)

// The detail sits left of the corner card, flips right where the screen has no room, and stays
// on the work area; on Windows its bottom is the card's.
func TestDetailBeside(t *testing.T) {
	wa := mygo.Rectangle{X: 0, Y: 25, Width: 1440, Height: 875}
	card := mygo.Rectangle{X: 1068, Y: 37, Width: approveW, Height: 180}
	if x, y := besideIn(wa, card, detailW, 300, "darwin"); x != 1068-detailGap-detailW || y != 37 {
		t.Errorf("left of a Mac's card: %d %d", x, y)
	}
	win := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}
	low := mygo.Rectangle{X: 1548, Y: 816, Width: approveW, Height: 212}
	if x, y := besideIn(win, low, detailW, 500, "windows"); x != 1548-detailGap-detailW || y != 816+212-500 {
		t.Errorf("Windows': %d %d", x, y)
	}
	// A card at the screen's left edge (a narrow screen): the detail on its right.
	edge := mygo.Rectangle{X: 10, Y: 37, Width: approveW, Height: 180}
	if x, _ := besideIn(wa, edge, detailW, 300, "linux"); x != 10+approveW+detailGap {
		t.Errorf("flipped: %d", x)
	}
	// Taller than the room under the card: pulled up onto the screen.
	if _, y := besideIn(wa, card, detailW, 870, "darwin"); y != 25+875-870 {
		t.Errorf("clamped: %d", y)
	}
}

// A session's ask is read whole from its session's state; a note is the card's own words; a
// confirmation has no detail here.
func TestFetchDetail(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.EscapedPath()
		_ = json.NewEncoder(w).Encode(api.SessionState{
			Session: api.Session{ID: "n/s1", Cwd: "/srv"},
			Asks: []api.Ask{
				{RequestID: "r0", Kind: "permission", Card: &api.Card{ID: "ask:n/s1:r0"}},
				{RequestID: "r1", Kind: "permission", Tool: "Bash", Input: map[string]any{"command": "make deploy"}, Card: &api.Card{ID: "ask:n/s1:r1"}},
			},
		})
	}))
	defer srv.Close()
	ctx := context.Background()
	card := cornerCard{request: trayRequest{SideRequest: api.SideRequest{ID: "ask:n/s1:r1", Kind: api.NeedAsk, Session: "n/s1"}, address: srv.URL}}
	got, err := fetchDetail(ctx, srv.Client(), "", card)
	if err != nil || got.Kind != "ask" || got.Ask.RequestID != "r1" || got.Cwd != "/srv" {
		t.Fatalf("ask: %+v %v", got, err)
	}
	if asked != "/v1/internal/sessions/n%2Fs1" {
		t.Errorf("asked %s", asked)
	}
	gone := card
	gone.request.ID = "ask:n/s1:r9"
	if got, err := fetchDetail(ctx, srv.Client(), "", gone); err != nil || got.Kind != "" {
		t.Errorf("an ask gone: %+v %v", got, err)
	}
	if got, _ := fetchDetail(ctx, srv.Client(), "", cornerCard{Waiting: true, Text: "看一下这份长长的说明"}); got.Kind != "note" || got.Text != "看一下这份长长的说明" {
		t.Errorf("note: %+v", got)
	}
	secret := cornerCard{request: trayRequest{SideRequest: api.SideRequest{ID: "n1", Kind: api.NeedSecretSet}, address: srv.URL}}
	if detailed(secret) {
		t.Error("a confirmation has no detail here")
	}
}

// An ask's answer from the detail goes to its card as the login of the app's stream: a
// question's choices and own words, a far session's channel.
func TestSendCard(t *testing.T) {
	var body map[string]any
	var user string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/internal/me":
			_ = json.NewEncoder(w).Encode(api.Me{App: "ir", Login: "L1"})
		case "/v1/internal/button":
			user = r.Header.Get("Satori-User-ID")
			_ = json.NewDecoder(r.Body).Decode(&body)
			_, _ = w.Write([]byte("{}"))
		}
	}))
	defer srv.Close()
	r := trayRequest{SideRequest: api.SideRequest{ID: "ask:n/s1:r2", Kind: api.NeedAsk, Session: "n/s1"}, address: srv.URL}
	err := sendCard(context.Background(), srv.Client(), "", r, api.CardAnswer{Choices: []string{"0.1"}, Words: []string{"", "mine"}})
	if err != nil || user != "L1" || body["id"] != "ask:n/s1:r2" || body["channel_id"] != "n/s1" || body["option"] != nil {
		t.Fatalf("%v %s %v", err, user, body)
	}
	if c, _ := body["choices"].([]any); len(c) != 1 || c[0] != "0.1" {
		t.Errorf("choices %v", body["choices"])
	}
	if w, _ := body["words"].([]any); len(w) != 2 || w[1] != "mine" {
		t.Errorf("words %v", body["words"])
	}
}
