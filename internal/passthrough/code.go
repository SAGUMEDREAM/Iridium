package passthrough

import (
	_ "embed"
	"encoding/json"
)

//go:embed invoke.js
var invokeSource string

// Extension assembles the standalone module each driver writes at launch.
// Keep parameters and the JS entry point identical across providers.
func Extension(source string) []byte {
	spec, _ := json.Marshal(codeSpec())
	return []byte(invokeSource + "\nconst irCode = " + string(spec) + ";\n" + source)
}

const ToolCode = "ir_code"

type CodeArgs struct {
	Code            string `json:"code"`
	TimeoutMS       int    `json:"timeout_ms,omitempty"`
	MaxOutputTokens int    `json:"max_output_tokens,omitempty"`
}

// Block is one item of the ordered MCP and native extension result.
type Block struct {
	Type string  `json:"type"`
	Text *string `json:"text,omitempty"`
	Data string  `json:"data,omitempty"`
	MIME string  `json:"mimeType,omitempty"`
}

func TextBlock(s string) Block { return Block{Type: "text", Text: &s} }

func codeSpec() object {
	return object{
		"name":        ToolCode,
		"description": "Run synchronous JS (no await/return) in the workspace. Only text(v) and image(pathOrHandle) emit output. API: ir.bash(`cmd`,{stdin}?), ir.sh(place,`cmd`,{stdin}?), ir.read/edit/write (local or /@ir/), ir.cu(host,`shot`), ir.img.{info,crop,resize,diff}, ir.api, store/load. Details: text(ir.help()).",
		"inputSchema": object{
			"type": "object", "additionalProperties": false,
			"properties": object{
				"code":              object{"type": "string"},
				"timeout_ms":        object{"type": "integer", "default": 30000},
				"max_output_tokens": object{"type": "integer", "default": 4000},
			},
			"required": []string{"code"},
		},
	}
}
