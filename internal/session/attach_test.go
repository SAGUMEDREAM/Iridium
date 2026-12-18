package session

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
)

// The plugin of an agent's host on this computer attaches to a session of it (session.attach):
// shown with the session, replaced, taken away; a press of a button in it goes back to it (session.button, the
// agent's own id), and what it attached goes when it does. One at another machine's session, or a
// place of no shape, is let be; an app's is the caller's to tell.
func TestAttach(t *testing.T) {
	t.Parallel()
	const id = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	hub := &remote.Hub{Logf: t.Logf}
	r := newRig(t, func(_ *config.Config, o *Options) {
		o.Remote = hub
	})
	h := r.m.newHosted(meta{ID: id, Agent: api.AgentDsh, Cwd: r.cwd})
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	r.m.mu.Lock()
	r.m.hosted[id] = h
	r.m.mu.Unlock()
	h.show()
	x := startHolderAs(t, hub, []string{wire.CapAttach}, "this-pc")
	attach := func(session, place string, content any) {
		t.Helper()
		b, _ := json.Marshal(content)
		if err := x.conn.Notify(bg, "session.attach", wire.AttachParams{Session: session, Place: place, Content: b}); err != nil {
			t.Fatal(err)
		}
	}
	attach(id, "effort", map[string]string{"zh": `<button id="x.on">开</button>`, "en": `<button id="x.on">On</button>`})
	st := r.waitState(id, "attached", func(s *api.SessionState) bool { return len(s.Attached) == 1 })
	if a := st.Attached[0]; a.From != "m:m1" || a.Place != "effort" || a.Content["en"] != `<button id="x.on">On</button>` {
		t.Fatalf("attached: %+v", a)
	}
	attach(id, "effort", `<button id="x.on" pressed>On</button>`)
	r.waitState(id, "replaced", func(s *api.SessionState) bool {
		return len(s.Attached) == 1 && s.Attached[0].Content[""] == `<button id="x.on" pressed>On</button>`
	})
	attach("eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", "effort", "<b>x</b>") // not a session here
	attach(id, "Bad Place", "<b>x</b>")

	if _, err := r.m.Press(bg, id, FromMachine("m1"), "x.on", PressUser{ID: "local", Name: "本机"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "session.button", func() bool {
		ev := x.told()
		return len(ev) == 1 && strings.HasPrefix(ev[0], "session.button ") && strings.Contains(ev[0], `"session":"`+id+`","id":"x.on","user":{"id":"local","name":"本机"}`)
	})
	if app, err := r.m.Press(bg, id, FromApp("bot"), "y", PressUser{}); err != nil || app != "bot" {
		t.Errorf("an app's: %q %v", app, err)
	}
	if _, err := r.m.Press(bg, id, "z", "y", PressUser{}); !errors.Is(err, ErrBadRequest) {
		t.Errorf("from nowhere: %v", err)
	}

	// An app's beside it; limits.
	if err := r.m.Attach(id, FromApp("bot"), "menu", map[string]string{"": "<b>bot</b>"}); err != nil {
		t.Fatal(err)
	}
	if err := r.m.Attach(id, FromApp("bot"), "menu", map[string]string{"": strings.Repeat("x", maxAttachText+1)}); !errors.Is(err, ErrBadRequest) {
		t.Errorf("too long: %v", err)
	}
	for _, p := range []string{"a", "b", "c"} {
		if err := r.m.Attach(id, FromApp("bot"), p, map[string]string{"": "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.m.Attach(id, FromApp("bot"), "d", map[string]string{"": "x"}); !errors.Is(err, ErrBadRequest) {
		t.Errorf("a fifth: %v", err)
	}
	if st, _ = r.m.State(id); len(st.Attached) != 5 {
		t.Fatalf("attached: %+v", st.Attached)
	}

	// Empty takes it away; the executor gone, its own go.
	attach(id, "effort", nil)
	r.waitState(id, "taken away", func(s *api.SessionState) bool { return len(s.Attached) == 4 })
	attach(id, "effort", "<b>again</b>")
	r.waitState(id, "again", func(s *api.SessionState) bool { return len(s.Attached) == 5 })
	x.conn.Close()
	st = r.waitState(id, "gone with it", func(s *api.SessionState) bool { return len(s.Attached) == 4 })
	for _, a := range st.Attached {
		if a.From != "a:bot" {
			t.Errorf("left: %+v", a)
		}
	}
}
