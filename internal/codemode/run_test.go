package codemode

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"reflect"
	"testing"

	"github.com/kumoSleeping/iridium/internal/passthrough"
)

// MCP keeps its process, pi and dsh start another. Only explicit JSON state
// survives either boundary, and only in the session that stored it.
func TestProgramScope(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	run := func(session, source string, want ...string) {
		t.Helper()
		args, err := Parse(passthrough.CodeArgs{Code: source})
		if err != nil {
			t.Fatal(err)
		}
		got, err := Run(t.Context(), args, Host{Session: session})
		if err != nil {
			t.Fatal(err)
		}
		var blocks []passthrough.Block
		for _, s := range want {
			blocks = append(blocks, passthrough.TextBlock(s))
		}
		if !reflect.DeepEqual(got.Content, blocks) {
			t.Fatalf("%s: got %v, want %v", session, got.Content, want)
		}
	}
	run("one", `const item = {x:42}; store('key',item); item.x=0; text('ok'); exit(); text('late')`, "ok")
	run("two", `text(typeof load('key'))`, "undefined")
	run("one", `text(typeof item); text(load('key').x)`, "undefined", "42")
}

// A deadline reached during a host call must prevent the rest of a
// multi-step program from running, even if JS catches the first error.
func TestProgramCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	host := Host{Session: "test", Shell: func(_ string, c Command) (Output, error) {
		calls++
		cancel()
		return Output{}, ctx.Err()
	}}
	_, err := Run(ctx, passthrough.CodeArgs{Code: `try {ir.bash('first')}catch(e){} ir.bash('second')`}, host)
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestConsoleAndProportionalResize(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 200, 100))); err != nil {
		t.Fatal(err)
	}
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	host := Host{
		Session: "test",
		File: func(req passthrough.Request) (passthrough.Result, error) {
			return passthrough.Result{Image: dataURI, MIME: "image/png"}, nil
		},
	}
	args, err := Parse(passthrough.CodeArgs{Code: `
		console.info('i'); console.warn('w'); console.error('e');
		const s = ir.read('pic.png');
		const a = ir.img.resize(s, 100, 0);
		const b = ir.img.resize(s, 0, 25);
		text(a.width + 'x' + a.height + ',' + b.width + 'x' + b.height);
	`})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Run(t.Context(), args, host)
	if err != nil {
		t.Fatal(err)
	}
	want := []passthrough.Block{
		passthrough.TextBlock("i"),
		passthrough.TextBlock("w"),
		passthrough.TextBlock("e"),
		passthrough.TextBlock("100x50,50x25"),
	}
	if !reflect.DeepEqual(got.Content, want) {
		t.Fatalf("got %+v, want %+v", got.Content, want)
	}
}
