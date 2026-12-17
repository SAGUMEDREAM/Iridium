package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/cuauto"
	"github.com/kumoSleeping/iridium/internal/place"
)

func (s *Server) icuProxyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/internal/icu/proxy", s.masked(s.nonGuestOr(s.agentHere, s.icuProxyRun)))
	mux.HandleFunc("POST /v1/internal/icu/proxy/test", s.masked(s.bashPerson(s.icuProxyTest)))
}

// resolveCUProxy builds a runnable cuauto.Config from saved config + credentials vault.
// API keys never leave the server process.
func (s *Server) resolveCUProxy(cp config.CUProxy, engineOverride string) (cfg cuauto.Config, secretName string, ready bool) {
	vals, _ := s.st.SecretValues()
	engine := strings.ToLower(strings.TrimSpace(cp.Engine))
	if ov := strings.ToLower(strings.TrimSpace(engineOverride)); ov == cuauto.EngineVLM || ov == cuauto.EngineJev {
		engine = ov
	}
	provider := strings.ToLower(strings.TrimSpace(cp.Provider))
	model := strings.TrimSpace(cp.Model)
	baseURL := strings.TrimSpace(cp.BaseURL)
	secretName = strings.TrimSpace(cp.Secret)

	// Auto-detect credential when secret is not explicitly pinned.
	if secretName == "" {
		switch {
		case engine == cuauto.EngineJev && provider == cuauto.ProviderTypeSafe:
			secretName = firstPresentSecret(vals, "TYPESAFE_API_KEY", "ICU_PROXY_API_KEY")
		case provider == cuauto.ProviderOpenAI:
			secretName = firstPresentSecret(vals, "ICU_PROXY_API_KEY", "OPENAI_API_KEY")
		default:
			if k := firstPresentSecret(vals, "ICU_PROXY_API_KEY", "OPENROUTER_API_KEY"); k != "" {
				secretName = k
			} else if engine == "" && provider == "" && vals["TYPESAFE_API_KEY"] != "" {
				secretName = "TYPESAFE_API_KEY"
				engine = cuauto.EngineJev
				provider = cuauto.ProviderTypeSafe
			}
		}
	}

	// If engine was overridden per call and user left model pinned to the other engine's default,
	// let cuauto pick the appropriate default for the overridden engine.
	if engineOverride != "" && cp.Model == "" {
		model = ""
	}
	if engine == "" {
		engine = cuauto.EngineVLM
	}
	if provider == "" {
		if engine == cuauto.EngineJev && secretName == "TYPESAFE_API_KEY" {
			provider = cuauto.ProviderTypeSafe
		} else {
			provider = cuauto.ProviderOpenRouter
		}
	}

	apiKey := ""
	if secretName != "" {
		apiKey = vals[secretName]
	}

	raw := cuauto.Config{
		Engine:   engine,
		Provider: provider,
		BaseURL:  baseURL,
		Model:    model,
		APIKey:   apiKey,
	}
	norm, err := raw.Normalized()
	if err == nil {
		return norm, secretName, true
	}
	// Populate resolved defaults even when key is missing, for UI display.
	raw.APIKey = "placeholder"
	if preview, perr := raw.Normalized(); perr == nil {
		preview.APIKey = ""
		return preview, secretName, false
	}
	raw.APIKey = ""
	return raw, secretName, false
}

func firstPresentSecret(vals map[string]string, names ...string) string {
	for _, n := range names {
		if strings.TrimSpace(vals[n]) != "" {
			return n
		}
	}
	return ""
}

func (s *Server) cuProxySettings(cp config.CUProxy) api.CUProxySettings {
	cfg, secretName, ready := s.resolveCUProxy(cp, "")
	return api.CUProxySettings{
		Engine:           cp.Engine,
		Provider:         cp.Provider,
		Model:            cp.Model,
		BaseURL:          cp.BaseURL,
		Secret:           cp.Secret,
		Ready:            ready,
		ResolvedEngine:   cfg.Engine,
		ResolvedProvider: cfg.Provider,
		ResolvedModel:    cfg.Model,
		ResolvedSecret:   secretName,
	}
}

func (s *Server) icuProxyTest(w http.ResponseWriter, r *http.Request) {
	var req api.ICUProxyTestRequest
	if r.ContentLength > 0 && !readJSON(w, r, &req) {
		return
	}
	s.cmu.Lock()
	cp := s.cfg.CUProxy
	s.cmu.Unlock()
	if req.Engine != "" {
		cp.Engine = req.Engine
	}
	if req.Provider != "" {
		cp.Provider = req.Provider
	}
	if req.Model != "" {
		cp.Model = req.Model
	}
	if req.BaseURL != "" {
		cp.BaseURL = req.BaseURL
	}
	if req.Secret != "" {
		cp.Secret = req.Secret
	}

	cfg, secretName, ready := s.resolveCUProxy(cp, "")
	if !ready {
		msg := "未找到可用凭据，请在设置中指定凭据或存入 ICU_PROXY_API_KEY / OPENROUTER_API_KEY"
		if cp.Secret != "" {
			msg = fmt.Sprintf("凭据 %s 不存在或为空", cp.Secret)
		}
		reply(w, http.StatusOK, api.ICUProxyTestReply{
			OK:     false,
			Engine: cfg.Engine,
			Model:  cfg.Model,
			Secret: secretName,
			Error:  msg,
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	model, ms, err := cuauto.Ping(ctx, cfg)
	if err != nil {
		reply(w, http.StatusOK, api.ICUProxyTestReply{
			OK:     false,
			Engine: cfg.Engine,
			Model:  model,
			Secret: secretName,
			MS:     ms,
			Error:  err.Error(),
		})
		return
	}
	reply(w, http.StatusOK, api.ICUProxyTestReply{
		OK:     true,
		Engine: cfg.Engine,
		Model:  model,
		Secret: secretName,
		MS:     ms,
	})
}

func (s *Server) icuProxyRun(w http.ResponseWriter, r *http.Request) {
	var req api.ICUProxyRequest
	if !readJSON(w, r, &req) {
		return
	}
	comp := strings.TrimSpace(req.Computer)
	if machine, _, ok := place.Split(comp); ok {
		comp = machine
	}
	if strings.TrimSpace(req.Goal) == "" || strings.TrimSpace(req.Accept) == "" || strings.TrimSpace(req.Stop) == "" {
		fail(w, http.StatusBadRequest, "goal, accept, and stop are all required")
		return
	}
	if req.Engine != "" && req.Engine != cuauto.EngineVLM && req.Engine != cuauto.EngineJev {
		fail(w, http.StatusBadRequest, `engine must be "vlm" or "jev"`)
		return
	}

	s.cmu.Lock()
	cp := s.cfg.CUProxy
	s.cmu.Unlock()

	cfg, secretName, ready := s.resolveCUProxy(cp, req.Engine)
	if !ready {
		hint := "icu proxy 未配置凭据：请在设置 › Harness › icu proxy 中选择凭据，或通过 AI 代配存入 ICU_PROXY_API_KEY / OPENROUTER_API_KEY（详见 ir help icu proxy）"
		if cp.Secret != "" {
			hint = fmt.Sprintf("icu proxy 指定的凭据 %s 不存在或为空（详见 ir help icu proxy）", cp.Secret)
		}
		fail(w, http.StatusPreconditionFailed, hint)
		return
	}

	backend := &serverNativeCUBackend{
		s:        s,
		caller:   r,
		computer: comp,
		session:  "proxy",
		maxWidth: 1024,
	}

	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()

	res, err := cuauto.Run(ctx, cfg, cuauto.Task{
		Computer: comp,
		Window:   req.Window,
		Goal:     req.Goal,
		Accept:   req.Accept,
		Stop:     req.Stop,
		Inputs:   req.Inputs,
		MaxSteps: req.MaxSteps,
	}, backend)

	target := comp
	if target == "" {
		target = "local"
	}
	s.logf("server: icu proxy (%s/%s via %s) on %s -> %s (%d steps, %dms, $%.5f)",
		res.Engine, res.Model, secretName, target, res.Status, res.Steps, res.TotalMS, res.TotalCost)

	if err != nil && res.Status == "error" && len(res.Trace) == 0 {
		var pe *inprocHTTPError
		if errors.As(err, &pe) && (pe.Status >= 400 && pe.Status < 500 || pe.Status == http.StatusNotImplemented) {
			if pe.Code != "" {
				refuse(w, pe.Status, pe.Code, pe.Message)
			} else {
				fail(w, pe.Status, pe.Message)
			}
			return
		}
		fail(w, http.StatusBadGateway, res.Summary)
		return
	}

	out := api.ICUProxyReply{
		Status:    res.Status,
		Engine:    res.Engine,
		Model:     res.Model,
		Steps:     res.Steps,
		Summary:   res.Summary,
		TotalMS:   res.TotalMS,
		ModelMS:   res.ModelMS,
		TotalCost: res.TotalCost,
		Trace:     make([]api.ICUProxyStep, 0, len(res.Trace)),
	}
	for _, st := range res.Trace {
		out.Trace = append(out.Trace, api.ICUProxyStep{
			Step:       st.Step,
			Action:     st.Action,
			ModelMS:    st.ModelMS,
			ActMS:      st.ActMS,
			CostUSD:    st.CostUSD,
			Confidence: st.Confidence,
			Refined:    st.Refined,
			Changed:    st.Changed,
			Note:       st.Note,
		})
	}
	if len(res.FinalJPEG) > 0 {
		out.ImageMIME = "image/jpeg"
		out.ImageBase64 = base64.StdEncoding.EncodeToString(res.FinalJPEG)
	}
	reply(w, http.StatusOK, out)
}

type inprocHTTPError struct {
	Status  int
	Code    string
	Message string
}

func (e *inprocHTTPError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.Status, e.Message)
}

// serverNativeCUBackend implements cuauto.Backend directly on top of s.cuRun
// (/v1/internal/cu/run), receiving in-memory JPEG frames and UI marks over local
// execution or Link forwarding without PTY shells or disk round-trips.
type serverNativeCUBackend struct {
	s        *Server
	caller   *http.Request
	computer string
	session  string
	maxWidth int
	zoomZone string
}

func (b *serverNativeCUBackend) Shot(ctx context.Context, window string) (cuauto.Frame, error) {
	b.zoomZone = ""
	script := "shot"
	if strings.TrimSpace(window) != "" {
		script += " --window " + quoteCUScriptArg(window)
	}
	return b.run(ctx, script)
}

func (b *serverNativeCUBackend) Zoom(ctx context.Context, zone string) (cuauto.Frame, error) {
	z := strings.ToUpper(strings.TrimSpace(zone))
	if z == "" {
		return cuauto.Frame{}, errors.New("cuauto: empty zoom zone")
	}
	b.zoomZone = z
	f, err := b.run(ctx, "zoom "+z)
	f.ZoomZone = z
	return f, err
}

func (b *serverNativeCUBackend) Execute(ctx context.Context, window string, act cuauto.Action) (cuauto.Frame, error) {
	wasZoomed := b.zoomZone != ""
	var lines []string
	target := act.Mark
	if target == "" && act.HasXY {
		target = fmt.Sprintf("%%%d,%d", act.X, act.Y)
	}

	switch act.Kind {
	case "click":
		if target == "" {
			return cuauto.Frame{}, errors.New("cuauto: click missing target")
		}
		lines = append(lines, fmt.Sprintf("click %s --wait 2", target))
	case "double_click":
		if target == "" {
			return cuauto.Frame{}, errors.New("cuauto: double_click missing target")
		}
		lines = append(lines, fmt.Sprintf("click %s --double --wait 2", target))
	case "right_click":
		if target == "" {
			return cuauto.Frame{}, errors.New("cuauto: right_click missing target")
		}
		lines = append(lines, fmt.Sprintf("click %s --right --wait 2", target))
	case "type":
		if target != "" {
			lines = append(lines, fmt.Sprintf("click %s --wait 0.5", target))
		}
		lines = append(lines, fmt.Sprintf("type %s --wait 0.5", quoteCUScriptArg(act.Text)))
		if act.Enter {
			lines = append(lines, "key enter --wait 2")
		}
	case "key":
		if act.Key == "" {
			return cuauto.Frame{}, errors.New("cuauto: key missing combo")
		}
		lines = append(lines, fmt.Sprintf("key %s --wait 2", quoteCUScriptArg(act.Key)))
	case "scroll":
		t := target
		if t == "" {
			t = "%500,500"
		}
		dy := act.DY
		if dy == 0 {
			dy = -6
		}
		lines = append(lines, fmt.Sprintf("scroll %s --dy %d --wait 0.5", t, dy))
	case "wait":
		w := "2"
		if act.WaitS >= 4 {
			w = "5"
		}
		lines = append(lines, fmt.Sprintf("wait --until fixed --wait %s", w))
	default:
		return cuauto.Frame{}, fmt.Errorf("cuauto: unsupported action kind %q", act.Kind)
	}

	if wasZoomed {
		if strings.TrimSpace(window) != "" {
			lines = append(lines, "shot --window "+quoteCUScriptArg(window))
		} else {
			lines = append(lines, "shot")
		}
		b.zoomZone = ""
	}
	return b.run(ctx, strings.Join(lines, "\n"))
}

func (b *serverNativeCUBackend) run(ctx context.Context, script string) (cuauto.Frame, error) {
	t0 := time.Now()
	body, err := json.Marshal(api.CURun{
		Computer:  b.computer,
		Script:    script,
		Session:   b.session,
		Format:    "jpg",
		MaxWidth:  b.maxWidth,
		Quality:   86,
		Raw:       true,
		NoOverlay: true,
	})
	if err != nil {
		return cuauto.Frame{}, err
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/internal/cu/run", bytes.NewReader(body)).WithContext(ctx)
	req.Header = b.caller.Header.Clone()
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	b.s.cuRun(rec, req)
	if rec.Code != http.StatusOK {
		return cuauto.Frame{}, parseInprocErr(rec.Code, rec.Body.Bytes())
	}
	var rep api.CUResult
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		return cuauto.Frame{}, fmt.Errorf("cuauto: decode cu result: %w", err)
	}
	if !rep.OK && rep.RawBase64 == "" && rep.MarkedBase64 == "" {
		msg := strings.TrimSpace(rep.Error)
		if msg == "" {
			msg = strings.TrimSpace(rep.Text)
		}
		if msg == "" {
			msg = "native cu run failed"
		}
		return cuauto.Frame{}, errors.New(msg)
	}

	var rawBytes, markedBytes []byte
	if rep.RawBase64 != "" {
		rawBytes, err = base64.StdEncoding.DecodeString(rep.RawBase64)
		if err != nil {
			return cuauto.Frame{}, fmt.Errorf("cuauto: decode raw image: %w", err)
		}
	}
	if rep.MarkedBase64 != "" {
		markedBytes, err = base64.StdEncoding.DecodeString(rep.MarkedBase64)
		if err != nil {
			return cuauto.Frame{}, fmt.Errorf("cuauto: decode marked image: %w", err)
		}
	}
	if len(rawBytes) == 0 {
		rawBytes = markedBytes
	}

	marks := make([]cuauto.Mark, 0, len(rep.Marks))
	for _, m := range rep.Marks {
		marks = append(marks, cuauto.Mark{
			Label: m.Label,
			Zone:  m.Zone,
			X1:    m.Box.X1,
			Y1:    m.Box.Y1,
			X2:    m.Box.X2,
			Y2:    m.Box.Y2,
			CX:    m.Center.X,
			CY:    m.Center.Y,
		})
	}
	return cuauto.Frame{
		RawJPEG:    rawBytes,
		MarkedJPEG: markedBytes,
		OutW:       rep.OutW,
		OutH:       rep.OutH,
		Marks:      marks,
		Changed:    rep.Changed,
		CaptureMS:  time.Since(t0).Milliseconds(),
	}, nil
}

func quoteCUScriptArg(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func parseInprocErr(code int, body []byte) error {
	var ae api.Error
	if json.Unmarshal(body, &ae) == nil && ae.Text() != "" {
		return &inprocHTTPError{Status: code, Code: ae.Code, Message: ae.Text()}
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		msg = http.StatusText(code)
	}
	return &inprocHTTPError{Status: code, Message: msg}
}
