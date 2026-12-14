package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/kumoSleeping/iridium/internal/api"
)

const utilsUsage = `ir utils — maintenance tools (run only when asked or prompted by Iridium)

  ir utils names list [--node <name>] [--scope <agent[/model]>] [--group <group>] [--color <color>] [--free] [--json]
  ir utils names add [--node <name>] [--for <scopes>] [--group <group>] [--color <color>] [--random|--manual] [--avatar <data>] [--groups <json>] <name[:color]>...
  ir utils names remove [--node <name>] <name>...
  ir utils names group list [--json]
  ir utils names group set <group> [--mode auto|pick|off]
  ir utils names group on|off|remove <group>

All actions accept --node <name> for a linked node (ir api GET internal/nodes).
Add keeps omitted fields. Use --for '*' for all agents, --group 默认 for the
default group, --color auto to clear a colour. Colours accept red, orange,
yellow, green, blue, purple, '#rgb', '#rrggbb' or 'rgb(r,g,b)'.
Scopes are comma-separated agents or agent/model patterns. --groups takes a
JSON map of scopes to names. New names are eligible for random draws by default.
Only auto groups take part in draws. Use --manual for a single name or pick for a group.
A repeated launch gets a four-digit hexadecimal suffix.
Group on selects auto. Removing a group moves its names to the default group.

Examples:
  ir utils names add --group MyGO Tomori:#77bbdd Anon:#ff8899
  ir utils names group set MyGO --mode pick
  ir utils names add --node StarFX-GServ --for 'agy/gemini-*' 'Rin:rgb(30,70,90)'
`

func namePoolPath(node string, groups bool) string {
	path := "/v1/internal/utils/names"
	if groups {
		path += "/groups"
	}
	node = strings.TrimSpace(node)
	if node == "" {
		return path
	}
	return path + "?node=" + url.QueryEscape(node)
}

func cmdUtils(e *env, args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(e.out, utilsUsage)
		return exitDone
	}
	switch args[0] {
	case "names":
		return cmdUtilsNames(e, args[1:])
	default:
		fmt.Fprintf(e.err, "ir utils: unknown subcommand %q\n\n%s", args[0], utilsUsage)
		return exitError
	}
}

func cmdUtilsNames(e *env, args []string) int {
	// Allow --node before the action too (e.g. `ir utils names --node X list`).
	var node string
	for len(args) > 0 && args[0] == "--node" {
		if len(args) < 2 {
			fmt.Fprintf(e.err, "ir utils names: --node needs a value\n")
			return exitError
		}
		node = args[1]
		args = args[2:]
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(e.out, utilsUsage)
		return exitDone
	}
	switch args[0] {
	case "list", "ls":
		return cmdUtilsNamesList(e, node, args[1:])
	case "group":
		return cmdUtilsNamesGroup(e, node, args[1:])
	case "add":
		return cmdUtilsNamesAdd(e, node, args[1:])
	case "remove", "rm", "delete", "del":
		return cmdUtilsNamesRemove(e, node, args[1:])
	default:
		fmt.Fprintf(e.err, "ir utils names: unknown action %q\n\n%s", args[0], utilsUsage)
		return exitError
	}
}

func cmdUtilsNamesList(e *env, node string, args []string) int {
	var scopeFilter string
	var group *string
	var color *api.Color
	var freeOnly, asJSON bool
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--free":
			freeOnly = true
		case "--json":
			asJSON = true
		case "--node":
			if i+1 >= len(args) {
				fmt.Fprintf(e.err, "ir utils names list: --node needs a value\n")
				return exitError
			}
			i++
			node = args[i]
		case "--group", "--color":
			if i+1 >= len(args) {
				return e.failf("ir utils names list: %s needs a value", args[i])
			}
			i++
			if args[i-1] == "--group" {
				group = new(poolGroupName(args[i]))
			} else {
				c, err := poolColor(args[i])
				if err != nil {
					return failed(e.err, "utils names list", err)
				}
				color = &c
			}
		case "--scope", "--for":
			if i+1 >= len(args) {
				fmt.Fprintf(e.err, "ir utils names list: %s needs a value\n", args[i])
				return exitError
			}
			i++
			scopeFilter = strings.ToLower(strings.TrimSpace(args[i]))
		default:
			fmt.Fprintf(e.err, "ir utils names list: unknown flag %q\n", args[i])
			return exitError
		}
	}
	var pool api.NamePool
	if err := e.do("GET", namePoolPath(node, false), nil, &pool); err != nil {
		return failed(e.err, "utils names list", err)
	}
	entries := make([]api.NamePoolEntry, 0, len(pool.Entries))
	for _, item := range pool.Entries {
		if group != nil && item.Group != *group || color != nil && item.Color != *color {
			continue
		}
		if freeOnly && item.Active {
			continue
		}
		if scopeFilter != "" {
			if scopeFilter == "*" {
				if len(item.Scopes) != 0 {
					continue
				}
			} else if !slices.ContainsFunc(item.Scopes, func(s string) bool { return strings.EqualFold(s, scopeFilter) }) {
				continue
			}
		}
		entries = append(entries, item)
	}
	if asJSON {
		pool.Entries = entries
		enc := json.NewEncoder(e.out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(pool)
		return exitDone
	}
	if pool.Node != "" {
		fmt.Fprintf(e.out, "pool (%s): %d total, %d active, %d free\n", pool.Node, pool.Total, pool.Active, pool.Free)
	} else {
		fmt.Fprintf(e.out, "pool: %d total, %d active, %d free\n", pool.Total, pool.Active, pool.Free)
	}
	for _, item := range entries {
		sc := "*"
		if len(item.Scopes) > 0 {
			sc = strings.Join(item.Scopes, ",")
		}
		state := "free"
		if item.Active {
			state = "active"
			if item.Agent != "" {
				state += " (" + string(item.Agent)
				if item.Model != "" {
					state += "/" + item.Model
				}
				state += ")"
			}
		} else if item.UsedEver {
			state = "free (used)"
		}
		if !item.Random {
			state += " (manual)"
		}
		if item.Role != "" {
			state += " " + item.Role
		}
		fmt.Fprintf(e.out, "  %-18s %-12s %-10s %-20s %s\n", item.Name, cmp.Or(item.Group, "默认"), cmp.Or(string(item.Color), "auto"), sc, state)
	}
	return exitDone
}

func cmdUtilsNamesAdd(e *env, node string, args []string) int {
	var scopes []string
	var groupsJSON string
	var req api.NamePoolAdd
	var names []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--node":
			if i+1 >= len(args) {
				fmt.Fprintf(e.err, "ir utils names add: --node needs a value\n")
				return exitError
			}
			i++
			node = args[i]
		case "--for", "--scope":
			if i+1 >= len(args) {
				fmt.Fprintf(e.err, "ir utils names add: %s needs a value\n", args[i])
				return exitError
			}
			i++
			scopes = append(scopes, args[i])
		case "--group", "--color":
			if i+1 >= len(args) {
				return e.failf("ir utils names add: %s needs a value", args[i])
			}
			i++
			if args[i-1] == "--group" {
				req.Group = new(poolGroupName(args[i]))
			} else {
				c, err := poolColor(args[i])
				if err != nil {
					return failed(e.err, "utils names add", err)
				}
				req.Color = &c
			}
		case "--random", "--manual":
			req.Random = new(args[i] == "--random")
		case "--avatar":
			if i+1 >= len(args) {
				return e.failf("ir utils names add: --avatar needs a value")
			}
			i++
			req.Avatar = &args[i]
		case "--groups":
			if i+1 >= len(args) {
				fmt.Fprintf(e.err, "ir utils names add: --groups needs JSON\n")
				return exitError
			}
			i++
			groupsJSON = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				fmt.Fprintf(e.err, "ir utils names add: unknown flag %q\n", args[i])
				return exitError
			}
			names = append(names, splitNames(args[i])...)
		}
	}
	req.Names, req.Scopes = names, scopes
	if groupsJSON != "" {
		if err := json.Unmarshal([]byte(groupsJSON), &req.Groups); err != nil {
			fmt.Fprintf(e.err, "ir utils names add: invalid --groups JSON: %v\n", err)
			return exitError
		}
	}
	// When invoked locally with piped stdin and no positional names/--groups, read from stdin.
	if len(req.Names) == 0 && len(req.Groups) == 0 && e.at == nil && !isTerminal(os.Stdin) {
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			return failed(e.err, "utils names add", err)
		}
		trimmed := strings.TrimSpace(string(raw))
		if strings.HasPrefix(trimmed, "{") {
			if err := json.Unmarshal([]byte(trimmed), &req.Groups); err != nil {
				fmt.Fprintf(e.err, "ir utils names add: invalid JSON on stdin: %v\n", err)
				return exitError
			}
		} else if trimmed != "" {
			req.Names = splitNames(trimmed)
		}
	}
	if len(req.Names) == 0 && len(req.Groups) == 0 {
		fmt.Fprintf(e.err, "ir utils names add: provide names, --groups JSON, or pipe stdin\n")
		return exitError
	}
	plain := req.Names[:0]
	for _, item := range req.Names {
		name, raw, colored := strings.Cut(item, ":")
		if !colored {
			plain = append(plain, item)
			continue
		}
		color, err := poolColor(raw)
		if err != nil {
			return failed(e.err, "utils names add", err)
		}
		req.Entries = append(req.Entries, api.NamePoolItem{Name: name, Color: &color})
	}
	req.Names = plain
	var res api.NamePoolAddResult
	if err := e.do("POST", namePoolPath(node, false), req, &res); err != nil {
		return failed(e.err, "utils names add", err)
	}
	if res.Node != "" {
		fmt.Fprintf(e.out, "node %s: added %d, updated %d (pool: %d total, %d free)\n", res.Node, res.Added, res.Updated, res.Total, res.Free)
	} else {
		fmt.Fprintf(e.out, "added %d, updated %d (pool: %d total, %d free)\n", res.Added, res.Updated, res.Total, res.Free)
	}
	if len(res.Invalid) > 0 {
		fmt.Fprintf(e.err, "skipped invalid names: %s\n", strings.Join(res.Invalid, ", "))
	}
	return exitDone
}

func cmdUtilsNamesRemove(e *env, node string, args []string) int {
	var names []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--node" {
			if i+1 >= len(args) {
				fmt.Fprintf(e.err, "ir utils names remove: --node needs a value\n")
				return exitError
			}
			i++
			node = args[i]
			continue
		}
		if strings.HasPrefix(args[i], "-") {
			fmt.Fprintf(e.err, "ir utils names remove: unknown flag %q\n", args[i])
			return exitError
		}
		names = append(names, splitNames(args[i])...)
	}
	if len(names) == 0 {
		fmt.Fprintf(e.err, "ir utils names remove: provide at least one name\n")
		return exitError
	}
	var res api.NamePoolRemoveResult
	if err := e.do("DELETE", namePoolPath(node, false), api.NamePoolRemove{Names: names}, &res); err != nil {
		return failed(e.err, "utils names remove", err)
	}
	if res.Node != "" {
		fmt.Fprintf(e.out, "node %s: removed %d (pool: %d total, %d free)\n", res.Node, res.Removed, res.Total, res.Free)
	} else {
		fmt.Fprintf(e.out, "removed %d (pool: %d total, %d free)\n", res.Removed, res.Total, res.Free)
	}
	return exitDone
}

func poolColor(s string) (api.Color, error) {
	if strings.EqualFold(s, "auto") {
		return "", nil
	}
	if c, ok := api.ParseColor(s); ok && c != "" {
		return c, nil
	}
	return "", fmt.Errorf("invalid colour %q", s)
}

func poolGroupName(s string) string {
	s = strings.TrimSpace(s)
	if s == "默认" {
		return ""
	}
	return s
}

func cmdUtilsNamesGroup(e *env, node string, args []string) int {
	if len(args) == 0 || args[0] == "--help" {
		fmt.Fprint(e.out, utilsUsage)
		return exitDone
	}
	action := args[0]
	var group api.NamePoolGroup
	var asJSON, haveName bool
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--node", "--mode":
			if i+1 == len(args) {
				return e.failf("ir utils names group: %s needs a value", arg)
			}
			i++
			switch arg {
			case "--node":
				node = args[i]
			case "--mode":
				group.Mode = args[i]
			}
		case "--json":
			asJSON = true
		default:
			if strings.HasPrefix(arg, "-") || haveName || strings.TrimSpace(arg) == "" {
				return e.failf("ir utils names group: unexpected %q", arg)
			}
			group.Name, haveName = poolGroupName(arg), true
		}
	}
	if (action == "list") == haveName || action != "set" && group.Mode != "" {
		return e.failf("ir utils names group: check the group name and options\n%s", utilsUsage)
	}
	method := "POST"
	var body any = &group
	switch action {
	case "list":
		method, body = "GET", nil
	case "on":
		group.Mode = "auto"
	case "off":
		group.Mode = "off"
	case "remove":
		method = "DELETE"
	case "set":
	default:
		return e.failf("ir utils names group: unknown action %q", action)
	}
	var pool api.NamePool
	if err := e.do(method, namePoolPath(node, action != "list"), body, &pool); err != nil {
		return failed(e.err, "utils names group "+action, err)
	}
	if asJSON {
		_ = json.NewEncoder(e.out).Encode(pool.Groups)
		return exitDone
	}
	for _, g := range pool.Groups {
		fmt.Fprintf(e.out, "  %-18s %s\n", cmp.Or(g.Name, "默认"), g.Mode)
	}
	return exitDone
}

// A comma separates names except inside a colour such as "Rin:rgb(0, 24, 64)".
func splitNames(s string) []string {
	var names []string
	start := 0
	inside := false
	for i, r := range s {
		switch r {
		case '(':
			inside = true
		case ')':
			inside = false
		default:
			if !inside && (unicode.IsSpace(r) || strings.ContainsRune(",，、", r)) {
				if i > start {
					names = append(names, s[start:i])
				}
				start = i + len(string(r))
			}
		}
	}
	if start < len(s) {
		names = append(names, s[start:])
	}
	return names
}
