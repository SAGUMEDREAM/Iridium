package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
	"github.com/kumoSleeping/iridium/internal/place"
)

func runICUProxyWith(
	req passthrough.Request,
	callProxy func(api.ICUProxyRequest) (api.ICUProxyReply, error),
) (passthrough.Result, error) {
	comp := normalizeICUComputer(req.Computer)
	if strings.TrimSpace(req.Goal) == "" || strings.TrimSpace(req.Accept) == "" || strings.TrimSpace(req.Stop) == "" {
		return passthrough.Result{}, errors.New("icu proxy: goal, accept, and stop are all required (see 'ir help icu proxy')")
	}
	rep, err := callProxy(api.ICUProxyRequest{
		Computer: comp,
		Window:   strings.TrimSpace(req.Window),
		Goal:     strings.TrimSpace(req.Goal),
		Accept:   strings.TrimSpace(req.Accept),
		Stop:     strings.TrimSpace(req.Stop),
		Inputs:   req.Inputs,
		MaxSteps: req.MaxSteps,
		Engine:   strings.TrimSpace(req.Engine),
	})
	if err != nil {
		target := comp
		if target == "" {
			target = "local"
		}
		return passthrough.Result{}, fmt.Errorf("icu proxy on %s: %w", target, err)
	}
	label := comp
	if label == "" {
		label = "local"
	}
	out := passthrough.Result{Text: formatICUProxySummary(label, rep)}
	if rep.ImageBase64 != "" {
		mime := rep.ImageMIME
		if mime == "" {
			mime = "image/jpeg"
		}
		out.MIME = mime
		out.Image = "data:" + mime + ";base64," + rep.ImageBase64
	}
	return out, nil
}

func formatICUProxySummary(comp string, rep api.ICUProxyReply) string {
	var b strings.Builder
	fmt.Fprintf(&b, "icu proxy [%s] status=%s engine=%s model=%s steps=%d total=%dms model=%dms cost=$%.5f",
		comp, rep.Status, rep.Engine, rep.Model, rep.Steps, rep.TotalMS, rep.ModelMS, rep.TotalCost)
	if rep.Summary != "" {
		fmt.Fprintf(&b, "\nsummary: %s", rep.Summary)
	}
	for _, st := range rep.Trace {
		chg := ""
		if st.Changed != nil {
			if *st.Changed {
				chg = " changed=true"
			} else {
				chg = " changed=false"
			}
		}
		ref := ""
		if st.Refined {
			ref = " refined"
		}
		fmt.Fprintf(&b, "\n  %d. %s (%dms+%dms%s%s)", st.Step, st.Action, st.ModelMS, st.ActMS, chg, ref)
	}
	return b.String()
}

func runICUWith(
	req passthrough.Request,
	callCU func(api.CURun) (api.CUResult, error),
) (passthrough.Result, error) {
	comp := normalizeICUComputer(req.Computer)
	script := strings.TrimSpace(req.Script)
	if script == "" {
		return passthrough.Result{}, errors.New("icu: script is empty")
	}

	rep, err := callCU(api.CURun{
		Computer: comp,
		Script:   script,
		Session:  strings.TrimSpace(req.Session),
		NoZones:  req.NoZones,
		Force:    req.Force,
	})
	if err != nil {
		target := comp
		if target == "" {
			target = "local"
		}
		return passthrough.Result{}, fmt.Errorf("icu on %s: %w", target, err)
	}
	if !rep.OK && rep.Text == "" && rep.MarkedBase64 == "" && rep.RawBase64 == "" {
		msg := strings.TrimSpace(rep.Error)
		if msg == "" {
			msg = "cu command failed"
		}
		return passthrough.Result{}, errors.New(msg)
	}

	text := strings.TrimSpace(rep.Text)
	if rep.Error != "" && !strings.Contains(text, rep.Error) {
		if text != "" {
			text += "\n"
		}
		text += "error: " + rep.Error
	}
	out := passthrough.Result{Text: text}
	imgB64 := rep.MarkedBase64
	if imgB64 == "" {
		imgB64 = rep.RawBase64
	}
	if imgB64 != "" {
		mime := rep.MIME
		if mime == "" {
			mime = "image/webp"
		}
		out.MIME = mime
		out.Image = "data:" + mime + ";base64," + imgB64
	}
	return out, nil
}

func normalizeICUComputer(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if machine, _, ok := place.Split(s); ok {
		return machine
	}
	return s
}
