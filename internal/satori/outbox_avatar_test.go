package satori

import "testing"

func TestStripDataAvatar(t *testing.T) {
	u := &User{ID: "u1", Name: "Mirei", Avatar: "data:image/png;base64,AAAA"}
	ev := Event{
		Type:  "login-updated",
		Login: &Login{User: u},
		User:  u,
	}
	got := stripDataAvatar(ev)
	if got.Login.User.Avatar != "" || got.User.Avatar != "" {
		t.Fatalf("data URI avatar should be stripped: login=%q user=%q", got.Login.User.Avatar, got.User.Avatar)
	}
	// Original in-memory event remains untouched for live subscribers.
	if ev.Login.User.Avatar != "data:image/png;base64,AAAA" {
		t.Fatalf("original event mutated: %q", ev.Login.User.Avatar)
	}
	// Non-data URL avatars are preserved.
	urlUser := &User{ID: "u2", Avatar: "/v1/internal/avatars/u2?v=1"}
	ev2 := Event{Type: "login-updated", Login: &Login{User: urlUser}, User: urlUser}
	got2 := stripDataAvatar(ev2)
	if got2.Login.User.Avatar != "/v1/internal/avatars/u2?v=1" {
		t.Fatalf("URL avatar should be kept: %q", got2.Login.User.Avatar)
	}
}
