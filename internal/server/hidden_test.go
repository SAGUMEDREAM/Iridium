package server

import (
	"slices"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// 隐藏群组 (kumo #428): each login's own list of hidden groups, kept with its favorites; [] shows
// them all again.
func TestHiddenGroups(t *testing.T) {
	t.Parallel()
	l := start(t)
	var f api.Favorites
	l.want(200, "web", "PATCH", "/v1/internal/favorites", api.FavoritesPatch{Hidden: &[]string{"3", "node1/7", "3"}}, &f)
	if !slices.Equal(f.Hidden, []string{"3", "node1/7"}) {
		t.Fatalf("hidden: %v", f.Hidden)
	}
	l.want(200, "web", "GET", "/v1/internal/favorites", nil, &f)
	if !slices.Equal(f.Hidden, []string{"3", "node1/7"}) {
		t.Fatalf("read again: %v", f.Hidden)
	}
	l.want(400, "web", "PATCH", "/v1/internal/favorites", api.FavoritesPatch{Hidden: &[]string{" "}}, nil)
	var again api.Favorites
	l.want(200, "web", "PATCH", "/v1/internal/favorites", api.FavoritesPatch{Hidden: &[]string{}}, &again)
	if len(again.Hidden) != 0 {
		t.Fatalf("shown again: %v", again.Hidden)
	}
}
