package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ir api GET of a file writes its bytes as they are (> file): not trimmed, no newline added.
func TestAPIRawFile(t *testing.T) {
	t.Parallel()
	body := []byte("\n\x00RIFF\x00\x00 webp\x00\x00\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/webp")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	hc := srv.Client()
	orig := hc.Transport
	hc.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		clone := req.Clone(req.Context())
		clone.URL.Scheme = "http"
		clone.URL.Host = strings.TrimPrefix(srv.URL, "http://")
		return orig.RoundTrip(clone)
	})
	var out, errBuf bytes.Buffer
	if code := RunAt([]string{"api", "GET", "internal/sessions/x/files/y"}, &out, &errBuf, hc, At{Machine: "m1", Session: "s1", Cwd: "/"}); code != 0 {
		t.Fatalf("exit %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(out.Bytes(), body) {
		t.Fatalf("got %q, want %q", out.Bytes(), body)
	}
}
