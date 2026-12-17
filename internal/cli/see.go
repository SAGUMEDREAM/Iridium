package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/cu"
	"github.com/kumoSleeping/iridium/internal/irhelp"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func init() {
	localTools["see"] = func(args []string) int {
		if irhelp.Wants(args) {
			fmt.Fprint(os.Stdout, irhelp.Command("see"))
			return exitDone
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := runSeeCLI(ctx, args, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitError
		}
		return exitDone
	}
}

func runSeeCLI(parent context.Context, args []string, out io.Writer) error {
	maxWidth := cu.DefaultMaxWidth
	quality := 82
	var paths []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			paths = append(paths, args[i+1:]...)
			i = len(args)
		case a == "--max-width" && i+1 < len(args):
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				return fmt.Errorf("ir see: invalid --max-width %q", args[i])
			}
			maxWidth = n
		case strings.HasPrefix(a, "--max-width="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--max-width="))
			if err != nil || n < 0 {
				return fmt.Errorf("ir see: invalid %s", a)
			}
			maxWidth = n
		case a == "--quality" && i+1 < len(args):
			i++
			q, err := strconv.Atoi(args[i])
			if err != nil || q < 1 || q > 100 {
				return fmt.Errorf("ir see: invalid --quality %q (1..100)", args[i])
			}
			quality = q
		case strings.HasPrefix(a, "--quality="):
			q, err := strconv.Atoi(strings.TrimPrefix(a, "--quality="))
			if err != nil || q < 1 || q > 100 {
				return fmt.Errorf("ir see: invalid %s (1..100)", a)
			}
			quality = q
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("ir see: unknown flag %q (see: ir help see)", a)
		default:
			paths = append(paths, a)
		}
	}
	if len(paths) == 0 {
		return errors.New("ir see: expected at least one image path (local or /@ir/...)")
	}
	if len(paths) > 8 {
		return errors.New("ir see: at most 8 images per call")
	}
	if caller() == "" {
		return errors.New("ir see: a hosted Iridium session is required")
	}
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	defer cancel()
	e := newToolEnv(ctx)
	return runSeeWith(paths, maxWidth, quality, func(p string) ([]byte, error) {
		if passthrough.IsVirtual(p) {
			rep, err := e.exchangeFile(passthrough.FileRequest{Path: p})
			if err != nil {
				return nil, err
			}
			return rep.Data, nil
		}
		return readLocalImage(p)
	}, e.exchangeInjectImages, out)
}

func runSeeWith(
	paths []string,
	maxWidth, quality int,
	load func(string) ([]byte, error),
	inject func(api.InjectImages) (api.InjectImagesResult, error),
	out io.Writer,
) error {
	imgs := make([]api.InjectedImage, 0, len(paths))
	notes := make([]string, 0, len(paths))
	for _, p := range paths {
		raw, err := load(p)
		if err != nil {
			return fmt.Errorf("ir see %s: %w", p, err)
		}
		comp, mime, w, h, err := cu.CompressForTurn(raw, maxWidth, quality)
		if err != nil {
			return fmt.Errorf("ir see %s: %w", p, err)
		}
		imgs = append(imgs, api.InjectedImage{
			MIME: mime,
			Data: base64.StdEncoding.EncodeToString(comp),
		})
		ext := strings.TrimPrefix(mime, "image/")
		notes = append(notes, fmt.Sprintf("%s (%dx%d %s, %d KB)", p, w, h, ext, (len(comp)+1023)/1024))
	}
	label := "see: " + strings.Join(paths, ", ")
	rep, err := inject(api.InjectImages{Tag: "see", Text: label, Images: imgs})
	if err != nil {
		return fmt.Errorf("ir see: %w", err)
	}
	if !rep.Injected {
		fmt.Fprintf(out, "warning: session not running; %d image(s) not injected\n", len(imgs))
		return nil
	}
	fmt.Fprintf(out, "injected %d image(s): %s\n", len(imgs), strings.Join(notes, "; "))
	return nil
}

func readLocalImage(p string) ([]byte, error) {
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			p = filepath.Join(home, p[2:])
		}
	}
	return os.ReadFile(p)
}
