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
		return runICUWith(req, e.exchangeCURun)
	case passthrough.ToolSee:
		return runSeeTool(req, e.loadImage)
	default:
		engine := passthrough.Engine{Session: session, Exchange: e.exchangeFile}
		return engine.Run(req)
	}
}
