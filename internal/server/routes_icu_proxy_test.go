package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/cuauto"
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
