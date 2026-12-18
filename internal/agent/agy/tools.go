package agy

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kumoSleeping/iridium/internal/passthrough"
)

// names are agy's tools by the names the page knows (Claude's, pi's): seen in agy 1.5.9's
// run_command, write_file, read_file and edit_file; the others as its binary names them.
var names = map[string]string{
	"invoke_subagent":      "spawn_agent",
	"run_command":          "bash",
	"write_file":           "write",
	"write_to_file":        "write",
	"create_file":          "write",
	"read_file":            "read",
	"view_file":            "read",
	"edit_file":            "edit",
	"replace_file_content": "edit",
	"grep_search":          "grep",
	"find_by_name":         "find",
	"list_dir":             "ls",
	"search_web":           "websearch",
	"read_url_content":     "webfetch",
}

var fileKeys = []string{"Path", "AbsolutePath", "TargetFile", "File"}

// aliases are agy's input fields by the names the page reads (file_path, command...), each
// given the first of its own that is there.
var aliases = []struct {
	to   string
	from []string
}{
	{"file_path", fileKeys},
	{"command", []string{"CommandLine"}},
	{"cwd", []string{"Cwd"}},
	{"content", []string{"Content", "CodeContent"}},
	{"old_string", []string{"Target", "TargetContent"}},
	{"new_string", []string{"Replacement", "ReplacementContent"}},
	{"pattern", []string{"Query", "Pattern"}},
	{"path", []string{"SearchPath", "SearchDirectory", "DirectoryPath"}},
	{"url", []string{"Url", "URL"}},
	{"description", []string{"toolSummary"}},
}

// toolOf is a call as Iridium shows it: its name and its input, agy's fields renamed where the
// page reads others (the rest kept as they are). A call agy names nothing is its title's.
func toolOf(u *update) (string, any) {
	name := u.Name
	if n, ok := names[name]; ok {
		name = n
	} else if n, ok := passthrough.CanonicalTool(name); ok {
		name = n
	}
	if name == "" {
		name = u.Title
	}
	var in map[string]any
	if json.Unmarshal(u.RawInput, &in) != nil || in == nil {
		return name, map[string]any{}
	}
	// An MCP tool agy calls through call_mcp_tool: the server's tool with its own arguments, as
	// Codex's are named (Iridium's own file tools as read, edit and write).
	if u.Name == "call_mcp_tool" {
		server, _ := in["ServerName"].(string)
		tool, _ := in["ToolName"].(string)
		if server != "" && tool != "" {
			args, _ := in["Arguments"].(map[string]any)
			if args == nil {
				args = map[string]any{}
			}
			if n, ok := passthrough.ServerTool(server, tool); ok {
				return n, args
			}
			return "mcp__" + server + "__" + tool, args
		}
	}
	if u.Name == "invoke_subagent" {
		// ACP acknowledges the dispatch at once. The answer is in the child session.
		role, _ := in["Role"].(string)
		kind, _ := in["TypeName"].(string)
		in["agent_path"] = cmp.Or(role, kind)
		in["prompt"] = in["Prompt"]
		delete(in, "Prompt")
		delete(in, "Role")
		return name, in
	}
	if name != u.Name {
		for _, a := range aliases {
			for _, f := range a.from {
				if v, ok := in[f]; ok {
					if _, taken := in[a.to]; !taken {
						in[a.to] = v
					}
					delete(in, f)
					break
				}
			}
		}
		delete(in, "WaitMsBeforeAsync")
	}
	return name, in
}

// resultOf is a call's result as text: what its content says (a command that exited 0: its output
// past agy's header of times and exit code), else its raw output's.
func resultOf(u *update) string {
	var pieces []piece
	_ = json.Unmarshal(u.Content, &pieces)
	var parts []string
	for _, p := range pieces {
		switch p.Type {
		case "content":
			var c piece
			if json.Unmarshal(p.Content, &c) == nil && c.Type == "text" {
				parts = append(parts, c.Text)
			}
		case "text":
			parts = append(parts, p.Text)
		}
	}
	text := strings.Join(parts, "\n\n")
	if text == "" {
		var out struct {
			Output string `json:"output"`
			Error  string `json:"error"`
		}
		if json.Unmarshal(u.RawOutput, &out) == nil {
			text = out.Output + out.Error
		}
	}
	// The header goes where the command did well; an exit code of another number stays said.
	if head, rest, ok := strings.Cut(text, "\nCommand output:\n"); ok && strings.HasPrefix(text, "Created At:") && strings.Contains(head, "exited with code 0.") {
		text = rest
	}
	return strings.ReplaceAll(text, "\r\n", "\n")
}

// pictureMax is the most of a picture agy read that is kept with its result.
const pictureMax = 8 << 20

// pictureTypes are the pictures by the end of their name, as the model is given them.
var pictureTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}

var pictureMIMEs = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

// imagesOf extracts image content blocks directly from an ACP tool_call_update, if present.
func imagesOf(u *update) json.RawMessage {
	if len(u.Content) == 0 {
		return nil
	}
	var pieces []piece
	if json.Unmarshal(u.Content, &pieces) != nil {
		return nil
	}
	var imgs []map[string]string
	take := func(c piece) {
		if c.Type == "image" && c.Data != "" {
			imgs = append(imgs, map[string]string{"type": "image", "data": c.Data, "mimeType": c.MimeType})
		}
	}
	for _, p := range pieces {
		switch p.Type {
		case "content":
			var c piece
			if json.Unmarshal(p.Content, &c) == nil {
				take(c)
			}
		case "image":
			take(p)
		}
	}
	if len(imgs) == 0 {
		return nil
	}
	b, _ := json.Marshal(imgs)
	return b
}

// offloadedImagesOf snapshots MCP image resources that antigravity-cli offloaded to disk
// ("[Resource offloaded to file:///.../media_0.webp]") on a live completion so the web UI can
// render thumbnails on the tool step.
func offloadedImagesOf(text string) json.RawMessage {
	const prefix = "[Resource offloaded to file://"
	if !strings.Contains(text, prefix) {
		return nil
	}
	var imgs []map[string]string
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, prefix)
		if !ok {
			continue
		}
		rawPath, ok := strings.CutSuffix(rest, "]")
		if !ok || rawPath == "" {
			continue
		}
		p, err := url.PathUnescape(rawPath)
		if err != nil {
			p = rawPath
		}
		mime := pictureTypes[strings.ToLower(filepath.Ext(p))]
		if mime == "" {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, int64(pictureMax)+1))
		_ = f.Close()
		if err != nil || len(data) == 0 || len(data) > pictureMax {
			continue
		}
		imgs = append(imgs, map[string]string{
			"type":     "image",
			"data":     base64.StdEncoding.EncodeToString(data),
			"mimeType": mime,
		})
		if len(imgs) >= 8 {
			break
		}
	}
	if len(imgs) == 0 {
		return nil
	}
	b, _ := json.Marshal(imgs)
	return b
}

// readTextMax caps the raw file size read for a text read_file result, and readLinesMax /
// readBytesMax mirror agy's read_file window (800 lines, 46 KiB).
const (
	readTextMax  = 2 << 20
	readLinesMax = 800
	readBytesMax = 46080
)

// ACP may give only a path. Snapshot it on a live completion, including
// after a daemon restart. Replaying a call must never read today's file.
func readResult(u *update, t tool, text, session string) (string, json.RawMessage) {
	if u.Status != "completed" || (u.ToolKind != "read" && t.name != "read") {
		return text, nil
	}
	path := ""
	if len(u.Locations) > 0 {
		path = u.Locations[0].Path
	}
	// The final update need not repeat the input from tool_call.
	in, _ := t.input.(map[string]any)
	var last map[string]any
	if len(u.RawInput) > 0 {
		_ = json.Unmarshal(u.RawInput, &last)
	}
	file := func(m map[string]any) string {
		if p, _ := m["file_path"].(string); p != "" {
			return p
		}
		for _, k := range fileKeys {
			if p, _ := m[k].(string); p != "" {
				return p
			}
		}
		return ""
	}
	if path == "" {
		path = cmp.Or(file(last), file(in))
	}
	if path == "" {
		return text, nil
	}
	diskPath := path
	if passthrough.IsVirtual(path) {
		shadow, ok := passthrough.Shadow(session, path)
		if !ok {
			return text, nil
		}
		diskPath = shadow
	}
	mime := pictureTypes[strings.ToLower(filepath.Ext(path))]
	if mime == "" && text != "" {
		return text, nil
	}
	limit := readTextMax
	if mime != "" {
		limit = pictureMax
	}
	f, err := os.Open(diskPath)
	if err != nil {
		return text, nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || len(data) == 0 || len(data) > limit {
		return text, nil
	}
	if mime == "" {
		if ct := http.DetectContentType(data); pictureMIMEs[ct] {
			mime = ct
		}
	}
	if mime != "" {
		b, _ := json.Marshal([]map[string]string{{"type": "image", "data": base64.StdEncoding.EncodeToString(data), "mimeType": mime}})
		return text, b
	}
	num := func(ks ...string) int {
		for _, k := range ks {
			if v, ok := last[k].(float64); ok {
				return max(0, int(v))
			}
			if v, ok := in[k].(float64); ok {
				return max(0, int(v))
			}
		}
		return 0
	}
	startLine := num("StartLine", "offset")
	endLine := num("EndLine")
	if endLine == 0 {
		if lim := num("limit"); lim > 0 {
			endLine = max(1, startLine) + lim - 1
		}
	}
	return readText(data, startLine, endLine), nil
}

func readText(data []byte, startLine, endLine int) string {
	sample := data[:min(len(data), 4096)]
	if bytes.IndexByte(sample, 0) >= 0 || !utf8.Valid(sample) {
		return ""
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return ""
	}
	from := max(1, startLine)
	if from > len(lines) {
		return ""
	}
	to := len(lines)
	if endLine > 0 && endLine < to {
		to = endLine
	}
	if to-from+1 > readLinesMax {
		to = from + readLinesMax - 1
	}
	var sb strings.Builder
	for i := from; i <= to; i++ {
		line := strconv.Itoa(i) + ": " + lines[i-1]
		if sb.Len() > 0 {
			if sb.Len()+1+len(line) > readBytesMax {
				break
			}
			sb.WriteByte('\n')
		} else if len(line) > readBytesMax {
			sb.WriteString(line[:readBytesMax])
			break
		}
		sb.WriteString(line)
	}
	return sb.String()
}
