package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func codeWorkspace(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("TMPDIR", dir)
	t.Setenv("IRIDIUM_SESSION", "test")
	t.Setenv("IRIDIUM_URL", "")
	t.Setenv("DSH_IRIDIUM_URL", "")
}

func testPNGBytes(t *testing.T) []byte {
	t.Helper()
	src := image.NewRGBA(image.Rect(0, 0, 16, 12))
	red := color.RGBA{255, 0, 0, 255}
	for y := 0; y < 12; y++ {
		for x := 0; x < 16; x++ {
			src.SetRGBA(x, y, red)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// ir icm executes JS in the workspace, prints text(), and injects WebP-compressed
// image() outputs into the running turn unless --no-image is set.
func TestICMCLI(t *testing.T) {
	codeWorkspace(t)
	if err := os.WriteFile("screen.png", testPNGBytes(t), 0600); err != nil {
		t.Fatal(err)
	}
	var got api.InjectImages
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/internal/sessions/inject-image" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
			http.Error(w, "bad", 400)
			return
		}
		json.NewEncoder(w).Encode(api.InjectImagesResult{OK: true, Injected: true})
	}))
	defer server.Close()
	t.Setenv("IRIDIUM_URL", server.URL)
	t.Setenv("IRIDIUM_TOKEN", "irs_test")

	var out bytes.Buffer
	code := `const s=ir.read('screen.png'); const a=ir.img.crop(s,0,0,8,6); image(a); text(ir.img.info(s).width); image(ir.img.resize(ir.img.diff(a,a),4,4))`
	if err := runICMCLI(context.Background(), []string{code}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "16\n") || !strings.Contains(out.String(), "2 image(s) injected") {
		t.Fatalf("unexpected output: %q", out.String())
	}
	if got.Tag != "icm" || len(got.Images) != 2 {
		t.Fatalf("injected: %+v", got)
	}
	for i, im := range got.Images {
		if im.MIME != "image/webp" && im.MIME != "image/jpeg" {
			t.Errorf("image %d mime = %q", i, im.MIME)
		}
		raw, err := base64.StdEncoding.DecodeString(im.Data)
		if err != nil || len(raw) == 0 {
			t.Errorf("image %d invalid data: %v", i, err)
		}
	}

	// --no-image suppresses injection.
	got = api.InjectImages{}
	out.Reset()
	if err := runICMCLI(context.Background(), []string{"--no-image"}, strings.NewReader(code), &out); err != nil {
		t.Fatal(err)
	}
	if len(got.Images) != 0 || strings.Contains(out.String(), "injected") {
		t.Fatalf("expected no injection with --no-image: got=%+v out=%q", got, out.String())
	}
}

// The agent may run away from the daemon. API, shell and remote file
// access must all use its session credential, never a local login.
func TestCodeAtComputer(t *testing.T) {
	codeWorkspace(t)
	const credential = "irs_test"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+credential || r.Header.Get(headerLocalLogin) != "" || r.Header.Get(headerSession) != "" {
			t.Error("wrong caller on", r.URL.Path)
			http.Error(w, "forbidden", 403)
			return
		}
		switch r.URL.Path {
		case "/v1/internal/example":
			json.NewEncoder(w).Encode(map[string]string{"target": "mac@node"})
		case "/v1/internal/terms/run":
			var req api.TermRun
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Computer != "mac@node" || req.Cwd != "/src" {
				t.Errorf("unexpected command: %+v", req)
			}
			json.NewEncoder(w).Encode(map[string]any{"exit": 0, "text": "answer"})
		case "/v1/internal/files/tool":
			var req passthrough.FileRequest
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Path != "/@ir/mac@node/src/answer" || req.Base != "" {
				t.Errorf("unexpected file: %+v", req)
			}
			http.Error(w, "access denied", 403)
		default:
			t.Errorf("unexpected route: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("IRIDIUM_URL", server.URL)
	t.Setenv("IRIDIUM_TOKEN", credential)
	var out bytes.Buffer
	err := runICMCLI(context.Background(), []string{`
        const dir='/@ir/'+ir.api('GET','internal/example').target+'/src'
        const run=ir.sh(dir,'echo answer')
        text(run.code)
        text(ir.read(dir+'/'+run.stdout))
    `}, nil, &out)
	if err == nil || !strings.Contains(err.Error(), "access denied") {
		t.Fatalf("expected denial: err=%v out=%q", err, out.String())
	}
}

// ir icu injects the screenshot by default and skips injection with --no-image.
func TestICUCLIInjectAndNoImage(t *testing.T) {
	pngB64 := base64.StdEncoding.EncodeToString(testPNGBytes(t))
	call := func(req api.CURun) (api.CUResult, error) {
		if req.Computer != "host@mac" || req.Script != "shot --window 42" || req.Input != "window" {
			t.Fatalf("unexpected CURun: %+v", req)
		}
		return api.CUResult{OK: true, Text: "completed=1/1", MarkedBase64: pngB64, MIME: "image/png", OutW: 16, OutH: 12}, nil
	}
	var injected []api.InjectImages
	inject := func(in api.InjectImages) (api.InjectImagesResult, error) {
		injected = append(injected, in)
		return api.InjectImagesResult{OK: true, Injected: true}, nil
	}

	o, err := parseICUArgs([]string{"host@mac", "shot", "--window", "42"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runICUCLIWith(o, call, inject, true, &out); err != nil {
		t.Fatal(err)
	}
	if len(injected) != 1 || injected[0].Tag != "icu" || len(injected[0].Images) != 1 {
		t.Fatalf("expected 1 injected screenshot: %+v", injected)
	}
	if !strings.Contains(out.String(), "screenshot injected into this turn") {
		t.Fatalf("unexpected out: %q", out.String())
	}

	o2, err := parseICUArgs([]string{"--no-image", "host@mac", "shot", "--window", "42"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runICUCLIWith(o2, call, inject, true, &out); err != nil {
		t.Fatal(err)
	}
	if len(injected) != 1 || !strings.Contains(out.String(), "skipped (--no-image)") {
		t.Fatalf("expected skipped injection: injected=%d out=%q", len(injected), out.String())
	}
}

// ir see compresses images locally to WebP (or JPEG fallback) and injects them into the turn.
func TestSeeCLI(t *testing.T) {
	raw := testPNGBytes(t)
	var got api.InjectImages
	var out bytes.Buffer
	err := runSeeWith([]string{"pic.png"}, 1600, 82,
		func(p string) ([]byte, error) { return raw, nil },
		func(in api.InjectImages) (api.InjectImagesResult, error) {
			got = in
			return api.InjectImagesResult{OK: true, Injected: true}, nil
		},
		&out,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tag != "see" || len(got.Images) != 1 {
		t.Fatalf("unexpected inject payload: %+v", got)
	}
	if got.Images[0].MIME != "image/webp" && got.Images[0].MIME != "image/jpeg" {
		t.Fatalf("unexpected mime %q", got.Images[0].MIME)
	}
	if !strings.Contains(out.String(), "injected 1 image(s)") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
}
