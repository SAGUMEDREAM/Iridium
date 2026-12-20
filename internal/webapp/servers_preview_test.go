package webapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/files"
)

func TestGatewayHTMLPreviewPolicy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src *; sandbox allow-scripts allow-same-origin")
		w.Header().Set("Set-Cookie", "secret=upstream-cookie")
		w.Write([]byte("<p>preview</p>"))
	}))
	defer upstream.Close()
	b := newServerBook(t.TempDir(), "")
	b.transport = http.DefaultTransport
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := &webServer{Info: serverInfo{ID: "server", Origin: upstream.URL}, cookie: "fixture=only", until: time.Now().Add(time.Hour), life: ctx, stop: cancel}
	for _, tc := range []struct{ path, query, policy string }{
		{"/v1/internal/sessions/s/files/f", "?preview=html", files.HTMLPreviewCSP},
		{"/v1/internal/web/files/content", "?path=file.html&preview=html", files.HTMLPreviewCSP},
		{"/v1/internal/sessions/s/files/f", "?preview=html&download=1", ""},
		{"/v1/internal/me", "?preview=html", ""},
	} {
		r := httptest.NewRequest("GET", "http://entry/web-servers/server"+tc.path+tc.query, nil)
		w := httptest.NewRecorder()
		b.proxy(w, r, server, tc.path)
		wantStatus(t, w, 200)
		policy := w.Header().Get("Content-Security-Policy")
		if tc.policy != "" && policy != tc.policy {
			t.Fatal("interactive file preview blocked")
		}
		if tc.policy == "" && strings.Contains(policy, "allow-scripts") {
			t.Fatal("script policy applied outside a file preview")
		}
		if strings.Contains(policy, "allow-same-origin") || w.Header().Get("Set-Cookie") != "" {
			t.Fatal("upstream policy or credential escaped")
		}
	}
}
