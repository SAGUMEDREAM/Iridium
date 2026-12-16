package store

import (
	"errors"
	"testing"
)

// A group in another, one level (kumo #477): in a group at the top, holding none itself; a
// parent deleted, its subgroups back at the top.
func TestWorkspaceParent(t *testing.T) {
	s, _ := open(t)
	a, _ := s.AddWorkspace("a", "")
	b, _ := s.AddWorkspace("b", "")
	c, _ := s.AddWorkspace("c", "")
	if err := s.SetWorkspaceParent(b, a); err != nil {
		t.Fatal(err)
	}
	if w, _ := s.Workspace(b); w.Parent != a {
		t.Fatalf("b in a: %+v", w)
	}
	for _, x := range []struct{ id, parent int64 }{{c, b}, {a, c}, {a, a}} {
		if err := s.SetWorkspaceParent(x.id, x.parent); !errors.Is(err, ErrNesting) {
			t.Fatalf("%d in %d: %v", x.id, x.parent, err)
		}
	}
	if err := s.SetWorkspaceParent(c, 99); !errors.Is(err, ErrNoWorkspace) {
		t.Fatalf("in none: %v", err)
	}
	if err := s.DeleteWorkspace(a, false); err != nil {
		t.Fatal(err)
	}
	if w, _ := s.Workspace(b); w.Parent != 0 {
		t.Fatalf("b after a went: %+v", w)
	}
	if err := s.SetWorkspaceParent(c, b); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWorkspaceParent(c, 0); err != nil {
		t.Fatal(err)
	}
}
