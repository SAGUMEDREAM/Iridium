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
// records always see plain read, edit, and write.
const Server = "files"

// ServerTool maps an internal passthrough server+tool pair back to canonical "read", "edit", or "write".
func ServerTool(server, tool string) (string, bool) {
	if server == Server && isFileOp(tool) {
		return tool, true
	}
	return "", false
}

// CanonicalTool strips a host-prefixed internal passthrough tool name (mcp__files__* or mcp_files_*)
// back to canonical "read", "edit", or "write".
func CanonicalTool(name string) (string, bool) {
	for _, pre := range []string{"mcp__" + Server + "__", "mcp_" + Server + "_"} {
		if tool, ok := strings.CutPrefix(name, pre); ok && isFileOp(tool) {
			return tool, true
		}
	}
	return "", false
}

func isFileOp(tool string) bool {
	return tool == "read" || tool == "edit" || tool == "write"
}

type object = map[string]any

func tools() []object {
	field := func(kind string) object { return object{"type": kind} }
	spec := func(name, description string, props object, required ...string) object {
		props["file_path"] = object{"type": "string", "description": "Single-file place path /@ir/<computer>@<node>/<path>"}
		return object{"name": name, "description": description, "inputSchema": object{
			"type": "object", "additionalProperties": false, "properties": props, "required": append([]string{"file_path"}, required...),
		}}
	}
	return []object{
		spec("read",
			"Read a single remote file (text or image) at /@ir/<computer>@<node>/<path>.\n1. file_path must start with /@ir/<computer>@<node>/.\n2. Optional offset is the 1-based start line; limit is the maximum number of lines to read.\n3. Directory listing and search are not supported; use ir sh <place> -- ... instead.",
			object{"offset": field("integer"), "limit": field("integer")}),
		spec("edit",
			"Perform an exact string replacement in a single remote file at /@ir/<computer>@<node>/<path>.\n1. Read the file first in this session before editing; concurrent external changes are rejected so unseen edits are never overwritten.\n2. old_string must match existing file text character-for-character, including leading whitespace and indentation.\n3. Fails if old_string matches multiple locations unless replace_all is true; include enough surrounding context to make old_string unique.",
			object{"old_string": field("string"), "new_string": field("string"), "replace_all": field("boolean")}, "old_string", "new_string"),
		spec("write",
			"Create a new file or overwrite an existing remote file at /@ir/<computer>@<node>/<path>.\n1. Read existing files first before overwriting; prefer edit for partial changes.\n2. Parent directories are created automatically.",
			object{"content": field("string")}, "content"),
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
			item := object{"type": "text", "text": res.Text}
			if err != nil {
				item["text"] = err.Error()
			} else if res.Image != "" {
				_, data, _ := strings.Cut(res.Image, ",")
				item = object{"type": "image", "mimeType": res.MIME, "data": data}
			}
			reply["result"] = object{"content": []object{item}, "isError": err != nil}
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
}

func call(req rpcRequest, run func(Request) (Result, error)) (Result, error) {
	if !isFileOp(req.Params.Name) {
		return Result{}, errors.New("unknown file tool")
	}
	var a mcpArgs
	if err := json.Unmarshal(req.Params.Args, &a); err != nil {
		return Result{}, err
	}
	return run(Request{
		Op:     req.Params.Name,
		Path:   a.FilePath,
		Text:   a.Content,
		Old:    a.Old,
		New:    a.New,
		All:    a.All,
		Offset: a.Offset,
		Limit:  a.Limit,
	})
}
