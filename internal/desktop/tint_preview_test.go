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
	for _, tint := range []string{"ink", "wave", "blue", "yellow"} {
		for _, night := range []bool{false, true} {
			pal := railDay
			if night {
				pal = railNight
			}
			m := &mainWin{panes: map[string]*pane{}}
			r := &railState{items: []railItem{
				{url: "https://a.example", label: "a", letter: "A", loggedIn: true},
				{url: "https://b.example", label: "b", letter: "B", loggedIn: true},
			}, pal: pal, zoom: 1, shown: "https://a.example", hubOpen: true, tint: tint}
			tt := mui.NewTester(func(c *mui.Context) {
				mui.Row(c).Fill().Background(pal.bg).Children(func() { m.railView(c, &ui{}, r, false) })
			}, 90, 420)
			tt.SetDark(night)
			tt.Frame()
			f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("rail-%s-%v.png", tint, night)))
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}
