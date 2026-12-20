package webui

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// liveFile may be set by -ldflags -X on a developer's own build. Ordinary
// releases never look beside the executable or in a project for scripts.
var liveFile string

// ForNode is mounted behind the same browser login as the embedded UI.
func ForNode(node string) http.Handler {
	app := Handler().Of(node)
	name := os.Getenv("IRIDIUM_WEB_LIVE")
	if name == "" {
		name = liveFile
	}
	if name == "" {
		return app
	}
	if name == "local" {
		base, err := os.UserCacheDir()
		if err != nil {
			log.Print("webui: no local cache directory")
			return app
		}
		name = filepath.Join(base, "Iridium-live", "ui.zip")
	}
	if !filepath.IsAbs(name) {
		log.Print("webui: IRIDIUM_WEB_LIVE needs an absolute file path")
		return app
	}
	app.revision = "embedded"
	return &liveSite{name: name, current: app}
}

type liveSite struct {
	mu                sync.Mutex
	name              string
	seen              time.Time
	size              int64
	current, previous *App
}

// Only an index request can switch the site. Keep the previous hashed assets
// available while older pages save their drafts and reload.
func (s *liveSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	index := r.URL.Path == "/" || r.URL.Path == "/index.html"
	s.mu.Lock()
	if index && (r.Method == "GET" || r.Method == "HEAD") {
		if st, err := os.Stat(s.name); err == nil && (st.ModTime() != s.seen || st.Size() != s.size) {
			s.seen, s.size = st.ModTime(), st.Size()
			app, err := readLive(s.name, s.current.node)
			if err != nil {
				log.Printf("webui: keeping current build: %v", err)
			} else if app.revision != s.current.revision {
				s.previous, s.current = s.current, app
			}
		}
	}
	a, prev := s.current, s.previous
	s.mu.Unlock()
	if prev != nil && strings.HasPrefix(r.URL.Path, "/assets/") && a.files[r.URL.Path] == nil {
		a = prev
	}
	a.ServeHTTP(w, r)
}

// The watcher publishes a closed, uncompressed zip by rename. Read it in
// one snapshot so Windows does not keep the published file locked.
func readLive(name, node string) (*App, error) {
	const limit = 96 << 20
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	f.Close()
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("UI archive too large")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var total uint64
	for _, item := range z.File {
		if item.Method != zip.Store || item.UncompressedSize64 > limit || !item.Mode().IsRegular() {
			return nil, fmt.Errorf("unexpected UI archive entry")
		}
		total += item.UncompressedSize64
		if total > limit {
			return nil, fmt.Errorf("UI assets too large")
		}
	}
	a := New(z).Of(node)
	a.revision = fmt.Sprintf("%x", sha256.Sum256(data))
	if !a.Built() || len(a.files) != len(z.File) {
		return nil, fmt.Errorf("incomplete UI archive")
	}
	index := a.files["/index.html"].raw
	if !bytes.Contains(index, []byte(`<meta name="ir-live"`)) || !bytes.Contains(index, []byte(`type="module"`)) {
		return nil, fmt.Errorf("invalid UI index")
	}
	return a, nil
}
