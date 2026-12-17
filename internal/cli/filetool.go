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

	"github.com/kumoSleeping/iridium/internal/codemode"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func init() {
	localTools["_code"] = func(args []string) int {
		var input passthrough.CodeArgs
		if err := json.NewDecoder(io.LimitReader(os.Stdin, 8<<20)).Decode(&input); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitError
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		res, err := runTool(ctx, passthrough.Request{Op: passthrough.ToolCode, CodeArgs: input}, false)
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
		case len(args) == 2 && args[1] == "--workspace":
			mcp.Workspace = true
		case len(args) == 3 && args[1] == "--tools":
			mcp.Only = strings.Split(args[2], ",")
		default:
			return errors.New("expected ir _file mcp [--workspace | --tools name,...]")
		}
		return mcp.Serve(in, out, func(req passthrough.Request) (passthrough.Result, error) {
			return runTool(context.Background(), req, mcp.Workspace)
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
	return runTool(context.Background(), req, false)
}

func runTool(parent context.Context, req passthrough.Request, workspace bool) (passthrough.Result, error) {
	session := caller()
	if session == "" {
		return passthrough.Result{}, errors.New("a hosted Iridium session is required")
	}
	timeout := time.Minute
	if req.Op == passthrough.ToolCode {
		parsed, err := codemode.Parse(req.CodeArgs)
		if err != nil {
			return passthrough.Result{}, err
		}
		req.CodeArgs = parsed
		timeout = time.Duration(parsed.TimeoutMS) * time.Millisecond
	} else if req.Op == passthrough.ToolICU {
		if strings.TrimSpace(req.Goal) != "" {
			timeout = 200 * time.Second
		} else {
			timeout = 2 * time.Minute
		}
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	e := newToolEnv(ctx)
	engine := passthrough.Engine{Session: session, Exchange: e.exchangeFile}
	file := func(r passthrough.Request) (passthrough.Result, error) {
		if r.Op == passthrough.ToolICU {
			if strings.TrimSpace(r.Goal) != "" {
				return runICUProxyWith(r, e.exchangeICUProxy)
			}
			return runICUWith(r, e.exchangeTermRun, e.exchangeFile)
		}
		return engine.RunFile(r)
	}
	switch req.Op {
	case passthrough.ToolCode:
		return codemode.Run(ctx, req.CodeArgs, codemode.Host{
			Session: session, File: file, API: e.codeAPI,
			Shell: func(place string, c codemode.Command) (codemode.Output, error) { return e.codeShell(ctx, place, c) },
		})
	case passthrough.ToolICU:
		return file(req)
	default:
		if workspace {
			return engine.RunFile(req)
		}
		return engine.Run(req)
	}
}
