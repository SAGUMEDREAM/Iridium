package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"unicode"

	"github.com/kumoSleeping/iridium/internal/api"
)

const utilsUsage = `ir utils — maintenance tools (run only when asked or prompted by Iridium)

  ir utils names list [--node <name>] [--free] [--json]
  ir utils names add [--node <name>] <name>...
  ir utils names remove [--node <name>] <name>...

The name pool: the built-in names (common Japanese given names) and the names
added here. A new agent without a name of its own draws a free one: no agent or
login goes by it, and no role card keeps it as its agentName. Built-in names
cannot be removed. All actions accept --node <name> for a linked node (ir api
GET internal/nodes). add reads names from stdin when none are given.

Examples:
  ir utils names add Tomori Anon Rana
  ir utils names list --free
`

func namePoolPath(node string) string {
	path := "/v1/internal/utils/names"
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
			return e.failf("ir utils names: --node needs a value")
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
	case "add":
		return cmdUtilsNamesAdd(e, node, args[1:])
	case "remove", "rm", "delete", "del":
		return cmdUtilsNamesRemove(e, node, args[1:])
	default:
		fmt.Fprintf(e.err, "ir utils names: unknown action %q\n\n%s", args[0], utilsUsage)
		return exitError
	}
}

// namesArgs reads --node and the names (split at spaces and commas) of args; flags are the other
// flags allowed, set true where given.
func namesArgs(e *env, what string, node *string, args []string, flags map[string]*bool) ([]string, bool) {
	var names []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--node":
			if i+1 >= len(args) {
				e.failf("ir utils names %s: --node needs a value", what)
				return nil, false
			}
			i++
			*node = args[i]
		case flags[args[i]] != nil:
			*flags[args[i]] = true
		case strings.HasPrefix(args[i], "-"):
			e.failf("ir utils names %s: unknown flag %q", what, args[i])
			return nil, false
		default:
			names = append(names, splitNames(args[i])...)
		}
	}
	return names, true
}

func cmdUtilsNamesList(e *env, node string, args []string) int {
	var freeOnly, asJSON bool
	names, ok := namesArgs(e, "list", &node, args, map[string]*bool{"--free": &freeOnly, "--json": &asJSON})
	if !ok {
		return exitError
	}
	if len(names) > 0 {
		return e.failf("ir utils names list: unexpected %q", names[0])
	}
	var pool api.NamePool
	if err := e.do("GET", namePoolPath(node), nil, &pool); err != nil {
		return failed(e.err, "utils names list", err)
	}
	entries := make([]api.NamePoolEntry, 0, len(pool.Entries))
	for _, item := range pool.Entries {
		if !freeOnly || !item.Active && item.Reserved == "" {
			entries = append(entries, item)
		}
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
		kind := "added"
		if item.Builtin {
			kind = "built-in"
		}
		state := "free"
		switch {
		case item.Active:
			state = "active"
			if item.Agent != "" {
				state += " (" + string(item.Agent)
				if item.Model != "" {
					state += "/" + item.Model
				}
				state += ")"
			}
			if item.Role != "" {
				state += " " + item.Role
			}
		case item.UsedEver:
			state = "free (used)"
		}
		if item.Reserved != "" {
			state += ", reserved by role " + item.Reserved
		}
		fmt.Fprintf(e.out, "  %-18s %-9s %s\n", item.Name, kind, state)
	}
	return exitDone
}

func cmdUtilsNamesAdd(e *env, node string, args []string) int {
	names, ok := namesArgs(e, "add", &node, args, nil)
	if !ok {
		return exitError
	}
	// When invoked locally with piped stdin and no names, read them from stdin.
	if len(names) == 0 && e.at == nil && !isTerminal(os.Stdin) {
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			return failed(e.err, "utils names add", err)
		}
		names = splitNames(string(raw))
	}
	if len(names) == 0 {
		return e.failf("ir utils names add: provide names or pipe them on stdin")
	}
	var res api.NamePoolAddResult
	if err := e.do("POST", namePoolPath(node), api.NamePoolAdd{Names: names}, &res); err != nil {
		return failed(e.err, "utils names add", err)
	}
	if res.Node != "" {
		fmt.Fprintf(e.out, "node %s: added %d (pool: %d total, %d free)\n", res.Node, res.Added, res.Total, res.Free)
	} else {
		fmt.Fprintf(e.out, "added %d (pool: %d total, %d free)\n", res.Added, res.Total, res.Free)
	}
	if len(res.Invalid) > 0 {
		fmt.Fprintf(e.err, "skipped invalid names: %s\n", strings.Join(res.Invalid, ", "))
	}
	return exitDone
}

func cmdUtilsNamesRemove(e *env, node string, args []string) int {
	names, ok := namesArgs(e, "remove", &node, args, nil)
	if !ok {
		return exitError
	}
	if len(names) == 0 {
		return e.failf("ir utils names remove: provide at least one name")
	}
	var res api.NamePoolRemoveResult
	if err := e.do("DELETE", namePoolPath(node), api.NamePoolRemove{Names: names}, &res); err != nil {
		return failed(e.err, "utils names remove", err)
	}
	if res.Node != "" {
		fmt.Fprintf(e.out, "node %s: removed %d (pool: %d total, %d free)\n", res.Node, res.Removed, res.Total, res.Free)
	} else {
		fmt.Fprintf(e.out, "removed %d (pool: %d total, %d free)\n", res.Removed, res.Total, res.Free)
	}
	if len(res.Builtin) > 0 {
		fmt.Fprintf(e.err, "built-in, not removed: %s\n", strings.Join(res.Builtin, ", "))
	}
	return exitDone
}

// splitNames splits s at spaces and commas.
func splitNames(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(",，、", r) })
}
