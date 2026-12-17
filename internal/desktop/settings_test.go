package desktop

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/computer/join"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
)

// Upgrading the window must neither grant broader permissions via Link
// nor disconnect a CLI join made independently of the window.
func TestWindowAndCLIJoins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.json")
	t.Setenv("IR_APP_CONFIG", path)
	const old = `{"servers":[
  {"url":"https://window.example","loggedIn":true,"noShell":true,"roots":["/project"]},
  {"url":"https://cli.example","loggedIn":true,"asked":42},
  {"url":"https://service.example"}
 ],"imported":["https://service.example"]}`
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := updateConfig(func(c *Config) { c.add("https://new.example") }); err != nil {
		t.Fatal(err)
	}
	if got := Joined(); len(got) != 2 || got[0] != "https://cli.example" || got[1] != "https://service.example" {
		t.Fatalf("CLI joins: %v", got)
	}
	c, err := loadConfig()
	if err != nil || !c.server("https://window.example").LoggedIn {
		t.Fatalf("lost desktop login: %v", err)
	}
}

func TestSettings(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	t.Setenv("IRIDIUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	// Nothing runs till asked for: no Iridium of its own, nothing joined.
	if !Fresh() || ServerOn() || Needed() {
		t.Fatal("fresh settings: something on")
	}
	if err := SetServer(true); err != nil || !ServerOn() || !Needed() {
		t.Fatalf("server on: %v", err)
	}
	if c, _ := loadConfig(); c.local() == nil || c.current() != c.local().URL {
		t.Fatalf("server on: not in the list, shown: %+v", c)
	}
	SetServer(false)
	if Needed() {
		t.Fatal("server off, nothing joined: still needed")
	}
	tm, _ := ParseTerms([]string{"a.example", "https://b.example"}, "nas", "", true)
	if err := Join(tm); err != nil || !Needed() {
		t.Fatal(err)
	}
	if got := Joined(); len(got) != 2 || got[0] != "https://a.example" {
		t.Fatalf("joined %q", got)
	}
	if err := Leave("a.example"); err != nil {
		t.Fatal(err)
	}
	if got := Joined(); len(got) != 1 || got[0] != "https://b.example" {
		t.Fatalf("after leave %q", got)
	}
	if Leave("c.example") == nil {
		t.Fatal("left one never joined")
	}
	SetServer(false)
	c, _ := loadConfig()
	if b := c.server("https://b.example"); ServerOn() || c.Name != "" || b.Computer != "nas" || b.computerName() != "nas" || !b.NoShell {
		t.Fatalf("settings %+v", c)
	}
	// The runtime joins neither this computer's own nor those left.
	if j := joinsOf(c); len(j.Servers) != 2 || j.Servers[0].Local {
		t.Fatalf("joinsOf %+v", j.Servers)
	}
}

// The one name of before (Config.Name) is each Iridium's own once read, none of this computer's
// own Iridium, a name of its own kept; written again, it is gone. None: the host name.
func TestNameMigrated(t *testing.T) {
	p := filepath.Join(t.TempDir(), "app.json")
	t.Setenv("IR_APP_CONFIG", p)
	old := `{"name":"nas","servers":[{"url":"http://127.0.0.1:7810","local":true},{"url":"https://a.example"},{"url":"https://b.example","computer":"box"}]}`
	if err := os.WriteFile(p, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := loadConfig()
	if err != nil || c.Name != "" || c.Servers[0].Computer != "" || c.Servers[1].Computer != "nas" || c.Servers[2].Computer != "box" {
		t.Fatalf("read: %v %+v", err, c)
	}
	if _, err := updateConfig(func(c *Config) { c.add("https://c.example") }); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	var raw map[string]any
	if json.Unmarshal(b, &raw) != nil || raw["name"] != nil {
		t.Fatalf("written: %s", b)
	}
	c, _ = loadConfig()
	if c.server("https://a.example").Computer != "nas" || c.server("https://c.example").computerName() != join.MachineName() {
		t.Fatalf("again: %+v", c.Servers)
	}
}

// A request goes to the window as a file and its answer comes back; with no window, no.
func TestAskWindow(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	items := []executor.Item{{Kind: "shell"}, {Kind: "folder", Value: "/x"}}
	if got := askWindow(context.Background(), "s", "by", items); got[0] || got[1] {
		t.Fatal("no window, yet allowed")
	}
	w := &Record{Kind: "window"}
	w.save(nil)
	defer w.remove()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go answerAsks(ctx, func(_ context.Context, server, by string, it []executor.Item) []bool {
		return []bool{server == "s" && by == "by", it[1].Value == "/x"}
	})
	got := askWindow(ctx, "s", "by", items)
	if !got[0] || !got[1] {
		t.Fatalf("answer %v", got)
	}
	d, _ := runDir()
	ents, _ := os.ReadDir(d)
	for _, e := range ents {
		if e.Name() != filepath.Base(d) && filepath.Ext(e.Name()) == ".json" {
			var r Record
			if b, _ := os.ReadFile(filepath.Join(d, e.Name())); json.Unmarshal(b, &r) != nil || r.Kind != "window" {
				t.Errorf("left behind: %s", e.Name())
			}
		}
	}
}
