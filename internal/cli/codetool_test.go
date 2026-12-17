package cli

import (
	"bytes"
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

// A single tool call can inspect an intermediate image and send just
// the chosen text and pictures, in program order.
func TestCodeMCP(t *testing.T) {
	codeWorkspace(t)
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	red := color.RGBA{255, 0, 0, 255}
	src.SetRGBA(2, 1, red)
	var b bytes.Buffer
	if err := png.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("screen.png", b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	in := strings.NewReader(`{"id":1,"method":"tools/call","params":{"name":"ir_code","arguments":{"code":"const s=ir.read('screen.png'); const a=ir.img.crop(s,2,1,1,1); image(a); text(ir.img.info(s).width); image(ir.img.resize(ir.img.diff(a,a),2,2))"}}}
{"id":2,"method":"tools/call","params":{"name":"write","arguments":{"file_path":"screen.png","content":"hidden"}}}
`)
	if err := runFile([]string{"mcp", "--tools", "icu,ir_code"}, in, &out); err != nil {
		t.Fatal(err)
	}
	var res struct {
		Result struct {
			Content []passthrough.Block
			IsError bool
		}
	}
	d := json.NewDecoder(&out)
	if err := d.Decode(&res); err != nil {
		t.Fatal(err)
	}
	blocks := res.Result.Content
	if res.Result.IsError || len(blocks) != 3 || blocks[1].Text == nil || *blocks[1].Text != "3" {
		t.Fatal(blocks)
	}
	for i, want := range map[int]color.RGBA{0: red, 2: {0, 0, 0, 255}} {
		if blocks[i].Type != "image" || blocks[i].MIME != "image/png" {
			t.Fatal(blocks[i])
		}
		pic, err := png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(blocks[i].Data)))
		if err != nil {
			t.Fatal(err)
		}
		if n := i/2 + 1; pic.Bounds() != image.Rect(0, 0, n, n) || pic.At(0, 0) != want {
			t.Errorf("block %d: %v %v", i, pic.Bounds(), pic.At(0, 0))
		}
	}
	if err := d.Decode(&res); err != nil || !res.Result.IsError || len(res.Result.Content) != 1 || res.Result.Content[0].Text == nil || *res.Result.Content[0].Text != "unknown tool" {
		t.Fatalf("hidden tool dispatched: %v %v", res, err)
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
	out, err := fileCommand(passthrough.Request{Op: passthrough.ToolCode, CodeArgs: passthrough.CodeArgs{Code: `
        const dir='/@ir/'+ir.api('GET','internal/example').target+'/src'
        const run=ir.sh(dir,'echo answer')
        text(run.code)
        text(ir.read(dir+'/'+run.stdout))
    `}})
	if err == nil || !strings.Contains(err.Error(), "access denied") || len(out.Content) != 1 || out.Content[0].Text == nil || *out.Content[0].Text != "0" {
		t.Fatalf("expected previous output and denial: %+v %v", out, err)
	}
}

// An external writer may create or change the file between two Agy
// tool calls. Match the current file and preserve unrelated lines.
func TestWorkspaceEditsAfterShell(t *testing.T) {
	codeWorkspace(t)
	const input = `{"id":1,"method":"tools/call","params":{"name":"edit","arguments":{"file_path":"a","old_string":"old","new_string":"new"}}}`
	edit := func(contents string, fail bool) {
		t.Helper()
		if err := os.WriteFile("a", []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := runFile([]string{"mcp", "--workspace"}, strings.NewReader(input), &out); err != nil {
			t.Fatal(err)
		}
		var reply struct{ Result struct{ IsError bool } }
		if err := json.Unmarshal(out.Bytes(), &reply); err != nil || reply.Result.IsError != fail {
			t.Fatal(out.String())
		}
		want := contents
		if !fail {
			want = strings.Replace(contents, "old", "new", 1)
		}
		if got, err := os.ReadFile("a"); err != nil || string(got) != want {
			t.Fatalf("got %q, %v", got, err)
		}
	}
	edit("old", false)
	edit("changed\nold", false)
	edit("old\nold", true)
}
