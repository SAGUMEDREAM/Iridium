package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	mui "github.com/egoist/mygo/ui"
)

// railTester draws m's rail of items alone, 400 by 600.
func railTester(m *mainWin, u *ui, items ...railItem) *mui.Tester {
	r := &railState{items: items, pal: railDay, zoom: 1}
	return mui.NewTester(func(c *mui.Context) {
		mui.Row(c).Fill().Children(func() { m.railView(c, u, r) })
	}, 400, 600)
}

// An icon dragged out of the rail and let go outside the window opens another window on it
// (kumo #185); let go inside, on nothing, nothing opens. Its menu has no 在新窗口打开 any more.
func TestRailTearOut(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	var torn []string
	m := &mainWin{panes: map[string]*pane{}, torn: func(a string, _ mui.Point) { torn = append(torn, a) }}
	u := &ui{}
	tt := railTester(m, u,
		railItem{url: "https://a.example", label: "a", letter: "A", loggedIn: true},
		railItem{url: "https://b.example", label: "b", letter: "B", loggedIn: true})
	tt.Frame()
	a, ok := tt.Find("a")
	if !ok {
		t.Fatalf("no icon: %v", tt.Texts())
	}
	drag := func(x, y float32) {
		tt.Press(a.X+10, a.Y+10)
		tt.Move(a.X+30, a.Y+30)
		tt.Move(x, y)
		tt.Release(x, y)
		tt.Frame()
		tt.Frame()
	}
	drag(300, 500) // inside, on nothing
	if len(torn) != 0 {
		t.Fatalf("let go inside: %v", torn)
	}
	drag(600, 200) // past the right edge
	if !slices.Equal(torn, []string{"https://a.example"}) {
		t.Fatalf("let go outside: %v", torn)
	}
	if err := tt.RightClick("a"); err != nil {
		t.Fatal(err)
	}
	if menu := strings.Join(tt.Menu(), "|"); !strings.Contains(menu, say("改名")) || strings.Contains(menu, say("在新窗口打开")) || strings.Contains(menu, say("合回主窗口")) {
		t.Fatalf("menu: %s", menu)
	}
}

// Windows of one Iridium alone are gone: what an app of before kept open (away) is dropped from
// its file, those Iridiums in the window with the rail as any other.
func TestAwayDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.json")
	t.Setenv("IR_APP_CONFIG", path)
	old := `{"servers":[{"url":"https://a.example"}],"away":[{"url":"https://a.example","frame":{"X":1,"Y":2,"W":800,"H":600}}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := updateConfig(func(c *Config) {}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "away") {
		t.Fatalf("kept: %s", b)
	}
}
