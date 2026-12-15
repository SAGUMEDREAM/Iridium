package desktop

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/kumoSleeping/iridium/internal/api"
)

// A corner card pressed opens its detail in a second small window beside it, to its left (kumo
// #198): the whole of a session's ask, drawn by the page's own card of it (web/src/chat/askcard.tsx
// in web/src/appwin/detail.tsx), every option of it pressable there, 打开频道 last; a channel's
// note whole. It closes with the card: answered, gone, or its window closed. A confirmation
// (credentials, pairing, invites: confirms.tsx, bound to the page's own data) opens the server's
// page of requests as before.

const detailW, detailMaxH, detailGap = 420, 560, 8

// noticeDetail is what the detail window draws. Kind: "ask" (Ask, as the session's panel has
// it, and the session's Cwd), "note" (Text, a channel's note for this person); "" none drawn
// there: pressed, the card opens what it is about as before.
type noticeDetail struct {
	Kind string   `json:"kind"`
	Ask  *api.Ask `json:"ask,omitempty"`
	Cwd  string   `json:"cwd,omitempty"`
	Text string   `json:"text,omitempty"`
}

// detailPane: the UI thread's alone, as the corner card's window is.
type detailPane struct {
	win    *mygo.Window
	key    requestKey // the card the window is for
	serial int
	busy   bool
	failed bool
	// ahead: the detail of the card at aheadKey, fetched as it came up (nil: not yet).
	aheadKey requestKey
	ahead    *noticeDetail
	fetching bool
}

// fetchDetail reads the whole of a card with the login of the app's stream: an ask's own from
// its session's state (GET sessions/{id}: the ask's card id is the request's).
func fetchDetail(ctx context.Context, client *http.Client, cookie string, card cornerCard) (noticeDetail, error) {
	if card.Waiting {
		return noticeDetail{Kind: "note", Text: card.Text}, nil
	}
	r := card.request
	if !detailed(card) {
		return noticeDetail{}, nil
	}
	var st api.SessionState
	if err := desktopJSON(ctx, client, http.MethodGet, r.address+"/v1/internal/sessions/"+url.PathEscape(r.Session), cookie, nil, nil, &st); err != nil {
		return noticeDetail{}, err
	}
	for _, a := range st.Asks {
		if a.Card != nil && a.Card.ID == r.ID {
			return noticeDetail{Kind: "ask", Ask: &a, Cwd: st.Cwd}, nil
		}
	}
	return noticeDetail{}, nil
}

// detailed says whether card has a detail to draw: a channel's note, a session's ask.
func detailed(card cornerCard) bool {
	return card.Waiting || card.request.Kind == api.NeedAsk && card.request.Session != ""
}

// detailAhead fetches card's detail unless it is had or on its way.
func (u *ui) detailAhead(card cornerCard) {
	d := &u.approving.detail
	if !detailed(card) || d.aheadKey == card.key && (d.ahead != nil || d.fetching) {
		return
	}
	d.aheadKey, d.ahead, d.fetching = card.key, nil, true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		got, err := fetchDetail(ctx, trayClient, u.cookies(card.key.server), card)
		cancel()
		mygo.RunOnMain(func() {
			if d.aheadKey != card.key {
				return
			}
			d.fetching = false
			if err != nil {
				appLog()("notice detail %s: %v", card.key.server, err)
				if d.win == nil || d.key != card.key {
					return // asked again as the card is pointed at or pressed
				}
			}
			d.ahead = &got
			u.drawDetail()
		})
	}()
}

// openDetail opens card's detail window, hidden till its page has drawn the card whole.
func (u *ui) openDetail(card cornerCard) {
	d := &u.approving.detail
	if d.win != nil && d.key == card.key {
		d.win.Focus()
		return
	}
	u.closeDetail()
	u.detailAhead(card)
	if !detailed(card) || d.aheadKey == card.key && d.ahead != nil && d.ahead.Kind == "" {
		u.noticeOpen(card)
		return
	}
	d.serial++
	d.key, d.busy, d.failed = card.key, false, false
	x, y := u.detailSpot(detailMaxH)
	win := mygo.NewWindow(cornerWindowOpts("/#detail", x, y, detailW, detailMaxH))
	d.win = win
	u.guard(win.Page(), "")
	u.refreshApprovalWindow() // the card stops counting down
	expiry := time.AfterFunc(10*time.Second, func() {
		mygo.RunOnMain(func() {
			if d.win == win && !win.IsVisible() {
				win.Close()
			}
		})
	})
	win.OnShow(func() { expiry.Stop() })
	win.OnClosed(func() {
		expiry.Stop()
		if d.win == win {
			d.win = nil
		}
		// The card, if still up, counts down again.
		go mygo.RunOnMain(func() {
			if u.approving.win != nil {
				u.refreshApprovalWindow()
			}
		})
	})
}

func (u *ui) closeDetail() {
	d := &u.approving.detail
	if d.win != nil {
		win := d.win
		d.win = nil
		win.Close()
	}
}

// drawDetail hands the detail window its card, once both are there.
func (u *ui) drawDetail() {
	q := &u.approving
	d := &q.detail
	if d.win == nil || d.aheadKey != d.key || d.ahead == nil {
		return
	}
	card, n := q.front()
	if n == 0 || card.key != d.key {
		u.closeDetail()
		return
	}
	if d.ahead.Kind == "" {
		u.closeDetail()
		u.noticeOpen(card)
		return
	}
	u.side.Lock()
	card.Row = u.side.withFace(card.key.server, card.Row)
	u.side.Unlock()
	c, _ := loadConfig()
	q.replies.send(d.win.Page(), map[string]any{
		"detail": d.ahead, "notice": card, "serial": d.serial,
		"busy": d.busy, "failed": d.failed, "lang": c.Lang, "theme": cmp.Or(c.Theme, "auto"),
	})
}

// detailSpot places the detail window, h high, beside the corner card's.
func (u *ui) detailSpot(h int) (x, y int) {
	wa := mygo.Screen.PrimaryDisplay().WorkArea
	var card mygo.Rectangle
	if u.approving.win != nil {
		card = u.approving.win.Bounds()
	}
	return besideIn(wa, card, detailW, h, runtime.GOOS)
}

// besideIn places a w by h window to the left of card (to its right where the screen has no
// room there), its top at the card's (its bottom, on Windows, where the card sits at the bottom
// of the screen), inside the work area wa.
func besideIn(wa, card mygo.Rectangle, w, h int, goos string) (x, y int) {
	x = card.X - detailGap - w
	if x < wa.X {
		x = card.X + card.Width + detailGap
	}
	y = card.Y
	if goos == "windows" {
		y = card.Y + card.Height - h
	}
	x = max(wa.X, min(x, wa.X+wa.Width-w))
	y = max(wa.Y, min(y, wa.Y+wa.Height-h))
	return x, y
}

// detailHeight is the window's height for a page h high: the whole of it, as the screen allows.
func detailHeight(h int) int {
	limit := detailMaxH
	if wa := mygo.Screen.PrimaryDisplay().WorkArea; wa.Height > 0 {
		limit = min(limit, wa.Height-24)
	}
	return max(120, min(h, limit))
}

// detailAction answers the detail window's page (web/src/appwin/detail.tsx).
func (u *ui) detailAction(p *mygo.Page, raw string) {
	var a struct {
		Op     string
		Serial int
		Height int
		ID     int            // an answer's, told back with how it went
		Reply  api.CardAnswer // the ask's answer
	}
	if json.Unmarshal([]byte(raw), &a) != nil {
		return
	}
	mygo.RunOnMain(func() {
		q := &u.approving
		d := &q.detail
		if d.win == nil || d.win.Page() != p {
			return
		}
		if a.Op == "hello" {
			u.drawDetail()
			return
		}
		card, n := q.front()
		if n == 0 || card.key != d.key || a.Serial != d.serial {
			return
		}
		switch a.Op {
		case "ready", "size":
			h := detailHeight(a.Height)
			x, y := u.detailSpot(h)
			d.win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: detailW, Height: h})
			if a.Op == "ready" && !d.win.IsVisible() {
				d.win.Show()
			}
		case "open":
			u.closeDetail()
			u.noticeOpen(card)
		case "dismiss":
			u.closeDetail()
		case "ask":
			if d.busy || card.Waiting {
				return
			}
			d.busy, d.failed = true, false
			go u.detailAnswer(p, card.request, a.ID, a.Serial, a.Reply)
		}
	})
}

// detailAnswer sends what the detail's card answered, the request still standing, and tells the
// page how it went.
func (u *ui) detailAnswer(p *mygo.Page, r trayRequest, id, serial int, reply api.CardAnswer) {
	err := errInteractive
	if now, ok := u.currentRequest(r.address, r.ID); ok && now.Kind == api.NeedAsk {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		err = sendCard(ctx, trayClient, u.cookies(r.address), now, reply)
		cancel()
	}
	if err != nil {
		appLog()("notice detail answer %s: %v", r.address, err)
	}
	mygo.RunOnMain(func() {
		d := &u.approving.detail
		told := map[string]any{"detailReply": id}
		if err != nil {
			told["error"] = err.Error()
		}
		u.approving.replies.send(p, told)
		if d.serial == serial {
			d.busy, d.failed = false, err != nil
			if d.failed {
				u.drawDetail()
			}
		}
	})
	if err == nil {
		// The card goes, and its detail with it (refreshApprovalWindow).
		u.requestDone(r)
	}
}
