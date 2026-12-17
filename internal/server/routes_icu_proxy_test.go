package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/cu"
	"github.com/kumoSleeping/iridium/internal/cuauto"
	"github.com/kumoSleeping/iridium/internal/place"
)

func TestICUProxySettingsAndPing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-test-secret-val" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "OK"}}},
		})
	}))
	defer srv.Close()

	l := start(t)
	// Before any secret exists, cuProxy is not ready and defaults to vlm / openrouter / qwen4.
	var got api.Settings
	l.want(200, "web", "GET", "/v1/internal/settings", nil, &got)
	if got.CUProxy.Ready {
		t.Fatalf("expected cuProxy.Ready=false without secrets")
	}
	if got.CUProxy.ResolvedEngine != cuauto.EngineVLM || got.CUProxy.ResolvedModel != cuauto.DefaultVLMModel {
		t.Fatalf("unexpected defaults: %+v", got.CUProxy)
	}

	// Store OPENROUTER_API_KEY via secrets API -> auto-detected!
	l.want(200, "web", "PUT", "/v1/internal/secrets/OPENROUTER_API_KEY", map[string]any{
		"value": "sk-test-secret-val",
		"note":  "test key",
	}, nil)

	l.want(200, "web", "GET", "/v1/internal/settings", nil, &got)
	if !got.CUProxy.Ready || got.CUProxy.ResolvedSecret != "OPENROUTER_API_KEY" {
		t.Fatalf("expected auto-detected OPENROUTER_API_KEY, got %+v", got.CUProxy)
	}

	// Update settings with custom baseUrl pointing to mock server.
	provider := cuauto.ProviderCustom
	base := srv.URL
	model := cuauto.DefaultVLMModel
	secret := "OPENROUTER_API_KEY"
	l.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{
		CUProxy: &api.CUProxyPatch{
			Provider: &provider,
			BaseURL:  &base,
			Model:    &model,
			Secret:   &secret,
		},
	}, &got)
	if !got.CUProxy.Ready || got.CUProxy.BaseURL != srv.URL {
		t.Fatalf("expected saved baseUrl and ready, got %+v", got.CUProxy)
	}

	// Test connectivity endpoint.
	var ping api.ICUProxyTestReply
	l.want(200, "web", "POST", "/v1/internal/icu/proxy/test", api.ICUProxyTestRequest{}, &ping)
	if !ping.OK || ping.Model != cuauto.DefaultVLMModel || ping.Secret != "OPENROUTER_API_KEY" {
		t.Fatalf("expected ping ok, got %+v", ping)
	}
}

type cuInteractiveScreen struct {
	cuScreen
	cursor  cu.FloatPoint
	clicked atomic.Int32
}

func (b *cuInteractiveScreen) Capture(ctx context.Context, d cu.Display) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	bg := color.RGBA{240, 240, 240, 255}
	if b.clicked.Load() > 0 {
		bg = color.RGBA{20, 180, 90, 255}
	}
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)
	return img, nil
}

func (b *cuInteractiveScreen) CursorPos() (cu.FloatPoint, error) { return b.cursor, nil }
func (b *cuInteractiveScreen) Move(pt cu.FloatPoint) error       { b.cursor = pt; return nil }
func (b *cuInteractiveScreen) MouseButton(_ cu.FloatPoint, _ cu.Button, down bool, _ int) error {
	if !down {
		b.clicked.Add(1)
	}
	return nil
}

func TestICUProxyNativeLoopAndUnsupported(t *testing.T) {
	t.Parallel()
	var modelCalls atomic.Int32
	vlmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := modelCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message": map[string]any{
						"content": `{"stop_hit":false,"accept_hit":false,"action":"click","xy":[500,500],"reason":"click center button"}`,
					},
				}},
				"usage": map[string]any{"prompt_tokens": 300, "completion_tokens": 25, "cost": 0.00007},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": `{"stop_hit":false,"accept_hit":true,"action":"done","summary":"screen turned green","reason":"done"}`,
				},
			}},
			"usage": map[string]any{"prompt_tokens": 310, "completion_tokens": 20, "cost": 0.00007},
		})
	}))
	defer vlmSrv.Close()

	screen := &cuInteractiveScreen{cuScreen: cuScreen{img: image.NewRGBA(image.Rect(0, 0, 400, 300))}}
	l := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.open = func() (cu.Backend, error) { return screen, nil }
	})

	l.want(200, "web", "PUT", "/v1/internal/secrets/ICU_PROXY_API_KEY", map[string]any{
		"value": "sk-native-loop-key",
		"note":  "proxy test key",
	}, nil)
	provider := cuauto.ProviderCustom
	base := vlmSrv.URL
	model := cuauto.DefaultVLMModel
	l.want(200, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{
		CUProxy: &api.CUProxyPatch{Provider: &provider, BaseURL: &base, Model: &model},
	}, nil)

	// Run end-to-end proxy loop directly on local host via in-process /v1/internal/cu/run.
	var rep api.ICUProxyReply
	l.want(200, "web", "POST", "/v1/internal/icu/proxy", api.ICUProxyRequest{
		Computer: "",
		Goal:     "click the center button",
		Accept:   "screen turns green",
		Stop:     "error dialog appears",
		MaxSteps: 5,
	}, &rep)
	if rep.Status != "accepted" || rep.Steps != 2 || screen.clicked.Load() != 1 {
		t.Fatalf("unexpected native proxy reply: %+v clicked=%d", rep, screen.clicked.Load())
	}
	if rep.ImageMIME != "image/jpeg" || rep.ImageBase64 == "" {
		t.Fatalf("expected final jpeg in reply, got mime=%q len=%d", rep.ImageMIME, len(rep.ImageBase64))
	}
	if _, err := base64.StdEncoding.DecodeString(rep.ImageBase64); err != nil {
		t.Fatalf("invalid base64 image: %v", err)
	}

	// Non-host Lite Bash computer returns 501 cu_not_supported cleanly.
	var errRep api.Error
	l.want(501, "web", "POST", "/v1/internal/icu/proxy", api.ICUProxyRequest{
		Computer: place.At("laptop", l.s.ownName()),
		Goal:     "click button",
		Accept:   "done",
		Stop:     "error",
	}, &errRep)
	if errRep.Code != "cu_not_supported" {
		t.Fatalf("expected cu_not_supported for Lite Bash computer, got %+v", errRep)
	}
}
