package webapp

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// A list belongs to one entry device, including on the local host. Only the
// public projection goes to the page. A new login always gets a new cache ID.
type serverInfo struct {
	ID      string `json:"id"`
	Origin  string `json:"origin"`
	Label   string `json:"label"`
	Name    string `json:"name"`
	Node    string `json:"node"`
	Desktop bool   `json:"desktop,omitempty"`
}

type webServer struct {
	Info   serverInfo
	Key    []byte
	Device string

	mu     sync.Mutex
	cookie string
	until  time.Time
	life   context.Context
	stop   context.CancelFunc
}

type serverBook struct {
	mu           sync.Mutex
	desktopMu    sync.Mutex
	desktop      map[string][]*webServer
	desktopStamp map[string]string
	dir          string
	allowed      map[string]bool
	transport    http.RoundTripper
	lists        map[string][]*webServer
	pending      map[string]pendingServer
}

type pendingServer struct {
	origin, id, secret string
	expires            time.Time
}

func newServerBook(dir, allow string) *serverBook {
	b := &serverBook{dir: dir, allowed: map[string]bool{}, lists: map[string][]*webServer{}, pending: map[string]pendingServer{},
		transport: &http.Transport{ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: time.Minute}}
	for _, raw := range strings.Split(allow, ",") {
		origin := strings.TrimSuffix(strings.TrimSpace(raw), "/")
		u, err := parseOrigin(origin)
		if err == nil && u.Scheme == "https" && u.Hostname() != "" && origin == "https://"+u.Host {
			b.allowed[origin] = true
		}
	}
	return b
}

func (b *serverBook) drop(owner string) {
	if b.dir == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.lists[owner] {
		s.stop()
	}
	for _, s := range b.desktop[owner] {
		s.stop()
	}
	delete(b.desktop, owner)
	delete(b.desktopStamp, owner)
	delete(b.lists, owner)
	delete(b.pending, owner)
	os.Remove(b.path(owner))
}

func (b *serverBook) path(owner string) string {
	sum := sha256.Sum256([]byte(owner))
	return filepath.Join(b.dir, "web-servers-"+hex.EncodeToString(sum[:])+".json")
}

// Called with b.mu. Never hold the book lock across a network request.
func (b *serverBook) load(owner string) ([]*webServer, error) {
	if l, ok := b.lists[owner]; ok {
		return l, nil
	}
	l := []*webServer{}
	raw, err := os.ReadFile(b.path(owner))
	if err == nil {
		err = json.Unmarshal(raw, &l)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, s := range l {
		s.life, s.stop = context.WithCancel(context.Background())
	}
	b.lists[owner] = l
	return l, nil
}

func (b *serverBook) save(owner string, l []*webServer) error {
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(b.dir, ".web-servers-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), b.path(owner))
	}
	if err == nil {
		b.lists[owner] = l
	}
	return err
}

const serverRoot = "/web-servers"

func (b *serverBook) serve(w http.ResponseWriter, r *http.Request) {
	owner := SessionOf(r.Context())
	w.Header().Set("Cache-Control", "no-store")
	if owner == "" || b.dir == "" || len(b.allowed) == 0 || (r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
		writeJSON(w, 403, apiError{"unavailable"})
		return
	}
	b.prepareDesktop(r)
	path := strings.TrimPrefix(r.URL.Path, serverRoot)
	if path == "" {
		if r.Method == http.MethodPost && r.Header.Get("X-Iridium-Servers") == "1" {
			var cmd serverCommand
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&cmd) != nil {
				writeJSON(w, 400, apiError{"bad_request"})
				return
			}
			b.command(w, r, owner, cmd)
			return
		}
		if r.Method != http.MethodGet {
			writeJSON(w, 405, apiError{"bad_method"})
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		l, err := b.load(owner)
		if err != nil {
			writeJSON(w, 500, apiError{"storage"})
			return
		}
		out := []serverInfo{}
		for _, s := range append(slices.Clone(b.desktop[owner]), l...) {
			if b.allowed[s.Info.Origin] {
				out = append(out, s.Info)
			}
		}
		writeJSON(w, 200, out)
		return
	}
	id, tail, ok := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	if ok {
		if target := b.find(owner, id); target != nil {
			b.proxy(w, r, target, "/"+tail)
			return
		}
	}
	writeJSON(w, 404, apiError{"no_server"})
}

func (b *serverBook) find(owner, id string) *webServer {
	if owner == "" || b.dir == "" || len(b.allowed) == 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	l, _ := b.load(owner)
	for _, s := range append(slices.Clone(b.desktop[owner]), l...) {
		if s.Info.ID == id && b.allowed[s.Info.Origin] {
			return s
		}
	}
	return nil
}

type serverCommand struct {
	Action, ID, Origin, Token, Name, Label string
}

func (b *serverBook) command(w http.ResponseWriter, r *http.Request, owner string, c serverCommand) {
	if len(c.Label) > 128 {
		writeJSON(w, 400, apiError{"bad_label"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	switch c.Action {
	case "start", "poll", "join":
		if !b.allowed[c.Origin] {
			writeJSON(w, 403, apiError{"not_allowed"})
			return
		}
		b.login(ctx, w, owner, c)
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	old, err := b.load(owner)
	if err != nil {
		writeJSON(w, 500, apiError{"storage"})
		return
	}
	l := slices.Clone(old)
	i := slices.IndexFunc(l, func(s *webServer) bool { return s.Info.ID == c.ID })
	if i < 0 {
		writeJSON(w, 404, apiError{"no_server"})
		return
	}
	s := l[i]
	switch c.Action {
	case "rename":
		// Info.Label is read only under the book lock.
		prev := s.Info.Label
		s.Info.Label = c.Label
		err = b.save(owner, l)
		if err != nil {
			s.Info.Label = prev
		}
	case "remove":
		err = b.save(owner, slices.Delete(l, i, i+1))
		if err == nil {
			s.stop()
		}
	case "up", "down":
		j := i + 1
		if c.Action == "up" {
			j = i - 1
		}
		if j >= 0 && j < len(l) {
			l[i], l[j] = l[j], l[i]
		}
		err = b.save(owner, l)
	default:
		writeJSON(w, 400, apiError{"bad_request"})
		return
	}
	if err != nil {
		writeJSON(w, 500, apiError{"storage"})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// RoundTrip deliberately follows no redirects and uses no ambient proxy or cookie jar.
func (b *serverBook) call(ctx context.Context, origin, path, cookie string, body, reply any) (string, int) {
	method := http.MethodPost
	if body == nil {
		method = http.MethodGet
	}
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, method, origin+path, bytes.NewReader(data))
	if err != nil {
		return "", 502
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	req.Header.Set("User-Agent", "Iridium Web Gateway")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	res, err := b.transport.RoundTrip(req)
	if err != nil {
		return "", 502
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", res.StatusCode
	}
	if json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(reply) != nil {
		return "", 502
	}
	for _, c := range res.Cookies() {
		if c.Name == CookieName && c.Secure && c.HttpOnly && c.Value != "" {
			return c.Name + "=" + c.Value, 200
		}
	}
	return "", 200
}

var serverEncoding = base64.RawURLEncoding

func (b *serverBook) login(ctx context.Context, w http.ResponseWriter, owner string, c serverCommand) {
	fail := func() { writeJSON(w, 400, apiError{"login_failed"}) }
	body := map[string]string{"token": c.Token, "name": c.Name}
	path := "/_ir/api/join/enter"
	switch c.Action {
	case "start":
		secret := gate.NewSecret()
		sum := sha256.Sum256([]byte(secret))
		var st struct {
			ID, Code string
			Number   int
		}
		_, status := b.call(ctx, c.Origin, "/_ir/api/app/start", "", map[string]any{"device": true, "verifier": serverEncoding.EncodeToString(sum[:])}, &st)
		if status != 200 || st.ID == "" || st.Number < 10 || st.Number > 99 {
			fail()
			return
		}
		b.mu.Lock()
		b.pending[owner] = pendingServer{c.Origin, st.ID, secret, time.Now().Add(10 * time.Minute)}
		b.mu.Unlock()
		writeJSON(w, 200, map[string]any{"number": st.Number, "code": st.Code, "url": c.Origin + "/_ir/app?id=" + url.QueryEscape(st.ID)})
		return
	case "poll":
		b.mu.Lock()
		p := b.pending[owner]
		b.mu.Unlock()
		if p.origin != c.Origin || time.Now().After(p.expires) {
			fail()
			return
		}
		var poll struct{ Status, Ticket string }
		_, status := b.call(ctx, p.origin, "/_ir/api/app/poll", "", map[string]string{"id": p.id, "secret": p.secret}, &poll)
		if status != 200 {
			fail()
			return
		}
		if poll.Status == "pending" {
			writeJSON(w, 202, map[string]bool{"pending": true})
			return
		}
		if poll.Status != "allowed" || poll.Ticket == "" {
			fail()
			return
		}
		path = "/_ir/api/app/finish"
		body = map[string]string{"ticket": poll.Ticket}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		fail()
		return
	}
	pub, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	body["key"] = serverEncoding.EncodeToString(pub)
	var login struct{ Device, Name string }
	cookie, status := b.call(ctx, c.Origin, path, "", body, &login)
	if status != 200 || cookie == "" || login.Device == "" {
		fail()
		return
	}
	var me struct {
		Node, Login string
		Local       bool
	}
	_, status = b.call(ctx, c.Origin, "/v1/internal/me", cookie, nil, &me)
	if status != 200 || me.Node == "" || me.Local || me.Login == "" {
		fail()
		return
	}
	der, _ := x509.MarshalECPrivateKey(key)
	s := &webServer{Info: serverInfo{ID: gate.NewID(16), Origin: c.Origin, Label: c.Label, Name: login.Name, Node: me.Node}, Device: login.Device, Key: der, cookie: cookie, until: time.Now().Add(CookieTTL)}
	s.life, s.stop = context.WithCancel(context.Background())
	b.mu.Lock()
	defer b.mu.Unlock()
	l, err := b.load(owner)
	if err != nil {
		fail()
		return
	}
	next := slices.Clone(l)
	i := slices.IndexFunc(next, func(x *webServer) bool { return x.Info.Origin == c.Origin })
	if i < 0 {
		next = append(next, s)
	} else {
		next[i] = s
	}
	if b.save(owner, next) != nil {
		fail()
		return
	}
	if i >= 0 {
		l[i].stop()
	}
	delete(b.pending, owner)
	writeJSON(w, 200, s.Info)
}

func (b *serverBook) credential(ctx context.Context, s *webServer) (string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Until(s.until) > time.Minute {
		return s.cookie, 200
	}
	key, err := x509.ParseECPrivateKey(s.Key)
	if err != nil || key.Curve != elliptic.P256() {
		return "", 401
	}
	var ch struct{ Nonce string }
	_, status := b.call(ctx, s.Info.Origin, "/_ir/api/device/challenge", "", map[string]string{"device": s.Device}, &ch)
	if status != 200 || ch.Nonce == "" {
		return "", 502
	}
	digest := sha256.Sum256(proofMessage(s.Info.Origin, s.Device, ch.Nonce))
	x, y, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", 502
	}
	sig := make([]byte, 64)
	x.FillBytes(sig[:32])
	y.FillBytes(sig[32:])
	var reply renewReply
	cookie, status := b.call(ctx, s.Info.Origin, "/_ir/api/device/renew", "", map[string]string{"device": s.Device, "nonce": ch.Nonce, "signature": serverEncoding.EncodeToString(sig)}, &reply)
	if status == 403 || status == 401 || status == 200 && !reply.OK {
		return "", 401
	}
	if status != 200 || cookie == "" {
		return "", 502
	}
	s.cookie, s.until = cookie, time.UnixMilli(reply.Until)
	return cookie, 200
}

func (b *serverBook) proxy(w http.ResponseWriter, r *http.Request, s *webServer, path string) {
	if !(strings.HasPrefix(path, "/v1/") || strings.HasPrefix(path, gate.AvatarPrefix) || path == "/_ir/api/session" || path == "/_ir/api/logout") || strings.Contains(path, "\\") || slices.Contains(strings.Split(path, "/"), "..") || r.Method == "CONNECT" || (isUpgrade(r) && !strings.EqualFold(r.Header.Get("Upgrade"), "websocket")) {
		writeJSON(w, 403, apiError{"no_permission"})
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(s.life, cancel)
	defer stop()
	defer cancel()
	cookie, status := b.credential(ctx, s)
	if status != 200 {
		if status == 401 {
			w.Header().Set("X-Iridium-Expired", "1")
		}
		writeJSON(w, status, apiError{"remote_login"})
		return
	}
	target, _ := url.Parse(s.Info.Origin)
	p := httputil.ReverseProxy{Transport: b.transport, ErrorLog: log.New(io.Discard, "", 0),
		Rewrite: func(q *httputil.ProxyRequest) {
			out := q.Out
			out.URL.Scheme, out.URL.Host, out.Host = target.Scheme, target.Host, target.Host
			out.URL.Path = path
			out.URL.RawPath = strings.TrimPrefix(r.URL.EscapedPath(), serverRoot+"/"+s.Info.ID)
			out.Header = onlyHeaders(out.Header, "Accept", "Content-Type", "Range", "X-Requested-With", "Connection", "Upgrade", "Sec-Websocket-Key", "Sec-Websocket-Version", "Sec-Websocket-Protocol", "Sec-Websocket-Extensions")
			out.Header.Set("Origin", s.Info.Origin)
			out.Header.Set("Cookie", cookie)
			out.Trailer = nil
		},
		ModifyResponse: func(res *http.Response) error {
			if res.StatusCode >= 300 && res.StatusCode < 400 {
				return errors.New("redirect")
			}
			res.Header = onlyHeaders(res.Header, "Content-Type", "Content-Disposition", "Content-Length", "Content-Range", "Accept-Ranges", "Connection", "Upgrade", "Sec-Websocket-Accept", "Sec-Websocket-Protocol", "Sec-Websocket-Extensions")
			res.Trailer = nil
			res.Header.Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors 'none'")
			previewPath := strings.Contains(path, "/files/") || strings.HasSuffix(path, "/web/files/content")
			if previewPath && (r.Method == http.MethodGet || r.Method == http.MethodHead) && files.HTMLPreview(r) && strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
				res.Header.Set("Content-Security-Policy", files.HTMLPreviewCSP)
			}
			res.Header.Set("Referrer-Policy", "no-referrer")
			res.Header.Set("X-Content-Type-Options", "nosniff")
			res.Header.Set("Cache-Control", "no-store")
			if res.StatusCode == 401 {
				res.Header.Set("X-Iridium-Expired", "1")
			}
			return nil
		}}
	p.ServeHTTP(w, r.WithContext(ctx))
}

func onlyHeaders(h http.Header, keys ...string) http.Header {
	out := http.Header{}
	for _, k := range keys {
		if v := h.Get(k); v != "" {
			out.Set(k, v)
		}
	}
	return out
}
