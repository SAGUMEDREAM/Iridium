package access

import (
	"slices"
	"testing"
)

func TestHigher(t *testing.T) {
	user := Grant{All: true}
	admin := Grant{Admin: true, All: true}
	if g := Higher(user, admin); !g.Admin || !g.All || g.Bash {
		t.Fatalf("user, admin: %+v", g)
	}
	if g := Higher(Grant{Guilds: []int64{3, 1}}, Grant{Guilds: []int64{2, 3}}); g.All || !slices.Equal(g.Guilds, []int64{1, 2, 3}) {
		t.Fatalf("groups: %+v", g)
	}
	if g := Higher(Grant{Guilds: []int64{1}}, user); !g.All || g.Guilds != nil {
		t.Fatalf("groups, user: %+v", g)
	}
	if g := Higher(Grant{}, Grant{}); Tier(false, g) != "" {
		t.Fatalf("none: %+v", g)
	}
}

func TestFromHost(t *testing.T) {
	if g := FromHost(true, Grant{}); Tier(false, g) != "admin_bash" {
		t.Fatalf("master: %+v", g)
	}
	if g := FromHost(false, Grant{Admin: true, All: true}); Tier(false, g) != "admin" {
		t.Fatalf("admin: %+v", g)
	}
	// The example of docs/link.md "账号绑定": the Master at one node, User by the other's Link.
	if g := Higher(Grant{All: true}, FromHost(true, Grant{})); Tier(false, g) != "admin_bash" {
		t.Fatalf("master and user: %+v", g)
	}
}
