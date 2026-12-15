package desktop

import (
	"cmp"
	"encoding/json"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/kumoSleeping/iridium/internal/api"
)

const approveW, approveH = 360, 212

// A corner card is independent of the server's web page. Its actions refer only to the
// current item; the app looks up the decision options again before sending one.
type cornerCard struct {
	key      requestKey
	request  trayRequest
	Title    string      `json:"title"`
	Node     string      `json:"node"`
	NodeFace string      `json:"nodeFace,omitempty"`
	Agent    string      `json:"agent,omitempty"`
	Color    api.Color   `json:"color,omitempty"`
	Row      api.SideRow `json:"row"`
	Text     string      `json:"text"`
	Quick    bool        `json:"quick,omitempty"`
	Waiting  bool        `json:"waiting,omitempty"`
}

// cards takes a complete snapshot, including the empty one when the last request is gone.
// Never infer the owner of a request from the channel's latest speaker.
func (s *sideState) cards(server Server) []cornerCard {
	addr := server.URL
	at := s.sides[addr]
	node := cmp.Or(at.Side.NodeName, serverName(server))
	var cards []cornerCard
	for _, r := range at.Side.Requests {
		req := trayRequest{SideRequest: r, address: addr, server: node}
		row := api.SideRow{Title: r.Agent, Agent: r.Harness, Face: r.Face}
		if row.Face == "" && row.Agent == "" {
			for _, ch := range at.Side.Needs {
				if ch.ID == r.Channel {
					row = ch
					break
				}
			}
		}
		agent := r.Agent
		if r.NodeName != "" && agent != "" {
			agent = r.NodeName + "/" + agent
		}
		cards = append(cards, cornerCard{
			key: requestKey{addr, r.ID}, request: req,
			Title: cmp.Or(r.Name, r.Agent, node), Agent: agent, Color: r.Color,
			Node: node, NodeFace: server.Face, Row: row,
			Text: cmp.Or(req.description(), say("需要确认")), Quick: r.Allow != "" && r.Deny != "",
		})
	}
	for _, row := range at.Side.Needs {
		if row.Needs == "" || !row.NeedsMe {
			continue
		}
		card := cornerCard{
			key: requestKey{addr, "wait:" + row.ID + ":" + row.Needs}, Waiting: true,
			Title: row.Title, Node: node, NodeFace: server.Face, Row: row, Text: row.Needs,
		}
		if row.Last != nil {
			card.Agent, card.Color = row.Last.Nick, row.Last.Color
		}
		cards = append(cards, card)
	}
	return cards
}

// Each card comes up once per pending request, even across unrelated side updates.
// The first snapshot's old channel notes are already in the Inbox.
type approvalQueue struct {
	mu      sync.Mutex
	seen    map[string]map[string]bool
	pending []cornerCard

	// Window, presentation and actions are confined to the UI thread.
	win          *mygo.Window
	shown        requestKey
	serial       int
	busy, failed bool
	replies      replyQueue
	detail       detailPane // the card's whole, beside it (noticedetail.go)
}

// note replaces one server's snapshot without disturbing the order of other servers.
func (q *approvalQueue) note(server string, cards []cornerCard, muted bool, focused map[string]bool) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.seen == nil {
		q.seen = make(map[string]map[string]bool)
	}
	seen := q.seen[server]
	now := make(map[string]bool, len(cards))
	live := make(map[string]cornerCard, len(cards))
	for _, card := range cards {
		id := card.key.id
		now[id] = true
		if !muted {
			live[id] = card
		}
	}
	q.seen[server] = now
	was := len(q.pending)
	showing := was > 0 && q.pending[0].key.server == server
	q.pending = slices.DeleteFunc(q.pending, func(c cornerCard) bool {
		_, ok := live[c.key.id]
		return c.key.server == server && !ok
	})
	for i, c := range q.pending {
		if c.key.server == server {
			q.pending[i] = live[c.key.id]
		}
	}
	for _, c := range cards {
		// A note already visible in the focused channel stays seen after focus moves.
		if muted || seen[c.key.id] || (c.Waiting && (seen == nil || focused[c.Row.ID])) {
			continue
		}
		q.pending = append(q.pending, c)
	}
	return was != len(q.pending) || showing
}

func (q *approvalQueue) front() (cornerCard, int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) == 0 {
		return cornerCard{}, 0
	}
	return q.pending[0], len(q.pending)
}

func (q *approvalQueue) dismiss(key requestKey) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) > 0 && q.pending[0].key == key {
		q.pending = slices.Delete(q.pending, 0, 1)
	}
}

// A disconnect retires the cards but is not a snapshot of cleared requests.
// Keep the watermark across reconnects, except when the login itself is gone.
func (u *ui) dropNotices(server string, removed bool) {
	q := &u.approving
	q.mu.Lock()
	if removed {
		delete(q.seen, server)
	}
	before := len(q.pending)
	q.pending = slices.DeleteFunc(q.pending, func(card cornerCard) bool { return card.key.server == server })
	changed := len(q.pending) != before
	q.mu.Unlock()
	if changed {
		mygo.RunOnMain(u.refreshApprovalWindow)
	}
}

func (u *ui) approvalsSaid(server string, c Config) {
	s := c.server(server)
	if s == nil {
		return
	}
	muted := c.DoNotDisturb || s.ApprovalReminder == "badge" || s.ApprovalReminder == "silent"
	u.side.Lock()
	if !u.side.sides[server].Up {
		u.side.Unlock()
		return
	}
	cards := u.side.cards(*s)
	u.side.Unlock()

	// Checking the focused page takes u.mu. Hold neither the side nor the queue lock here.
	focused := make(map[string]bool)
	for _, card := range cards {
		if card.Waiting && card.Row.ID != "" && u.focusedChannel(server, card.Row.ID) {
			focused[card.Row.ID] = true
		}
	}
	if u.approving.note(server, cards, muted, focused) {
		mygo.RunOnMain(u.refreshApprovalWindow)
	}
}

func (u *ui) applyReminderPolicy(c Config) {
	for _, s := range c.Servers {
		u.approvalsSaid(s.URL, c)
	}
}

func approveWindowOpts(x, y int) mygo.WindowOptions {
	return cornerWindowOpts("/#notice", x, y, approveW, approveH)
}

// cornerWindowOpts is a small window of the app's own page at hash: the corner card's and the
// detail's beside it, framed alike.
func cornerWindowOpts(hash string, x, y, w, h int) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title: "Iridium", URL: themed(hash), Page: pageOptions("", "", 0),
		Width: w, Height: h, X: x, Y: y,
		Hidden: true, DisableResize: true, AlwaysOnTop: true, DisableMaximize: true, DisableMinimize: true,
		Frameless: true, CornerRadius: 12, AutoHideMenuBar: true,
	}
}

// Keep the window hidden until the local page has drawn its first card. An empty
// snapshot always closes it, even if the page is still loading.
func (u *ui) refreshApprovalWindow() {
	q := &u.approving
	card, n := q.front()
	if n == 0 {
		u.closeDetail()
		if q.win != nil {
			q.win.Close()
		}
		return
	}
	if q.shown != card.key {
		q.serial++
		q.shown, q.busy, q.failed = card.key, false, false
	}
	if q.detail.win != nil && q.detail.key != card.key {
		u.closeDetail()
	}
	// Its detail fetched as it comes up, so that pressed it opens whole.
	u.detailAhead(card)
	if q.win == nil {
		x, y := approveCorner(approveW, approveH)
		win := mygo.NewWindow(approveWindowOpts(x, y))
		q.win = win
		u.guard(win.Page(), "")
		// A load failure must not block the remaining queue.
		expiry := time.AfterFunc(10*time.Second, func() {
			mygo.RunOnMain(func() {
				if q.win == win && !win.IsVisible() {
					win.Close()
				}
			})
		})
		win.OnShow(func() { expiry.Stop() })
		win.OnClosed(func() {
			expiry.Stop()
			if q.win == win {
				u.closeDetail()
				q.dismiss(q.shown)
				q.win, q.shown = nil, requestKey{}
				go mygo.RunOnMain(u.refreshApprovalWindow)
			}
		})
		return
	}
	u.side.Lock()
	card.Row = u.side.withFace(card.key.server, card.Row)
	u.side.Unlock()
	c, _ := loadConfig()
	q.replies.send(q.win.Page(), map[string]any{
		"notice": card, "serial": q.serial, "more": n - 1, "busy": q.busy, "failed": q.failed,
		"lang": c.Lang, "theme": cmp.Or(c.Theme, "auto"),
		// A note's countdown waits while its detail is open (noticedetail.go).
		"detail": q.detail.win != nil && q.detail.key == card.key,
	})
}

// Only the app's own notification window can operate the card it actually displayed.
func (u *ui) noticeAction(p *mygo.Page, raw string) {
	var a struct {
		Op     string
		Serial int
		Height int
	}
	if json.Unmarshal([]byte(raw), &a) != nil {
		return
	}
	mygo.RunOnMain(func() {
		q := &u.approving
		if q.win == nil || q.win.Page() != p {
			return
		}
		if a.Op == "hello" {
			u.refreshApprovalWindow()
			return
		}
		card, n := q.front()
		if n == 0 || card.key != q.shown || a.Serial != q.serial {
			return
		}
		switch a.Op {
		case "ready":
			h := min(approveH, max(136, a.Height))
			x, y := approveCorner(approveW, h)
			q.win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: approveW, Height: h})
			if !q.win.IsVisible() {
				q.win.ShowInactive()
			}
		case "ahead":
			u.detailAhead(card)
		case "detail":
			u.openDetail(card)
		case "open":
			u.noticeOpen(card)
		case "expire":
			// A note's 10 s are up; not while its detail is open.
			if q.detail.win != nil && q.detail.key == card.key {
				return
			}
			q.dismiss(card.key)
			u.refreshApprovalWindow()
		case "dismiss":
			q.dismiss(card.key)
			u.refreshApprovalWindow()
		case "allow", "deny":
			if q.busy || !card.Quick {
				return
			}
			q.busy, q.failed = true, false
			u.refreshApprovalWindow()
			u.decideRequest(card.request, a.Op == "allow", func(err error) {
				mygo.RunOnMain(func() {
					if q.serial == a.Serial && q.win != nil {
						q.busy, q.failed = false, err != nil
						u.refreshApprovalWindow()
					}
				})
			})
		}
	})
}

// noticeOpen retires the card and opens what it is about: its channel, or the server's page of
// requests.
func (u *ui) noticeOpen(card cornerCard) {
	u.approving.dismiss(card.key)
	u.refreshApprovalWindow()
	if card.Waiting {
		go u.openRow(card.key.server, card.Row.ID, "")
	} else {
		go u.openRequest(card.request)
	}
}

// approveCorner places a w by h window in the notification corner of the primary display work area.
func approveCorner(w, h int) (x, y int) {
	wa := mygo.Screen.PrimaryDisplay().WorkArea
	if wa.Width <= 0 || wa.Height <= 0 {
		return 0, 0
	}
	return cornerIn(wa, w, h, runtime.GOOS)
}

func cornerIn(wa mygo.Rectangle, w, h int, goos string) (x, y int) {
	const gap = 12
	x = wa.X + wa.Width - w - gap
	y = wa.Y + gap
	if goos == "windows" {
		y = wa.Y + wa.Height - h - gap
	}
	return max(x, wa.X), max(y, wa.Y)
}
