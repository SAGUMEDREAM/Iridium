package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/agents"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
	"github.com/kumoSleeping/iridium/internal/place"
)

type icuRunResult struct {
	Completed     int             `json:"completed"`
	Total         int             `json:"total"`
	StoppedReason string          `json:"stopped_reason,omitempty"`
	FinalMarked   string          `json:"final_marked,omitempty"`
	Steps         []icuStepResult `json:"steps"`
}

type icuStepResult struct {
	Index           int    `json:"index"`
	Line            string `json:"line"`
	Seq             int    `json:"seq,omitempty"`
	MarksCount      int    `json:"marks_count,omitempty"`
	Marked          string `json:"marked,omitempty"`
	Changed         *bool  `json:"changed,omitempty"`
	SettledReason   string `json:"settled_reason,omitempty"`
	Interrupted     bool   `json:"interrupted,omitempty"`
	InterruptReason string `json:"interrupt_reason,omitempty"`
	ElapsedMS       int64  `json:"elapsed_ms"`
	Error           string `json:"error,omitempty"`
}

func runICU(req passthrough.Request) (passthrough.Result, error) {
	return runICUWith(req, exchangeTermRun, exchangeFile)
}

func runICUWith(
	req passthrough.Request,
	runTerm func(api.TermRun) (api.TermScreen, error),
	readFile func(passthrough.FileRequest) (passthrough.FileReply, error),
) (passthrough.Result, error) {
	comp := normalizeICUComputer(req.Computer)
	if comp == "" {
		return passthrough.Result{}, errors.New("icu: computer is required (e.g. kumodeMac@Kumo-2)")
	}
	lines := nonEmptyScriptLines(req.Script)
	if len(lines) == 0 {
		return passthrough.Result{}, errors.New("icu: script is empty")
	}

	infoMode := isSingleInfoCommand(lines)
	cmdLine := buildICUShellCommand(req, lines, infoMode)

	screen, err := runTerm(api.TermRun{
		Computer: comp,
		Line:     cmdLine,
		Wait:     90,
	})
	if err != nil {
		return passthrough.Result{}, fmt.Errorf("icu on %s: %w", comp, err)
	}
	if screen.Running {
		return passthrough.Result{}, fmt.Errorf("icu on %s timed out while still running (terminal %s)", comp, screen.Term)
	}
	if screen.Error != "" && strings.TrimSpace(screen.Text) == "" {
		return passthrough.Result{}, fmt.Errorf("icu on %s: %s", comp, screen.Error)
	}

	rawOut := strings.TrimSpace(screen.Text)
	if strings.Contains(rawOut, "IR_CU_NOT_FOUND") {
		return passthrough.Result{}, fmt.Errorf("ir-cu is not installed on %s (expected in PATH or ~/.local/bin/ir-cu)", comp)
	}
	if infoMode {
		if screen.Exit != nil && *screen.Exit != 0 {
			if rawOut != "" {
				return passthrough.Result{}, fmt.Errorf("icu on %s failed (exit %d): %s", comp, *screen.Exit, rawOut)
			}
			return passthrough.Result{}, fmt.Errorf("icu on %s failed (exit %d)", comp, *screen.Exit)
		}
		return passthrough.Result{Text: rawOut}, nil
	}

	jsonBlob, ok := extractLastJSONObject(rawOut)
	if !ok {
		if screen.Exit != nil && *screen.Exit != 0 {
			return passthrough.Result{}, fmt.Errorf("icu on %s failed (exit %d): %s", comp, *screen.Exit, rawOut)
		}
		return passthrough.Result{Text: rawOut}, nil
	}
	var rr icuRunResult
	if err := json.Unmarshal([]byte(jsonBlob), &rr); err != nil {
		return passthrough.Result{}, fmt.Errorf("icu on %s: parse output: %w (raw: %s)", comp, err, rawOut)
	}

	out := passthrough.Result{Text: formatICUSummary(comp, rr)}
	if rr.FinalMarked != "" {
		vpath := remoteFilePath(comp, rr.FinalMarked)
		reply, err := readFile(passthrough.FileRequest{Path: vpath})
		if err != nil {
			out.Text += fmt.Sprintf("\n(note: failed to fetch screenshot %s: %v)", rr.FinalMarked, err)
		} else if len(reply.Data) > 0 {
			mime := imageMIME(rr.FinalMarked, reply.Data)
			out.MIME = mime
			out.Image = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(reply.Data)
		}
	}
	return out, nil
}

func normalizeICUComputer(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if machine, _, ok := place.Split(s); ok {
		return machine
	}
	return s
}

func nonEmptyScriptLines(script string) []string {
	var out []string
	for _, raw := range strings.Split(script, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

func isSingleInfoCommand(lines []string) bool {
	if len(lines) != 1 {
		return false
	}
	fields := strings.Fields(lines[0])
	if len(fields) == 0 {
		return false
	}
	if fields[0] == "ir-cu" {
		fields = fields[1:]
		if len(fields) == 0 {
			return false
		}
	}
	switch fields[0] {
	case "status", "windows", "resolve", "version", "display":
		return true
	default:
		return false
	}
}

func buildICUShellCommand(req passthrough.Request, lines []string, infoMode bool) string {
	sess := strings.TrimSpace(req.Session)
	if sess == "" {
		sess = "default"
	}
	var flags []string
	flags = append(flags, "--session", shQuote(sess))
	if req.NoZones {
		flags = append(flags, "--no-zones")
	}
	if req.Force {
		flags = append(flags, "--force")
	}
	flagStr := strings.Join(flags, " ")

	locate := `BIN=$(command -v ir-cu 2>/dev/null || { [ -x "$HOME/.local/bin/ir-cu" ] && echo "$HOME/.local/bin/ir-cu"; }); if [ -z "$BIN" ]; then echo IR_CU_NOT_FOUND; exit 127; fi`
	if infoMode {
		fields := strings.Fields(lines[0])
		if len(fields) > 0 && fields[0] == "ir-cu" {
			fields = fields[1:]
		}
		quoted := make([]string, len(fields))
		for i, f := range fields {
			quoted[i] = shQuote(f)
		}
		return fmt.Sprintf(`%s; "$BIN" %s --plain %s`, locate, flagStr, strings.Join(quoted, " "))
	}

	b64 := base64.StdEncoding.EncodeToString([]byte(strings.Join(lines, "\n") + "\n"))
	return fmt.Sprintf(`%s; printf %%s %s | base64 -d | "$BIN" %s run -`, locate, shQuote(b64), flagStr)
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func remoteFilePath(computer, absPath string) string {
	p := strings.ReplaceAll(strings.TrimSpace(absPath), "\\", "/")
	if len(p) >= 2 && p[1] == ':' {
		p = "/" + strings.ToUpper(p[:1]) + p[2:]
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "/@ir/" + computer + p
}

func imageMIME(path string, data []byte) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".webp":
		return "image/webp"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	default:
		if m := http.DetectContentType(data); strings.HasPrefix(m, "image/") {
			return m
		}
		return "image/webp"
	}
}

func formatICUSummary(comp string, rr icuRunResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "icu %s: completed=%d/%d", comp, rr.Completed, rr.Total)
	if rr.StoppedReason != "" {
		fmt.Fprintf(&b, " stopped=%s", rr.StoppedReason)
	}
	for _, s := range rr.Steps {
		fmt.Fprintf(&b, "\n[%d/%d] %s -> seq=%d marks=%d %dms", s.Index, rr.Total, s.Line, s.Seq, s.MarksCount, s.ElapsedMS)
		if s.Changed != nil {
			fmt.Fprintf(&b, " changed=%v(%s)", *s.Changed, s.SettledReason)
		}
		if s.Interrupted {
			fmt.Fprintf(&b, " interrupted=%s", s.InterruptReason)
		}
		if s.Error != "" {
			fmt.Fprintf(&b, " error=%q", s.Error)
		}
	}
	return b.String()
}

// extractLastJSONObject finds the final top-level JSON object in s, tolerating any leading
// terminal noise or ANSI sequences emitted by a remote PTY shell.
func extractLastJSONObject(s string) (string, bool) {
	end := strings.LastIndexByte(s, '}')
	if end < 0 {
		return "", false
	}
	depth := 0
	inStr := false
	escaped := false
	for i := end; i >= 0; i-- {
		c := s[i]
		if inStr {
			if c == '"' {
				// Count preceding backslashes to distinguish escaped quote.
				bs := 0
				for j := i - 1; j >= 0 && s[j] == '\\'; j-- {
					bs++
				}
				if bs%2 == 0 {
					inStr = false
				}
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '}':
			depth++
		case '{':
			depth--
			if depth == 0 {
				cand := s[i : end+1]
				if json.Valid([]byte(cand)) {
					return cand, true
				}
				return "", false
			}
		}
	}
	return "", false
}

func exchangeTermRun(in api.TermRun) (out api.TermScreen, err error) {
	const route = "/v1/internal/terms/run"
	url, tok := agents.ForwardEnv(os.Getenv)
	if url == "" {
		e := newEnv(io.Discard, io.Discard)
		e.hc.Timeout = 2 * time.Minute
		err = e.do(http.MethodPost, route, in, &out)
		return
	}
	data, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(url, "/")+route, bytes.NewReader(data))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var ae api.Error
		if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&ae) == nil && ae.Text() != "" {
			return out, errors.New(ae.Text())
		}
		return out, errors.New(resp.Status)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out)
	return
}
