package store

import (
	"cmp"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/deliver"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
)

// The name pool (docs/channels.md "名字池"): the built-in names (names.json, common Japanese given
// names) and the ones added here (name_pool). A new agent draws a free one: no active agent or
// login goes by it, and no role card keeps it as its agentName.

//go:embed names.json
var namesJSON []byte

// builtinNames are the built-in names, as names.json lists them.
var builtinNames = func() []string {
	var out []string
	if err := json.Unmarshal(namesJSON, &out); err != nil {
		panic(err)
	}
	return out
}()

// BuiltinName says whether name (any case) is a built-in one.
func BuiltinName(name string) bool {
	return slices.ContainsFunc(builtinNames, func(n string) bool { return strings.EqualFold(n, name) })
}

type poolReader interface {
	Query(string, ...any) (*sql.Rows, error)
}

// NamePool is the pool's entries by name, each with the role card that reserves it, if any, and
// whether an agent ever went by it; who holds each now is the server's to say.
func (s *Store) NamePool() ([]api.NamePoolEntry, error) {
	return readPool(s.db)
}

func readPool(q poolReader) ([]api.NamePoolEntry, error) {
	custom, err := strs(q, `SELECT name FROM name_pool`)
	if err != nil {
		return nil, err
	}
	reserved, err := reservedNames(q)
	if err != nil {
		return nil, err
	}
	used, err := strs(q, `SELECT DISTINCT name FROM agent_names`)
	if err != nil {
		return nil, err
	}
	usedEver := map[string]bool{}
	for _, n := range used {
		usedEver[gate.NameKey(n)] = true
	}
	seen := map[string]bool{}
	out := make([]api.NamePoolEntry, 0, len(builtinNames)+len(custom))
	add := func(name string, builtin bool) {
		k := gate.NameKey(name)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, api.NamePoolEntry{Name: name, Builtin: builtin, Reserved: reserved[k], UsedEver: usedEver[k]})
	}
	for _, n := range builtinNames {
		add(n, true)
	}
	for _, n := range custom {
		add(n, false)
	}
	slices.SortFunc(out, func(a, b api.NamePoolEntry) int { return strings.Compare(gate.NameKey(a.Name), gate.NameKey(b.Name)) })
	return out, nil
}

// reservedNames are the role/decor cards' agentNames, by NameKey, each to its card's name (or
// agentName when it has no label, such as a decor card).
func reservedNames(q poolReader) (map[string]string, error) {
	rows, err := q.Query(`SELECT agent_name, name FROM roles WHERE agent_name <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var agentName, name string
		if err := rows.Scan(&agentName, &name); err != nil {
			return nil, err
		}
		out[gate.NameKey(agentName)] = cmp.Or(name, agentName)
	}
	return out, rows.Err()
}

// AddNamePool adds names (valid nicks) to the pool; a built-in or present one is not added again.
func (s *Store) AddNamePool(names []string) (added int, err error) {
	ts := now()
	err = s.Tx(func(tx *sql.Tx) error {
		for _, n := range names {
			if BuiltinName(n) {
				continue
			}
			res, err := tx.Exec(`INSERT INTO name_pool (name, created_at) VALUES (?, ?) ON CONFLICT (name) DO NOTHING`, n, ts)
			if err != nil {
				return err
			}
			k, err := res.RowsAffected()
			if err != nil {
				return err
			}
			added += int(k)
		}
		return nil
	})
	return added, err
}

// RemoveNamePool takes added names away (any case); the built-in ones stay (builtin).
func (s *Store) RemoveNamePool(names []string) (removed int, builtin []string, err error) {
	err = s.Tx(func(tx *sql.Tx) error {
		for _, n := range names {
			n = strings.TrimSpace(n)
			if BuiltinName(n) {
				builtin = append(builtin, n)
				continue
			}
			res, err := tx.Exec(`DELETE FROM name_pool WHERE name = ?`, n)
			if err != nil {
				return err
			}
			k, err := res.RowsAffected()
			if err != nil {
				return err
			}
			removed += int(k)
		}
		return nil
	})
	return removed, builtin, err
}

// NameRequest assigns a new session's name. Nick is a choice, Preferred its role's agentName.
// SuffixOnTaken appends -2, -3, ... when the requested name is already active (cosmetic decor cards).
type NameRequest struct {
	Session, Nick, Preferred string
	SuffixOnTaken            bool
}

// NumberedNick appends "-<n>" to base while keeping the result within a nick's 32-rune limit.
func NumberedNick(base string, n int) string {
	tail := "-" + strconv.Itoa(n)
	runes := []rune(base)
	if limit := 32 - len([]rune(tail)); len(runes) > limit {
		runes = runes[:max(limit, 1)]
	}
	return string(runes) + tail
}

func (s *Store) nextFreeNick(tx *sql.Tx, member, base string) (string, error) {
	active, err := s.activeNames(tx)
	if err != nil {
		return "", err
	}
	taken := make(map[string]bool, len(active))
	for _, a := range active {
		if a.Member != member {
			taken[gate.NameKey(a.Name)] = true
		}
	}
	for n := 2; ; n++ {
		cand := NumberedNick(base, n)
		if !deliver.Reserved(cand) && deliver.ValidNick(cand) && !taken[gate.NameKey(cand)] {
			return cand, nil
		}
	}
}

// PoolDraw is the name given (Name; "" none free) and, for a draw (Auto), how many stay free.
type PoolDraw struct {
	Name      string
	Auto      bool
	Remaining int
}

// AssignPoolName gives session Nick, else Preferred (ErrNickTaken where another goes by it, or
// "-2"/"-3"… when SuffixOnTaken is set for cosmetic decor cards), else a free name drawn at random,
// under the same lock as visibility and manual renames.
func (s *Store) AssignPoolName(req NameRequest) (PoolDraw, error) {
	var draw PoolDraw
	member := ident.AgentOf(s.Node(), req.Session)
	err := s.Tx(func(tx *sql.Tx) error {
		if name := cmp.Or(req.Nick, req.Preferred); name != "" {
			if !deliver.ValidNick(name) {
				return fmt.Errorf("%q: %w", name, ErrNickTaken)
			}
			if err := s.checkName(tx, member, name); err != nil {
				if !req.SuffixOnTaken || !errors.Is(err, ErrNickTaken) {
					return err
				}
				chosen, err2 := s.nextFreeNick(tx, member, name)
				if err2 != nil {
					return err2
				}
				name = chosen
			}
			draw.Name = name
			return putAgentName(tx, req.Session, name)
		}
		draw.Auto = true
		active, err := s.activeNames(tx)
		if err != nil {
			return err
		}
		taken := map[string]bool{}
		for _, a := range active {
			if a.Member != member {
				taken[gate.NameKey(a.Name)] = true
			}
		}
		pool, err := readPool(tx)
		if err != nil {
			return err
		}
		var free []string
		for _, e := range pool {
			if e.Reserved == "" && !taken[gate.NameKey(e.Name)] {
				free = append(free, e.Name)
			}
		}
		if len(free) == 0 {
			return nil
		}
		draw.Name = free[rand.IntN(len(free))]
		draw.Remaining = len(free) - 1
		return putAgentName(tx, req.Session, draw.Name)
	})
	if err == nil && draw.Name != "" {
		s.nameRevision.Add(1)
	}
	return draw, err
}
