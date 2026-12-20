package webapp

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopServers(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "Iridium")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, v any) {
		t.Helper()
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	entry := newHarness(t, "")
	owner, err := entry.g.CreateWebLogin("owner")
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := entry.g.CreateWebLogin("stranger")
	if err != nil {
		t.Fatal(err)
	}
	device := func(login string) (*http.Cookie, string) {
		token, s, e := entry.w.LocalDevice(login, "browser")
		if e != nil {
			t.Fatal(e)
		}
		return LocalLoginCookieOf(token, s.ExpiresAt), s.ID
	}
	first, firstID := device(owner.ID)
	second, _ := device(owner.ID)
	other, _ := device(stranger.ID)
	upstream := httptest.NewUnstartedServer(nil)
	origin := "https://" + upstream.Listener.Addr().String()
	remote := newHarness(t, origin)
	upstream.Config.Handler = remote.chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"node": "remote-node", "name": "remote-user", "login": "remote-login"})
	}))
	upstream.StartTLS()
	defer upstream.Close()
	book := newServerBook(entry.w.cfg.StateDir, origin)
	book.transport = upstream.Client().Transport
	entry.w.servers = book
	foreign := false
	request := func(cookie *http.Cookie, path string, cmd any) *httptest.ResponseRecorder {
		t.Helper()
		data, _ := json.Marshal(cmd)
		method := "GET"
		if cmd != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, "http://localhost/web-servers"+path, bytes.NewReader(data))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("X-Iridium-Servers", "1")
		if foreign {
			r.Header.Set("Sec-Fetch-Site", "same-site")
		}
		w := httptest.NewRecorder()
		entry.chain(http.NotFoundHandler()).ServeHTTP(w, r)
		return w
	}
	invite, e := remote.w.CreateInvite("remote-user", nil)
	if e != nil {
		t.Fatal(e)
	}
	_, token, _ := strings.Cut(invite.URL, "#")
	wantStatus(t, request(first, "", serverCommand{Action: "join", Origin: origin, Token: token, Name: "remote-user"}), 200)
	saved := book.lists[firstID][0]
	parsed, e := x509.ParseECPrivateKey(saved.Key)
	if e != nil {
		t.Fatal(e)
	}
	native, e := x509.MarshalPKCS8PrivateKey(parsed)
	if e != nil {
		t.Fatal(e)
	}
	write("web-desktop.json", map[string]string{"login": owner.ID})
	write("app.json", map[string]any{"servers": []map[string]any{{"url": origin, "loggedIn": true, "name": "remote-user"}}})
	write("device-keys.json", map[string]any{origin: map[string]string{"device": saved.Device, "key": base64.StdEncoding.EncodeToString(native)}})
	book.drop(firstID)
	foreign = true
	wantStatus(t, request(first, "", nil), 403)
	foreign = false
	if len(book.desktop[firstID]) != 0 {
		t.Fatal("foreign request imported desktop credentials")
	}
	var same string
	for _, cookie := range []*http.Cookie{first, second} {
		w := request(cookie, "", nil)
		wantStatus(t, w, 200)
		list := decode[[]serverInfo](t, w)
		if len(list) != 1 || !list[0].Desktop || list[0].Node != "remote-node" {
			t.Fatal("desktop login not reused")
		}
		if same != "" && same != list[0].ID {
			t.Fatal("IDs changed across devices")
		}
		same = list[0].ID
		if bytes.Contains(w.Body.Bytes(), []byte(saved.Device)) || bytes.Contains(w.Body.Bytes(), native) {
			t.Fatal("credentials leaked")
		}
		wantStatus(t, request(cookie, "/"+same+"/v1/internal/me", nil), 200)
	}
	write("app.json", map[string]any{"servers": []map[string]any{{"url": origin, "loggedIn": true, "name": "remote-user", "title": "Renamed in App"}}})
	renamed := decode[[]serverInfo](t, request(first, "", nil))
	if len(renamed) != 1 || renamed[0].ID != same || renamed[0].Label != "Renamed in App" {
		t.Fatal("desktop label not refreshed")
	}
	if list := decode[[]serverInfo](t, request(other, "", nil)); len(list) != 0 {
		t.Fatal("desktop identity shared with other login")
	}
	wantStatus(t, request(other, "/"+same+"/v1/internal/me", nil), 404)
	if list := book.lists[firstID]; len(list) != 0 {
		t.Fatal("borrowed credentials persisted")
	}
	third, _ := device(owner.ID)
	originalTransport := book.transport
	book.transport = desktopRevokeTransport{base: originalTransport, revoke: func() {
		write("web-desktop.json", map[string]string{"login": ""})
	}}
	if list := decode[[]serverInfo](t, request(third, "", nil)); len(list) != 0 {
		t.Fatal("binding revoked during renewal was published")
	}
	book.transport = originalTransport
	write("web-desktop.json", map[string]string{"login": owner.ID})
	write("app.json", map[string]any{"servers": []any{}})
	if list := decode[[]serverInfo](t, request(first, "", nil)); len(list) != 0 {
		t.Fatal("removed desktop server still available")
	}
	wantStatus(t, request(first, "/"+same+"/v1/internal/me", nil), 404)
}

type desktopRevokeTransport struct {
	base   http.RoundTripper
	revoke func()
}

func (t desktopRevokeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Path, "/device/challenge") {
		t.revoke()
	}
	return t.base.RoundTrip(r)
}
