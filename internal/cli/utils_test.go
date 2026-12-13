package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestUtilsNamesCLI(t *testing.T) {
	t.Parallel()
	var lastAdd api.NamePoolAdd
	var lastRemove api.NamePoolRemove
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/v1/internal/utils/names":
			_ = json.NewEncoder(w).Encode(api.NamePool{
				Total: 2, Active: 1, Free: 1,
				Entries: []api.NamePoolEntry{
					{Name: "Lumina", Scopes: []string{"agy/gemini-*"}, Active: true, Agent: api.AgentAgy, Model: "gemini-4-neon"},
					{Name: "Sora", Scopes: nil, UsedEver: false},
				},
			})
		case r.Method == "POST" && r.URL.Path == "/v1/internal/utils/names":
			_ = json.NewDecoder(r.Body).Decode(&lastAdd)
			_ = json.NewEncoder(w).Encode(api.NamePoolAddResult{Added: 2, Total: 4, Free: 3})
		case r.Method == "DELETE" && r.URL.Path == "/v1/internal/utils/names":
			_ = json.NewDecoder(r.Body).Decode(&lastRemove)
			_ = json.NewEncoder(w).Encode(api.NamePoolRemoveResult{Removed: 1, Total: 3, Free: 2})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	hc := srv.Client()
	// Route requests with dummy host "http://ir" to httptest server.
	orig := hc.Transport
	hc.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		clone := req.Clone(req.Context())
		clone.URL.Scheme = "http"
		clone.URL.Host = strings.TrimPrefix(srv.URL, "http://")
		return orig.RoundTrip(clone)
	})
	runCLI := func(args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := RunAt(args, &out, &errBuf, hc, At{Machine: "m1", Session: "s1", Cwd: "/"})
		return code, out.String(), errBuf.String()
	}

	// Help
	if code, out, _ := runCLI("utils", "--help"); code != 0 || !strings.Contains(out, "ir utils names add") {
		t.Fatalf("help: code=%d out=%q", code, out)
	}
	// List with --free filter
	if code, out, errOut := runCLI("utils", "names", "list", "--free"); code != 0 || !strings.Contains(out, "Sora") || strings.Contains(out, "Lumina") {
		t.Fatalf("list --free: code=%d out=%q err=%q", code, out, errOut)
	}
	// Add with --for scope
	if code, out, errOut := runCLI("utils", "names", "add", "--for", "agy/gemini-*", "Astra", "Vega"); code != 0 || !strings.Contains(out, "added 2") {
		t.Fatalf("add: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(lastAdd.Names) != 2 || lastAdd.Names[0] != "Astra" || len(lastAdd.Scopes) != 1 || lastAdd.Scopes[0] != "agy/gemini-*" {
		t.Fatalf("add payload: %+v", lastAdd)
	}
	// Add with --groups JSON
	lastAdd = api.NamePoolAdd{}
	if code, _, errOut := runCLI("utils", "names", "add", "--groups", `{"*":["Mio"],"claude":["Ren"]}`); code != 0 {
		t.Fatalf("add --groups: code=%d err=%q", code, errOut)
	}
	if len(lastAdd.Groups["claude"]) != 1 || lastAdd.Groups["claude"][0] != "Ren" {
		t.Fatalf("groups payload: %+v", lastAdd)
	}
	// Remove
	if code, out, errOut := runCLI("utils", "names", "remove", "Sora"); code != 0 || !strings.Contains(out, "removed 1") {
		t.Fatalf("remove: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(lastRemove.Names) != 1 || lastRemove.Names[0] != "Sora" {
		t.Fatalf("remove payload: %+v", lastRemove)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
