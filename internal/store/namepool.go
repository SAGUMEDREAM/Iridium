package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/deliver"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
)

const defaultPoolNames = "Aki Akane Anzu Aoi Aya Botan Chie Chise Ema Emi En Fumi Fuyu Hana Haru Hina Hiro Hoshi Iori Itsuki Izumi Jun Kaede Kai Kana Kei Ken Kiri Kiyo Koto Kou Kuro Mai Maki Masa Mei Mika Mina Mio Mirai Mitsu Momiji Nagi Nao Natsu Nene Noa Rei Ren Riku Rin Rina Ritsu Rui Ryo Sakura Saki Sena Shima Shin Shun Sora Sumire Taki Tama Tetsu Toki Tsubaki Umi Wakaba Yoru Yui Yuki Yuna Zen"

func seedNamePool(tx *sql.Tx) error {
	ts := now()
	stmt, err := tx.Prepare(`INSERT OR IGNORE INTO name_pool (name, scopes, created_at, used_ever) VALUES (?, '[]', ?, 0)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, n := range strings.Fields(defaultPoolNames) {
		if _, err := stmt.Exec(n, ts); err != nil {
			return err
		}
	}
	// Mark names already held by existing agents as unlocked in the Pokédex.
	_, err = tx.Exec(`UPDATE name_pool SET used_ever = 1 WHERE name IN (SELECT name FROM agent_names)`)
	return err
}

// NormalizeScopes deduplicates and lowercases scopes; empty or containing "*" becomes nil (universal).
func NormalizeScopes(scopes []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, raw := range scopes {
		for _, part := range strings.Split(raw, ",") {
			s := strings.ToLower(strings.TrimSpace(part))
			if s == "" || s == "*" || s == "all" {
				return nil
			}
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	slices.Sort(out)
	return out
}

type poolReader interface {
	Query(string, ...any) (*sql.Rows, error)
}

func poolGroups(q poolReader) ([]api.NamePoolGroup, error) {
	rows, err := q.Query(`SELECT name,mode FROM name_pool_groups ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var groups []api.NamePoolGroup
	for rows.Next() {
		var g api.NamePoolGroup
		if err := rows.Scan(&g.Name, &g.Mode); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

var ErrPoolConflict = errors.New("a card or category with that name already exists")
var ErrNoPoolItem = errors.New("no such name or category")

func renamePoolItem(tx *sql.Tx, table, from, to string) error {
	res, err := tx.Exec("UPDATE "+table+" SET name=? WHERE name=?", to, from)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrPoolConflict
		}
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNoPoolItem
	}
	return err
}

// SetPoolGroup moves entries with their category when it is renamed.
func (s *Store) SetPoolGroup(g api.NamePoolGroup) error {
	return s.Tx(func(tx *sql.Tx) error {
		if g.PreviousName != "" && g.PreviousName != g.Name {
			if err := renamePoolItem(tx, "name_pool_groups", g.PreviousName, g.Name); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE name_pool SET pool_group=? WHERE pool_group=?`, g.Name, g.PreviousName); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`INSERT INTO name_pool_groups(name,mode) VALUES (?1,coalesce(nullif(?2,''),'auto'))
            ON CONFLICT(name) DO UPDATE SET mode=coalesce(nullif(?2,''),mode)`, g.Name, g.Mode)
		return err
	})
}

// RemovePoolGroup moves its names back to the default group, preserving scope, colour and history.
func (s *Store) RemovePoolGroup(name string) error {
	return s.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE name_pool SET pool_group='' WHERE pool_group=?`, name); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM name_pool_groups WHERE name=? AND name<>''`, name)
		return err
	})
}

// NamePool returns the entries and their group rules.
func (s *Store) NamePool() (api.NamePool, error) {
	return readPool(s.db)
}

func readPool(q poolReader) (api.NamePool, error) {
	groups, err := poolGroups(q)
	if err != nil {
		return api.NamePool{}, err
	}
	rows, err := q.Query(`SELECT n.name, n.scopes, n.pool_group, n.color, n.created_at, n.used_ever, n.random, coalesce(a.version,'')
        FROM name_pool n LEFT JOIN name_pool_avatars a ON a.name=n.name ORDER BY n.name`)
	if err != nil {
		return api.NamePool{}, err
	}
	defer rows.Close()
	out := api.NamePool{Groups: groups, Entries: []api.NamePoolEntry{}}
	for rows.Next() {
		var e api.NamePoolEntry
		var raw string
		if err := rows.Scan(&e.Name, &raw, &e.Group, &e.Color, &e.CreatedAt, &e.UsedEver, &e.Random, &e.Avatar); err != nil {
			return api.NamePool{}, err
		}
		if err := json.Unmarshal([]byte(raw), &e.Scopes); err != nil {
			return api.NamePool{}, err
		}
		out.Entries = append(out.Entries, e)
	}
	return out, rows.Err()
}

// PoolAvatar is a server-compressed image. List requests only read the version.
type PoolAvatar struct {
	Image   []byte
	Version string
}

func (s *Store) PoolAvatar(name string) (PoolAvatar, error) {
	var a PoolAvatar
	err := s.db.QueryRow(`SELECT image,version FROM name_pool_avatars WHERE name=?`, name).Scan(&a.Image, &a.Version)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoPoolItem
	}
	return a, err
}

// AddNamePool writes names, preferences and compressed portraits in a single transaction.
func (s *Store) AddNamePool(items []api.NamePoolItem, faces map[string]PoolAvatar) (added, updated int, err error) {
	ts := now()
	err = s.Tx(func(tx *sql.Tx) error {
		for _, item := range items {
			if item.PreviousName != "" && item.PreviousName != item.Name {
				if err := renamePoolItem(tx, "name_pool", item.PreviousName, item.Name); err != nil {
					return err
				}
			}
			if item.Group != nil && *item.Group != "" {
				if _, err := tx.Exec(`INSERT OR IGNORE INTO name_pool_groups(name) VALUES(?)`, *item.Group); err != nil {
					return err
				}
			}
			var scopes any
			if item.Scopes != nil {
				b, _ := json.Marshal(append([]string{}, NormalizeScopes(item.Scopes)...))
				scopes = string(b)
			}
			res, err := tx.Exec(`INSERT INTO name_pool(name,created_at,scopes,pool_group,color,random)
                VALUES(?,?,coalesce(?,'[]'),coalesce(?,''),coalesce(?,''),coalesce(?,1))
                ON CONFLICT(name) DO NOTHING`, item.Name, ts, scopes, item.Group, item.Color, item.Random)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n != 0 {
				added++
			} else {
				if _, err := tx.Exec(`UPDATE name_pool SET name=?1,scopes=coalesce(?2,scopes),pool_group=coalesce(?3,pool_group),
                    color=coalesce(?4,color),random=coalesce(?5,random) WHERE name=?1`, item.Name, scopes, item.Group, item.Color, item.Random); err != nil {
					return err
				}
				updated++
			}
			if a, ok := faces[item.Name]; ok {
				if len(a.Image) == 0 {
					_, err = tx.Exec(`DELETE FROM name_pool_avatars WHERE name=?`, item.Name)
				} else {
					_, err = tx.Exec(`INSERT INTO name_pool_avatars(name,image,version) VALUES(?,?,?)
                        ON CONFLICT(name) DO UPDATE SET image=excluded.image,version=excluded.version`, item.Name, a.Image, a.Version)
				}
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
	return
}

// RemoveNamePool deletes matching names from the pool (case-insensitive).
func (s *Store) RemoveNamePool(names []string) (removed int, err error) {
	err = s.Tx(func(tx *sql.Tx) error {
		for _, n := range names {
			n = strings.TrimSpace(n)
			if n == "" {
				continue
			}
			res, err := tx.Exec(`DELETE FROM name_pool WHERE name = ? COLLATE NOCASE`, n)
			if err != nil {
				return err
			}
			if k, _ := res.RowsAffected(); k > 0 {
				removed += int(k)
			}
		}
		return nil
	})
	return removed, err
}

// PoolTier classifies how an entry matches (agent, model):
// 0 = model-specific, 1 = agent-specific, 2 = universal, -1 = does not match.
func PoolTier(scopes []string, agent, model string) int {
	if len(scopes) == 0 {
		return 2
	}
	a := strings.ToLower(strings.TrimSpace(agent))
	m := strings.ToLower(strings.TrimSpace(model))
	best := -1
	for _, raw := range scopes {
		sc := strings.ToLower(strings.TrimSpace(raw))
		if sc == "" || sc == "*" {
			if best < 0 || best > 2 {
				best = 2
			}
			continue
		}
		if sa, sm, hasModel := strings.Cut(sc, "/"); hasModel {
			if a != "" && m != "" && (sa == "*" || sa == a) && matchModelPattern(sm, m) {
				return 0
			}
			continue
		}
		if a != "" && sc == a {
			if best < 0 || best > 1 {
				best = 1
			}
		}
	}
	return best
}

// matchModelPattern matches pattern against model (both lowercased): exact, glob (* / ?), or
// substring match (so "opus" matches "claude-opus-4-6" and "gemini-*" matches "gemini-4-neon").
func matchModelPattern(pattern, model string) bool {
	if pattern == "" || pattern == "*" || pattern == model {
		return true
	}
	if strings.ContainsAny(pattern, "*?[]") {
		if ok, err := path.Match(pattern, model); err == nil && ok {
			return true
		}
		return false
	}
	return strings.Contains(model, pattern)
}

// NameRequest assigns a new session's name. Nick is a choice, Preferred a template default.
type NameRequest struct {
	Session, Agent, Model string
	Nick, Preferred       string
	AvoidColors           map[api.Color]bool
}

type PoolDraw struct {
	Avatar    PoolAvatar
	Name      string
	Color     api.Color
	Auto      bool
	Remaining int
}

// AssignPoolName selects and claims a name under the same lock as visibility and manual renames.
func (s *Store) AssignPoolName(req NameRequest) (PoolDraw, error) {
	var draw PoolDraw
	err := s.Tx(func(tx *sql.Tx) error {
		active, err := s.activeNames(tx)
		if err != nil {
			return err
		}
		taken := make(map[string]bool, len(active))
		member := ident.AgentOf(s.Node(), req.Session)
		for _, a := range active {
			if a.Member != member {
				taken[gate.NameKey(a.Name)] = true
			}
		}
		pool, err := readPool(tx)
		if err != nil {
			return err
		}
		base, err := chooseName(pool, req, taken, &draw)
		if err != nil || draw.Name == "" {
			return err
		}
		if err := tx.QueryRow(`SELECT image,version FROM name_pool_avatars WHERE name=?`, base).Scan(&draw.Avatar.Image, &draw.Avatar.Version); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return putAgentName(tx, req.Session, draw.Name, base)
	})
	if err == nil && draw.Name != "" {
		s.nameRevision.Add(1)
	}
	return draw, err
}

// Free names precede duplicates across all scopes. Within each scope prefer an unused colour.
func chooseName(pool api.NamePool, req NameRequest, taken map[string]bool, draw *PoolDraw) (string, error) {
	rules := map[string]api.NamePoolGroup{}
	for _, g := range pool.Groups {
		rules[g.Name] = g
	}
	name := req.Nick
	if name == "" {
		name = req.Preferred
	}
	if name != "" {
		if !deliver.ValidNick(name) {
			return "", fmt.Errorf("%q: %w", name, ErrNickTaken)
		}
		draw.Name = name
		base := name
		for _, e := range pool.Entries {
			if strings.EqualFold(name, e.Name) {
				base, draw.Color = e.Name, e.Color
				break
			}
		}
		if taken[gate.NameKey(name)] {
			draw.Name = suffixedName(req.Session, name, taken, pool.Entries)
			if draw.Name == "" {
				return "", ErrNickTaken
			}
		}
		return base, nil
	}

	draw.Auto = true
	const scopes = 3 // model, agent, universal
	var buckets [2 * scopes][]api.NamePoolEntry
	for _, e := range pool.Entries {
		g := rules[e.Group]
		if !e.Random || g.Mode != "auto" || !deliver.ValidNick(e.Name) {
			continue
		}
		tier := PoolTier(e.Scopes, req.Agent, req.Model)
		if tier < 0 {
			continue
		}
		if taken[gate.NameKey(e.Name)] {
			tier += scopes
		} else {
			draw.Remaining++
		}
		buckets[tier] = append(buckets[tier], e)
	}
	for i, bucket := range buckets {
		if len(bucket) == 0 {
			continue
		}
		candidates := bucket
		if len(req.AvoidColors) > 0 {
			var free []api.NamePoolEntry
			for _, e := range bucket {
				if !req.AvoidColors[e.Color] {
					free = append(free, e)
				}
			}
			if len(free) > 0 {
				candidates = free
			}
		}
		e := candidates[rand.IntN(len(candidates))]
		draw.Name, draw.Color = e.Name, e.Color
		if i >= scopes {
			draw.Name = suffixedName(req.Session, e.Name, taken, pool.Entries)
			if draw.Name == "" {
				return "", ErrNickTaken
			}
		} else {
			draw.Remaining--
		}
		return e.Name, nil
	}
	return "", nil
}

// Reserve five characters for "-xxxx" within the 32-character nick limit. Skip collisions
// with active names and saved cards, even when two session IDs have the same prefix.
func suffixedName(id, base string, taken map[string]bool, entries []api.NamePoolEntry) string {
	prefix := []rune(base)
	prefix = prefix[:min(27, len(prefix))]
	start, err := strconv.ParseUint(id[:min(4, len(id))], 16, 16)
	if err != nil {
		start = uint64(rand.IntN(1 << 16))
	}
	for _, e := range entries {
		taken[gate.NameKey(e.Name)] = true
	}
	for i := range 1 << 16 {
		n := fmt.Sprintf("%s-%04x", string(prefix), uint16(start)+uint16(i))
		if !taken[gate.NameKey(n)] {
			return n
		}
	}
	return ""
}
