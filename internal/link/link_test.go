package link

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// fakeLocal is a Local that does nothing.
type fakeLocal struct{}

func (fakeLocal) Peer(app, name string) (string, error) { return "app", nil }
func (fakeLocal) Origin() string                        { return "" }
func (fakeLocal) Node() string                          { return "linklinklinklink" }
func (fakeLocal) Back(string, string, []api.PairLogin) (string, string, error) {
	return "app", "tok", nil
}
func (fakeLocal) Face() []byte                  { return nil }
func (fakeLocal) PeerFace(string, []byte) error { return nil }

// The links kept: 0600, TOKEN and all, read back as written; given out with no TOKEN.
func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", FileName)
	m, err := New(path, fakeLocal{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	l, err := Check(NewLink{URL: "http://127.0.0.1:1", Token: "ir_TOPSECRETTOKEN", Offered: []OfferState{{Agent: api.AgentClaude}}})
	if err != nil {
		t.Fatal(err)
	}
	told := 0
	m.OnTokens = func() { told++ }
	v, err := m.Add(l)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the file: %v %v", fi, err)
	}
	for _, x := range []any{v, m.List()} {
		b, _ := json.Marshal(x)
		if strings.Contains(string(b), "TOPSECRET") || strings.Contains(strings.ToLower(string(b)), "token") {
			t.Errorf("given out: %s", b)
		}
	}
	if m.Tokens()[l.ID] != "ir_TOPSECRETTOKEN" || told != 1 {
		t.Errorf("tokens: %v, told %d", m.Tokens(), told)
	}
	again, err := New(path, fakeLocal{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.List(); len(got) != 1 || got[0].ID != l.ID || got[0].Offered[0].Login != "claude" {
		t.Errorf("read back: %+v", got)
	}
	if k, ok := again.get(l.ID); !ok || k.Token != "ir_TOPSECRETTOKEN" {
		t.Errorf("kept: %+v", k)
	}
	if err := m.Remove("nosuch"); !errors.Is(err, ErrNoLink) {
		t.Errorf("remove none: %v", err)
	}
	if err := m.Remove(l.ID); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); strings.Contains(string(b), "TOPSECRET") || told != 2 {
		t.Errorf("after removing: %s, told %d", b, told)
	}
}

// upgradedOffers are the links kept as kept (from before 0.2.114), read as they are, then made over
// once by UpgradeOffers (server upgrade 0.2.121-link-offers) and kept so.
func upgradedOffers(t *testing.T, kept string) *Manager {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(kept), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := New(path, fakeLocal{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	var was file
	if err := json.Unmarshal([]byte(kept), &was); err != nil {
		t.Fatal(err)
	}
	if got := m.List(); len(got) != 1 || len(got[0].Offered) != len(was.Links[0].Offered) {
		t.Fatalf("read as kept: %+v", got)
	}
	if n, err := m.UpgradeOffers(); n != 1 || err != nil {
		t.Fatalf("upgrade: %d %v", n, err)
	}
	if n, err := m.UpgradeOffers(); n != 0 || err != nil {
		t.Fatalf("again: %d %v", n, err)
	}
	again, err := New(path, fakeLocal{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := again.List(), m.List(); len(a) != len(b) || len(a[0].Offered) != len(b[0].Offered) {
		t.Fatalf("not kept: %+v, %+v", a, b)
	}
	return again
}

// An offer's login is its kind, one each: one named apart (a role's name, Fable) is its kind, kept
// ones too (0.2.114).
func TestOffersByKind(t *testing.T) {
	l, err := Check(NewLink{URL: "http://127.0.0.1:1", Offered: []OfferState{{Login: "Fable", Agent: api.AgentClaude}, {Agent: api.AgentPi}}})
	if err != nil || len(l.Offered) != 2 || l.Offered[0].Login != "claude" || l.Offered[1].Login != "pi" {
		t.Fatalf("%+v %v", l.Offered, err)
	}
	if _, err := Check(NewLink{URL: "http://127.0.0.1:1", Offered: []OfferState{{Agent: api.AgentClaude}, {Login: "Fable", Agent: api.AgentClaude}}}); !errors.Is(err, ErrBad) {
		t.Errorf("claude twice: %v", err)
	}
	m := upgradedOffers(t, `{"links": [{"id": "l1", "url": "http://127.0.0.1:1", "offered": [{"login": "claude", "agent": "claude"}, {"login": "克劳德大小姐", "agent": "claude"}, {"login": "Fable", "agent": "claude", "cwd": "/x"}, {"login": "色色肥鱼", "agent": "pi", "cwd": "/y"}]}]}`)
	got := m.List()
	if len(got) != 1 || len(got[0].Offered) != 2 || got[0].Offered[0].Login != "claude" || got[0].Offered[1].Login != "pi" || got[0].Offered[1].Cwd != "/y" {
		t.Errorf("kept before: %+v", got)
	}
}

type backLocal struct {
	fakeLocal
	issued int
	active string
}

func (l *backLocal) Back(app, _ string, _ []api.PairLogin) (string, string, error) {
	l.issued++
	l.active = fmt.Sprintf("test-reverse-%d", l.issued)
	return app, l.active, nil
}

type backTransport func(*http.Request) (*http.Response, error)

func (f backTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A peer can save the reverse credential before the response is lost. Retrying the
// handoff, even after reopening the manager, must leave that credential valid.
func TestBackOwedRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	local := &backLocal{}
	var accepted string
	attempts := 0
	transport := backTransport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		if r.Method != http.MethodPost || r.URL.Path != "/v1/internal/pair/back" {
			t.Fatal("expected a reverse pairing request")
		}
		var req struct{ Token string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Token == "" {
			t.Fatal("missing reverse credential")
		}
		attempts++
		if attempts == 1 {
			accepted = req.Token
			return nil, io.EOF
		}
		if req.Token != accepted {
			t.Error("retry sent a different credential than the one the peer saved")
		}
		refusal := "{\"code\":\"no_link_back\"}"
		return &http.Response{StatusCode: http.StatusUnprocessableEntity, Body: io.NopCloser(strings.NewReader(refusal))}, nil
	})
	open := func() *Manager {
		t.Helper()
		m, err := New(path, local, t.Logf)
		if err != nil {
			t.Fatal(err)
		}
		m.hc.Transport = transport
		return m
	}
	m := open()
	l := Link{ID: "link", App: "peer", URL: "http://peer.invalid", Token: "test-outbound", BackOwed: true}
	if _, err := m.Add(l); err != nil {
		t.Fatal(err)
	}
	if m.backOwed(t.Context(), l.ID) {
		t.Fatal("lost response ended the handoff")
	}
	m = open()
	if !m.backOwed(t.Context(), l.ID) {
		t.Fatal("definitive response did not end the handoff")
	}
	if attempts != 2 || local.issued != 1 || local.active != accepted {
		t.Fatalf("after %d attempts, issued %d credentials, peer credential still valid: %t",
			attempts, local.issued, local.active == accepted)
	}
	got, ok := open().Get(l.ID)
	if !ok || got.BackOwed || got.BackToken != "" {
		t.Fatal("finished handoff was not cleared from disk")
	}
}

func TestForwardReadRetry(t *testing.T) {
	for _, tc := range []struct {
		method      string
		current     bool
		code, calls int
	}{
		{"GET", true, 503, 2}, {"GET", false, 503, 1}, {"GET", true, 403, 1}, {"POST", true, 503, 1},
	} {
		m, err := New(filepath.Join(t.TempDir(), FileName), fakeLocal{}, t.Logf)
		if err != nil {
			t.Fatal(err)
		}
		l, err := m.Add(Link{ID: "peer", Name: "peer", App: "there", Token: "fixture", URL: "http://127.0.0.1:1"})
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		client := *m.hc
		client.Transport = backTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Header.Get(HeaderSession) != "session" {
				t.Fatal("session changed")
			}
			status := tc.code
			if calls > 1 {
				status = 200
			}
			return &http.Response{StatusCode: status, Body: http.NoBody, Header: http.Header{}}, nil
		})
		m.hc = &client
		w := httptest.NewRecorder()
		r := httptest.NewRequest(tc.method, "/v1/internal/github", nil)
		if !m.Forward(w, r, l.ID, "session", func() bool { return tc.current }) || calls != tc.calls || tc.calls > 1 && w.Code != 200 {
			t.Fatalf("%+v: %d requests, HTTP %d", tc, calls, w.Code)
		}
	}
}
