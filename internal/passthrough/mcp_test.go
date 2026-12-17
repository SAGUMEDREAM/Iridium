package passthrough

import "testing"

func TestCanonicalToolNames(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"mcp__ir__read", "read", true},
		{"mcp_ir_edit", "edit", true},
		{"mcp__ir__icu", ToolICU, true},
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
	if DisplayTool("mcp__ir__read") != "read" || DisplayTool("bash") != "bash" {
		t.Fatalf("DisplayTool mismatch")
	}
}
