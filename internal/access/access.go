// Package access is what the interactive terminals may do (plan "交互终端"): everything, every
// terminal alike (the user, 2026-11-08), Claude as any other agent; what an app or login may use
// is its Perms (agents and folders, internal/server/perms.go).
package access

import (
	"errors"
	"slices"

	"github.com/kumoSleeping/iridium/internal/api"
)

// Denied is what a check refuses; the server answers 403.
type Denied struct{ Reason string }

func (d *Denied) Error() string { return d.Reason }

// IsDenied reports whether err is (or wraps) a Denied.
func IsDenied(err error) bool {
	var d *Denied
	return errors.As(err, &d)
}

// ErrManage refuses managing to one that may not.
var ErrManage = &Denied{"only people (logins of this node) and the host manage this"}

// A bound pair (docs/link.md "账号绑定") is one person on each machine: its grant there is the
// higher of what that machine gives each of the two logins.

// Grant is a machine's grant to a login (store.Access, api.MachineGrant).
type Grant = api.MachineGrant

// Higher is one person's grant of the two a machine gives it: each right either gives, the
// groups of both.
func Higher(a, b Grant) Grant {
	out := Grant{Admin: a.Admin || b.Admin, Bash: a.Bash || b.Bash, All: a.All || b.All}
	if !out.All {
		out.Guilds = slices.Clone(a.Guilds)
		for _, g := range b.Guilds {
			if !slices.Contains(out.Guilds, g) {
				out.Guilds = append(out.Guilds, g)
			}
		}
		slices.Sort(out.Guilds)
	}
	return out
}

// FromHost is a host grant as a Link roster has it: the Master's is Admin[Bash], the others the
// same tier (a Link has no Master).
func FromHost(master bool, g Grant) Grant {
	if master {
		return Grant{Admin: true, Bash: true, All: true}
	}
	return g
}

// ToHost is a Link roster grant as the host has it: the folder groups the Link shares (all:
// every group, host User), never admin or bash; a roster grant of some groups, those of them
// the Link shares.
func ToHost(g Grant, all bool, groups []int64) Grant {
	switch {
	case g.All && all:
		return Grant{All: true}
	case g.All:
		return Grant{Guilds: slices.Clone(groups)}
	case all:
		return Grant{Guilds: slices.Clone(g.Guilds)}
	}
	var out []int64
	for _, x := range g.Guilds {
		if slices.Contains(groups, x) {
			out = append(out, x)
		}
	}
	return Grant{Guilds: out}
}

// Tier names a grant's tier as the page does: master, admin_bash, admin, user, guilds, "" none.
func Tier(master bool, g Grant) string {
	switch {
	case master:
		return "master"
	case g.Bash:
		return "admin_bash"
	case g.Admin:
		return "admin"
	case g.All:
		return "user"
	case len(g.Guilds) > 0:
		return "guilds"
	}
	return ""
}
