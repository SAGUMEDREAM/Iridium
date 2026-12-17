package passthrough

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Server is the internal stdio tool provider key used by drivers without native file hooks.
// Driver and transcript intake strip its host prefix via ServerTool / CanonicalTool so UI and
// records always see plain read, edit, write, and icu.
const Server = "ir"

// ToolICU is the MCP tool name for visual computer use backed by computer-side ir-cu.
const ToolICU = "icu"

// ToolsFingerprint identifies the MCP tool contract exposed by Serve for driver ToolsHash checks.
func ToolsFingerprint() string {
	return "read,edit,write,icu-v1"
}

// ServerTool maps an internal passthrough server+tool pair back to canonical "read", "edit", "write", or "icu".
func ServerTool(server, tool string) (string, bool) {
	if server == Server && isMCPTool(tool) {
		return tool, true
	}
	return "", false
}

// CanonicalTool strips a host-prefixed internal passthrough tool name (mcp__ir__* or mcp_ir_*)
// back to canonical "read", "edit", "write", or "icu".
func CanonicalTool(name string) (string, bool) {
	for _, pre := range []string{"mcp__" + Server + "__", "mcp_" + Server + "_"} {
		if tool, ok := strings.CutPrefix(name, pre); ok && isMCPTool(tool) {
			return tool, true
		}
	}
	return "", false
}

func isFileOp(tool string) bool {
	return tool == "read" || tool == "edit" || tool == "write"
}

func isMCPTool(tool string) bool {
	return isFileOp(tool) || tool == ToolICU
}

type object = map[string]any

func tools() []object {
	field := func(kind string) object { return object{"type": kind} }
	fileSpec := func(name, description string, props object, required ...string) object {
		props["file_path"] = object{"type": "string", "description": "/@ir/<computer>@<node>/<path> (works for both personal computers and linked node hosts host@<node>)"}
		return object{"name": name, "description": description, "inputSchema": object{
			"type": "object", "additionalProperties": false, "properties": props, "required": append([]string{"file_path"}, required...),
		}}
	}
	icuSpec := object{
		"name":        ToolICU,
		"description": "Visual computer use via ir-cu on a connected computer (6 color zones A-F; click directly when clear, zoom A..F only when dense). Accepts one command or a multi-line script and returns both summary text and the marked screenshot.",
		"inputSchema": object{
			"type":                 "object",
			"additionalProperties": false,
			"properties": object{
				"computer": object{"type": "string", "description": "Target computer (<computer>@<node>, e.g. kumodeMac@Kumo-2)"},
				"script":   object{"type": "string", "description": "Single ir-cu command or multi-line script (status, windows, shot, zoom A..F, click, hover, drag, scroll, type, key, wait, sleep, display)"},
				"session":  object{"type": "string", "description": "Optional ir-cu session name (default \"default\")"},
				"no_zones": object{"type": "boolean", "description": "Disable 6-zone A-F grid and use flat numeric marks 1..N"},
				"force":    object{"type": "boolean", "description": "Bypass pre-action cross-app / mouse-takeover guard"},
			},
			"required": []string{"computer", "script"},
		},
	}
	return []object{
		fileSpec("read",
			"Read a remote text or image file (1-based line offset and line limit optional).",
			object{"offset": field("integer"), "limit": field("integer")}),
		fileSpec("edit",
			"Replace exact old_string with new_string in a remote file read earlier (must match uniquely unless replace_all is true).",
			object{"old_string": field("string"), "new_string": field("string"), "replace_all": field("boolean")}, "old_string", "new_string"),
		fileSpec("write",
			"Create or overwrite a remote file (read existing files first; parent directories are created).",
			object{"content": field("string")}, "content"),
		icuSpec,
	}
}

type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		Version string          `json:"protocolVersion"`
		Name    string          `json:"name"`
		Args    json.RawMessage `json:"arguments"`
	} `json:"params"`
}

// Serve is the stdio adapter shared by drivers without native file hooks.
func Serve(in io.Reader, out io.Writer, run func(Request) (Result, error)) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(nil, 8<<20)
	send := json.NewEncoder(out)
	for sc.Scan() {
		var req rpcRequest
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			if err := send.Encode(object{"jsonrpc": "2.0", "id": nil, "error": object{"code": -32700, "message": "parse error"}}); err != nil {
				return err
			}
			continue
		}
		if len(req.ID) == 0 {
			continue
		}
		reply := object{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "initialize":
			reply["result"] = object{"protocolVersion": req.Params.Version, "capabilities": object{"tools": object{}}, "serverInfo": object{"name": "iridium", "version": "1"}}
		case "ping":
			reply["result"] = object{}
		case "tools/list":
			reply["result"] = object{"tools": tools()}
		case "tools/call":
			res, err := call(req, run)
			var content []object
			if err != nil {
				content = []object{{"type": "text", "text": err.Error()}}
			} else {
				if res.Text != "" || res.Image == "" {
					content = append(content, object{"type": "text", "text": res.Text})
				}
				if res.Image != "" {
					_, data, _ := strings.Cut(res.Image, ",")
					content = append(content, object{"type": "image", "mimeType": res.MIME, "data": data})
				}
			}
			reply["result"] = object{"content": content, "isError": err != nil}
		default:
			reply["error"] = object{"code": -32601, "message": "method not found"}
		}
		if err := send.Encode(reply); err != nil {
			return err
		}
	}
	return sc.Err()
}

type mcpArgs struct {
	FilePath string  `json:"file_path"`
	Content  *string `json:"content,omitempty"`
	Old      string  `json:"old_string,omitempty"`
	New      *string `json:"new_string,omitempty"`
	All      bool    `json:"replace_all,omitempty"`
	Offset   int     `json:"offset,omitempty"`
	Limit    int     `json:"limit,omitempty"`
	Computer string  `json:"computer,omitempty"`
	Script   string  `json:"script,omitempty"`
	Session  string  `json:"session,omitempty"`
	NoZones  bool    `json:"no_zones,omitempty"`
	Force    bool    `json:"force,omitempty"`
}

func call(req rpcRequest, run func(Request) (Result, error)) (Result, error) {
	if !isMCPTool(req.Params.Name) {
		return Result{}, errors.New("unknown tool")
	}
	var a mcpArgs
	if err := json.Unmarshal(req.Params.Args, &a); err != nil {
		return Result{}, err
	}
	return run(Request{
		Op:       req.Params.Name,
		Path:     a.FilePath,
		Text:     a.Content,
		Old:      a.Old,
		New:      a.New,
		All:      a.All,
		Offset:   a.Offset,
		Limit:    a.Limit,
		Computer: a.Computer,
		Script:   a.Script,
		Session:  a.Session,
		NoZones:  a.NoZones,
		Force:    a.Force,
	})
}
