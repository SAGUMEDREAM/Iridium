package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// A pasted issued link opens in the app's own window (kumo, 2026-12-07): the app asks for its
// login as before (the device name and a secret's hash), and the link the window
// opens carries the request and the secret behind the token, in the fragment alone. An Iridium
// that does not offer it (no join) is left to the browser's way.
func TestJoinInApp(t *testing.T) {
	var join bool
	var asked map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_ir/api/app/start" {
			http.NotFound(rw, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&asked)
		_ = json.NewEncoder(rw).Encode(map[string]any{"id": "req1", "code": "AB", "url": "http://" + r.Host + "/_ir/app?id=req1", "join": join})
	}))
	defer srv.Close()
	invite := srv.URL + "/_ir/join#tok_123-x"
	ctx := context.Background()

	if link, ok, err := joinInApp(ctx, srv.URL, invite, "kumo-mac", "kumo"); ok || err != nil || link != "" {
		t.Fatalf("an Iridium from before: %q %v %v", link, ok, err)
	}
	join = true
	link, ok, err := joinInApp(ctx, srv.URL, invite, "kumo-mac", "kumo")
	if !ok || err != nil {
		t.Fatalf("join in app: %v %v", ok, err)
	}
	if asked["name"] != "kumo-mac" || asked["machine"] != "" || asked["verifier"] == "" {
		t.Fatalf("app/start asked %v", asked)
	}
	u, _ := url.Parse(link)
	if u.Scheme+"://"+u.Host != srv.URL || u.Path != "/_ir/join" || u.Query().Get("name") != "kumo" || u.Query().Get("secret") != "" || u.Query().Get("app") != "" {
		t.Fatalf("link %s", link)
	}
	tok, rest, _ := strings.Cut(u.Fragment, "&")
	f, _ := url.ParseQuery(rest)
	sum := sha256.Sum256([]byte(f.Get("secret")))
	if tok != "tok_123-x" || f.Get("app") != "req1" || base64.RawURLEncoding.EncodeToString(sum[:]) != asked["verifier"] {
		t.Fatalf("fragment %q", u.Fragment)
	}

	// No token, nothing asked; a link pasted with an app part already keeps its token alone.
	asked = nil
	if _, ok, _ := joinInApp(ctx, srv.URL, srv.URL+"/_ir/join", "pc", ""); ok || asked != nil {
		t.Fatal("a link with no token")
	}
	if l, ok := appJoinLink(srv.URL, invite+"&app=old&secret=old", "id", "s", ""); !ok || l != srv.URL+"/_ir/join#tok_123-x&app=id&secret=s" {
		t.Fatalf("link %s", l)
	}
	// An Iridium that cannot be reached: its error, not the browser.
	if _, ok, err := joinInApp(ctx, "http://127.0.0.1:1", "http://127.0.0.1:1/_ir/join#t", "pc", ""); ok || err == nil {
		t.Fatal("unreachable")
	}
}
