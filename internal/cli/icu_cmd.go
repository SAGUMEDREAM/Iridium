package cli

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/cu"
	"github.com/kumoSleeping/iridium/internal/irhelp"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/tui"
)

func init() {
	localTools["icu"] = func(args []string) int {
		if len(args) == 0 && tui.IsTerminal(os.Stdin) {
			fmt.Fprint(os.Stdout, irhelp.Command("icu"))
			return exitDone
		}
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
			fmt.Fprint(os.Stdout, irhelp.Command("icu"))
			return exitDone
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		var stdin io.Reader
		if !tui.IsTerminal(os.Stdin) {
			stdin = os.Stdin
		}
		if err := runICUCLI(ctx, args, stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitError
		}
		return exitDone
	}
}

type icuCLIOpts struct {
	computer string
	script   string
	input    string
	session  string
	noZones  bool
	force    bool
	noImage  bool
	save     string
}

var cuCommands = map[string]bool{
	"status": true, "windows": true, "shot": true, "zoom": true,
	"click": true, "hover": true, "drag": true, "scroll": true,
	"type": true, "key": true, "wait": true, "sleep": true, "display": true,
}

func isICUTarget(arg string) bool {
	if arg == "" || strings.ContainsAny(arg, " \t\n\r") {
		return false
	}
	if arg == "local" {
		return true
	}
	if cuCommands[strings.ToLower(arg)] {
		return false
	}
	if strings.Contains(arg, "@") {
		return true
	}
	_, _, ok := place.Split(arg)
	return ok
}

func parseICUArgs(args []string, stdin io.Reader) (icuCLIOpts, error) {
	o := icuCLIOpts{input: "window"}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(rest) == 0 {
			switch {
			case a == "--":
				rest = append(rest, args[i+1:]...)
				i = len(args)
				continue
			case a == "--no-image" || a == "--no-inject":
				o.noImage = true
				continue
			case a == "--no-zones":
				o.noZones = true
				continue
			case a == "--force":
				o.force = true
				continue
			case a == "--input" && i+1 < len(args):
				i++
				o.input = args[i]
				continue
			case strings.HasPrefix(a, "--input="):
				o.input = strings.TrimPrefix(a, "--input=")
				continue
			case a == "--session" && i+1 < len(args):
				i++
				o.session = args[i]
				continue
			case strings.HasPrefix(a, "--session="):
				o.session = strings.TrimPrefix(a, "--session=")
				continue
			case a == "--computer" && i+1 < len(args):
				i++
				o.computer = args[i]
				continue
			case strings.HasPrefix(a, "--computer="):
				o.computer = strings.TrimPrefix(a, "--computer=")
				continue
			case a == "--save" && i+1 < len(args):
				i++
				o.save = args[i]
				continue
			case strings.HasPrefix(a, "--save="):
				o.save = strings.TrimPrefix(a, "--save=")
				continue
			}
			if o.computer == "" && isICUTarget(a) {
				o.computer = a
				continue
			}
		}
		rest = append(rest, a)
	}
	if o.computer == "local" {
		o.computer = ""
	}
	o.computer = normalizeICUComputer(o.computer)
	if len(rest) > 0 {
		o.script = strings.Join(rest, " ")
	} else if stdin != nil {
		b, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
		if err != nil {
			return o, err
		}
		o.script = string(b)
	}
	o.script = strings.TrimSpace(o.script)
	if o.script == "" {
		return o, errors.New("ir icu: empty script (pass a cu command or heredoc; see: ir help icu)")
	}
	if o.input != "window" && o.input != "system" {
		return o, fmt.Errorf("ir icu: --input must be window or system (got %q)", o.input)
	}
	return o, nil
}

func runICUCLI(parent context.Context, args []string, stdin io.Reader, out io.Writer) error {
	o, err := parseICUArgs(args, stdin)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	e := newToolEnv(ctx)
	return runICUCLIWith(o, e.exchangeCURun, e.exchangeInjectImages, caller() != "", out)
}

func runICUCLIWith(
	o icuCLIOpts,
	callCU func(api.CURun) (api.CUResult, error),
	inject func(api.InjectImages) (api.InjectImagesResult, error),
	hasSession bool,
	out io.Writer,
) error {
	rep, err := callCU(api.CURun{
		Computer: o.computer,
		Script:   o.script,
		Input:    cmp.Or(o.input, "window"),
		Session:  strings.TrimSpace(o.session),
		NoZones:  o.noZones,
		Force:    o.force,
	})
	if err != nil {
		target := cmp.Or(o.computer, "local")
		return fmt.Errorf("ir icu on %s: %w", target, err)
	}
	if !rep.OK && rep.Text == "" && rep.MarkedBase64 == "" && rep.RawBase64 == "" {
		return errors.New(cmp.Or(strings.TrimSpace(rep.Error), "cu command failed"))
	}

	text := strings.TrimSpace(rep.Text)
	if rep.Error != "" && !strings.Contains(text, rep.Error) {
		if text != "" {
			text += "\n"
		}
		text += "error: " + rep.Error
	}

	imgB64 := cmp.Or(rep.MarkedBase64, rep.RawBase64)
	var note string
	if imgB64 != "" {
		raw, err := base64.StdEncoding.DecodeString(imgB64)
		if err != nil {
			return fmt.Errorf("ir icu: decode screenshot: %w", err)
		}
		if o.save != "" {
			if err := os.MkdirAll(filepath.Dir(o.save), 0755); err != nil {
				return fmt.Errorf("ir icu: save %s: %w", o.save, err)
			}
			if err := os.WriteFile(o.save, raw, 0644); err != nil {
				return fmt.Errorf("ir icu: save %s: %w", o.save, err)
			}
		}
		if o.noImage {
			note = "[screenshot skipped (--no-image)]"
		} else if hasSession {
			comp, mime, w, h, err := cu.CompressForTurn(raw, cu.DefaultMaxWidth, cu.DefaultQuality)
			if err != nil {
				comp, mime = raw, cmp.Or(rep.MIME, "image/webp")
				w, h = rep.OutW, rep.OutH
			}
			target := cmp.Or(o.computer, "local")
			res, err := inject(api.InjectImages{
				Tag:  "icu",
				Text: fmt.Sprintf("icu screenshot (%s, %dx%d)", target, w, h),
				Images: []api.InjectedImage{{
					MIME: mime,
					Data: base64.StdEncoding.EncodeToString(comp),
				}},
			})
			if err != nil {
				return fmt.Errorf("ir icu: inject screenshot: %w", err)
			}
			if res.Injected {
				note = fmt.Sprintf("[screenshot injected into this turn (%dx%d %s, %d KB)]", w, h, strings.TrimPrefix(mime, "image/"), (len(comp)+1023)/1024)
			} else {
				note = "[session not running; screenshot not injected]"
			}
		}
	}

	if text != "" {
		fmt.Fprintln(out, text)
	}
	if note != "" {
		fmt.Fprintln(out, note)
	}
	return nil
}
