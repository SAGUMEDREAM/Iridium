package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/hub"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/store/storetest"
	"github.com/kumoSleeping/iridium/internal/testagent"
	"github.com/kumoSleeping/iridium/internal/webapp"
)

// restartRig is an Iridium run again and again on the same state: its agents' processes (held)
// going on between runs, as a restart of iridium serve leaves them.
type restartRig struct {
	t    *testing.T
	cfg  config.Config
	st   *store.Store
	l    *platform.Direct
	work string
}

func newRestartRig(t *testing.T) *restartRig {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	os.MkdirAll(bin, 0o700)
	cfg := config.Default()
	cfg.Listen = "127.0.0.1:0"
	cfg.StateDir = filepath.Join(root, "state")
	cfg.Socket = filepath.Join(root, "run", "ir.sock")
	cfg.ClaudeHome = filepath.Join(root, "claude")
	cfg.Programs = testagent.Programs(t, bin)
	cfg.Public.Origin = "https://ir.example.com"
	os.MkdirAll(cfg.StateDir, 0o700)
	st, err := store.Open(storetest.Seeded(t, filepath.Join(cfg.StateDir, "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	work := filepath.Join(root, "work")
	os.MkdirAll(work, 0o700)
	r := &restartRig{t: t, cfg: cfg, st: st, l: &platform.Direct{}, work: work}
	t.Cleanup(func() { testagent.KillAll(r.l, "iridium-test-") })
	return r
}

// up runs Iridium on the rig's state: a live to call it, and how to stop it.
func (r *restartRig) up() (*live, func()) {
	t := r.t
	h := hub.New()
	var srv *Server
	m, err := session.New(session.Options{Config: r.cfg, Store: r.st, Hub: h, Launcher: r.l, Exe: os.Args[0], UnitPrefix: "iridium-test-", Logf: t.Logf, Poll: 10 * time.Millisecond, ReadEvery: 20 * time.Millisecond, Tag: func(id string) string { return srv.Tag(id) }})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	srv = New(r.cfg, m, h, t.Logf)
	srv.relay.RequireTurnMark = false // The restart fixture echoes messages without calling ir, as in start.
	srv.ch.GiveName = testNames(srv)
	logInHere(t, srv)
	tcp, unix, err := srv.Listen()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, tcp, unix) }()
	sock := &http.Client{Timeout: 20 * time.Second, Transport: loggedIn{state: r.cfg.StatePath(), socket: true, rt: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", r.cfg.SocketPath())
	}}}}
	l := &live{t: t, s: srv, cfg: r.cfg, work: r.work, base: "http://" + tcp.Addr().String(), web: stateClient(r.cfg.StatePath()), sock: sock}
	stop := sync.OnceFunc(func() { cancel(); <-done; srv.Close(); m.Close() })
	t.Cleanup(stop)
	return l, stop
}

// asWeb is method path (/v1/…) by login of this node on l: the status, the answer into out.
func asWeb(l *live, login, method, path string, body, out any) int {
	l.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, l.base+path, rd)
	req.Header.Set("Authorization", "Bearer "+l.s.webToken)
	req.Header.Set(HeaderLogin, login)
	req.Header.Set(satori.HeaderPlatform, l.s.self)
	resp, err := l.web.Do(req)
	if err != nil {
		l.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if out != nil {
		json.Unmarshal(raw, out)
	}
	return resp.StatusCode
}

// Whose turn it is outlives a restart while the turn goes on (origin.go): a guest's own open
// question is still its own after one restart and after two, and it answers it then; a non-guest
// one's turn in a channel shared with the guest still acts as not a guest; once a turn is over
// nothing of it is kept, and a turn with none kept in such a channel counts as a guest's.
func TestOriginAcrossRestarts(t *testing.T) {
	t.Parallel()
	r := newRestartRig(t)
	l, stop := r.up()
	a := l.create(200, "socket", api.NewSession{Cwd: atHost(r.work)})
	var ms api.ChannelMembers
	l.want(200, "socket", "POST", "/v1/internal/channels/"+a+"/members", api.NewMember{Agent: api.AgentClaude}, &ms)
	agent := ""
	for _, m := range ms.Members {
		if m.Session != "" {
			agent = m.Session
		}
	}
	l.want(200, "socket", "PUT", "/v1/internal/channels/"+a+"/people", api.People{People: []string{l.s.self + "/*"}}, nil)
	kumo := l.addPanel("kumo")
	info, err := l.s.gate().CreateWebLogin("guest")
	if err != nil {
		t.Fatal(err)
	}
	l.s.joined(webapp.Joined{Endpoint: info})
	guest := info.ID
	l.nameLogin(a, guest)
	nick := "@" + l.s.ch.Name(agent)
	asked := func(l *live) api.Ask {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if st, err := l.s.m.State(agent); err == nil && len(st.Asks) > 0 {
				return st.Asks[0]
			}
			if time.Now().After(end) {
				t.Fatal("no ask")
			}
		}
	}
	idle := func(l *live) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if st, err := l.s.m.State(agent); err == nil && len(st.Asks) == 0 && st.Status == api.StatusIdle && len(st.Queue) == 0 {
				return
			}
			if time.Now().After(end) {
				st, _ := l.s.m.State(agent)
				t.Fatalf("not idle: %s asks %d queue %d", st.Status, len(st.Asks), len(st.Queue))
			}
		}
	}
	// Back after a restart: past the replayed output and the new handshake (an ask answered before
	// it is told open again by it: TestRestartOverHTTP waits the same), the ask there again.
	back := func(l *live) {
		t.Helper()
		time.Sleep(300 * time.Millisecond)
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if st, err := l.s.m.State(agent); err == nil && st.Live && len(st.Asks) == 1 && st.Asks[0].Card != nil {
				return
			}
			if time.Now().After(end) {
				t.Fatal("the ask not back")
			}
		}
	}
	hers := func(l *live) bool {
		t.Helper()
		var ns api.Needs
		asWeb(l, guest, "GET", "/v1/internal/needs", nil, &ns)
		return len(ns.Pending) == 1 && ns.Pending[0].Session == agent
	}

	// Her own question, across two restarts: hers, and answered by her.
	if code := asWeb(l, guest, "POST", "/v1/message.create", map[string]any{"channel_id": a, "content": nick + " please QUESTION"}, nil); code != 200 {
		t.Fatalf("said: %d", code)
	}
	q := asked(l)
	if !hers(l) {
		t.Fatal("her question not hers")
	}
	for range 2 {
		stop()
		l, stop = r.up()
		back(l)
		if !hers(l) {
			o, _ := l.s.originOf(agent)
			t.Fatalf("her question not hers after a restart (the turn's: %+v)", o)
		}
	}
	for _, b := range []string{"#0.1", "#1.0", "#submit"} {
		if code := asWeb(l, guest, "POST", "/v1/internal/button", map[string]any{"id": "ask:" + agent + ":" + q.RequestID + b}, nil); code != 200 {
			t.Fatalf("she answers it after two restarts (%s): %d", b, code)
		}
	}
	idle(l)
	for end := time.Now().Add(10 * time.Second); r.st.Kept(originKey(agent)) != "" || r.st.Kept(askOriginKey(agent, q.RequestID)) != ""; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the turn and its ask over, still kept: %q %q", r.st.Kept(originKey(agent)), r.st.Kept(askOriginKey(agent, q.RequestID)))
		}
	}

	// One not a guest's turn (waiting on its question) across a restart: still not a guest.
	if code := asWeb(l, kumo, "POST", "/v1/message.create", map[string]any{"channel_id": a, "content": nick + " please QUESTION"}, nil); code != 200 {
		t.Fatalf("said: %d", code)
	}
	p := asked(l)
	stop()
	l, stop = r.up()
	back(l)
	if o, ok := l.s.originOf(agent); !ok || o.Login != kumo || !l.s.nonGuestID(o) {
		t.Fatalf("the non-guest's turn after a restart: %+v %v", o, ok)
	}
	if code := l.do("agent-in:"+agent, "GET", "/v1/internal/settings", nil, nil); code != 200 {
		t.Fatalf("its agent's ir after a restart: %d", code)
	}
	if hers(l) {
		t.Fatal("the non-guest's question hers")
	}
	for _, b := range []string{"#0.1", "#1.0", "#submit"} {
		if code := asWeb(l, kumo, "POST", "/v1/internal/button", map[string]any{"id": "ask:" + agent + ":" + p.RequestID + b}, nil); code != 200 {
			t.Fatalf("the non-guest answers it (%s): %d", b, code)
		}
	}
	idle(l)
	stop()
}

// noteOrigin: a turn of c's (by an agent's ir, via: of that session's turn's) goes on in session
// id now, as if a message of theirs began it, till its end.
func (s *Server) noteOrigin(c caller, id, via string) {
	o := s.originFor(c, via)
	s.turns.mu.Lock()
	s.turns.init()
	s.turns.turn[id] = &turnOf{base: &o}
	s.turns.last[id] = o
	s.turns.mu.Unlock()
	s.keepOrigin(originKey(id), &o)
}
