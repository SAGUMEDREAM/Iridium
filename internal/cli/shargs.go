package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// shArgs is ir sh's arguments after its name, read: where, its own flags, and the command line or
// the text typed (rest; typing: there is one).
type shArgs struct {
	wait   int
	at     string
	mode   string // --full, --stop, --tail, --keys; "": none
	keys   []string
	pin    bool
	tail   int
	rest   []string
	typing bool
}

// winArgs is ir cmd's and ir ps's: where, how long, the command line.
type winArgs struct {
	wait int
	at   string
	rest []string
}

// errShUsage: the arguments are not as the usage says; it is shown.
var errShUsage = errors.New("usage")

// shArgsFailed is ir sh's, ir cmd's or ir ps's exit for arguments parseSh or parseWin refused.
func shArgsFailed(e *env, err error, usage string) int {
	if errors.Is(err, errShUsage) {
		fmt.Fprint(e.err, usage)
		return exitError
	}
	return e.fail(err)
}

// parseSh reads ir sh's arguments (args has at least one: none, or --mine alone, is the list).
func parseSh(args []string) (a shArgs, err error) {
	// --wait may come first too.
	if len(args) >= 3 && args[0] == "--wait" {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 0 {
			return a, errors.New("--wait takes seconds")
		}
		a.wait, args = n, args[2:]
	}
	if len(args) == 0 {
		return a, errShUsage
	}
	a.at, args = args[0], args[1:]
	// Its own flags come before the --, or where there is none before anything else.
	for len(args) > 0 && strings.HasPrefix(args[0], "--") && args[0] != "--" {
		switch f := args[0]; f {
		case "--wait":
			if len(args) < 2 {
				return a, errShUsage
			}
			n, err := strconv.Atoi(args[1])
			if err != nil || n < 0 {
				return a, errors.New("--wait takes seconds")
			}
			a.wait, args = n, args[2:]
			continue
		case "--pin":
			a.pin, args = true, args[1:]
			continue
		case "--full", "--stop":
			a.mode, args = f, args[1:]
			continue
		case "--tail":
			if len(args) < 2 {
				return a, errShUsage
			}
			n, err := strconv.Atoi(args[1])
			if err != nil || n < 1 {
				return a, errors.New("--tail takes a number of lines")
			}
			a.mode, a.tail, args = f, n, args[2:]
			continue
		case "--keys":
			a.mode, a.keys, args = f, args[1:], nil
			continue
		}
		break
	}
	a.typing = len(args) > 0
	if a.typing && args[0] == "--" {
		args = args[1:]
	}
	a.rest = args
	return a, nil
}

// parseWin reads ir cmd's and ir ps's arguments: --wait anywhere before the command line.
func parseWin(args []string) (a winArgs, err error) {
	for i := 0; i < len(args); i++ {
		switch x := args[i]; {
		case x == "--wait" && i+1 < len(args):
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 0 {
				return a, errors.New("--wait takes seconds")
			}
			a.wait = n
			i++
			continue
		case x == "--" && a.at != "":
			a.rest = args[i+1:]
		case a.at == "" && !strings.HasPrefix(x, "--"):
			a.at = x
			continue
		case a.at != "" && !strings.HasPrefix(x, "--"):
			a.rest = args[i:]
		default:
			return a, errShUsage
		}
		break
	}
	return a, nil
}

// withStdinLine is ir's arguments with the command line (ir sh, ir cmd, ir ps) or the text typed
// (ir sh <terminal>) read from stdin, after a --, when the arguments give none and stdin is a pipe
// or a file (a heredoc: ir sh X <<'EOF'): nothing in it is the local shell's to read, quotes and
// all (kumo, 2026-12-16). A terminal or /dev/null as stdin (a person typing, an agent's tool) is
// not read; nor is an empty one.
func withStdinLine(args []string, stdin *os.File) []string {
	if len(args) < 2 || args[1] == "-h" || args[1] == "--help" {
		return args
	}
	switch args[0] {
	case "sh":
		if len(args) == 2 && args[1] == "--mine" {
			return args
		}
		a, err := parseSh(args[1:])
		if err != nil || a.typing || a.mode != "" {
			return args
		}
	case "cmd", "ps":
		a, err := parseWin(args[1:])
		if err != nil || a.at == "" || len(a.rest) > 0 {
			return args
		}
	default:
		return args
	}
	if st, err := stdin.Stat(); err != nil || st.Mode()&os.ModeNamedPipe == 0 && !st.Mode().IsRegular() {
		return args
	}
	b, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
	line := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if err != nil || strings.TrimSpace(line) == "" {
		return args
	}
	return append(args[:len(args):len(args)], "--", line)
}
