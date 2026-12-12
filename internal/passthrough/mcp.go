package passthrough

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

type object = map[string]any

func tools() []object {
	field := func(kind string) object { return object{"type": kind} }
	spec := func(name, description string, props object, required ...string) object {
		props["path"] = object{"type": "string", "description": "Absolute /@ir/<computer>@<node>/<path> for a single file"}
		return object{"name": name, "description": description, "inputSchema": object{
			"type": "object", "additionalProperties": false, "properties": props, "required": append([]string{"path"}, required...),
		}}
	}
	return []object{
		spec("ir_read", "Read remote text or an image. Optional offset is the first line (1-based), limit is a line count.", object{"offset": field("integer"), "limit": field("integer")}),
		spec("ir_edit", "Replace an exact string in a previously read remote text file. Requires one match unless replace_all is set.", object{"old_text": field("string"), "new_text": field("string"), "replace_all": field("boolean")}, "old_text", "new_text"),
		spec("ir_write", "Write remote text. Read existing files first. If the file changed, read it again.", object{"text": field("string")}, "text"),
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

// Serve is the stdio MCP adapter shared by drivers without native file hooks.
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

func call(req rpcRequest, run func(Request) (Result, error)) (Result, error) {
	var args Request
	switch req.Params.Name {
	case "ir_read", "ir_edit", "ir_write":
	default:
		return Result{}, errors.New("unknown file tool")
	}
	if err := json.Unmarshal(req.Params.Args, &args); err != nil {
		return Result{}, err
	}
	args.Op = strings.TrimPrefix(req.Params.Name, "ir_")
	return run(args)
}
