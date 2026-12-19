package webapp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/gate"
)

// Two independent TLS gates with real invites, device keys and revocation.
// The stand-in core reports exactly the identity each gate admitted.
func TestWebServers(t *testing.T) {
	entry := newHarness(t, "")
	device := func(name string) *http.Cookie {
		info, err := entry.g.CreateWebLogin(name)
		if err != nil {
			t.Fatal(err)
		}
		token, s, err := entry.w.LocalDevice(info.ID, "browser")
		if err != nil {
			t.Fatal(err)
		}
		return LocalLoginCookieOf(token, s.ExpiresAt)
	}
	mine, other := device("owner"), device("other")
	request := func(cookie *http.Cookie, path string, body any, origin string) *httptest.ResponseRecorder {
		data, _ := json.Marshal(body)
		method := "GET"
		if body != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, "http://localhost"+serverRoot+path, bytes.NewReader(data))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Iridium-Servers", "1")
		r.Header.Set(HeaderUser, "wrong")
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		entry.h.ServeHTTP(w, r)
		if w.Header().Get("Set-Cookie") != "" || bytes.Contains(w.Body.Bytes(), []byte(cookie.Value)) {
			t.Fatal("credential crossed boundary")
		}
		return w
	}
	cmd := func(c serverCommand) *httptest.ResponseRecorder { return request(mine, "", c, "http://localhost") }
	var servers []serverInfo
	var origins []string
	for _, name := range []string{"alice", "bob"} {
		ts := httptest.NewUnstartedServer(nil)
		origin := "https://" + ts.Listener.Addr().String()
		h := newHarness(t, origin)
		ts.Config.Handler = h.chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := gate.FromContext(r.Context())
			if !ok || !id.Web() || id.Name != name {
				t.Error("wrong upstream identity")
			}
			w.Header().Set("Set-Cookie", "bad=1")
			writeJSON(w, 200, map[string]string{"node": name, "login": id.Login, "name": id.Name})
		}))
		ts.StartTLS()
		t.Cleanup(ts.Close)
		origins = append(origins, origin)
		entry.w.servers.allowed[origin] = true
		entry.w.servers.transport = ts.Client().Transport
		invite, err := h.w.CreateInvite(name, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, token, _ := strings.Cut(invite.URL, "#")
		var w *httptest.ResponseRecorder
		if name == "alice" {
			w = cmd(serverCommand{Action: "join", Origin: origin, Token: token, Name: name})
		} else {
			// An existing browser at the original origin approves by number.
			cookie, status := entry.w.servers.call(t.Context(), origin, "/_ir/api/join/enter", "", map[string]string{"token": token, "name": name}, &struct{}{})
			if status != 200 || cookie == "" {
				t.Fatal("existing login")
			}
			start := cmd(serverCommand{Action: "start", Origin: origin})
			wantStatus(t, start, 200)
			st := decode[struct {
				URL    string
				Number int
			}](t, start)
			u, err := url.Parse(st.URL)
			if err != nil || u.Query().Get("id") == "" {
				t.Fatal("missing request")
			}
			wantStatus(t, cmd(serverCommand{Action: "poll", Origin: origin}), 202)
			_, status = entry.w.servers.call(t.Context(), origin, "/_ir/api/app/answer", cookie, appIDRequest{ID: u.Query().Get("id"), Allow: true, Pick: st.Number}, &struct{}{})
			if status != 200 {
				t.Fatalf("approve: %d", status)
			}
			w = cmd(serverCommand{Action: "poll", Origin: origin})
		}

		wantStatus(t, w, 200)
		servers = append(servers, decode[serverInfo](t, w))
	}
	wantStatus(t, cmd(serverCommand{Action: "start", Origin: "https://localhost"}), 403)
	wantStatus(t, request(mine, "", serverCommand{Action: "remove", ID: servers[0].ID}, "https://foreign.test"), 403)
	wantStatus(t, cmd(serverCommand{Action: "up", ID: servers[1].ID}), 200)
	book := newServerBook(entry.w.cfg.StateDir, strings.Join(origins, ","))
	book.transport = entry.w.servers.transport
	entry.w.servers = book
	list := decode[[]serverInfo](t, request(mine, "", nil, ""))
	if len(list) != 2 || list[0] != servers[1] {
		t.Fatal("lost server order")
	}
	for _, i := range []int{0, 1, 0} {
		path := "/" + servers[i].ID + "/v1/internal/me"
		wantStatus(t, request(other, path, nil, ""), 404)
		w := request(mine, path, nil, "")
		wantStatus(t, w, 200)
		if decode[serverInfo](t, w).Name != servers[i].Name {
			t.Fatal("crossed logins")
		}
	}
	wantStatus(t, request(mine, "/"+servers[0].ID+"/_ir/api/device/renew", map[string]string{}, "http://localhost"), 403)
	wantStatus(t, request(mine, "/"+servers[0].ID+"/_ir/api/logout", map[string]string{}, "http://localhost"), 200)
	wantStatus(t, request(mine, "/"+servers[0].ID+"/v1/internal/me", nil, ""), 401)
	wantStatus(t, request(mine, "/"+servers[1].ID+"/v1/internal/me", nil, ""), 200)
	wantStatus(t, cmd(serverCommand{Action: "remove", ID: servers[1].ID}), 200)
	wantStatus(t, request(mine, "/"+servers[1].ID+"/v1/internal/me", nil, ""), 404)
}
