package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/webapp"
)

// localIdentity is the host as the gate gives it, this machine's own way in as no one, for tests
// that make a caller by hand.
var localIdentity = gate.HostIdentity

// meName is the person the tests' own ways in are logged in as (setup's): no system account's
// name, so newPerson's fallback.
const meName = "用户"

func init() { systemAccount = func() []string { return nil } }

// testLogins are setup's local logins, by the server's state (a restart finds them): ir's token,
// the page's.
var testLogins sync.Map // state dir → [2]string

// logInHere makes meName and its local logins, ir's and the page's, as ir login and the page's
// 登录 do (docs/node.md "本机").
func logInHere(t testing.TB, s *Server) {
	t.Helper()
	if s.g == nil || s.web() == nil {
		return
	}
	if _, ok := testLogins.Load(s.cfg.StatePath()); ok {
		return // started again on the same state: logged in still
	}
	info, err := s.newPerson()
	if err != nil {
		t.Fatal(err)
	}
	ir, _, err := s.web().LocalDevice(info.ID, "test · ir")
	if err != nil {
		t.Fatal(err)
	}
	page, _, err := s.web().LocalDevice(info.ID, "test")
	if err != nil {
		t.Fatal(err)
	}
	testLogins.Store(s.cfg.StatePath(), [2]string{ir, page})
}

// meID is meName's login.
func (s *Server) meID() string {
	for _, e := range s.gate().Access().Endpoints {
		if e.Kind == gate.KindPanel && e.Name == meName {
			return e.ID
		}
	}
	return ""
}

// meIdentity is meName by this machine's own way in.
func (s *Server) meIdentity() gate.Identity {
	id, _ := s.localIdentity(s.meID())
	return id
}

// loggedIn sends what the tests' own ways in send as logged in: ir on the socket its token, the
// page its cookie; a request that says none (X-Test-Bare) goes as no one.
type loggedIn struct {
	state  string // the server's state dir (testLogins)
	socket bool
	rt     http.RoundTripper
}

func (t loggedIn) RoundTrip(r *http.Request) (*http.Response, error) {
	v, ok := testLogins.Load(t.state)
	if r.Header.Get("X-Test-Bare") != "" || !ok {
		r = r.Clone(r.Context())
		r.Header.Del("X-Test-Bare")
		return t.rt.RoundTrip(r)
	}
	toks := v.([2]string)
	r = r.Clone(r.Context())
	if t.socket {
		r.Header.Set(HeaderLocalLogin, toks[0])
	} else {
		r.AddCookie(&http.Cookie{Name: webapp.LocalLoginCookie, Value: toks[1]})
		// This machine's page has had the local window's cookie since external access was off.
		if b, err := os.ReadFile(filepath.Join(t.state, "local-window")); err == nil {
			r.AddCookie(&http.Cookie{Name: webapp.LocalCookie, Value: strings.TrimSpace(string(b))})
		}
	}
	return t.rt.RoundTrip(r)
}

// pageClient is this machine's own page logged in as meName (setup's).
func pageClient(s *Server) *http.Client {
	return stateClient(s.cfg.StatePath())
}

// stateClient is this machine's own page, of the server whose state dir is state, logged in as
// meName (once a server started on it).
func stateClient(state string) *http.Client {
	return &http.Client{Timeout: 20 * time.Second, Transport: loggedIn{state: state, rt: http.DefaultTransport}}
}

// logged is c (an httptest server's client) as this machine's own page logged in as meName.
func logged(s *Server, c *http.Client) *http.Client {
	rt := c.Transport
	if rt == nil {
		rt = http.DefaultTransport
	}
	out := *c
	out.Transport = loggedIn{state: s.cfg.StatePath(), rt: rt}
	return &out
}

// pageCookie is the Cookie header of this machine's own page logged in as meName (setup's).
func pageCookie(s *Server) string {
	v, _ := testLogins.Load(s.cfg.StatePath())
	toks, _ := v.([2]string)
	return (&http.Cookie{Name: webapp.LocalLoginCookie, Value: toks[1]}).String()
}
