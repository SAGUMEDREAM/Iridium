package passthrough

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
)

// Server names the internal stdio tool provider.
const Server = "ir"

// ToolICU is the MCP tool name for visual computer use backed by computer-side ir-cu.
const ToolICU = "icu"

// ToolsFingerprint identifies the MCP tool contract exposed by Serve for driver ToolsHash checks.
func ToolsFingerprint() string {
	b, _ := json.Marshal([][]object{tools(false), tools(true)})
	return Hash(b)
}

// ServerTool maps an internal passthrough server+tool pair back to its tool name.
func ServerTool(server, tool string) (string, bool) {
	if server == Server && isMCPTool(tool) {
		return tool, true
	}
	return "", false
}

// CanonicalTool strips a host-prefixed internal passthrough tool name (mcp__ir__* or mcp_ir_*)
// back to its tool name.
func CanonicalTool(name string) (string, bool) {
	for _, pre := range []string{"mcp__" + Server + "__", "mcp_" + Server + "_"} {
		if tool, ok := strings.CutPrefix(name, pre); ok && isMCPTool(tool) {
			return tool, true
		}
	}
	return "", false
}

// DisplayTool preserves names from other servers and built-in tools.
func DisplayTool(name string) string {
	if n, ok := CanonicalTool(name); ok {
		return n
	}
	return name
}

func isFileOp(tool string) bool {
	return tool == "read" || tool == "edit" || tool == "write"
}

func isMCPTool(tool string) bool {
	return isFileOp(tool) || tool == ToolICU || tool == ToolCode
}

type object = map[string]any

func tools(workspace bool) []object {
	path := "/@ir/host@<node>/<path> or /@ir/<name>@<node>/<path>"
	read := "Read a remote text or image file."
	edit := "Replace exact text in a remote file read earlier."
	write := "Create or overwrite a remote file. Read existing files first."
	if workspace {
		path = "Local path or " + path
		read = "Read text or an image."
		edit = "Replace exact text, including after shell writes. Only remote files need a prior read."
		write = "Create or replace a file. Only existing remote files need a prior read."
	}
	field := func(kind string) object { return object{"type": kind} }
	fileSpec := func(name, description string, props object, required ...string) object {
		props["file_path"] = object{"type": "string", "description": path}
		return object{"name": name, "description": description, "inputSchema": object{
			"type": "object", "additionalProperties": false, "properties": props, "required": append([]string{"file_path"}, required...),
		}}
	}
	icuSpec := object{
		"name":        ToolICU,
		"description": "Visual computer use on macOS or Linux X11/VNC. ONLY on Link hosts (host@<node>) or a supported local host; Lite Bash connections are NOT supported. Pass a cu command or multi-line script. Use windows (or windows --all), shot --window ID and screenshot coordinates. Prefer window input. Never activate an app to work around occlusion.",
		"inputSchema": object{
			"type":                 "object",
			"additionalProperties": false,
			"properties": object{
				"computer": object{"type": "string", "description": "Target host: empty for local host, or host@<linked node>"},
				"input":    object{"type": "string", "enum": []string{"window", "system"}, "description": "Prefer window (default): virtual pointer, no foreground activation. Choose system only for this call when needed: takes over the physical mouse and keyboard. Verify before retrying a click."},
				"script":   object{"type": "string", "description": "cu command or multi-line script (status, windows, shot, zoom, click, hover, drag, scroll, type, key, wait, sleep, display)"},
				"session":  object{"type": "string", "description": "ir-cu session name (default \"default\")"},
				"no_zones": object{"type": "boolean", "description": "flat numeric marks 1..N instead of A-F zones"},
				"force":    object{"type": "boolean", "description": "skip visual drift checks"},
			},
			"required": []string{"computer", "script"},
		},
	}
	return []object{
		fileSpec("read",
			read+" Optional 1-based line offset and line limit.",
			object{"offset": field("integer"), "limit": field("integer")}),
		fileSpec("edit",
			edit+" old_string must be unique unless replace_all is true.",
			object{"old_string": field("string"), "new_string": field("string"), "replace_all": field("boolean")}, "old_string", "new_string"),
		fileSpec("write",
			write+" Creates parent directories.",
			object{"content": field("string")}, "content"),
		icuSpec, codeSpec(),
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

type MCP struct {
	Workspace bool
	Only      []string
}

// Serve runs a stdio MCP server. A driver with native file hooks requests
// a subset. Enforce the same allowlist on discovery and dispatch.
func (m MCP) Serve(in io.Reader, out io.Writer, run func(Request) (Result, error)) error {
	only := m.Only
	catalog := tools(m.Workspace)
	if len(only) != 0 {
		catalog = slices.DeleteFunc(catalog, func(t object) bool { return !slices.Contains(only, t["name"].(string)) })
	}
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
			reply["result"] = object{"tools": catalog}
		case "tools/call":
			res, err := call(req, run, only)
			reply["result"] = ToolResponse(res, err)
		default:
			reply["error"] = object{"code": -32601, "message": "method not found"}
		}
		if err := send.Encode(reply); err != nil {
			return err
		}
	}
	return sc.Err()
}

func ToolResponse(res Result, err error) object {
	content := res.Content
	if content == nil && err == nil {
		if res.Text != "" || res.Image == "" {
			content = append(content, TextBlock(res.Text))
		}
		if res.Image != "" {
			_, data, _ := strings.Cut(res.Image, ",")
			content = append(content, Block{Type: "image", MIME: res.MIME, Data: data})
		}
	}
	if err != nil {
		content = append(content, TextBlock(err.Error()))
	}
	return object{"content": content, "isError": err != nil}
}

type mcpArgs struct {
	CodeArgs
	FilePath string  `json:"file_path"`
	Content  *string `json:"content,omitempty"`
	Old      string  `json:"old_string,omitempty"`
	New      *string `json:"new_string,omitempty"`
	All      bool    `json:"replace_all,omitempty"`
	Offset   int     `json:"offset,omitempty"`
	Limit    int     `json:"limit,omitempty"`
	Computer string  `json:"computer,omitempty"`
	Script   string  `json:"script,omitempty"`
	Input    string  `json:"input,omitempty"`
	Session  string  `json:"session,omitempty"`
	NoZones  bool    `json:"no_zones,omitempty"`
	Force    bool    `json:"force,omitempty"`
}

func call(req rpcRequest, run func(Request) (Result, error), only []string) (Result, error) {
	if !isMCPTool(req.Params.Name) || len(only) > 0 && !slices.Contains(only, req.Params.Name) {
		return Result{}, errors.New("unknown tool")
	}
	var a mcpArgs
	if err := json.Unmarshal(req.Params.Args, &a); err != nil {
		return Result{}, err
	}
	return run(Request{
		CodeArgs: a.CodeArgs,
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
		Input:    a.Input,
		Session:  a.Session,
		NoZones:  a.NoZones,
		Force:    a.Force,
	})
}
