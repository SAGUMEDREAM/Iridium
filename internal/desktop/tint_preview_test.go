package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	mui "github.com/egoist/mygo/ui"
)

// TINT_PNG=dir: the rail in each 颜色, day and night, the Iridium "a" shown, the inbox open.
func TestTintPreview(t *testing.T) {
	dir := os.Getenv("TINT_PNG")
	if dir == "" {
		t.Skip("TINT_PNG unset")
	}
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	for _, tint := range []string{"ink", "wave", "blue", "yellow", "ink+red"} {
		rim := ""
		if tint == "ink+red" {
			tint, rim = "ink", "red"
		}
		for _, night := range []bool{false, true} {
			pal := railDay
			if night {
				pal = railNight
			}
			m := &mainWin{panes: map[string]*pane{}}
			r := &railState{items: []railItem{
				{url: "https://a.example", label: "a", letter: "A", loggedIn: true},
				{url: "https://b.example", label: "b", letter: "B", loggedIn: true},
			}, pal: pal, zoom: 1, shown: "https://a.example", hubOpen: true, tint: tint, frame: rim}
			tt := mui.NewTester(func(c *mui.Context) {
				// As the window's root lays it out (rail.go drawIn): the rail as tall as the window.
				mui.Row(c).Fill().AlignItems(mui.Stretch).Background(pal.paper).Children(func() { m.railView(c, &ui{}, r, false) })
			}, 90, 420)
			tt.SetDark(night)
			tt.Frame()
			f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("rail-%s%s-%v.png", tint, rim, night)))
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}
