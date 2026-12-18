package satori

import (
	"strings"
	"testing"
)

func TestStripDataAvatar(t *testing.T) {
	u1 := &User{ID: "u1", Name: "Mirei", Avatar: "data:image/png;base64,AAAA"}
	u2 := &User{ID: "u1", Name: "Mirei", Avatar: "data:image/png;base64,BBBB"}
	ev1 := Event{Type: "login-updated", Login: &Login{User: u1}, User: u1}
	ev2 := Event{Type: "login-updated", Login: &Login{User: u2}, User: u2}

	got1 := stripDataAvatar(ev1)
	got2 := stripDataAvatar(ev2)
	if !strings.HasPrefix(got1.Login.User.Avatar, "sha256:") || got1.User.Avatar != got1.Login.User.Avatar {
		t.Fatalf("expected sha256 digest placeholder: login=%q user=%q", got1.Login.User.Avatar, got1.User.Avatar)
	}
	if got1.User.Avatar == got2.User.Avatar {
		t.Fatalf("distinct avatars must yield distinct digests: %q", got1.User.Avatar)
	}
	// Original in-memory event remains untouched for live subscribers.
	if ev1.Login.User.Avatar != "data:image/png;base64,AAAA" {
		t.Fatalf("original event mutated: %q", ev1.Login.User.Avatar)
	}
	// Reloading clears synthetic digest placeholders so clients never receive them as image URLs.
	reloaded := clearAvatarDigest(got1)
	if reloaded.Login.User.Avatar != "" || reloaded.User.Avatar != "" {
		t.Fatalf("reloaded event should clear sha256 placeholder: %+v", reloaded.User)
	}
	// Non-data URL avatars are preserved.
	urlUser := &User{ID: "u2", Avatar: "/v1/internal/avatars/u2?v=1"}
	evURL := Event{Type: "login-updated", Login: &Login{User: urlUser}, User: urlUser}
	gotURL := stripDataAvatar(evURL)
	if gotURL.Login.User.Avatar != "/v1/internal/avatars/u2?v=1" {
		t.Fatalf("URL avatar should be kept: %q", gotURL.Login.User.Avatar)
	}
}
