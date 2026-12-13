package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
)

const utilsUsage = `ir utils — maintenance tools (run only when asked or prompted by Iridium)

  ir utils names list [--scope <agent[/model]>] [--free] [--json]
  ir utils names add [--for <agent[/model],...>] [--groups <json>] <name>...
  ir utils names remove <name>...

Scopes: omit --for for all agents/models ("*"). Otherwise comma-separated agent
names (claude, codex, agy, dsh, pi) or agent/model patterns (agy/gemini-*, claude/opus).
Draw order prefers model-specific > agent-specific > universal ("*").
`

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
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(e.out, utilsUsage)
		return exitDone
	}
	switch args[0] {
	case "list", "ls":
		return cmdUtilsNamesList(e, args[1:])
	case "add":
		return cmdUtilsNamesAdd(e, args[1:])
	case "remove", "rm", "delete", "del":
		return cmdUtilsNamesRemove(e, args[1:])
	default:
		fmt.Fprintf(e.err, "ir utils names: unknown action %q\n\n%s", args[0], utilsUsage)
		return exitError
	}
}

func cmdUtilsNamesList(e *env, args []string) int {
	var scopeFilter string
	var freeOnly, asJSON bool
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--free":
			freeOnly = true
		case "--json":
			asJSON = true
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
	if err := e.do("GET", "/v1/internal/utils/names", nil, &pool); err != nil {
		return failed(e.err, "utils names list", err)
	}
	var entries []api.NamePoolEntry
	for _, item := range pool.Entries {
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
	fmt.Fprintf(e.out, "pool: %d total, %d active, %d free\n", pool.Total, pool.Active, pool.Free)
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
		fmt.Fprintf(e.out, "  %-18s %-20s %s\n", item.Name, sc, state)
	}
	return exitDone
}

func cmdUtilsNamesAdd(e *env, args []string) int {
	var scopes []string
	var groupsJSON string
	var names []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--for", "--scope":
			if i+1 >= len(args) {
				fmt.Fprintf(e.err, "ir utils names add: %s needs a value\n", args[i])
				return exitError
			}
			i++
			scopes = append(scopes, args[i])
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
	req := api.NamePoolAdd{Names: names, Scopes: scopes}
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
	var res api.NamePoolAddResult
	if err := e.do("POST", "/v1/internal/utils/names", req, &res); err != nil {
		return failed(e.err, "utils names add", err)
	}
	fmt.Fprintf(e.out, "added %d, updated %d (pool: %d total, %d free)\n", res.Added, res.Updated, res.Total, res.Free)
	if len(res.Invalid) > 0 {
		fmt.Fprintf(e.err, "skipped invalid names: %s\n", strings.Join(res.Invalid, ", "))
	}
	return exitDone
}

func cmdUtilsNamesRemove(e *env, args []string) int {
	var names []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			fmt.Fprintf(e.err, "ir utils names remove: unknown flag %q\n", a)
			return exitError
		}
		names = append(names, splitNames(a)...)
	}
	if len(names) == 0 {
		fmt.Fprintf(e.err, "ir utils names remove: provide at least one name\n")
		return exitError
	}
	var res api.NamePoolRemoveResult
	if err := e.do("DELETE", "/v1/internal/utils/names", api.NamePoolRemove{Names: names}, &res); err != nil {
		return failed(e.err, "utils names remove", err)
	}
	fmt.Fprintf(e.out, "removed %d (pool: %d total, %d free)\n", res.Removed, res.Total, res.Free)
	return exitDone
}

func splitNames(s string) []string {
	repl := strings.NewReplacer(",", " ", "，", " ", "、", " ", "\t", " ", "\n", " ", "\r", " ")
	return strings.Fields(repl.Replace(s))
}
