package passthrough

import (
	_ "embed"
	"encoding/json"
)

//go:embed invoke.js
var invokeSource string

// Extension assembles the standalone remote-file and tool plugin module each driver writes at launch.
// Keep tool schemas and the JS entry point identical across providers.
func Extension(source string, only ...string) []byte {
	spec, _ := json.Marshal(toolsFor(only))
	return []byte(invokeSource + "\nconst irTools = " + string(spec) + ";\n" + source)
}

// ToolCode is the historical internal tool name for Code Mode (retained for transcript display).
const ToolCode = "ir_code"

// Block is one item of an ordered MCP / native plugin result.
type Block struct {
	Type string  `json:"type"`
	Text *string `json:"text,omitempty"`
	Data string  `json:"data,omitempty"`
	MIME string  `json:"mimeType,omitempty"`
}

func TextBlock(s string) Block { return Block{Type: "text", Text: &s} }
