package cli

import (
	"reflect"
	"testing"
)

func TestReorderFlags(t *testing.T) {
	got := reorderFlags(
		[]string{"12-15", "--right", "--wait", "5", "--until=fixed"},
		map[string]bool{"right": true, "double": true, "middle": true},
	)
	want := []string{"--right", "--wait", "5", "--until=fixed", "12-15"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	// Negative numeric values like --dy -5 must stay attached to --dy, not treated as flags.
	got = reorderFlags([]string{"here", "--dy", "-5", "--wait", "0.5"}, nil)
	want = []string{"--dy", "-5", "--wait", "0.5", "here"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseGlobalsAnywhere(t *testing.T) {
	g, cmd, rest, err := parseGlobals([]string{"status", "--plain", "--session", "demo"})
	if err != nil {
		t.Fatalf("parseGlobals: %v", err)
	}
	if cmd != "status" || !g.plain || g.session != "demo" || len(rest) != 0 {
		t.Fatalf("unexpected result: g=%+v cmd=%q rest=%v", g, cmd, rest)
	}
	g, cmd, rest, err = parseGlobals([]string{"click", "12-15", "--wait", "5", "--format", "png", "--no-zones", "--plain"})
	if err != nil {
		t.Fatalf("parseGlobals click: %v", err)
	}
	if cmd != "click" || !g.plain || !g.noZones || g.format != "png" || !reflect.DeepEqual(rest, []string{"12-15", "--wait", "5"}) {
		t.Fatalf("unexpected click parse: g=%+v cmd=%q rest=%v", g, cmd, rest)
	}
}

func TestSplitScriptLine(t *testing.T) {
	got, err := splitScriptLine(`type "hello world" --wait 0.5 # trailing comment`)
	if err != nil {
		t.Fatalf("splitScriptLine: %v", err)
	}
	want := []string{"type", "hello world", "--wait", "0.5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := splitScriptLine(`type "unterminated`); err == nil {
		t.Fatal("expected error for unterminated quote")
	}
}

func TestButtonFlagAndHelpCommand(t *testing.T) {
	fs := newFS("click")
	pf := pressFlags(fs)
	if err := fs.Parse(reorderFlags([]string{"D20", "--button", "right"}, pressBools("double"))); err != nil {
		t.Fatalf("parse --button right: %v", err)
	}
	p, err := pf.press()
	if err != nil || p.Button != "right" || fs.Arg(0) != "D20" {
		t.Fatalf("unexpected press: p=%+v arg=%q err=%v", p, fs.Arg(0), err)
	}

	out, err := dispatchAction(t.Context(), nil, "help", nil)
	if err != nil {
		t.Fatalf("help returned error: %v", err)
	}
	if s, ok := out.(string); !ok || len(s) < 100 {
		t.Fatalf("unexpected help output: %T %v", out, out)
	}
}
