package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/codemode"
	"github.com/kumoSleeping/iridium/internal/cu"
	"github.com/kumoSleeping/iridium/internal/irhelp"
	"github.com/kumoSleeping/iridium/internal/passthrough"
	"github.com/kumoSleeping/iridium/internal/tui"
)

func init() {
	localTools["icm"] = func(args []string) int {
		if len(args) == 0 && tui.IsTerminal(os.Stdin) {
			fmt.Fprint(os.Stdout, irhelp.Command("icm"))
			return exitDone
		}
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
			fmt.Fprint(os.Stdout, irhelp.Command("icm"))
			return exitDone
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		var stdin io.Reader
		if !tui.IsTerminal(os.Stdin) {
			stdin = os.Stdin
		}
		if err := runICMCLI(ctx, args, stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitError
		}
		return exitDone
	}
}

type icmCLIOpts struct {
	codeArgs passthrough.CodeArgs
	noImage  bool
}

func parseICMArgs(args []string, stdin io.Reader) (icmCLIOpts, error) {
	var o icmCLIOpts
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
			case a == "--timeout" && i+1 < len(args):
				i++
				n, err := strconv.Atoi(args[i])
				if err != nil || n <= 0 {
					return o, fmt.Errorf("ir icm: invalid --timeout %q", args[i])
				}
				o.codeArgs.TimeoutMS = n
				continue
			case strings.HasPrefix(a, "--timeout="):
				n, err := strconv.Atoi(strings.TrimPrefix(a, "--timeout="))
				if err != nil || n <= 0 {
					return o, fmt.Errorf("ir icm: invalid %s", a)
				}
				o.codeArgs.TimeoutMS = n
				continue
			case a == "--max-tokens" && i+1 < len(args):
				i++
				n, err := strconv.Atoi(args[i])
				if err != nil || n <= 0 {
					return o, fmt.Errorf("ir icm: invalid --max-tokens %q", args[i])
				}
				o.codeArgs.MaxOutputTokens = n
				continue
			case strings.HasPrefix(a, "--max-tokens="):
				n, err := strconv.Atoi(strings.TrimPrefix(a, "--max-tokens="))
				if err != nil || n <= 0 {
					return o, fmt.Errorf("ir icm: invalid %s", a)
				}
				o.codeArgs.MaxOutputTokens = n
				continue
			}
			if strings.HasPrefix(a, "-") {
				return o, fmt.Errorf("ir icm: unknown flag %q (see: ir help icm)", a)
			}
		}
		rest = append(rest, a)
	}
	if len(rest) > 0 {
		o.codeArgs.Code = strings.Join(rest, "\n")
	} else if stdin != nil {
		b, err := io.ReadAll(io.LimitReader(stdin, 4<<20))
		if err != nil {
			return o, err
		}
		o.codeArgs.Code = string(b)
	}
	parsed, err := codemode.Parse(o.codeArgs)
	if err != nil {
		return o, err
	}
	o.codeArgs = parsed
	return o, nil
}

func runICMCLI(parent context.Context, args []string, stdin io.Reader, out io.Writer) error {
	o, err := parseICMArgs(args, stdin)
	if err != nil {
		return err
	}
	session := caller()
	if session == "" {
		return errors.New("ir icm: a hosted Iridium session is required")
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(o.codeArgs.TimeoutMS)*time.Millisecond)
	defer cancel()
	e := newToolEnv(ctx)
	engine := passthrough.Engine{Session: session, Exchange: e.exchangeFile}
	file := func(r passthrough.Request) (passthrough.Result, error) {
		if r.Op == passthrough.ToolICU {
			return runICUWith(r, e.exchangeCURun)
		}
		return engine.RunFile(r)
	}
	res, err := codemode.Run(ctx, o.codeArgs, codemode.Host{
		Session: session,
		File:    file,
		API:     e.codeAPI,
		Shell:   func(place string, c codemode.Command) (codemode.Output, error) { return e.codeShell(ctx, place, c) },
	})
	if err != nil {
		return err
	}
	return emitICMResult(res, o.noImage, e.exchangeInjectImages, out)
}

func emitICMResult(
	res passthrough.Result,
	noImage bool,
	inject func(api.InjectImages) (api.InjectImagesResult, error),
	out io.Writer,
) error {
	var texts []string
	var imgs []api.InjectedImage
	for _, blk := range res.Content {
		switch blk.Type {
		case "text":
			if blk.Text != nil && *blk.Text != "" {
				texts = append(texts, *blk.Text)
			}
		case "image":
			if blk.Data == "" || noImage {
				continue
			}
			raw, err := base64.StdEncoding.DecodeString(blk.Data)
			if err != nil {
				return fmt.Errorf("ir icm: decode image: %w", err)
			}
			comp, mime, _, _, err := cu.CompressForTurn(raw, cu.DefaultMaxWidth, 82)
			if err != nil {
				comp, mime = raw, blk.MIME
			}
			imgs = append(imgs, api.InjectedImage{
				MIME: mime,
				Data: base64.StdEncoding.EncodeToString(comp),
			})
		}
	}
	if len(texts) > 0 {
		fmt.Fprintln(out, strings.Join(texts, "\n"))
	}
	if len(imgs) > 0 {
		rep, err := inject(api.InjectImages{Tag: "icm", Images: imgs})
		if err != nil {
			return fmt.Errorf("ir icm: inject image: %w", err)
		}
		if rep.Injected {
			fmt.Fprintf(out, "[%d image(s) injected into this turn]\n", len(imgs))
		} else {
			fmt.Fprintf(out, "[session not running; %d image(s) not injected]\n", len(imgs))
		}
	}
	return nil
}
