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

func TestCUProxyAndDirectModes(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 16, 12))); err != nil {
		t.Fatal(err)
	}
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	var reqs []passthrough.Request
	host := Host{
		Session: "test",
		File: func(req passthrough.Request) (passthrough.Result, error) {
			reqs = append(reqs, req)
			if req.Goal != "" {
				return passthrough.Result{Text: "status=accepted", Image: dataURI, MIME: "image/png"}, nil
			}
			return passthrough.Result{Text: "completed=1/1", Image: dataURI, MIME: "image/png"}, nil
		},
	}
	args, err := Parse(passthrough.CodeArgs{Code: `
		const d = ir.cu('mac@node', 'shot', { session: 'web', no_zones: true });
		const p = ir.cu('mac@node', {
			window: 'Chrome',
			goal: 'open versions',
			accept: 'tab=versions',
			stop: 'captcha',
			inputs: { q: 'iridium' },
			max_steps: 6,
			engine: 'vlm',
		});
		text(d.text + '|' + p.text + '|' + p.image.width + 'x' + p.image.height + '|' + (p.localPath.length > 0));
		image(p.image);
	`})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Run(t.Context(), args, host)
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(reqs))
	}
	if reqs[0].Op != passthrough.ToolICU || reqs[0].Computer != "mac@node" || reqs[0].Script != "shot" || reqs[0].Session != "web" || !reqs[0].NoZones {
		t.Fatalf("unexpected direct req: %+v", reqs[0])
	}
	if reqs[1].Op != passthrough.ToolICU || reqs[1].Computer != "mac@node" || reqs[1].Window != "Chrome" ||
		reqs[1].Goal != "open versions" || reqs[1].Accept != "tab=versions" || reqs[1].Stop != "captcha" ||
		reqs[1].Inputs["q"] != "iridium" || reqs[1].MaxSteps != 6 || reqs[1].Engine != "vlm" {
		t.Fatalf("unexpected proxy req: %+v", reqs[1])
	}
	if len(got.Content) != 2 || got.Content[0].Text == nil || *got.Content[0].Text != "completed=1/1|status=accepted|16x12|true" || got.Content[1].Type != "image" {
		t.Fatalf("unexpected result: %+v", got.Content)
	}
}
