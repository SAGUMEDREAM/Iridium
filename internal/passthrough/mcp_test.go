package passthrough

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// A discovery probe precedes initialize on agy. Codex sends notifications
// between calls. Neither may swallow the next request or rewrite its ID.
func TestFileMCP(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"server/discover"}
{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":3,"method":"tools/list"}
{"jsonrpc":"2.0","id":"pic","method":"tools/call","params":{"name":"read","arguments":{"file_path":"/@ir/pc@A/a.png","op":"write"}}}
{"jsonrpc":"2.0","id":"edit","method":"tools/call","params":{"name":"edit","arguments":{"file_path":"/@ir/pc@A/a","old_string":"one","new_string":""}}}
{"jsonrpc":"2.0","id":"cu","method":"tools/call","params":{"name":"icu","arguments":{"computer":"pc@A","script":"shot --window Safari","session":"web","no_zones":true}}}
{"jsonrpc":"2.0","id":"cuproxy","method":"tools/call","params":{"name":"icu","arguments":{"computer":"pc@A","window":"Chrome","goal":"open versions","accept":"tab=versions","stop":"captcha","max_steps":6,"engine":"vlm"}}}
`)
	err := (MCP{}).Serve(in, &out, func(r Request) (Result, error) {
		switch r.Op {
		case "read":
			return Result{Image: "data:image/png;base64,YQ==", MIME: "image/png"}, nil
		case "edit":
			if r.Old != "one" || r.New == nil || *r.New != "" {
				t.Fatalf("edit arguments: %+v", r)
			}
			return Result{}, ErrChanged
		case ToolICU:
			if r.Goal != "" {
				if r.Computer != "pc@A" || r.Window != "Chrome" || r.Goal != "open versions" || r.Accept != "tab=versions" || r.Stop != "captcha" || r.MaxSteps != 6 || r.Engine != "vlm" {
					t.Fatalf("icu proxy arguments: %+v", r)
				}
				return Result{Text: "status=accepted", Image: "data:image/jpeg;base64,SlBHRw==", MIME: "image/jpeg"}, nil
			}
			if r.Computer != "pc@A" || r.Script != "shot --window Safari" || r.Session != "web" || !r.NoZones {
				t.Fatalf("icu arguments: %+v", r)
			}
			return Result{Text: "completed=1/1", Image: "data:image/webp;base64,V0VCUA==", MIME: "image/webp"}, nil
		}
		t.Fatalf("unexpected tool %q", r.Op)
		return Result{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	type response struct {
		ID     any
		Error  struct{ Code int }
		Result struct {
			ProtocolVersion string
			Tools           []struct{ Name string }
			Content         []struct{ Type, Data, MimeType, Text string }
			IsError         bool
		}
	}
	var got []response
	for _, line := range bytes.Split(bytes.TrimSpace(out.Bytes()), []byte("\n")) {
		var msg response
		if err := json.Unmarshal(line, &msg); err != nil {
			t.Fatal(err)
		}
		got = append(got, msg)
	}
	if len(got) != 7 || got[0].Error.Code != -32601 || got[1].Result.ProtocolVersion != "2025-11-25" || len(got[2].Result.Tools) != 5 {
		t.Fatalf("handshake: %s", out.String())
	}
	image := got[3].Result.Content[0]
	if got[3].ID != "pic" || image.Type != "image" || image.MimeType != "image/png" || image.Data != "YQ==" {
		t.Fatalf("image reply: %s", out.String())
	}
	if !got[4].Result.IsError || got[4].Result.Content[0].Text != ErrChanged.Error() {
		t.Fatalf("conflict: %s", out.String())
	}
	cuContent := got[5].Result.Content
	if got[5].ID != "cu" || got[5].Result.IsError || len(cuContent) != 2 ||
		cuContent[0].Type != "text" || cuContent[0].Text != "completed=1/1" ||
		cuContent[1].Type != "image" || cuContent[1].MimeType != "image/webp" || cuContent[1].Data != "V0VCUA==" {
		t.Fatalf("icu reply: %s", out.String())
	}
	proxyContent := got[6].Result.Content
	if got[6].ID != "cuproxy" || got[6].Result.IsError || len(proxyContent) != 2 ||
		proxyContent[0].Text != "status=accepted" || proxyContent[1].MimeType != "image/jpeg" || proxyContent[1].Data != "SlBHRw==" {
		t.Fatalf("icu proxy reply: %s", out.String())
	}
	if name, ok := CanonicalTool("mcp__ir__icu"); !ok || name != ToolICU {
		t.Fatalf("CanonicalTool(mcp__ir__icu) = (%q, %v)", name, ok)
	}
	if name, ok := ServerTool(Server, ToolICU); !ok || name != ToolICU {
		t.Fatalf("ServerTool(ir, icu) = (%q, %v)", name, ok)
	}
	raw, _ := json.Marshal(tools(false))
	if strings.Contains(string(raw), "kumodeMac") {
		t.Fatalf("tools schema leaks private computer name: %s", raw)
	}
}
