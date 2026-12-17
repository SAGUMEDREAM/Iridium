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
	"github.com/kumoSleeping/iridium/internal/passthrough"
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
	if comp == "" {
		fail(w, http.StatusBadRequest, "computer is required")
		return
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

	backend := &cuauto.IRBackend{
		Computer:   comp,
		Session:    "proxy",
		Dir:        "/tmp/ir-cu-auto",
		MaxWidth:   1024,
		NeedMarked: false, // fast path skips marked image fetch; Zoom() fetches marked crop on demand
		Runner: &serverCURunner{
			s:      s,
			caller: r,
		},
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

	s.logf("server: icu proxy (%s/%s via %s) on %s -> %s (%d steps, %dms, $%.5f)",
		res.Engine, res.Model, secretName, comp, res.Status, res.Steps, res.TotalMS, res.TotalCost)

	if err != nil && res.Status == "error" && len(res.Trace) == 0 {
		// Propagate permission denials cleanly when the first remote call fails with 403.
		var pe *inprocHTTPError
		if errors.As(err, &pe) && pe.Status >= 400 && pe.Status < 500 {
			fail(w, pe.Status, pe.Message)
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
	Message string
}

func (e *inprocHTTPError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.Status, e.Message)
}

// serverCURunner invokes s.termRun and s.fileTool in-process under the caller's exact context,
// preserving all Iridium computer permissions, roster checks, no_shell enforcement, and Link routing.
type serverCURunner struct {
	s      *Server
	caller *http.Request
}

func (r *serverCURunner) RunShell(ctx context.Context, computer, script string) (string, error) {
	body, err := json.Marshal(api.TermRun{
		Computer: computer,
		Line:     script,
		Wait:     60,
	})
	if err != nil {
		return "", err
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/internal/terms/run", bytes.NewReader(body)).WithContext(ctx)
	req.Header = r.caller.Header.Clone()
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.s.termRun(rec, req)
	if rec.Code != http.StatusOK {
		return "", parseInprocErr(rec.Code, rec.Body.Bytes())
	}
	var sc api.TermScreen
	if err := json.Unmarshal(rec.Body.Bytes(), &sc); err != nil {
		return "", err
	}
	if sc.Running {
		return sc.Text, fmt.Errorf("remote command timed out (term %s)", sc.Term)
	}
	if sc.Exit != nil && *sc.Exit != 0 {
		return sc.Text, fmt.Errorf("exit %d: %s", *sc.Exit, strings.TrimSpace(sc.Text))
	}
	if sc.Error != "" && strings.TrimSpace(sc.Text) == "" {
		return "", errors.New(sc.Error)
	}
	return sc.Text, nil
}

func (r *serverCURunner) ReadFile(ctx context.Context, computer, remotePath string) ([]byte, error) {
	vpath := "/@ir/" + computer + "/" + strings.TrimPrefix(remotePath, "/")
	body, err := json.Marshal(passthrough.FileRequest{
		Path: vpath,
	})
	if err != nil {
		return nil, err
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/internal/files/tool", bytes.NewReader(body)).WithContext(ctx)
	req.Header = r.caller.Header.Clone()
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.s.fileTool(rec, req)
	if rec.Code != http.StatusOK {
		return nil, parseInprocErr(rec.Code, rec.Body.Bytes())
	}
	var fr passthrough.FileReply
	if err := json.Unmarshal(rec.Body.Bytes(), &fr); err != nil {
		return nil, err
	}
	return fr.Data, nil
}

func parseInprocErr(code int, body []byte) error {
	var ae api.Error
	if json.Unmarshal(body, &ae) == nil && ae.Text() != "" {
		return &inprocHTTPError{Status: code, Message: ae.Text()}
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		msg = http.StatusText(code)
	}
	return &inprocHTTPError{Status: code, Message: msg}
}
