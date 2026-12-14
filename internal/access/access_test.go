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

// A Link's grant never lifts the host beyond what the Link shares, nor to admin or bash.
func TestToHost(t *testing.T) {
	adminBash := Grant{Admin: true, Bash: true, All: true}
	if g := ToHost(adminBash, true, nil); g.Admin || g.Bash || !g.All {
		t.Fatalf("admin[bash], the whole node shared: %+v", g)
	}
	if g := ToHost(Grant{All: true}, false, []int64{4, 7}); g.All || g.Admin || !slices.Equal(g.Guilds, []int64{4, 7}) {
		t.Fatalf("user, two groups shared: %+v", g)
	}
	if g := ToHost(Grant{Guilds: []int64{4, 9}}, false, []int64{4, 7}); !slices.Equal(g.Guilds, []int64{4}) {
		t.Fatalf("one group given, one of them shared: %+v", g)
	}
	if g := ToHost(Grant{}, true, nil); Tier(false, g) != "" {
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
