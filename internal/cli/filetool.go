package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func init() {
	localTools["_tool"] = func(args []string) int {
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.NewDecoder(io.LimitReader(os.Stdin, 8<<20)).Decode(&call); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitError
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		res, err := passthrough.CallTool(call.Name, call.Arguments, func(req passthrough.Request) (passthrough.Result, error) {
			return runTool(ctx, req)
		}, nil)
		if err := json.NewEncoder(os.Stdout).Encode(passthrough.ToolResponse(res, err)); err != nil {
			return exitError
		}
		return exitDone
	}
	localTools["_file"] = func(args []string) int {
		if err := runFile(args, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitError
		}
		return exitDone
	}
}

func runFile(args []string, in io.Reader, out io.Writer) error {
	if len(args) > 0 && args[0] == "mcp" {
		var mcp passthrough.MCP
		switch {
		case len(args) == 1:
		case len(args) == 3 && args[1] == "--tools":
			mcp.Only = strings.Split(args[2], ",")
		default:
			return errors.New("expected ir _file mcp [--tools name,...]")
		}
		return mcp.Serve(in, out, func(req passthrough.Request) (passthrough.Result, error) {
			return runTool(context.Background(), req)
		})
	}
	if len(args) != 0 {
		return errors.New("expected ir _file [mcp]")
	}
	var req passthrough.Request
	if err := json.NewDecoder(io.LimitReader(in, 8<<20)).Decode(&req); err != nil {
		return err
	}
	result, err := fileCommand(req)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

func fileCommand(req passthrough.Request) (passthrough.Result, error) {
	return runTool(context.Background(), req)
}

func runTool(parent context.Context, req passthrough.Request) (passthrough.Result, error) {
	session := caller()
	if session == "" {
		return passthrough.Result{}, errors.New("a hosted Iridium session is required")
	}
	timeout := time.Minute
	if req.Op == passthrough.ToolICU {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	e := newToolEnv(ctx)
	switch req.Op {
	case passthrough.ToolICU:
		res, err := runICUWith(req, e.exchangeCURun)
		if err != nil {
			return res, err
		}
		if os.Getenv("IRIDIUM_AGENT") == "agy" {
			return steerImagesForAgy(req.Op, res, e.exchangeInjectImages), nil
		}
		return res, nil
	case passthrough.ToolSee:
		res, err := runSeeTool(req, e.loadImage)
		if err != nil {
			return res, err
		}
		if os.Getenv("IRIDIUM_AGENT") == "agy" {
			return steerImagesForAgy(req.Op, res, e.exchangeInjectImages), nil
		}
		return res, nil
	default:
		engine := passthrough.Engine{Session: session, Exchange: e.exchangeFile}
		return engine.Run(req)
	}
}

// steerImagesForAgy delivers icu/see images directly into agy's active turn via session/prompt
// because antigravity-cli unconditionally offloads MCP type:"image" blocks to disk files.
// On success, image blocks are omitted from the MCP response so agy does not offload or spend a
// second read_file round; if injection fails or the turn is not running, the original MCP result
// is returned unchanged as a safe fallback.
func steerImagesForAgy(
	op string,
	res passthrough.Result,
	inject func(api.InjectImages) (api.InjectImagesResult, error),
) passthrough.Result {
	var imgs []api.InjectedImage
	if res.Content != nil {
		for _, b := range res.Content {
			if b.Type == "image" && b.Data != "" {
				imgs = append(imgs, api.InjectedImage{MIME: b.MIME, Data: b.Data})
			}
		}
	} else if res.Image != "" {
		_, data, _ := strings.Cut(res.Image, ",")
		if data != "" {
			imgs = append(imgs, api.InjectedImage{MIME: res.MIME, Data: data})
		}
	}
	if len(imgs) == 0 {
		return res
	}
	label := fmt.Sprintf("%s image attached", op)
	if len(imgs) > 1 {
		label = fmt.Sprintf("%s: %d images attached", op, len(imgs))
	}
	rep, err := inject(api.InjectImages{Tag: op, Text: label, Images: imgs})
	if err != nil || !rep.Injected {
		return res
	}
	note := "[screenshot attached to this turn]"
	if op != passthrough.ToolICU {
		if len(imgs) == 1 {
			note = "[1 image attached to this turn]"
		} else {
			note = fmt.Sprintf("[%d images attached to this turn]", len(imgs))
		}
	}
	if res.Content != nil {
		textOnly := make([]passthrough.Block, 0, len(res.Content))
		for _, b := range res.Content {
			if b.Type != "image" {
				textOnly = append(textOnly, b)
			}
		}
		textOnly = append(textOnly, passthrough.TextBlock(note))
		return passthrough.Result{Content: textOnly}
	}
	text := res.Text
	if text != "" {
		text += "\n"
	}
	text += note
	return passthrough.Result{Text: text}
}
