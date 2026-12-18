package webapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLinkConfirmRedirectToSPA(t *testing.T) {
	h := newHarness(t, "https://ir.example.com")
	local := &http.Cookie{Name: LocalCookie, Value: h.w.LocalSecret()}
	get := func(host, remote, path string, cs ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		r.Host, r.RemoteAddr = host, remote
		for _, c := range cs {
			r.AddCookie(c)
		}
		rw := httptest.NewRecorder()
		h.h.ServeHTTP(rw, r)
		return rw
	}
	// Unauthenticated public visitor is still gated at login (with next preserved).
	unauth := get("ir.example.com", "203.0.113.10:1234", "/_ir/link?code=abc")
	if unauth.Code == http.StatusOK || strings.HasPrefix(unauth.Header().Get("Location"), "/#/link") {
		t.Fatalf("unauthenticated /_ir/link bypassed gate: code=%d loc=%q", unauth.Code, unauth.Header().Get("Location"))
	}
	// Authenticated local window redirects to the SPA route carrying the code.
	got := get("127.0.0.1:7810", "127.0.0.1:54321", "/_ir/link?code=abc+1", local)
	if got.Code != http.StatusFound || got.Header().Get("Location") != "/#/link?code=abc+1" {
		t.Fatalf("redirect with code: code=%d loc=%q", got.Code, got.Header().Get("Location"))
	}
	empty := get("127.0.0.1:7810", "127.0.0.1:54321", "/_ir/link", local)
	if empty.Code != http.StatusFound || empty.Header().Get("Location") != "/#/link" {
		t.Fatalf("redirect without code: code=%d loc=%q", empty.Code, empty.Header().Get("Location"))
	}
}
