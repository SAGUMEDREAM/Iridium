package axnotice

import (
	"bytes"
	"encoding/json"
	"runtime"
)

// Automation (-1743), missing UI elements (-1719), and shell permissions do
// not imply a denial of Accessibility access.
func denied(p []byte) bool {
	has := func(s string) bool { return bytes.Contains(p, []byte(s)) }
	return has("not allowed assistive access") || has("not allowed to send keystrokes") || has("not allowed to send key strokes") ||
		has("不允许") && (has("辅助访问") || has("辅助功能访问") || has("发送按键")) ||
		has("不允許") && (has("輔助使用") || has("傳送按鍵")) ||
		has("kAXErrorAPIDisabled") || has("AXError.apiDisabled") || has("-25211") && has("AXError")
}

// Output watches a single command. A diagnostic can span PTY reads.
type Output struct {
	tail []byte
	sent bool
}

func (o *Output) Observe(p []byte) {
	if runtime.GOOS != "darwin" || o.sent {
		return
	}
	if o.match(p) {
		o.sent = true
		signal()
	}
}

func (o *Output) match(p []byte) bool {
	const overlap = 160
	if denied(p) {
		return true
	}
	if len(o.tail) > 0 && denied(append(o.tail, p[:min(len(p), overlap)]...)) {
		return true
	}
	if len(p) >= overlap {
		o.tail = append(o.tail[:0], p[len(p)-overlap:]...)
	} else {
		o.tail = append(o.tail, p...)
		if len(o.tail) > overlap {
			o.tail = append(o.tail[:0], o.tail[len(o.tail)-overlap:]...)
		}
	}
	return false
}

// ToolResults sees live output on the machine running the agent. A command,
// user message or assistant reply can quote the error without encountering it.
func ToolResults(lines []byte) {
	if runtime.GOOS != "darwin" || !denied(lines) {
		return
	}
	for line := range bytes.SplitSeq(lines, []byte{'\n'}) {
		if denied(line) && toolDenied(line) {
			signal()
			return
		}
	}
}

func toolDenied(line []byte) bool {
	var e struct {
		Method, Type string
		Params       struct {
			Delta string
			Item  struct{ AggregatedOutput string }
		}
		Message struct {
			Content []struct {
				Type    string
				Content json.RawMessage
			}
		}
		Result json.RawMessage
	}
	if json.Unmarshal(line, &e) != nil {
		return false
	}
	switch e.Method {
	case "item/completed":
		return denied([]byte(e.Params.Item.AggregatedOutput))
	case "item/commandExecution/outputDelta":
		return denied([]byte(e.Params.Delta))
	}
	switch e.Type {
	case "user":
		for _, b := range e.Message.Content {
			if b.Type == "tool_result" && denied(b.Content) {
				return true
			}
		}
	case "tool_execution_end":
		return denied(e.Result)
	}
	return false
}
