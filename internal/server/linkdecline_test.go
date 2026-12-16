package server

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

// 不接受此共享 (kumo #440): B declines a group A shares, and A's link shares it no more; a link
// sharing every group gives every one but that.
func TestLinkDecline(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	g, err := a.s.st.AddWorkspace("g", filepath.Join(a.work, "g"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := a.s.st.AddWorkspace("h", filepath.Join(a.work, "h"))
	if err != nil {
		t.Fatal(err)
	}
	id := a.s.links.List()[0].ID
	shared := func() ([]int64, bool) {
		l, _ := a.s.links.Get(id)
		return l.Groups, l.All
	}
	decline := func(gid int64) {
		t.Helper()
		path := fmt.Sprintf("/v1/internal/nodes/%s/guilds/%d/decline", rm.App, gid)
		// B learns A's share a moment after A's change.
		for end := time.Now().Add(10 * time.Second); ; {
			code := b.do("socket", "POST", path, nil, nil)
			if code == 200 {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("decline %d: %d", gid, code)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+id, api.ServerLinkPatch{Groups: &[]int64{g, h}}, nil)
	decline(g)
	if gs, all := shared(); all || !slices.Equal(gs, []int64{h}) {
		t.Fatalf("after declining g: %v all=%v", gs, all)
	}

	all := true
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+id, api.ServerLinkPatch{All: &all}, nil)
	decline(h)
	if gs, all := shared(); all || slices.Contains(gs, h) || !slices.Contains(gs, g) {
		t.Fatalf("after declining h of all: %v all=%v", gs, all)
	}
}
