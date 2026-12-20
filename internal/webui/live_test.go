package webui

import (
	"archive/zip"
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveBuild(t *testing.T) {
	name := filepath.Join(t.TempDir(), "live.zip")
	t.Setenv("IRIDIUM_WEB_LIVE", name)
	h := ForNode("test")
	publish := func(asset, index string) {
		t.Helper()
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for key, content := range map[string]string{"index.html": index, "assets/" + asset + ".js": asset} {
			w, err := z.CreateHeader(&zip.FileHeader{Name: key, Method: zip.Store})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const first = `<head><script type="module" src="/assets/one.js"></script></head>`
	publish("one", first)
	a := get(t, h, "/", nil)
	id := a.Header().Get("X-Iridium-UI")
	if id == "" || !strings.Contains(a.Body.String(), `name="ir-live" content="`+id+`"`) || !strings.Contains(a.Body.String(), `name="ir-node" content="test"`) || a.Header().Get("Content-Security-Policy") != CSP {
		t.Fatalf("incomplete initial live page, status %d", a.Code)
	}
	publish("broken", "<head>unfinished")
	if b := get(t, h, "/", nil); b.Header().Get("X-Iridium-UI") != id || b.Body.String() != a.Body.String() {
		t.Fatal("incomplete build replaced current page")
	}
	publish("two", strings.Replace(first, "one", "two", 1)+"<body></body>")
	b := get(t, h, "/index.html", nil)
	if b.Header().Get("X-Iridium-UI") == id || !strings.Contains(b.Body.String(), "two.js") {
		t.Fatal("new build not selected")
	}
	for _, asset := range []string{"one", "two"} {
		if r := get(t, h, "/assets/"+asset+".js", nil); r.Code != http.StatusOK || r.Body.String() != asset {
			t.Fatal("missing asset", asset)
		}
	}
	if r := get(t, h, "/live.zip", nil); r.Code != http.StatusNotFound {
		t.Fatal("published archive itself")
	}
}
