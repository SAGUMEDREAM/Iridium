//go:build linux

package icu

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	x "github.com/jezek/xgb/xproto"
)

func desktopCmdEnv(env map[string]string) []string {
	out := os.Environ()
	for _, k := range desktopKeys {
		if v := env[k]; v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// ReadClipboard reads plain UTF-8 text from the Linux X11 or Wayland clipboard.
func ReadClipboard() (string, error) {
	env := desktopEnv()
	if env["DISPLAY"] != "" {
		if txt, err := readX11Clipboard(env); err == nil {
			return txt, nil
		}
		cmdEnv := desktopCmdEnv(env)
		for _, spec := range [][]string{
			{"xclip", "-selection", "clipboard", "-o"},
			{"xsel", "--clipboard", "--output"},
		} {
			if p, err := exec.LookPath(spec[0]); err == nil {
				cmd := exec.Command(p, spec[1:]...)
				cmd.Env = cmdEnv
				if out, err := cmd.Output(); err == nil {
					return string(out), nil
				}
			}
		}
	}
	if env["WAYLAND_DISPLAY"] != "" {
		if p, err := exec.LookPath("wl-paste"); err == nil {
			cmd := exec.Command(p, "--no-newline")
			cmd.Env = desktopCmdEnv(env)
			if out, err := cmd.Output(); err == nil {
				return string(out), nil
			}
		}
	}
	return "", errors.New("clipboard unavailable on this Linux session")
}

// WriteClipboard writes plain UTF-8 text to the Linux X11 or Wayland clipboard when a clipboard helper is present.
func WriteClipboard(text string) error {
	env := desktopEnv()
	cmdEnv := desktopCmdEnv(env)
	if env["DISPLAY"] != "" {
		for _, spec := range [][]string{
			{"xclip", "-selection", "clipboard", "-i"},
			{"xsel", "--clipboard", "--input"},
		} {
			if p, err := exec.LookPath(spec[0]); err == nil {
				cmd := exec.Command(p, spec[1:]...)
				cmd.Env = cmdEnv
				cmd.Stdin = strings.NewReader(text)
				if err := cmd.Run(); err == nil {
					return nil
				}
			}
		}
	}
	if env["WAYLAND_DISPLAY"] != "" {
		if p, err := exec.LookPath("wl-copy"); err == nil {
			cmd := exec.Command(p)
			cmd.Env = cmdEnv
			cmd.Stdin = strings.NewReader(text)
			if err := cmd.Run(); err == nil {
				return nil
			}
		}
	}
	return fmt.Errorf("no clipboard owner helper (xclip/xsel/wl-copy) installed")
}

func readX11Clipboard(env map[string]string) (string, error) {
	c, err := dialX(env)
	if err != nil {
		return "", err
	}
	defer c.Close()
	s := x.Setup(c)
	if c.DefaultScreen < 0 || c.DefaultScreen >= len(s.Roots) {
		return "", errors.New("invalid X11 screen")
	}
	root := s.DefaultScreen(c).Root

	var clipAtom, utf8Atom, propAtom, incrAtom x.Atom
	for name, dst := range map[string]*x.Atom{
		"CLIPBOARD":   &clipAtom,
		"UTF8_STRING": &utf8Atom,
		"IR_CU_CLIP":  &propAtom,
		"INCR":        &incrAtom,
	} {
		rep, err := x.InternAtom(c, false, uint16(len(name)), name).Reply()
		if err != nil {
			return "", err
		}
		*dst = rep.Atom
	}
	ownerRep, err := x.GetSelectionOwner(c, clipAtom).Reply()
	if err != nil {
		return "", err
	}
	if ownerRep == nil || ownerRep.Owner == x.WindowNone {
		return "", nil
	}

	win, err := x.NewWindowId(c)
	if err != nil {
		return "", err
	}
	if err := x.CreateWindowChecked(c, 0, win, root, 0, 0, 1, 1, 0, x.WindowClassInputOnly, 0, 0, nil).Check(); err != nil {
		return "", err
	}
	defer x.DestroyWindow(c, win)

	for _, target := range []x.Atom{utf8Atom, x.AtomString} {
		_ = x.DeletePropertyChecked(c, win, propAtom).Check()
		x.ConvertSelection(c, win, clipAtom, target, propAtom, x.TimeCurrentTime)
		deadline := time.Now().Add(600 * time.Millisecond)
		for time.Now().Before(deadline) {
			ev, werr := c.PollForEvent()
			if werr != nil {
				return "", werr
			}
			if ev == nil {
				time.Sleep(5 * time.Millisecond)
				continue
			}
			sn, ok := ev.(x.SelectionNotifyEvent)
			if !ok || sn.Requestor != win || sn.Selection != clipAtom {
				continue
			}
			if sn.Property == x.AtomNone {
				break
			}
			prop, err := x.GetProperty(c, true, win, propAtom, x.AtomAny, 0, 1<<20).Reply()
			if err != nil || prop == nil {
				return "", err
			}
			if prop.Type == incrAtom {
				return "", errors.New("incremental clipboard unsupported via raw X11")
			}
			return string(prop.Value), nil
		}
	}
	return "", nil
}
