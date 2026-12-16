package server

import (
	"errors"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// This Iridium's own name as a node (PUT internal/name, docs/node.md "名字"): a manager's; one no
// other node here has; the old one still this node's till a node takes it.
func TestOwnName(t *testing.T) {
	t.Parallel()
	l := start(t)
	was := l.s.ownName()
	// An app by this node's own name: taken, and told so (a Link's row: 与本机同名).
	if _, _, err := l.s.gate().CreateApp(was, linkAppType); !errors.Is(err, gate.ErrNameTaken) || !errors.Is(err, gate.ErrOwnName) {
		t.Fatalf("an app by this node's name: %v", err)
	}
	var got api.OwnName
	l.want(403, "agent", "PUT", "/v1/internal/name", api.OwnName{Name: "box"}, nil)
	l.want(422, "socket", "PUT", "/v1/internal/name", api.OwnName{Name: "a/b"}, nil)
	l.want(200, "socket", "PUT", "/v1/internal/name", api.OwnName{Name: "box"}, &got)
	if got.Name != "box" || l.s.ownName() != "box" || !l.s.ownNamed("box") || !l.s.ownNamed(was) {
		t.Fatalf("named %+v: own %q, old %q still: %v", got, l.s.ownName(), was, l.s.ownNamed(was))
	}
	l.want(200, "socket", "PUT", "/v1/internal/name", api.OwnName{Name: "box"}, &got) // its own name again
	// A node by the old name: the old one is that node's now; another node's name is not taken.
	if _, _, err := l.s.gate().CreateApp(was, linkAppType); err != nil {
		t.Fatal(err)
	}
	if l.s.ownNamed(was) {
		t.Fatal("an old name another node has still this node's")
	}
	l.want(409, "socket", "PUT", "/v1/internal/name", api.OwnName{Name: was}, nil)
}
