package webapp

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type loginKey struct{}

// desktopFiles is opt-in local operator configuration. A login name is never
// sufficient to claim a desktop identity.
func desktopFiles(login string) (string, []byte, []byte, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", nil, nil, err
	}
	dir := filepath.Join(base, "Iridium")
	raw, err := os.ReadFile(filepath.Join(dir, "web-desktop.json"))
	if err != nil {
		return "", nil, nil, err
	}
	var binding struct{ Login string }
	if json.Unmarshal(raw, &binding) != nil || binding.Login == "" || binding.Login != login {
		return "", nil, nil, nil
	}
	config, err := os.ReadFile(filepath.Join(dir, "app.json"))
	if err != nil {
		return "", nil, nil, err
	}
	keys, err := os.ReadFile(filepath.Join(dir, "device-keys.json"))
	return string(raw), config, keys, err
}

// prepareDesktop borrows only the configured person's already-verified native
// device keys. Other logins and unauthenticated requests never read those keys.
// Credentials stay in the gateway and are never copied into its persisted lists.
func (b *serverBook) prepareDesktop(r *http.Request) {
	owner := SessionOf(r.Context())
	login, _ := r.Context().Value(loginKey{}).(string)
	if owner == "" || login == "" {
		return
	}
	binding, config, raw, err := desktopFiles(login)
	if err != nil || binding == "" {
		b.mu.Lock()
		for _, s := range b.desktop[owner] {
			s.stop()
		}
		delete(b.desktop, owner)
		delete(b.desktopStamp, owner)
		b.mu.Unlock()
		return
	}
	b.desktopMu.Lock()
	defer b.desktopMu.Unlock()
	binding, config, raw, err = desktopFiles(login)
	stamp := ""
	if err == nil && binding != "" {
		sum := sha256.Sum256(append(append([]byte(binding), config...), raw...))
		stamp = hex.EncodeToString(sum[:])
	}
	b.mu.Lock()
	if b.desktop == nil {
		b.desktop = map[string][]*webServer{}
		b.desktopStamp = map[string]string{}
	}
	old := b.desktop[owner]
	same := b.desktopStamp[owner] == stamp
	b.mu.Unlock()
	if same {
		return
	}
	next := []*webServer{}
	requestedStamp := stamp
	defer func() {
		// A local binding can be revoked while the upstream renewal is in flight.
		currentBinding, currentConfig, currentRaw, currentErr := desktopFiles(login)
		currentStamp := ""
		if currentErr == nil && currentBinding != "" {
			sum := sha256.Sum256(append(append([]byte(currentBinding), currentConfig...), currentRaw...))
			currentStamp = hex.EncodeToString(sum[:])
		}
		if currentStamp != requestedStamp {
			for _, s := range next {
				if !containsDesktop(old, s) {
					s.stop()
				}
			}
			next, stamp = nil, ""
		}
		b.mu.Lock()
		if r.Context().Err() != nil && currentStamp == requestedStamp {
			for _, s := range next {
				if !containsDesktop(old, s) {
					s.stop()
				}
			}
			b.mu.Unlock()
			return
		}
		for _, s := range old {
			if !containsDesktop(next, s) {
				s.stop()
			}
		}
		b.desktop[owner] = next
		// Failed renewal can recover without changing the desktop file.
		b.desktopStamp[owner] = stamp
		b.mu.Unlock()
	}()
	if stamp == "" {
		return
	}
	var native struct {
		Servers []struct {
			URL, Name, Title string
			Local, LoggedIn  bool
		}
	}
	var keys map[string]struct{ Device, Key string }
	if json.Unmarshal(config, &native) != nil || json.Unmarshal(raw, &keys) != nil {
		return
	}
	for _, record := range native.Servers {
		origin := strings.TrimSuffix(record.URL, "/")
		k := keys[origin]
		if record.Local || !record.LoggedIn || !b.allowed[origin] || k.Device == "" || k.Key == "" {
			continue
		}
		pkcs8, e := base64.StdEncoding.DecodeString(k.Key)
		if e != nil {
			continue
		}
		parsed, e := x509.ParsePKCS8PrivateKey(pkcs8)
		if e != nil {
			continue
		}
		key, ok := parsed.(*ecdsa.PrivateKey)
		if !ok || key.Curve != elliptic.P256() {
			continue
		}
		der, e := x509.MarshalECPrivateKey(key)
		if e != nil {
			continue
		}
		var s *webServer
		for _, prev := range old {
			if prev.Info.Origin == origin && prev.Device == k.Device && bytes.Equal(prev.Key, der) {
				s = prev
				break
			}
		}
		if s == nil {
			id := sha256.Sum256([]byte(login + "\x00" + origin + "\x00" + k.Device))
			s = &webServer{Info: serverInfo{ID: "desktop-" + hex.EncodeToString(id[:16]), Origin: origin, Label: record.Title, Name: record.Name, Desktop: true}, Key: der, Device: k.Device}
			s.life, s.stop = context.WithCancel(context.Background())
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			cookie, status := b.credential(ctx, s)
			var me struct{ Node, Name string }
			if status == 200 {
				_, status = b.call(ctx, origin, "/v1/internal/me", cookie, nil, &me)
			}
			cancel()
			if status != 200 || me.Node == "" {
				s.stop()
				stamp = ""
				continue
			}
			s.Info.Node = me.Node
			if me.Name != "" {
				s.Info.Name = me.Name
			}
		}
		b.mu.Lock()
		s.Info.Label = record.Title
		b.mu.Unlock()
		next = append(next, s)
	}
}

func containsDesktop(list []*webServer, s *webServer) bool {
	for _, it := range list {
		if it == s {
			return true
		}
	}
	return false
}
