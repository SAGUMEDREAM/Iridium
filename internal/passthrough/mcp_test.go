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

func TestMCPServeListsAndCallsRemoteFilesAndICU(t *testing.T) {
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"icu","arguments":{"computer":"host@mac","script":"shot","image":false}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"read","arguments":{"file_path":"/@ir/host@mac/tmp/a.png","offset":2,"limit":10}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"edit","arguments":{"file_path":"/@ir/host@mac/tmp/a.go","old_string":"a","new_string":"","replace_all":true}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"write","arguments":{"file_path":"/@ir/host@mac/tmp/b.go","content":""}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"see","arguments":{"paths":["/@ir/host@mac/tmp/a.png"]}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"ir_code","arguments":{"code":"text(1)"}}}`,
	}, "\n") + "\n"

	var calls []Request
	var out bytes.Buffer
	if err := (MCP{}).Serve(strings.NewReader(in), &out, func(req Request) (Result, error) {
		calls = append(calls, req)
		if req.Op == "read" {
			return Result{MIME: "image/png", Image: "data:image/png;base64,AA=="}, nil
		}
		return Result{Text: "ok"}, nil
	}); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 8 {
		t.Fatalf("got %d responses, want 8:\n%s", len(lines), out.String())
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
	wantNames := []string{"read", "edit", "write", ToolICU}
	if len(listResp.Result.Tools) != len(wantNames) {
		t.Fatalf("tools/list = %+v, want %v", listResp.Result.Tools, wantNames)
	}
	for i, w := range wantNames {
		if listResp.Result.Tools[i].Name != w {
			t.Fatalf("tools/list[%d] = %q, want %q", i, listResp.Result.Tools[i].Name, w)
		}
	}

	if len(calls) != 4 {
		t.Fatalf("got %d calls, want 4", len(calls))
	}
	if calls[0].Op != ToolICU || calls[0].Computer != "host@mac" || calls[0].Script != "shot" || !calls[0].NoImage {
		t.Fatalf("icu call = %+v", calls[0])
	}
	if calls[1].Op != "read" || calls[1].Path != "/@ir/host@mac/tmp/a.png" || calls[1].Offset != 2 || calls[1].Limit != 10 {
		t.Fatalf("read call = %+v", calls[1])
	}
	if calls[2].Op != "edit" || calls[2].Path != "/@ir/host@mac/tmp/a.go" || calls[2].Old != "a" || calls[2].New == nil || *calls[2].New != "" || !calls[2].All {
		t.Fatalf("edit call = %+v", calls[2])
	}
	if calls[3].Op != "write" || calls[3].Path != "/@ir/host@mac/tmp/b.go" || calls[3].Text == nil || *calls[3].Text != "" {
		t.Fatalf("write call = %+v", calls[3])
	}

	for _, idx := range []int{6, 7} {
		var unknownResp struct {
			Result struct {
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(lines[idx]), &unknownResp); err != nil {
			t.Fatalf("decode unknown tool resp %d: %v", idx, err)
		}
		if !unknownResp.Result.IsError {
			t.Fatalf("expected call %d to fail as unknown tool: %s", idx, lines[idx])
		}
	}
}

func TestMCPOnlyFiltersDiscoveryAndDispatch(t *testing.T) {
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"read","arguments":{"file_path":"/@ir/host@mac/tmp/a.go"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"icu","arguments":{"script":"status"}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := (MCP{Only: []string{ToolICU}}).Serve(strings.NewReader(in), &out, func(req Request) (Result, error) {
		return Result{Text: req.Op}, nil
	}); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d responses, want 3:\n%s", len(lines), out.String())
	}
	if !strings.Contains(lines[0], `"name":"icu"`) || strings.Contains(lines[0], `"name":"read"`) {
		t.Fatalf("filtered tools/list = %s", lines[0])
	}
	if !strings.Contains(lines[1], `"isError":true`) || strings.Contains(lines[2], `"isError":true`) {
		t.Fatalf("filtered dispatch mismatch: read=%s icu=%s", lines[1], lines[2])
	}
}
