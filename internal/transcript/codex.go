package transcript

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

// Codex is codex-cli's rollout format (Rhodium §6.4, §7.7; 0.162.1–0.165.0): one
// {timestamp, type, payload} per line. The conversation comes from event_msg lines.
// response_item also carries Iridium updates and the pictures shown by scripts.
var Codex Format = codexBlocks

type codexLine struct {
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Payload   struct {
		Type    string          `json:"type"`
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
		Item    json.RawMessage `json:"item"`
	} `json:"payload"`
}

type codexItem struct {
	Type     string          `json:"type"`
	ID       string          `json:"id"`
	ClientID string          `json:"client_id"`
	Content  json.RawMessage `json:"content"`
	Summary  []string        `json:"summary_text"`
	Status   string          `json:"status"`
	// CommandExecution
	Command []string `json:"command"`
	Output  string   `json:"aggregated_output"`
	// FileChange: by path
	Changes map[string]json.RawMessage `json:"changes"`
	Stdout  string                     `json:"stdout"`
	Stderr  string                     `json:"stderr"`
	// McpToolCall
	Server    string          `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Result    *struct {
		Content json.RawMessage `json:"content"`
		IsError bool            `json:"isError"`
	} `json:"result"`
	Error json.RawMessage `json:"error"`
	// ImageView
	Path string `json:"path"`
	// Extension
	Kind    string `json:"kind"`
	Query   string `json:"query"`
	Results []struct {
		Title string `json:"title"`
		URL   string `json:"url"`
	} `json:"results"`
	// SubAgentActivity
	AgentPath string `json:"agent_path"`
}

func codexTime(stamp string) int64 {
	if ts, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
		return ts.UnixMilli()
	}
	return 0
}

func codexBlocks(off int64, raw []byte, max int, sources Sources) []api.Block {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	var l codexLine
	if trimmed[0] != '{' || json.Unmarshal(raw, &l) != nil {
		text, n := clip(string(raw), max)
		return []api.Block{{At: fmt.Sprintf("%d.0", off), Kind: api.BlockKindSystem, Event: api.SystemEventUnreadable, Text: text, Length: n}}
	}
	var blocks []api.Block
	t := codexTime(l.Timestamp)
	add := func(b api.Block) {
		b.At = fmt.Sprintf("%d.%d", off, len(blocks))
		b.Time = t
		blocks = append(blocks, b)
	}
	if l.Type == "response_item" {
		if l.Payload.Type == "message" && l.Payload.Role == "developer" {
			var parts []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			_ = json.Unmarshal(l.Payload.Content, &parts)
			var out []string
			for _, p := range parts {
				if (p.Type == "input_text" || p.Type == "text") && p.Text != "" {
					out = append(out, p.Text)
				}
			}
			text := strings.TrimSpace(strings.Join(out, "\n\n"))
			if strings.HasPrefix(text, "<update ") || strings.HasPrefix(text, "<prompt-now ") {
				add(api.Block{Kind: api.BlockKindSystem, Event: api.SystemEventIridium, Text: text})
				return blocks
			}
		}
		return nil
	}
	if l.Type != "event_msg" {
		return nil
	}
	switch l.Payload.Type {
	case "turn_aborted":
		add(api.Block{Kind: api.BlockKindSystem, Event: api.SystemEventInterrupted})
		return blocks
	case "item_completed":
	default:
		return nil
	}
	var it codexItem
	if json.Unmarshal(l.Payload.Item, &it) != nil {
		return nil
	}
	call := func(name string, input any, result string, failed bool, images ...api.Image) {
		b, _ := json.Marshal(input)
		in, n := formatToolInput(b, max)
		add(api.Block{Kind: api.BlockKindTool, ID: it.ID, Name: name, Input: in, Length: n})
		text, m := clip(result, max)
		add(api.Block{Kind: api.BlockKindResult, ID: it.ID, Text: text, Length: m, Error: failed, Images: images})
	}
	failed := it.Status != "" && it.Status != "completed"
	switch it.Type {
	case "UserMessage":
		text := strings.Join(texts(it.Content), "\n\n")
		if strings.TrimSpace(text) == "" {
			break
		}
		b := api.Block{Kind: api.BlockKindUser, Text: text, ID: it.ClientID}
		if sources != nil && it.ClientID != "" {
			if terminal, tag, ok := sources(it.ClientID); ok {
				fromSource(&b, text, terminal, tag)
			}
		}
		add(b)
	case "AgentMessage":
		// Its text blocks are of type "Text".
		var items []struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(it.Content, &items)
		var said []string
		for _, i := range items {
			said = append(said, i.Text)
		}
		if text := strings.Join(said, ""); strings.TrimSpace(text) != "" {
			add(api.Block{Kind: api.BlockKindAssistant, Text: text})
		}
	case "Reasoning":
		if text := strings.Join(it.Summary, "\n\n"); strings.TrimSpace(text) != "" {
			c, n := clip(text, max)
			add(api.Block{Kind: api.BlockKindThinking, Text: c, Length: n})
		}
	case "ContextCompaction":
		add(api.Block{Kind: api.BlockKindSystem, Event: api.SystemEventCompact})
	case "CommandExecution":
		// What ran: the last of `bash -lc`'s words.
		cmd := ""
		if len(it.Command) > 0 {
			cmd = it.Command[len(it.Command)-1]
		}
		call("exec_command", map[string]any{"command": cmd}, it.Output, failed)
	case "FileChange":
		paths := make([]string, 0, len(it.Changes))
		for p := range it.Changes {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		changes := []map[string]any{}
		for _, p := range paths {
			c := map[string]any{}
			_ = json.Unmarshal(it.Changes[p], &c)
			c["path"] = p
			changes = append(changes, c)
		}
		call("apply_patch", map[string]any{"changes": changes}, it.Stdout+it.Stderr, failed)
	case "McpToolCall":
		args := any(map[string]any{})
		if len(it.Arguments) > 0 && string(it.Arguments) != "null" {
			args = it.Arguments
		}
		out, isErr := "", false
		var images []api.Image
		if it.Result != nil {
			out, isErr, images = joined(it.Result.Content), it.Result.IsError, pictures(it.Result.Content, max < 0)
		}
		if out == "" && len(it.Error) > 0 && string(it.Error) != "null" {
			out = string(it.Error)
		}
		name := "mcp__" + it.Server + "__" + it.Tool
		if n, ok := passthrough.ServerTool(it.Server, it.Tool); ok {
			name = n
		}
		call(name, args, out, failed || isErr, images...)
	case "ImageView":
		// The picture is not on this line: the output of the script that viewed it has it
		// (codexViews). Its type by its name, till it is read.
		path := codexImagePath(it.Path)
		call("view_image", map[string]any{"path": path}, "", false, api.Image{Mime: mime.TypeByExtension(strings.ToLower(filepath.Ext(path))), Later: true})
	case "Extension":
		// Its web search; other kinds (clock.sleep...) are not the conversation.
		if it.Kind != "web.search" {
			break
		}
		var found []string
		for _, r := range it.Results {
			found = append(found, strings.TrimSpace(r.Title+" "+r.URL))
		}
		call("web_search", map[string]any{"query": it.Query}, strings.Join(found, "\n"), false)
	case "SubAgentActivity":
		// A subagent it started is its spawn_agent; their later back and forth is no call.
		if it.Kind == "started" {
			call("spawn_agent", map[string]any{"agent_path": it.AgentPath}, "", false)
		}
	}
	return blocks
}

// CodexHome is $CODEX_HOME in env, else ~/.codex.
func CodexHome(env []string) string {
	if d := getenv(env, "CODEX_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".codex")
}

// FindCodex is the rollout of thread id under home's sessions (or archived_sessions); "" if none
// yet: Codex writes it at the first turn.
func FindCodex(home, id string) (string, error) {
	if !validID(id) {
		return "", fmt.Errorf("transcript: not a thread id: %q", id)
	}
	for _, dir := range []string{"sessions", "archived_sessions"} {
		m, err := filepath.Glob(filepath.Join(home, dir, "*", "*", "*", "rollout-*-"+id+".jsonl"))
		if err != nil {
			return "", err
		}
		if len(m) > 0 {
			return m[0], nil
		}
		if m, _ = filepath.Glob(filepath.Join(home, dir, "rollout-*-"+id+".jsonl")); len(m) > 0 {
			return m[0], nil
		}
	}
	return "", nil
}

// CodexThreadTime is when thread id was made, for a UUIDv7 (Codex's thread ids): its first 48
// bits are Unix milliseconds. ok false for any other id (an older Codex's).
func CodexThreadTime(id string) (t time.Time, ok bool) {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' || id[14] != '7' || !validID(id) {
		return time.Time{}, false
	}
	ms, err := strconv.ParseInt(id[:8]+id[9:13], 16, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.UnixMilli(ms), true
}

func getenv(env []string, k string) string {
	v := ""
	for _, kv := range env {
		if s, ok := strings.CutPrefix(kv, k+"="); ok {
			v = s
		}
	}
	return v
}

// Codex writes file URLs for ImageView, but can also give a plain path. Only
// unescape URLs: a percent sign in a plain filename is literal.
func codexImagePath(path string) string {
	escaped, ok := strings.CutPrefix(path, "file://")
	if !ok {
		return path
	}
	if decoded, err := url.PathUnescape(escaped); err == nil {
		return decoded
	}
	return escaped
}

// A Codex script calls view_image, then shows pictures with image(). ImageView events
// name the files in completion order. Direct view_image tool calls bind to their own
// call_id; script views stay together until the script's output arrives, including a
// wait taking up a yielded script.
type codexViews struct {
	end       int64
	open      map[string]string // calls without their output: the cell each waits for ("" none)
	running   map[string]bool   // yielded cell -> could itself be viewing pictures
	plain     map[string]bool   // complete exec inputs without image operations
	showsView bool              // the foreground script explicitly emits a view_image result
	last      string
	pending   []codexRead
	viewCalls map[string]string      // open/seen direct view_image call_id -> normalized path
	byCall    map[string][]codexRead // ImageViews bound to a specific call_id awaiting its output
	outByCall map[string]codexShot   // outputs of direct view_image calls arrived before ImageView
	shots     map[int64]codexShot
	// A long line may have hidden another call or output in this turn.
	lost bool
}

type codexRead struct {
	off    int64
	verify bool
	path   string
	time   int64
}

// A script's output line, shared by its views until first read. Then each
// matching view keeps just its picture's index and metadata, never its bytes.
type codexShot struct {
	at    int64
	n     int
	views []codexRead
	index int
	info  api.Image
}

// read reads the rollout on from c.end to size.
func (c *codexViews) read(r io.ReaderAt, size int64) error {
	if c.end >= size {
		return nil
	}
	if c.shots == nil {
		c.shots = map[int64]codexShot{}
		c.open = map[string]string{}
		c.running = map[string]bool{}
		c.plain = map[string]bool{}
		c.viewCalls = map[string]string{}
		c.byCall = map[string][]codexRead{}
		c.outByCall = map[string]codexShot{}
	}
	br := bufio.NewReaderSize(io.NewSectionReader(r, c.end, size-c.end), 64<<10)
	for c.end < size {
		head, n, err := lineHead(br)
		if err != nil {
			return err
		}
		c.step(codexStep(head, len(head) == n), c.end, n)
		c.end += int64(n) + 1
	}
	return nil
}

// step takes in line l, at (n bytes long).
func (c *codexViews) step(l codexStepLine, at int64, n int) {
	switch l.kind {
	case codexLost:
		c.pending = nil
		c.lost = true
	case codexEnd:
		clear(c.open)
		clear(c.running)
		clear(c.plain)
		clear(c.viewCalls)
		clear(c.byCall)
		clear(c.outByCall)
		c.pending, c.last, c.lost = nil, "", false
	case codexCall:
		c.pending = nil // another call began before the output
		c.open[l.call], c.last = l.cell, l.call
		c.showsView = l.showsView
		if l.plain {
			c.plain[l.call] = true
		}
		if possible, ok := c.running[l.cell]; ok && !possible {
			c.plain[l.call] = true
		}
		if l.view {
			c.viewCalls[l.call] = l.path
		}
	case codexView:
		if callID := c.matchViewCall(l); callID != "" {
			v := codexRead{off: at, path: l.path, time: l.time}
			if out, ok := c.outByCall[callID]; ok {
				out.views = []codexRead{v}
				c.shots[at] = out
				delete(c.outByCall, callID)
				delete(c.viewCalls, callID)
			} else {
				c.byCall[callID] = append(c.byCall[callID], v)
			}
			return
		}
		waits, open := c.open[c.last]
		if c.lost || !open || len(c.open) != 1 {
			c.pending, c.last = nil, ""
			return
		}
		// Another cell may have produced this view. Only a verified upload
		// can identify it in the foreground call's output.
		_, resuming := c.running[waits]
		alone := waits == "" && len(c.running) == 0 || waits != "" && len(c.running) == 1 && resuming
		// A yielded exec stays in the rollout until a wait consumes it, even
		// after it finished. Only discount non-image scripts for an explicit
		// foreground view -> image. Unknown or clipped inputs stay ambiguous.
		if !alone && c.showsView {
			alone = true
			for _, possible := range c.running {
				if possible {
					alone = false
					break
				}
			}
		}
		c.pending = append(c.pending, codexRead{off: at, verify: !alone, path: l.path, time: l.time})
	case codexOutput:
		if views := c.byCall[l.call]; len(views) > 0 {
			for _, v := range views {
				c.shots[v.off] = codexShot{at: at, n: n, views: views}
			}
			delete(c.byCall, l.call)
			delete(c.viewCalls, l.call)
		} else if _, isView := c.viewCalls[l.call]; isView {
			c.outByCall[l.call] = codexShot{at: at, n: n}
		}
		if l.call == c.last && len(c.pending) > 0 {
			for _, v := range c.pending {
				c.shots[v.off] = codexShot{at: at, n: n, views: c.pending}
			}
			c.pending = nil
		}
		if waits := c.open[l.call]; waits != "" && l.yielded == "" {
			delete(c.running, waits)
		}
		delete(c.open, l.call)
		plain := c.plain[l.call]
		delete(c.plain, l.call)
		if l.yielded != "" {
			c.running[l.yielded] = !plain
		}
	}
}

// matchViewCall resolves an ImageView directly to its tool call_id when Codex reports the
// call_id on item.id, or when a unique direct view_image call matches its path.
func (c *codexViews) matchViewCall(l codexStepLine) string {
	if l.call != "" {
		if _, ok := c.open[l.call]; ok {
			return l.call
		}
		if _, ok := c.outByCall[l.call]; ok {
			return l.call
		}
	}
	if l.path != "" {
		found := ""
		for id, p := range c.viewCalls {
			if p != l.path || len(c.byCall[id]) > 0 {
				continue
			}
			if found != "" {
				return ""
			}
			found = id
		}
		return found
	}
	return ""
}

// codexWhere locates the picture shown for a view. f.mu is held.
func (f *File) codexWhere(r io.ReaderAt, e entry) (codexShot, error) {
	if f.views == nil {
		f.views = &codexViews{}
	}
	c := f.views
	if err := c.read(r, f.size); err != nil {
		return codexShot{}, err
	}
	s, ok := c.shots[e.off]
	if ok && len(s.views) > 0 {
		if err := c.match(r, s, f.uploadSum); err != nil {
			return codexShot{}, err
		}
		s, ok = c.shots[e.off]
	}
	if ok {
		return s, nil
	}
	for _, v := range c.pending {
		if v.off == e.off {
			return codexShot{}, ErrNotYet
		}
	}
	for _, vs := range c.byCall {
		for _, v := range vs {
			if v.off == e.off {
				return codexShot{}, ErrNotYet
			}
		}
	}
	return codexShot{}, ErrNoImage
}

// Match recorded images to views: verify direct uploads by SHA-256 first, then fall back to
// positional order for remaining non-upload views when the call is unambiguous and counts match.
func (c *codexViews) match(r io.ReaderAt, s codexShot, uploadSum func(string, int64) string) error {
	ambiguousCell := s.views[0].verify
	bySum := make(map[string][]int64)
	verified := make(map[int64]bool)
	if uploadSum != nil && (len(s.views) > 1 || ambiguousCell) {
		for _, v := range s.views {
			if sum := uploadSum(v.path, v.time); sum != "" {
				bySum[sum] = append(bySum[sum], v.off)
				verified[v.off] = true
			}
		}
	}
	var images []api.Image
	if !ambiguousCell || len(bySum) > 0 {
		var err error
		images, err = s.pictures(r, len(bySum) > 0)
		if err != nil {
			return err
		}
	}
	for _, v := range s.views {
		delete(c.shots, v.off)
	}
	matchedView := make(map[int64]bool)
	matchedImg := make(map[int]bool)
	if len(bySum) > 0 {
		for i, img := range images {
			h := sha256.New()
			if _, err := io.Copy(h, base64.NewDecoder(base64.StdEncoding, strings.NewReader(img.Data))); err != nil {
				continue
			}
			offsets := bySum[hex.EncodeToString(h.Sum(nil))]
			if len(offsets) == 0 {
				continue
			}
			matchedImg[i] = true
			for _, off := range offsets {
				matchedView[off] = true
				c.shots[off] = codexShot{at: s.at, n: s.n, index: i, info: api.Image{Mime: img.Mime, W: img.W, H: img.H, Later: true}}
			}
		}
	}
	if !ambiguousCell {
		var leftViews []codexRead
		for _, v := range s.views {
			if !matchedView[v.off] && !verified[v.off] {
				leftViews = append(leftViews, v)
			}
		}
		var leftImgs []int
		for i := range images {
			if !matchedImg[i] {
				leftImgs = append(leftImgs, i)
			}
		}
		if len(leftViews) > 0 && len(leftViews) == len(leftImgs) {
			for k, v := range leftViews {
				i := leftImgs[k]
				img := images[i]
				c.shots[v.off] = codexShot{at: s.at, n: s.n, index: i, info: api.Image{Mime: img.Mime, W: img.W, H: img.H, Later: true}}
			}
		}
	}
	return nil
}

func (s codexShot) pictures(r io.ReaderAt, keep bool) ([]api.Image, error) {
	line := make([]byte, s.n)
	if _, err := r.ReadAt(line, s.at); err != nil {
		return nil, err
	}
	return pictures(outputOf(line), keep), nil
}

// What a rollout line is to codexViews.
const (
	codexOther  = iota
	codexView   // an ImageView completed
	codexCall   // a tool call the model made (a script's, or another's)
	codexOutput // a call's output, as the model was given it
	codexEnd    // a turn began or ended: no call of the one before is open
	codexLost   // a long line not told by its head
)

// codexStepLine is a rollout line as codexViews reads it.
type codexStepLine struct {
	kind             int
	call             string // a call's, output's, or ImageView's id
	plain, showsView bool
	view             bool // codexCall for direct view_image tool
	// cell: the script cell a wait call takes up; yielded: the cell an output says goes on.
	cell, yielded string
	path          string
	time          int64
}

// payloadType is how a rollout line begins its payload: its type is read off the line's start,
// a line of no other kind passed over without reading it whole (a script's output may be tens of
// MB of pictures).
var payloadType = regexp.MustCompile(`"payload":\{"type":"([a-z_]+)"`)

// codexKinds are the payload types codexViews reads.
var codexKinds = map[string]bool{"item_completed": true, "task_started": true, "task_complete": true, "turn_aborted": true,
	"custom_tool_call": true, "function_call": true, "custom_tool_call_output": true, "function_call_output": true}

// codexStep is what line is to codexViews; whole false: line is only a long line's head (a
// script's output with its pictures, a long script), read off its start.
func codexStep(line []byte, whole bool) codexStepLine {
	m := payloadType.FindSubmatch(line[:min(len(line), 1024)])
	if m != nil && !codexKinds[string(m[1])] {
		return codexStepLine{}
	}
	if !whole {
		return codexHead(line, m)
	}
	var l struct {
		Timestamp string `json:"timestamp"`
		Type      string `json:"type"`
		Payload   struct {
			Type      string                          `json:"type"`
			Name      string                          `json:"name"`
			CallID    string                          `json:"call_id"`
			Arguments string                          `json:"arguments"`
			Input     string                          `json:"input"`
			Item      struct{ Type, ID, Path string } `json:"item"`
			Output    outputHead                      `json:"output"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &l) != nil {
		return codexStepLine{}
	}
	p := l.Payload
	switch {
	case l.Type == "event_msg" && p.Type == "item_completed" && p.Item.Type == "ImageView":
		return codexStepLine{kind: codexView, call: p.Item.ID, path: codexImagePath(p.Item.Path), time: codexTime(l.Timestamp)}
	case l.Type == "event_msg" && (p.Type == "task_started" || p.Type == "task_complete" || p.Type == "turn_aborted"):
		return codexStepLine{kind: codexEnd}
	case l.Type == "response_item" && (p.Type == "custom_tool_call" || p.Type == "function_call"):
		c := codexStepLine{kind: codexCall, call: p.CallID}
		switch p.Name {
		case "exec":
			c.plain = strings.Contains(p.Input, "await") && !strings.Contains(p.Input, "image")
			c.showsView = emitsView.MatchString(p.Input)
		case "wait":
			var a struct {
				Cell json.RawMessage `json:"cell_id"`
			}
			_ = json.Unmarshal([]byte(p.Arguments), &a)
			c.cell = strings.Trim(string(a.Cell), `"`)
		case "view_image":
			c.view = true
			var a struct {
				Path string `json:"path"`
			}
			rawArgs := p.Arguments
			if rawArgs == "" {
				rawArgs = p.Input
			}
			_ = json.Unmarshal([]byte(rawArgs), &a)
			c.path = codexImagePath(a.Path)
		}
		return c
	case l.Type == "response_item" && (p.Type == "custom_tool_call_output" || p.Type == "function_call_output"):
		return codexStepLine{kind: codexOutput, call: p.CallID, yielded: string(p.Output)}
	}
	return codexStepLine{}
}

// codexHead is what a long line is to codexViews, read off its head: its payload's type (m), its
// call's id, and an output's start. An ImageView or a turn's event is never long. One whose kind
// is not told, a call or an output it may be, is codexLost.
func codexHead(head []byte, m [][]byte) codexStepLine {
	if m == nil {
		if t := topType.FindSubmatch(head); t != nil && string(t[1]) != "response_item" && string(t[1]) != "event_msg" {
			return codexStepLine{} // compacted history, a turn's context, …
		}
		return codexStepLine{kind: codexLost}
	}
	kind := string(m[1])
	if kind != "custom_tool_call" && kind != "function_call" && kind != "custom_tool_call_output" && kind != "function_call_output" {
		return codexStepLine{}
	}
	id := callID.FindSubmatch(head[:min(len(head), 1024)])
	if id == nil {
		return codexStepLine{kind: codexLost}
	}
	if kind == "custom_tool_call" || kind == "function_call" {
		c := codexStepLine{kind: codexCall, call: string(id[1])}
		prefix := head[:min(len(head), 1024)]
		if bytes.Contains(prefix, []byte(`"name":"wait"`)) {
			if a := waitCell.FindSubmatch(head); a != nil {
				c.cell = string(a[1])
			}
		} else if bytes.Contains(prefix, []byte(`"name":"view_image"`)) {
			c.view = true
			if a := viewPath.FindSubmatch(head); a != nil {
				var p string
				if json.Unmarshal([]byte(`"`+string(a[1])+`"`), &p) == nil {
					c.path = codexImagePath(p)
				} else {
					c.path = codexImagePath(string(a[1]))
				}
			}
		}
		return c
	}
	c := codexStepLine{kind: codexOutput, call: string(id[1])}
	if i := bytes.Index(head, []byte(`"output":`)); i >= 0 {
		var o outputHead
		_ = o.UnmarshalJSON(head[i+len(`"output":`):])
		c.yielded = string(o)
	}
	return c
}

// topType is a rollout line's own type, as Codex writes it first.
var topType = regexp.MustCompile(`^\{"timestamp":"[^"]*",(?:"ordinal":\d+,)?"type":"([a-z_]+)"`)

// callID is a call's id on a rollout line; waitCell the cell a wait call takes up, in its
// arguments (a string of JSON).
var (
	callID    = regexp.MustCompile(`"call_id":"([^"\\]+)"`)
	emitsView = regexp.MustCompile(`\bimage\s*\(\s*\(?\s*await\s+tools\.view_image\s*\(`)
	waitCell  = regexp.MustCompile(`\\"cell_id\\":(?:\\")?([^"\\,}\s]+)`)
	viewPath  = regexp.MustCompile(`\\"path\\":\\"((?:[^"\\]|\\.)*)\\"`)
)

// outputHead is, of an output, the cell a script that goes on after it names ("Script running
// with cell ID n", its text's start); "" for any other. The output is not copied.
type outputHead string

// yieldedOutput is the start of the output of a script that goes on after it, as JSON writes it.
var yieldedOutput = regexp.MustCompile(`^(?:\[\{[^{}]*?"text":)?"Script running with cell ID ([^\s\\"]+)`)

func (o *outputHead) UnmarshalJSON(b []byte) error {
	*o = ""
	if m := yieldedOutput.FindSubmatch(b[:min(len(b), 256)]); m != nil {
		*o = outputHead(m[1])
	}
	return nil
}

// outputOf is the output on a rollout line, whole.
func outputOf(line []byte) json.RawMessage {
	var l struct {
		Payload struct {
			Output json.RawMessage `json:"output"`
		} `json:"payload"`
	}
	_ = json.Unmarshal(line, &l)
	return l.Payload.Output
}

// headLine is the most of a line codexViews reads: a longer one is told by its head.
const headLine = 64 << 10

// lineHead is br's next line, without its newline, up to headLine bytes of it, and its whole
// length.
func lineHead(br *bufio.Reader) ([]byte, int, error) {
	var head []byte
	n := 0
	for {
		chunk, err := br.ReadSlice('\n')
		if err != nil && err != bufio.ErrBufferFull {
			return nil, 0, err
		}
		n += len(chunk)
		if err == nil {
			chunk = chunk[:len(chunk)-1]
		}
		if room := headLine - len(head); room > 0 {
			head = append(head, chunk[:min(len(chunk), room)]...)
		}
		if err == nil {
			return head, n - 1, nil
		}
	}
}
