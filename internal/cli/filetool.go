package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func init() {
	localTools["_file"] = func(args []string) int {
		if err := runFile(args, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitError
		}
		return exitDone
	}
}

func runFile(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 0 {
		return errors.New("expected ir _file")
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
	session := caller()
	if session == "" {
		return passthrough.Result{}, errors.New("a hosted Iridium session is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	e := newToolEnv(ctx)
	engine := passthrough.Engine{Session: session, Exchange: e.exchangeFile}
	return engine.Run(req)
}
