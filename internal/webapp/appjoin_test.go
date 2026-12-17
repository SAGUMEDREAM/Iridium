package webapp

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"slices"
	"testing"
	"time"
)

// An issued link the desktop app's own window opens (docs/app.md "登录", kumo, 2026-12-07): no
// browser. The request and secret bind the issued link to the desktop device.
func TestAppJoin(t *testing.T) {
	h := newHarness(t, testOrigin)
	start := func(secret string) string {
		t.Helper()
		v := sha256.Sum256([]byte(secret))
		w := h.do(req{method: "POST", path: "/_ir/api/app/start", noCookie: true, header: map[string]string{"Origin": "", "Sec-Fetch-Site": ""},
			body: appStartRequest{Name: "kumo-mac", Verifier: base64.RawURLEncoding.EncodeToString(v[:])}})
		wantStatus(t, w, http.StatusOK)
		r := decode[map[string]any](t, w)
		if r["join"] != true {
			t.Fatalf("start: no join: %v", r)
		}
		h.secrets = append(h.secrets, r["id"].(string), secret)
		return r["id"].(string)
	}
	enter := func(token string, name *string, app *appJoin) *http.Response {
		t.Helper()
		h.cookie = ""
		h.dev = newDevice(t)
		w := h.do(req{method: "POST", path: "/_ir/api/join/enter", body: joinRequest{Token: token, Name: name, Key: h.dev.pub, App: app}})
		if w.Code == http.StatusOK {
			h.dev.id = decode[map[string]any](t, w)["device"].(string)
		}
		return w.Result()
	}

	// A new login, by the first-run link, in the app's window.
	id := start("first secret")
	r := enter(h.setupToken(), ptr("kumo"), &appJoin{ID: id, Secret: "first secret"})
	if r.StatusCode != http.StatusOK {
		t.Fatalf("enter: %d", r.StatusCode)
	}
	if c := r.Cookies()[0]; c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("the app's cookie: SameSite %v", c.SameSite)
	}
	me, _ := h.whoami()
	d := h.w.Devices(me.Login, "")
	if len(d) != 1 || !d[0].App || d[0].Via != ViaIssue || d[0].Platform != "kumo-mac" || d[0].Device != DeviceComputer || !d[0].Bound {
		t.Fatalf("devices: %+v", d)
	}
	// Its request is used: the app's poll finds it no more, and it admits no second device.
	if _, code := h.pollApp(id, "first secret"); code != http.StatusNotFound {
		t.Fatalf("poll after the join: %d", code)
	}
	link, _ := h.w.IssueLink(me.Login)
	if r := enter(tokenOf(t, link.URL), nil, &appJoin{ID: id, Secret: "first secret"}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("the request again: %d", r.StatusCode)
	}

	// A link issued for the login there; the request's id without its secret is refused, the link
	// not used up by it.
	id = start("second secret")
	if r := enter(tokenOf(t, link.URL), nil, &appJoin{ID: id, Secret: "a guess"}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("a wrong secret: %d", r.StatusCode)
	}
	id = start("third secret")
	if r := enter(tokenOf(t, link.URL), nil, &appJoin{ID: id, Secret: "third secret"}); r.StatusCode != http.StatusOK {
		t.Fatalf("enter for the login there: %d", r.StatusCode)
	}
	if got, _ := h.whoami(); got.Login != me.Login {
		t.Fatalf("the app is %+v", got)
	}
	// Came by 签发: it may let another device in, as an issued one does.
	if d := h.w.Devices(me.Login, h.dev.id); !slices.ContainsFunc(d, func(x DeviceInfo) bool { return x.Current && x.App && x.Via == ViaIssue }) {
		t.Fatalf("devices: %+v", d)
	}
	// A browser's request (添加设备) is no app's: refused.
	v := sha256.Sum256([]byte("browser"))
	w := h.do(req{method: "POST", path: "/_ir/api/app/start", noCookie: true, body: appStartRequest{Device: true, Verifier: base64.RawURLEncoding.EncodeToString(v[:])}})
	b := decode[map[string]any](t, w)
	h.secrets = append(h.secrets, b["id"].(string))
	link, _ = h.w.IssueLink(me.Login)
	if r := enter(tokenOf(t, link.URL), nil, &appJoin{ID: b["id"].(string), Secret: "browser"}); r.StatusCode != http.StatusForbidden || b["join"] != false {
		t.Fatalf("a browser's request: %d %v", r.StatusCode, b["join"])
	}

	// A window that could keep no key (未绑定, as ir-test's app on 2026-12-08): its cookie still
	// outlives the app (a session cookie went with each restart: logged in again), for as long as
	// the login holds.
	id = start("keyless secret")
	link, _ = h.w.IssueLink(me.Login)
	h.cookie = ""
	w = h.do(req{method: "POST", path: "/_ir/api/join/enter", body: joinRequest{Token: tokenOf(t, link.URL), App: &appJoin{ID: id, Secret: "keyless secret"}}})
	wantStatus(t, w, http.StatusOK)
	if c := w.Result().Cookies()[0]; c.MaxAge != int(UnboundTTL/time.Second) || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("the keyless app's cookie lasts %ds, SameSite %v", c.MaxAge, c.SameSite)
	}
	h.noSecretsLogged()
}
