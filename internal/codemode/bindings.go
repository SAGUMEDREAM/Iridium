package codemode

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"

	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func help(topic string) string {
	const commands = "ir.bash(cmd, opts?), ir.sh(place, cmd, opts?) -> {code,stdout,stderr}. place is host@<node> (Link host), <name>@<node> (Lite Bash), or /@ir/<place>/<dir>. opts.stdin is literal text. For Windows use opts.with='ps' or 'cmd'."
	const files = "ir.read(path, {offset,limit}?) -> text or image handle. ir.edit(path,old,new,replaceAll?), ir.write(path,content). Edit local files directly, even after shell writes. Read existing remote files (/@ir/host@<node>/path or /@ir/<name>@<node>/path) first."
	const cu = "ir.cu(host, script, {session,no_zones,force}?) or ir.cu(host, {goal,accept,stop,window?,inputs?,max_steps?,engine?}) -> {text,image,localPath}. Targets the local host (\"\") or host@<linked node> (Lite Bash connections unsupported). Direct mode runs cu scripts; proxy mode delegates multi-step UI tasks to the configured low-cost proxy model (ir help icu proxy). localPath is temporary."
	const images = "image(pathOrHandle) emits a picture (up to four). Handles expose .width, .height, .mimeType (also via ir.img.info(img)). ir.img.crop(img,x,y,w,h) (must stay within bounds), ir.img.resize(img,w,h) (pass 0 on one side to keep aspect ratio), ir.img.diff(a,b) (same size) return handles."
	const extra = "ir.api(method,path,body?) -> JSON from the session's ir api (e.g. ir.api('GET','internal/apps') or ir.api('POST','message.list',{channel_id})). text(value), console.log/info/warn/error(...), store(key,json), load(key), exit()."
	switch strings.TrimPrefix(topic, "ir.") {
	case "bash", "sh":
		return commands
	case "read", "edit", "write":
		return files
	case "cu":
		return cu
	case "img", "image":
		return images
	case "api", "store", "load":
		return extra
	default:
		return strings.Join([]string{commands, files, cu, images, extra}, "\n")
	}
}

func (p *program) options(v goja.Value, out any) {
	if v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
		p.check(json.Unmarshal(p.json(v), out))
	}
}

const maxTraceOutput = 32 << 10

func traceJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func (p *program) recordTrace(st passthrough.TraceStep) int {
	if st.Error {
		p.hostErrored = true
	}
	st.Output = clip(st.Output, maxTraceOutput)
	idx := len(p.trace)
	p.trace = append(p.trace, st)
	return idx
}

func (p *program) fileRaw(req passthrough.Request) (passthrough.Result, error) {
	p.check(p.ctx.Err())
	return p.host.File(req)
}

func (p *program) read(path string, opts goja.Value) goja.Value {
	var o struct{ Offset, Limit int }
	p.options(opts, &o)
	t0 := time.Now().UnixMilli()
	r, err := p.fileRaw(passthrough.Request{Op: "read", Path: path, Offset: o.Offset, Limit: o.Limit})
	t1 := time.Now().UnixMilli()
	in := map[string]any{"file_path": path}
	if o.Offset != 0 {
		in["offset"] = o.Offset
	}
	if o.Limit != 0 {
		in["limit"] = o.Limit
	}
	out := r.Text
	if err != nil {
		out = err.Error()
	}
	idx := p.recordTrace(passthrough.TraceStep{
		Name: "read", Input: traceJSON(in), Output: out,
		Error: err != nil, HasImage: r.Image != "", Started: t0, Ended: t1,
	})
	if err == nil && r.Image == "" {
		p.readTexts[path] = r.Text
		p.readStepIdx[path] = idx
	}
	p.check(err)
	if r.Image != "" {
		return p.picture(r)
	}
	return p.vm.ToValue(r.Text)
}

func (p *program) edit(path, old string, replacement goja.Value, all bool) string {
	s := p.stringArg(replacement)
	t0 := time.Now().UnixMilli()
	r, err := p.fileRaw(passthrough.Request{Op: "edit", Path: path, Old: old, New: &s, All: all})
	t1 := time.Now().UnixMilli()
	in := map[string]any{"file_path": path, "old_string": old, "new_string": s}
	if all {
		in["replace_all"] = true
	}
	out := r.Text
	if err != nil {
		out = err.Error()
	}
	p.recordTrace(passthrough.TraceStep{
		Name: "edit", Input: traceJSON(in), Output: out,
		Error: err != nil, Started: t0, Ended: t1,
	})
	if err == nil {
		delete(p.readTexts, path)
		delete(p.readStepIdx, path)
	}
	p.check(err)
	return r.Text
}

// trimEditWindow narrows a full-file read+write pair to the changed span plus
// up to 3 lines of context so StepCard diffs stay compact and trace lines stay small.
func trimEditWindow(oldText, newText string) (string, string) {
	if oldText == newText {
		return "", ""
	}
	ol := strings.Split(oldText, "\n")
	nl := strings.Split(newText, "\n")
	pre := 0
	for pre < len(ol) && pre < len(nl) && ol[pre] == nl[pre] {
		pre++
	}
	suf := 0
	for suf < len(ol)-pre && suf < len(nl)-pre && ol[len(ol)-1-suf] == nl[len(nl)-1-suf] {
		suf++
	}
	const ctx = 3
	start := max(0, pre-ctx)
	oEnd := min(len(ol), len(ol)-suf+ctx)
	nEnd := min(len(nl), len(nl)-suf+ctx)
	oldWin := strings.Join(ol[start:oEnd], "\n")
	newWin := strings.Join(nl[start:nEnd], "\n")
	const maxSide = 64 << 10
	if len(oldWin) > maxSide || len(newWin) > maxSide {
		return "", ""
	}
	return oldWin, newWin
}

func (p *program) write(path string, content goja.Value) string {
	s := p.stringArg(content)
	t0 := time.Now().UnixMilli()
	r, err := p.fileRaw(passthrough.Request{Op: "write", Path: path, Text: &s})
	t1 := time.Now().UnixMilli()
	out := r.Text
	if err != nil {
		out = err.Error()
	}
	// Collapse read+write on the same path (e.g. change(f, fn)) into one native edit with real diff.
	if oldText, hadRead := p.readTexts[path]; hadRead {
		if idx, ok := p.readStepIdx[path]; ok && idx >= 0 && idx < len(p.trace) {
			prev := p.trace[idx]
			if prev.Name == "read" && !prev.Error && !prev.HasImage {
				p.trace[idx].Name = ""
			}
			p.readStepIdx[path] = -1
		}
		in := map[string]any{"file_path": path}
		if o, n := trimEditWindow(oldText, s); o != "" || n != "" {
			in["old_string"] = o
			in["new_string"] = n
		}
		p.recordTrace(passthrough.TraceStep{
			Name: "edit", Input: traceJSON(in), Output: out,
			Error: err != nil, Started: t0, Ended: t1,
		})
	} else {
		in := map[string]any{"file_path": path}
		if len(s) <= 64<<10 {
			in["content"] = s
		}
		p.recordTrace(passthrough.TraceStep{
			Name: "write", Input: traceJSON(in), Output: out,
			Error: err != nil, Started: t0, Ended: t1,
		})
	}
	if err == nil {
		p.readTexts[path] = s
		p.readStepIdx[path] = -1
	}
	p.check(err)
	return r.Text
}

func (p *program) stringArg(v goja.Value) string {
	if _, ok := v.(goja.String); !ok {
		panic(p.vm.NewTypeError("expected a string"))
	}
	return v.String()
}

func (p *program) cu(computer string, scriptOrProxy, opts goja.Value) *goja.Object {
	req := passthrough.Request{Op: passthrough.ToolICU, Computer: computer}
	if _, ok := scriptOrProxy.(goja.String); ok {
		var o struct {
			Session string
			NoZones bool `json:"no_zones"`
			Force   bool
		}
		p.options(opts, &o)
		req.Script = scriptOrProxy.String()
		req.Session = o.Session
		req.NoZones = o.NoZones
		req.Force = o.Force
	} else if obj, ok := scriptOrProxy.(*goja.Object); ok && obj != nil && obj.ClassName() != "Array" {
		var o struct {
			Window      string            `json:"window"`
			Goal        string            `json:"goal"`
			Accept      string            `json:"accept"`
			Stop        string            `json:"stop"`
			Inputs      map[string]string `json:"inputs"`
			MaxSteps    int               `json:"max_steps"`
			MaxStepsAlt int               `json:"maxSteps"`
			Engine      string            `json:"engine"`
		}
		p.options(scriptOrProxy, &o)
		if strings.TrimSpace(o.Goal) == "" {
			panic(p.vm.NewTypeError("ir.cu proxy options require goal"))
		}
		maxSteps := o.MaxSteps
		if maxSteps == 0 {
			maxSteps = o.MaxStepsAlt
		}
		req.Window = o.Window
		req.Goal = o.Goal
		req.Accept = o.Accept
		req.Stop = o.Stop
		req.Inputs = o.Inputs
		req.MaxSteps = maxSteps
		req.Engine = o.Engine
	} else {
		panic(p.vm.NewTypeError("ir.cu expects a script string or proxy options {goal, accept, stop}"))
	}
	t0 := time.Now().UnixMilli()
	r, err := p.fileRaw(req)
	t1 := time.Now().UnixMilli()
	in := map[string]any{"computer": computer}
	if req.Script != "" {
		in["script"] = req.Script
	}
	if req.Session != "" {
		in["session"] = req.Session
	}
	if req.Goal != "" {
		in["goal"] = req.Goal
	}
	if req.Accept != "" {
		in["accept"] = req.Accept
	}
	if req.Stop != "" {
		in["stop"] = req.Stop
	}
	if req.Window != "" {
		in["window"] = req.Window
	}
	outText := r.Text
	if err != nil {
		outText = err.Error()
	}
	p.recordTrace(passthrough.TraceStep{
		Name: passthrough.ToolICU, Input: traceJSON(in), Output: outText,
		Error: err != nil, HasImage: r.Image != "", Started: t0, Ended: t1,
	})
	p.check(err)
	out := p.vm.NewObject()
	out.Set("text", r.Text)
	if r.Image != "" {
		handle := p.picture(r)
		out.Set("image", handle)
		img := p.images[handle]
		var path string
		get := p.vm.ToValue(func() string {
			if path == "" {
				path = p.tempImage(img)
			}
			return path
		})
		p.check(out.DefineAccessorProperty("localPath", get, nil, goja.FLAG_FALSE, goja.FLAG_FALSE))
	}
	return out
}

func (p *program) bash(cmd, opts goja.Value) Output {
	return p.command("", cmd, opts)
}

func (p *program) sh(place string, cmd, opts goja.Value) Output {
	if strings.TrimSpace(place) == "" {
		panic(p.vm.NewTypeError("ir.sh requires a computer"))
	}
	return p.command(place, cmd, opts)
}

func (p *program) command(place string, cmd, opts goja.Value) Output {
	var o struct {
		Stdin *string
		With  string
	}
	p.options(opts, &o)
	c := Command{Stdin: o.Stdin, With: o.With}
	if _, ok := cmd.(goja.String); ok {
		c.Line = cmd.String()
	} else if obj, ok := cmd.(*goja.Object); ok && obj.ClassName() == "Array" {
		n := obj.Get("length").ToInteger()
		if n < 1 || n > 65536 {
			panic(p.vm.NewTypeError("expected a nonempty argument list"))
		}
		for i := range int(n) {
			c.Args = append(c.Args, p.stringArg(obj.Get(strconv.Itoa(i))))
		}
	}
	if strings.TrimSpace(c.Line) == "" && (len(c.Args) == 0 || c.Args[0] == "") {
		panic(p.vm.NewTypeError("expected a command"))
	}
	p.check(p.ctx.Err())
	t0 := time.Now().UnixMilli()
	result, err := p.host.Shell(place, c)
	t1 := time.Now().UnixMilli()
	cmdLine := c.Line
	if cmdLine == "" {
		cmdLine = strings.Join(c.Args, " ")
	}
	in := map[string]any{"command": cmdLine}
	if place != "" {
		in["place"] = place
	}
	if c.With != "" {
		in["with"] = c.With
	}
	var outText string
	if err != nil {
		outText = err.Error()
	} else {
		outText = result.Stdout
		if result.Stderr != "" {
			if outText != "" && !strings.HasSuffix(outText, "\n") {
				outText += "\n"
			}
			outText += result.Stderr
		}
	}
	p.recordTrace(passthrough.TraceStep{
		Name: "bash", Input: traceJSON(in), Output: outText,
		Error: err != nil || result.Code != 0, Started: t0, Ended: t1,
	})
	p.check(err)
	return result
}

func (p *program) api(method, path string, body goja.Value) any {
	var raw json.RawMessage
	if body != nil && !goja.IsUndefined(body) {
		raw = p.json(body)
	}
	p.check(p.ctx.Err())
	t0 := time.Now().UnixMilli()
	result, err := p.host.API(method, path, raw)
	t1 := time.Now().UnixMilli()
	m := strings.ToUpper(strings.TrimSpace(method))
	apiCmd := "ir api " + strings.TrimSpace(path)
	if strings.Contains(path, "/") && m != "" {
		apiCmd = "ir api " + m + " " + strings.TrimSpace(path)
	}
	if len(raw) > 0 && len(raw) <= 200 {
		apiCmd += " " + string(raw)
	}
	var outText string
	if err != nil {
		outText = err.Error()
	} else if result != nil {
		if b, merr := json.MarshalIndent(result, "", "  "); merr == nil {
			outText = string(b)
		}
	}
	p.recordTrace(passthrough.TraceStep{
		Name: "bash", Input: traceJSON(map[string]any{"command": apiCmd}), Output: outText,
		Error: err != nil, Started: t0, Ended: t1,
	})
	p.check(err)
	return result
}
