package desktop

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/kumoSleeping/iridium/internal/api"
)

func TestTrayFlyoutPos(t *testing.T) {
	bottom := mygo.Rectangle{Width: 1920, Height: 1040}
	for _, tc := range []struct {
		name string
		wa   mygo.Rectangle
		pt   mygo.Point
		want mygo.Point
	}{
		{"bottom taskbar", bottom, mygo.Point{X: 1400, Y: 1060}, mygo.Point{X: 1240, Y: 788}},
		{"right edge", bottom, mygo.Point{X: 1900, Y: 1060}, mygo.Point{X: 1588, Y: 788}},
		{"tray overflow", bottom, mygo.Point{X: 1520, Y: 894}, mygo.Point{X: 1360, Y: 646}},
		{"near top", bottom, mygo.Point{X: 800, Y: 200}, mygo.Point{X: 640, Y: 208}},
		{"top taskbar", mygo.Rectangle{Y: 40, Width: 1920, Height: 1040}, mygo.Point{X: 800, Y: 20}, mygo.Point{X: 640, Y: 52}},
		{"left display", mygo.Rectangle{X: -1880, Y: -120, Width: 1880, Height: 1080}, mygo.Point{X: -1900, Y: 600}, mygo.Point{X: -1868, Y: 352}},
		{"small work area", mygo.Rectangle{X: 100, Y: 60, Width: 330, Height: 250}, mygo.Point{X: 400, Y: 320}, mygo.Point{X: 105, Y: 65}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := trayFlyoutPos(tc.pt, 320, 240, tc.wa); got != tc.want {
				t.Errorf("trayFlyoutPos = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildTrayPanelAndFlyoutOpts(t *testing.T) {
	c := Config{
		Theme:   "light",
		Current: "https://b.example",
		Servers: []Server{
			{URL: "http://127.0.0.1:7810", Local: true},
			{URL: "https://b.example", Title: "Beta", LoggedIn: true},
			{URL: "https://c.example", Title: "Gamma", LoggedIn: false},
		},
	}
	u := &ui{
		lamps: map[string]railLamps{
			"https://b.example": {Running: true, Asks: 2, Unread: true},
		},
		side: sideState{sides: map[string]sideAt{
			"https://b.example": {
				Up: true,
				Side: api.Side{
					Requests: []api.SideRequest{{ID: "ask:s1:r1", Kind: api.NeedAsk, Name: "dev", Summary: "Run tests", Allow: "allow", Deny: "deny"}},
				},
			},
		}},
		todo: trayTodoState{n: 3},
	}
	st := u.buildTrayPanel(c)
	if !st.localOn || st.todo != 3 || len(st.requests) != 1 || st.requests[0].ID != "ask:s1:r1" {
		t.Fatalf("header/todo/requests state: localOn=%v todo=%d requests=%+v", st.localOn, st.todo, st.requests)
	}
	if len(st.servers) != 3 {
		t.Fatalf("servers count: %d", len(st.servers))
	}
	if !st.servers[0].local || st.servers[1].url != "https://b.example" || !st.servers[1].active || !st.servers[1].running || st.servers[1].asks != 2 || st.servers[2].loggedIn {
		t.Fatalf("server rows: %+v", st.servers)
	}

	c.NoServer = true
	stopped := u.buildTrayPanel(c)
	if stopped.localOn || stopped.localStatus != "已停止" {
		t.Fatalf("stopped local state: localOn=%v status=%q", stopped.localOn, stopped.localStatus)
	}

	opts := trayFlyoutOpts(nil, nil)
	if opts.MinWidth != 320 || opts.MaxWidth != 320 || !opts.FitContent || opts.CornerRadius != 12 {
		t.Fatalf("flyout opts: %+v", opts)
	}
}
