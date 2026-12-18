package passthrough

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestCanonicalToolNames(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"mcp__ir__read", "read", true},
		{"mcp_ir_edit", "edit", true},
		{"mcp__ir__icu", ToolICU, true},
		{"mcp_ir_icu", ToolICU, true},
		{"mcp__ir__see", ToolSee, true},
		{"mcp_ir_see", ToolSee, true},
		{"mcp_ir_ir_code", ToolCode, true},
		{"mcp__other__read", "", false},
		{"read_file", "", false},
	} {
		got, ok := CanonicalTool(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("CanonicalTool(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	if name, ok := ServerTool(Server, ToolICU); !ok || name != ToolICU {
		t.Fatalf("ServerTool(ir, icu) = (%q, %v)", name, ok)
	}
	if name, ok := ServerTool(Server, ToolSee); !ok || name != ToolSee {
		t.Fatalf("ServerTool(ir, see) = (%q, %v)", name, ok)
	}
	if DisplayTool("mcp__ir__see") != ToolSee || DisplayTool("mcp__ir__read") != "read" || DisplayTool("bash") != "bash" {
		t.Fatalf("DisplayTool mismatch")
	}
}

func TestMCPServeListsAndCallsICUAndSee(t *testing.T) {
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"icu","arguments":{"computer":"host@mac","script":"shot","image":false}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"see","arguments":{"paths":["/@ir/host@mac/tmp/a.png"],"crop":"0,0,100,100"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"ir_code","arguments":{"code":"text(1)"}}}`,
	}, "\n") + "\n"

	var calls []Request
	var out bytes.Buffer
	if err := (MCP{}).Serve(strings.NewReader(in), &out, func(req Request) (Result, error) {
		calls = append(calls, req)
		if req.Op == ToolICU {
			return Result{Text: "ok"}, nil
		}
		return Result{Content: []Block{TextBlock("1 image"), {Type: "image", MIME: "image/webp", Data: "AA=="}}}, nil
	}); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d responses, want 5:\n%s", len(lines), out.String())
	}

	var listResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	if len(listResp.Result.Tools) != 2 || listResp.Result.Tools[0].Name != ToolICU || listResp.Result.Tools[1].Name != ToolSee {
		t.Fatalf("tools/list = %+v, want [icu, see]", listResp.Result.Tools)
	}

	if len(calls) != 2 {
		t.Fatalf("got %d calls, want 2", len(calls))
	}
	if calls[0].Op != ToolICU || calls[0].Computer != "host@mac" || calls[0].Script != "shot" || !calls[0].NoImage {
		t.Fatalf("icu call = %+v", calls[0])
	}
	if calls[1].Op != ToolSee || len(calls[1].Paths) != 1 || calls[1].Paths[0] != "/@ir/host@mac/tmp/a.png" || calls[1].Crop != "0,0,100,100" {
		t.Fatalf("see call = %+v", calls[1])
	}

	var unknownResp struct {
		Result struct {
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[4]), &unknownResp); err != nil {
		t.Fatalf("decode unknown tool resp: %v", err)
	}
	if !unknownResp.Result.IsError {
		t.Fatalf("expected ir_code call to fail as unknown tool: %s", lines[4])
	}
}
