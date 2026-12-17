// Package codemode runs one synchronous JS program per tool call.
// The driver approves the whole program before it runs.
package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"

	"github.com/kumoSleeping/iridium/internal/passthrough"
)

type Host struct {
	Session string
	File    func(passthrough.Request) (passthrough.Result, error)
	Shell   func(place string, command Command) (Output, error)
	API     func(method, path string, body json.RawMessage) (any, error)
}

type Command struct {
	Line  string
	Args  []string
	Stdin *string
	With  string
}

type Output struct {
	Code   int
	Stdout string
	Stderr string
}

type program struct {
	vm                          *goja.Runtime
	ctx                         context.Context
	host                        Host
	result                      passthrough.Result
	remaining                   int
	images                      map[*goja.Object]*picture
	tempFiles                   []string
	pixels, emitted, imageBytes int
	stringify                   goja.Callable
	started                     int64
	trace                       []passthrough.TraceStep
	readTexts                   map[string]string
	readStepIdx                 map[string]int
	hostErrored                 bool
}

// Parse also accepts pi's leading options comment. Tool arguments take precedence.
func Parse(a passthrough.CodeArgs) (passthrough.CodeArgs, error) {
	code := strings.TrimSpace(a.Code)
	head, body, _ := strings.Cut(code, "\n")
	if strings.HasSuffix(code, "```") {
		switch strings.TrimSpace(head) {
		case "```", "```js", "```javascript":
			code = strings.TrimSpace(strings.TrimSuffix(body, "```"))
		}
	}
	head, body, _ = strings.Cut(code, "\n")
	if opts, ok := strings.CutPrefix(head, "// @options:"); ok {
		var v passthrough.CodeArgs
		if err := json.Unmarshal([]byte(opts), &v); err != nil {
			return a, fmt.Errorf("@options: %w", err)
		}
		if a.TimeoutMS == 0 {
			a.TimeoutMS = v.TimeoutMS
		}
		if a.MaxOutputTokens == 0 {
			a.MaxOutputTokens = v.MaxOutputTokens
		}
		code = strings.TrimSpace(body)
	}
	if code == "" {
		return a, errors.New("ir_code requires code")
	}
	if a.TimeoutMS == 0 {
		a.TimeoutMS = 30000
	}
	if a.MaxOutputTokens == 0 {
		a.MaxOutputTokens = 4000
	}
	if a.TimeoutMS < 1 || a.TimeoutMS > 300000 {
		return a, errors.New("timeout_ms must be 1..300000")
	}
	if a.MaxOutputTokens < 1 || a.MaxOutputTokens > 100000 {
		return a, errors.New("max_output_tokens must be 1..100000")
	}
	a.Code = code
	return a, nil
}

var errExit = errors.New("exit")

// Run shares a deadline with all host calls. Disable source maps so their
// URLs cannot cause implicit file reads.
func Run(ctx context.Context, args passthrough.CodeArgs, host Host) (res passthrough.Result, runErr error) {
	if host.Session == "" {
		return passthrough.Result{}, errors.New("a hosted Iridium session is required")
	}
	vm := goja.New()
	vm.SetParserOptions(parser.WithDisableSourceMaps)
	vm.SetMaxCallStackSize(1024)
	vm.SetFieldNameMapper(goja.UncapFieldNameMapper())
	p := &program{
		vm:          vm,
		ctx:         ctx,
		host:        host,
		remaining:   args.MaxOutputTokens * 4,
		images:      make(map[*goja.Object]*picture),
		started:     time.Now().UnixMilli(),
		readTexts:   make(map[string]string),
		readStepIdx: make(map[string]int),
	}
	defer func() {
		for _, path := range p.tempFiles {
			os.Remove(path)
		}
		var steps []passthrough.TraceStep
		for _, st := range p.trace {
			if st.Name != "" {
				steps = append(steps, st)
			}
		}
		tr := passthrough.CodeTrace{
			Hash:    passthrough.CodeHash(args.Code),
			Started: p.started,
			Ended:   time.Now().UnixMilli(),
			Steps:   steps,
		}
		if runErr != nil && !p.hostErrored {
			tr.RunError = runErr.Error()
		}
		_ = passthrough.RecordTrace(host.Session, tr)
	}()
	p.stringify, _ = goja.AssertFunction(vm.Get("JSON").ToObject(vm).Get("stringify"))
	vm.Set("ir", map[string]any{
		"bash": p.bash, "sh": p.sh, "cu": p.cu, "read": p.read, "edit": p.edit, "write": p.write,
		"api": p.api, "help": help,
		"img": map[string]any{"info": p.info, "crop": p.crop, "resize": p.resize, "diff": p.diff},
	})
	vm.Set("text", p.text)
	vm.Set("console", map[string]any{"log": p.text, "info": p.text, "warn": p.text, "error": p.text})
	vm.Set("image", p.emitImage)
	vm.Set("store", p.store)
	vm.Set("load", p.load)
	vm.Set("exit", func() { vm.Interrupt(errExit) })
	stop := context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	defer stop()
	_, err := vm.RunScript("ir_code.js", args.Code)
	if ctx.Err() != nil {
		return p.result, fmt.Errorf("ir_code: %w", ctx.Err())
	}
	if err != nil && !errors.Is(err, errExit) {
		msg := clip(err.Error(), 4096)
		if strings.Contains(msg, "SyntaxError") && (strings.Contains(args.Code, "await") || strings.Contains(args.Code, "return")) {
			msg += " (ir icm runs synchronous JS: omit await and top-level return)"
		}
		return p.result, errors.New(msg)
	}
	if len(p.result.Content) == 0 {
		p.result.Content = []passthrough.Block{passthrough.TextBlock("(no output)")}
	}
	return p.result, nil
}

func (p *program) check(err error) {
	if err != nil {
		panic(p.vm.NewTypeError("%s", err))
	}
}

func (p *program) json(v goja.Value) json.RawMessage {
	s, err := p.stringify(goja.Undefined(), v)
	p.check(err)
	if goja.IsUndefined(s) {
		panic(p.vm.NewTypeError("expected a JSON value"))
	}
	return json.RawMessage(s.String())
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// Estimate the shared token budget in UTF-8 bytes. Intermediate values
// never consume the budget.
func (p *program) text(call goja.FunctionCall) goja.Value {
	if p.remaining <= 0 {
		return goja.Undefined()
	}
	var parts []string
	for _, v := range call.Arguments {
		if _, object := v.(*goja.Object); object {
			parts = append(parts, string(p.json(v)))
		} else {
			parts = append(parts, v.String())
		}
	}
	s := strings.Join(parts, " ")
	if s != "" {
		s = clip(s, p.remaining)
		p.remaining -= len(s)
		p.result.Content = append(p.result.Content, passthrough.TextBlock(s))
	}
	return goja.Undefined()
}

func (p *program) store(key string, v goja.Value) {
	_, err := passthrough.State(p.host.Session, key, p.json(v))
	p.check(err)
}

func (p *program) load(key string) goja.Value {
	data, err := passthrough.State(p.host.Session, key, nil)
	p.check(err)
	if data == nil {
		return goja.Undefined()
	}
	var v any
	p.check(json.Unmarshal(data, &v))
	return p.vm.ToValue(v)
}
