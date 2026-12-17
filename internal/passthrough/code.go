package passthrough

import _ "embed"

//go:embed invoke.js
var invokeSource string

// Extension assembles the standalone remote-file module each driver writes at launch.
func Extension(source string) []byte {
	return []byte(invokeSource + "\n" + source)
}

const ToolCode = "ir_code"

type CodeArgs struct {
	Code            string `json:"code"`
	TimeoutMS       int    `json:"timeout_ms,omitempty"`
	MaxOutputTokens int    `json:"max_output_tokens,omitempty"`
}

// Block is one item of the ordered Code Mode result.
type Block struct {
	Type string  `json:"type"`
	Text *string `json:"text,omitempty"`
	Data string  `json:"data,omitempty"`
	MIME string  `json:"mimeType,omitempty"`
}

func TextBlock(s string) Block { return Block{Type: "text", Text: &s} }
