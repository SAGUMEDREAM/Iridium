package cli

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func TestRunICUScriptAndImageFetch(t *testing.T) {
	var gotTerm api.TermRun
	var gotFile passthrough.FileRequest
	webpBytes := []byte("RIFF\x00\x00\x00\x00WEBPfake")

	res, err := runICUWith(
		passthrough.Request{
			Op:       passthrough.ToolICU,
			Computer: "kumodeMac@Kumo-2",
			Script:   "shot --window Safari\nclick B2 --wait 0.5",
			Session:  "web",
			NoZones:  true,
		},
		func(in api.TermRun) (api.TermScreen, error) {
			gotTerm = in
			exit := 0
			return api.TermScreen{
				Exit: &exit,
				Text: `some-pty-prefix
{
  "completed": 2,
  "total": 2,
  "final_marked": "/Users/kumo/Library/Caches/ir-cu/web/0002-marked.webp",
  "steps": [
    {"index": 1, "line": "shot --window Safari", "seq": 1, "marks_count": 90, "elapsed_ms": 180},
    {"index": 2, "line": "click B2 --wait 0.5", "seq": 2, "marks_count": 92, "changed": true, "settled_reason": "settled", "elapsed_ms": 620}
  ]
}`,
			}, nil
		},
		func(in passthrough.FileRequest) (passthrough.FileReply, error) {
			gotFile = in
			return passthrough.FileReply{Data: webpBytes}, nil
		},
	)
	if err != nil {
		t.Fatalf("runICUWith: %v", err)
	}
	if gotTerm.Computer != "kumodeMac@Kumo-2" || !strings.Contains(gotTerm.Line, "--session 'web'") || !strings.Contains(gotTerm.Line, "--no-zones") || !strings.Contains(gotTerm.Line, "run -") {
		t.Fatalf("unexpected term run: %+v", gotTerm)
	}
	if gotFile.Path != "/@ir/kumodeMac@Kumo-2/Users/kumo/Library/Caches/ir-cu/web/0002-marked.webp" {
		t.Fatalf("unexpected file fetch path: %q", gotFile.Path)
	}
	if res.MIME != "image/webp" || res.Image != "data:image/webp;base64,"+base64.StdEncoding.EncodeToString(webpBytes) {
		t.Fatalf("unexpected image result: mime=%q image=%q", res.MIME, res.Image)
	}
	if !strings.Contains(res.Text, "completed=2/2") || !strings.Contains(res.Text, "changed=true(settled)") {
		t.Fatalf("unexpected summary text:\n%s", res.Text)
	}
}

func TestRunICUInfoAndMissingBinary(t *testing.T) {
	// Single info command runs directly with --plain.
	res, err := runICUWith(
		passthrough.Request{Op: passthrough.ToolICU, Computer: "/@ir/kumodeMac@Kumo-2/~/proj", Script: "windows"},
		func(in api.TermRun) (api.TermScreen, error) {
			if in.Computer != "kumodeMac@Kumo-2" || !strings.Contains(in.Line, "--plain 'windows'") {
				t.Fatalf("unexpected info cmd: %+v", in)
			}
			exit := 0
			return api.TermScreen{Exit: &exit, Text: `id=10 pid=20 app="Safari"`}, nil
		},
		func(passthrough.FileRequest) (passthrough.FileReply, error) {
			t.Fatal("info command should not fetch image")
			return passthrough.FileReply{}, nil
		},
	)
	if err != nil || !strings.Contains(res.Text, `app="Safari"`) || res.Image != "" {
		t.Fatalf("unexpected info result: res=%+v err=%v", res, err)
	}

	// Missing ir-cu reports actionable error.
	_, err = runICUWith(
		passthrough.Request{Op: passthrough.ToolICU, Computer: "pc@A", Script: "shot"},
		func(api.TermRun) (api.TermScreen, error) {
			exit := 127
			return api.TermScreen{Exit: &exit, Text: "IR_CU_NOT_FOUND"}, nil
		},
		nil,
	)
	if err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("expected not-installed error, got %v", err)
	}
}

func TestRunICUProxy(t *testing.T) {
	tr := true
	var gotReq api.ICUProxyRequest
	res, err := runICUProxyWith(
		passthrough.Request{
			Op:       passthrough.ToolICU,
			Computer: "mac@node",
			Window:   "Google Chrome",
			Goal:     "open versions",
			Accept:   "tab=versions",
			Stop:     "login or captcha",
			MaxSteps: 8,
		},
		func(in api.ICUProxyRequest) (api.ICUProxyReply, error) {
			gotReq = in
			return api.ICUProxyReply{
				Status:      "accepted",
				Engine:      "vlm",
				Model:       "qwen/qwen4-35b-a3b",
				Steps:       2,
				Summary:     "versions list visible",
				TotalMS:     4200,
				ModelMS:     1500,
				TotalCost:   0.00025,
				Trace:       []api.ICUProxyStep{{Step: 1, Action: "click %80,300", ModelMS: 800, ActMS: 2000, Changed: &tr}},
				ImageBase64: base64.StdEncoding.EncodeToString([]byte("fakejpg")),
				ImageMIME:   "image/jpeg",
			}, nil
		},
	)
	if err != nil {
		t.Fatalf("runICUProxyWith: %v", err)
	}
	if gotReq.Computer != "mac@node" || gotReq.Goal != "open versions" || gotReq.MaxSteps != 8 {
		t.Fatalf("unexpected proxy req: %+v", gotReq)
	}
	if !strings.Contains(res.Text, "status=accepted") || !strings.Contains(res.Text, "versions list visible") || res.MIME != "image/jpeg" || !strings.HasPrefix(res.Image, "data:image/jpeg;base64,") {
		t.Fatalf("unexpected proxy result: %+v", res)
	}

	// Missing accept/stop returns actionable error pointing to ir help icu proxy.
	_, err = runICUProxyWith(passthrough.Request{Computer: "pc@A", Goal: "do something"}, nil)
	if err == nil || !strings.Contains(err.Error(), "ir help icu proxy") {
		t.Fatalf("expected missing boundary error, got %v", err)
	}
}
