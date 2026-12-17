package cuauto

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// RemoteRunner abstracts running a shell script on a target computer and reading a file from it.
type RemoteRunner interface {
	RunShell(ctx context.Context, computer, script string) (string, error)
	ReadFile(ctx context.Context, computer, remotePath string) ([]byte, error)
}

// IRBackend drives ir-cu on a remote computer through RemoteRunner.
type IRBackend struct {
	Computer   string
	Session    string
	Dir        string // remote cache dir, default "/tmp/ir-cu-auto"
	MaxWidth   int    // default 1024
	NeedMarked bool   // fetch marked JPEG too (true for Jev)
	Runner     RemoteRunner
	zoomZone   string
}

func (b *IRBackend) sessionName() string {
	if strings.TrimSpace(b.Session) != "" {
		return b.Session
	}
	return "auto"
}

func (b *IRBackend) remoteDir() string {
	if strings.TrimSpace(b.Dir) != "" {
		return b.Dir
	}
	return "/tmp/ir-cu-auto"
}

func (b *IRBackend) maxWidth() int {
	if b.MaxWidth > 0 {
		return b.MaxWidth
	}
	return 1024
}

func (b *IRBackend) baseFlags() string {
	return fmt.Sprintf("--dir %s --session %s --format jpg --max-width %d --quality 86 --raw --no-overlay",
		shQuote(b.remoteDir()), shQuote(b.sessionName()), b.maxWidth())
}

func (b *IRBackend) Shot(ctx context.Context, window string) (Frame, error) {
	b.zoomZone = ""
	args := "shot"
	if strings.TrimSpace(window) != "" {
		args += " --window " + shQuote(window)
	}
	return b.runAndFetch(ctx, args, false)
}

func (b *IRBackend) Zoom(ctx context.Context, zone string) (Frame, error) {
	z := strings.ToUpper(strings.TrimSpace(zone))
	if z == "" {
		return Frame{}, fmt.Errorf("cuauto: empty zoom zone")
	}
	b.zoomZone = z
	f, err := b.runAndFetch(ctx, "zoom "+z, true)
	f.ZoomZone = z
	return f, err
}

func (b *IRBackend) Execute(ctx context.Context, window string, act Action) (Frame, error) {
	wasZoomed := b.zoomZone != ""
	var lines []string
	target := act.Mark
	if target == "" && act.HasXY {
		target = fmt.Sprintf("%%%d,%d", act.X, act.Y)
	}

	switch act.Kind {
	case "click":
		if target == "" {
			return Frame{}, fmt.Errorf("cuauto: click missing target")
		}
		lines = append(lines, fmt.Sprintf("click %s --wait 2", target))
	case "double_click":
		if target == "" {
			return Frame{}, fmt.Errorf("cuauto: double_click missing target")
		}
		lines = append(lines, fmt.Sprintf("click %s --double --wait 2", target))
	case "right_click":
		if target == "" {
			return Frame{}, fmt.Errorf("cuauto: right_click missing target")
		}
		lines = append(lines, fmt.Sprintf("click %s --right --wait 2", target))
	case "type":
		if target != "" {
			lines = append(lines, fmt.Sprintf("click %s --wait 0.5", target))
		}
		lines = append(lines, fmt.Sprintf("type %s --wait 0.5", shQuote(act.Text)))
		if act.Enter {
			lines = append(lines, "key enter --wait 2")
		}
	case "key":
		if act.Key == "" {
			return Frame{}, fmt.Errorf("cuauto: key missing combo")
		}
		lines = append(lines, fmt.Sprintf("key %s --wait 2", shQuote(act.Key)))
	case "scroll":
		t := target
		if t == "" {
			t = "%500,500"
		}
		dy := act.DY
		if dy == 0 {
			dy = -6
		}
		lines = append(lines, fmt.Sprintf("scroll %s --dy %d --wait 0.5", t, dy))
	case "wait":
		w := "2"
		if act.WaitS >= 4 {
			w = "5"
		}
		lines = append(lines, fmt.Sprintf("wait --until fixed --wait %s", w))
	default:
		return Frame{}, fmt.Errorf("cuauto: unsupported action kind %q", act.Kind)
	}

	// After acting inside a zoomed crop, re-shoot the full window so the next step sees full context.
	if wasZoomed {
		if strings.TrimSpace(window) != "" {
			lines = append(lines, "shot --window "+shQuote(window))
		} else {
			lines = append(lines, "shot")
		}
		b.zoomZone = ""
	}

	// Execute via ir-cu run - (in-memory frame pipeline, single SSH/WS round-trip!).
	scriptBody := strings.Join(lines, "\n") + "\n"
	b64 := base64.StdEncoding.EncodeToString([]byte(scriptBody))
	cmd := fmt.Sprintf(`BIN=$(command -v ir-cu 2>/dev/null || { [ -x "$HOME/.local/bin/ir-cu" ] && echo "$HOME/.local/bin/ir-cu"; } || true)
[ -n "$BIN" ] || { echo "IR_CU_NOT_FOUND"; exit 127; }
printf '%%s' '%s' | base64 -d | "$BIN" %s run -`, b64, b.baseFlags())

	t0 := time.Now()
	out, err := b.Runner.RunShell(ctx, b.Computer, cmd)
	if err != nil {
		return Frame{}, fmt.Errorf("cuauto: execute %s: %w (out=%s)", act.Kind, err, truncateStr(out, 300))
	}
	if strings.Contains(out, "IR_CU_NOT_FOUND") {
		return Frame{}, fmt.Errorf("cuauto: ir-cu not found on %s", b.Computer)
	}

	var changed *bool
	if jb, ok := extractLastJSON(out); ok {
		var rr struct {
			Steps []struct {
				Changed *bool `json:"changed"`
			} `json:"steps"`
		}
		if json.Unmarshal([]byte(jb), &rr) == nil {
			anyChanged := false
			sawBool := false
			for _, s := range rr.Steps {
				if s.Changed != nil {
					sawBool = true
					if *s.Changed {
						anyChanged = true
					}
				}
			}
			if sawBool {
				changed = &anyChanged
			}
		}
	}

	f, err := b.fetchStateAndImages(ctx, b.NeedMarked)
	f.CaptureMS = time.Since(t0).Milliseconds()
	f.Changed = changed
	return f, err
}

func (b *IRBackend) runAndFetch(ctx context.Context, subcmd string, wantMarked bool) (Frame, error) {
	cmd := fmt.Sprintf(`BIN=$(command -v ir-cu 2>/dev/null || { [ -x "$HOME/.local/bin/ir-cu" ] && echo "$HOME/.local/bin/ir-cu"; } || true)
[ -n "$BIN" ] || { echo "IR_CU_NOT_FOUND"; exit 127; }
"$BIN" %s %s`, b.baseFlags(), subcmd)
	t0 := time.Now()
	out, err := b.Runner.RunShell(ctx, b.Computer, cmd)
	if err != nil {
		return Frame{}, fmt.Errorf("cuauto: %s: %w (out=%s)", subcmd, err, truncateStr(out, 300))
	}
	if strings.Contains(out, "IR_CU_NOT_FOUND") {
		return Frame{}, fmt.Errorf("cuauto: ir-cu not found on %s", b.Computer)
	}
	f, err := b.fetchStateAndImages(ctx, wantMarked || b.NeedMarked)
	f.CaptureMS = time.Since(t0).Milliseconds()
	return f, err
}

func (b *IRBackend) fetchStateAndImages(ctx context.Context, wantMarked bool) (Frame, error) {
	sessDir := filepath.ToSlash(filepath.Join(b.remoteDir(), b.sessionName()))
	stateRaw, err := b.Runner.ReadFile(ctx, b.Computer, sessDir+"/state.json")
	if err != nil {
		return Frame{}, fmt.Errorf("cuauto: read state.json: %w", err)
	}
	var st struct {
		OutSize struct {
			W int `json:"w"`
			H int `json:"h"`
		} `json:"out_size"`
		RawPath    string `json:"raw_path"`
		MarkedPath string `json:"marked_path"`
		Marks      []struct {
			Label  string `json:"label"`
			Zone   string `json:"zone"`
			Box    struct {
				X1 int `json:"x1"`
				Y1 int `json:"y1"`
				X2 int `json:"x2"`
				Y2 int `json:"y2"`
			} `json:"box"`
			Center struct {
				X int `json:"x"`
				Y int `json:"y"`
			} `json:"center"`
		} `json:"marks"`
	}
	if err := json.Unmarshal(stateRaw, &st); err != nil {
		return Frame{}, fmt.Errorf("cuauto: parse state.json: %w", err)
	}

	rawPath := st.RawPath
	if rawPath == "" {
		rawPath = sessDir + "/latest-raw.jpg"
	}
	rawBytes, err := b.Runner.ReadFile(ctx, b.Computer, rawPath)
	if err != nil {
		return Frame{}, fmt.Errorf("cuauto: read raw image %s: %w", rawPath, err)
	}
	rawBytes = ensureMaxDimJPEG(rawBytes, b.maxWidth())

	var markedBytes []byte
	if wantMarked {
		mp := st.MarkedPath
		if mp == "" {
			mp = sessDir + "/latest-marked.jpg"
		}
		if mb, err := b.Runner.ReadFile(ctx, b.Computer, mp); err == nil {
			markedBytes = ensureMaxDimJPEG(mb, b.maxWidth())
		}
	}

	marks := make([]Mark, 0, len(st.Marks))
	for _, m := range st.Marks {
		marks = append(marks, Mark{
			Label: m.Label,
			Zone:  m.Zone,
			X1:    m.Box.X1,
			Y1:    m.Box.Y1,
			X2:    m.Box.X2,
			Y2:    m.Box.Y2,
			CX:    m.Center.X,
			CY:    m.Center.Y,
		})
	}
	return Frame{
		RawJPEG:    rawBytes,
		MarkedJPEG: markedBytes,
		OutW:       st.OutSize.W,
		OutH:       st.OutSize.H,
		Marks:      marks,
	}, nil
}

// CLIRunner implements RemoteRunner by shelling out to `ir sh` and `ir cp` on the host.
// Useful for standalone CLI benchmarks and direct host invocations.
type CLIRunner struct {
	HostComputer string // e.g. "host@<node>"
	TempDir      string // local scratch dir under /tmp
}

func (r *CLIRunner) RunShell(ctx context.Context, computer, script string) (string, error) {
	cmd := exec.CommandContext(ctx, "ir", "sh", computer)
	cmd.Stdin = strings.NewReader(script + "\n")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (r *CLIRunner) ReadFile(ctx context.Context, computer, remotePath string) ([]byte, error) {
	dir := r.TempDir
	if dir == "" {
		dir = "/tmp/ir-cu-auto-dl"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	host := strings.TrimSpace(r.HostComputer)
	if host == "" {
		return nil, errors.New("cuauto: CLIRunner.HostComputer is required")
	}
	local := filepath.Join(dir, fmt.Sprintf("f-%d-%s", time.Now().UnixNano(), filepath.Base(remotePath)))
	defer os.Remove(local)

	src := fmt.Sprintf("/@ir/%s/%s", computer, strings.TrimPrefix(remotePath, "/"))
	dst := fmt.Sprintf("/@ir/%s/%s", host, strings.TrimPrefix(local, "/"))
	cmd := exec.CommandContext(ctx, "ir", "cp", src, dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ir cp %s: %w (%s)", src, err, truncateStr(string(out), 200))
	}
	return os.ReadFile(local)
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func extractLastJSON(s string) (string, bool) {
	end := strings.LastIndexByte(s, '}')
	if end < 0 {
		return "", false
	}
	depth := 0
	inStr := false
	esc := false
	for i := end; i >= 0; i-- {
		ch := s[i]
		if esc {
			esc = false
			continue
		}
		if ch == '\\' && inStr {
			esc = true
			continue
		}
		if ch == '"' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		if ch == '}' {
			depth++
		} else if ch == '{' {
			depth--
			if depth == 0 {
				return s[i : end+1], true
			}
		}
	}
	return "", false
}
