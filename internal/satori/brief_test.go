package satori

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestBriefPageICMAndICU(t *testing.T) {
	longCode := `const base="/@ir/host@Kumo-2/repo/"; ` + strings.Repeat("x", 500) + `; ir.sh(base, "go test ./...")`
	codeIn, _ := json.Marshal(map[string]any{"code": longCode, "timeout_ms": 25000})
	icuIn, _ := json.Marshal(map[string]any{"computer": "mac@n", "goal": "open settings", "accept": "done"})

	page := BriefPage(api.MessagePage{
		Blocks: []api.Block{
			{At: "1.0", Kind: api.BlockKindTool, ID: "a", Name: "mcp__ir__ir_code", Input: string(codeIn)},
			{At: "2.0", Kind: api.BlockKindTool, ID: "b", Name: "mcp__ir__icu", Input: string(icuIn)},
		},
	}, func(s string) string { return s })

	if !page.Brief || len(page.Blocks) != 2 {
		t.Fatalf("unexpected brief page: %+v", page)
	}
	var gotCode map[string]any
	if err := json.Unmarshal([]byte(page.Blocks[0].Input), &gotCode); err != nil {
		t.Fatal(err)
	}
	if gotCode["code"] != longCode {
		t.Fatalf("expected ir_code up to 1000 runes preserved, got len %d", len(gotCode["code"].(string)))
	}
	var gotICU map[string]any
	if err := json.Unmarshal([]byte(page.Blocks[1].Input), &gotICU); err != nil {
		t.Fatal(err)
	}
	if gotICU["computer"] != "mac@n" || gotICU["goal"] != "open settings" {
		t.Fatalf("expected icu computer+goal preserved, got %+v", gotICU)
	}
}
