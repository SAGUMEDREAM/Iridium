package cli

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func TestRunICUNativeScriptAndImage(t *testing.T) {
	var got api.CURun
	webpB64 := base64.StdEncoding.EncodeToString([]byte("RIFF\x00\x00\x00\x00WEBPfake"))
	tr := true

	res, err := runICUWith(
		passthrough.Request{
			Op:       passthrough.ToolICU,
			Computer: "host@Alpha",
			Script:   "shot --window Safari\nclick B2 --wait 0.5",
			Session:  "web",
			NoZones:  true,
			Force:    true,
		},
		func(in api.CURun) (api.CUResult, error) {
			got = in
			return api.CUResult{
				OK:           true,
				Text:         "completed=2/2\n1. shot --window Safari marks=90\n2. click B2 --wait 0.5 changed=true(settled)",
				MarkedBase64: webpB64,
				MIME:         "image/webp",
				OutW:         1600,
				OutH:         1000,
				Changed:      &tr,
			}, nil
		},
	)
	if err != nil {
		t.Fatalf("runICUWith: %v", err)
	}
	if got.Computer != "host@Alpha" || got.Session != "web" || !got.NoZones || !got.Force || !strings.Contains(got.Script, "click B2") {
		t.Fatalf("unexpected CURun: %+v", got)
	}
	if res.MIME != "image/webp" || res.Image != "data:image/webp;base64,"+webpB64 {
		t.Fatalf("unexpected image result: mime=%q image=%q", res.MIME, res.Image)
	}
	if !strings.Contains(res.Text, "completed=2/2") || !strings.Contains(res.Text, "changed=true(settled)") {
		t.Fatalf("unexpected summary text:\n%s", res.Text)
	}
}

func TestRunICUInfoAndUnsupportedError(t *testing.T) {
	res, err := runICUWith(
		passthrough.Request{Op: passthrough.ToolICU, Computer: "/@ir/host@Alpha/~/proj", Script: "windows"},
		func(in api.CURun) (api.CUResult, error) {
			if in.Computer != "host@Alpha" || in.Script != "windows" {
				t.Fatalf("unexpected info CURun: %+v", in)
			}
			return api.CUResult{OK: true, Text: `id=10 pid=20 app="Safari"`}, nil
		},
	)
	if err != nil || !strings.Contains(res.Text, `app="Safari"`) || res.Image != "" {
		t.Fatalf("unexpected info result: res=%+v err=%v", res, err)
	}

	_, err = runICUWith(
		passthrough.Request{Op: passthrough.ToolICU, Computer: "lite@Alpha", Script: "shot"},
		func(api.CURun) (api.CUResult, error) {
			return api.CUResult{}, errors.New("cu_not_supported: Lite Bash connections do not support screen control")
		},
	)
	if err == nil || !strings.Contains(err.Error(), "cu_not_supported") {
		t.Fatalf("expected cu_not_supported error, got %v", err)
	}
}

func TestRunICUProxy(t *testing.T) {
	tr := true
	var gotReq api.ICUProxyRequest
	res, err := runICUProxyWith(
		passthrough.Request{
			Op:       passthrough.ToolICU,
			Computer: "host@Alpha",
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
	if gotReq.Computer != "host@Alpha" || gotReq.Goal != "open versions" || gotReq.MaxSteps != 8 {
		t.Fatalf("unexpected proxy req: %+v", gotReq)
	}
	if !strings.Contains(res.Text, "status=accepted") || !strings.Contains(res.Text, "versions list visible") || res.MIME != "image/jpeg" || !strings.HasPrefix(res.Image, "data:image/jpeg;base64,") {
		t.Fatalf("unexpected proxy result: %+v", res)
	}

	_, err = runICUProxyWith(passthrough.Request{Computer: "host@Alpha", Goal: "do something"}, nil)
	if err == nil || !strings.Contains(err.Error(), "ir help icu proxy") {
		t.Fatalf("expected missing boundary error, got %v", err)
	}
}
