package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/cmdline"
	"github.com/kumoSleeping/iridium/internal/codemode"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
)

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func (e *env) codeShell(ctx context.Context, place string, c codemode.Command) (codemode.Output, error) {
	if !cmdline.Known(c.With) {
		return codemode.Output{}, errors.New("with: sh, cmd or ps")
	}
	if place == "" {
		return localCommand(ctx, c)
	}
	computer, dir := runPlace(place)
	if computer == "" {
		return codemode.Output{}, errors.New("ir.sh requires a computer or /@ir/ place")
	}
	line, err := remoteLine(c)
	if err != nil {
		return codemode.Output{}, err
	}
	deadline, _ := ctx.Deadline()
	req := api.TermRun{Computer: computer, Cwd: dir, Line: line, With: c.With, Wait: max(1, int(time.Until(deadline)/time.Second)+1)}
	var screen api.TermScreen
	if err := e.do(http.MethodPost, "/v1/internal/terms/run?pipes=1", req, &screen); err != nil {
		return codemode.Output{}, err
	}
	if screen.Running {
		return codemode.Output{}, fmt.Errorf("command still running in terminal %s", screen.Term)
	}
	if screen.Error != "" && screen.Exit == nil {
		return codemode.Output{}, errors.New(screen.Error)
	}
	out := codemode.Output{Stdout: screen.Text, Stderr: screen.Stderr + screen.Error, Code: -1}
	if screen.Exit != nil {
		out.Code = *screen.Exit
	}
	if screen.Signal != "" {
		out.Stderr += "signal: " + screen.Signal
	}
	return out, nil
}

func stdinPipe(s string) string {
	return "printf %s " + shQuote(base64.StdEncoding.EncodeToString([]byte(s))) + " | base64 -d | "
}

func remoteLine(c codemode.Command) (string, error) {
	line := c.Line
	if cmdline.ForWindows(c.With) {
		if c.With == cmdline.Cmd && (len(c.Args) > 0 || c.Stdin != nil) {
			return "", errors.New("use with:'ps' for arguments or stdin on Windows")
		}
		if len(c.Args) > 0 {
			words := []string{"&"}
			for _, s := range c.Args {
				words = append(words, "'"+strings.ReplaceAll(s, "'", "''")+"'")
			}
			line = strings.Join(words, " ")
		}
		if c.Stdin != nil {
			line = "[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" + base64.StdEncoding.EncodeToString([]byte(*c.Stdin)) + "')) | " + line
		}
		return line, nil
	}
	if len(c.Args) > 0 {
		words := make([]string, len(c.Args))
		for i, s := range c.Args {
			words[i] = shQuote(s)
		}
		line = "exec " + strings.Join(words, " ")
	} else if c.Stdin != nil {
		// Pipe to the whole script, including compound commands.
		line = "sh -c " + shQuote(line)
	}
	if c.Stdin != nil {
		line = stdinPipe(*c.Stdin) + line
	}
	return line, nil
}

func localCommand(ctx context.Context, c codemode.Command) (codemode.Output, error) {
	argv := c.Args
	if len(argv) == 0 {
		if runtime.GOOS == "windows" && c.With == "" {
			c.With = cmdline.PS
		}
		if err := cmdline.Fits(runtime.GOOS, c.With); err != nil {
			return codemode.Output{}, err
		}
		argv = []string{"bash", "-c", c.Line}
		if c.With == cmdline.Sh {
			argv[0] = "/bin/sh"
		}
		if runtime.GOOS == "windows" {
			ps := cmdline.PowerShell(func(name string) string { p, _ := exec.LookPath(name); return p })
			argv = cmdline.Windows(c.With, c.Line, ps)
		}
	}
	cmd := executor.CommandContext(ctx, argv)
	if c.Stdin != nil {
		cmd.Stdin = strings.NewReader(*c.Stdin)
	}
	stdout, stderr := cmdline.Output{Max: 1 << 20}, cmdline.Output{Max: 1 << 20}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return codemode.Output{}, ctx.Err()
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return codemode.Output{}, err
	}
	return codemode.Output{Code: cmd.ProcessState.ExitCode(), Stdout: stdout.Text(), Stderr: stderr.Text()}, nil
}
