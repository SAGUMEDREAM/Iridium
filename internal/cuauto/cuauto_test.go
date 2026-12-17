package cuauto

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

type fakeBackend struct {
	frames    []Frame
	zoomFrame Frame
	actions   []Action
	idx       int
}

func (f *fakeBackend) Shot(_ context.Context, _ string) (Frame, error) {
	return f.frames[0], nil
}

func (f *fakeBackend) Zoom(_ context.Context, zone string) (Frame, error) {
	zf := f.zoomFrame
	zf.ZoomZone = zone
	return zf, nil
}

func (f *fakeBackend) Execute(_ context.Context, _ string, act Action) (Frame, error) {
	f.actions = append(f.actions, act)
	f.idx++
	if f.idx >= len(f.frames) {
		return f.frames[len(f.frames)-1], nil
	}
	return f.frames[f.idx], nil
}

func TestVLMRunAcceptAndStop(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message": map[string]any{
						"content": `{"stop_hit":false,"accept_hit":false,"action":"type","xy":[400,200],"text":"golang.org/x/image","enter":true,"reason":"search package"}`,
					},
				}},
				"usage": map[string]any{"prompt_tokens": 500, "completion_tokens": 40, "cost": 0.00007},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": `{"stop_hit":false,"accept_hit":true,"action":"done","summary":"found golang.org/x/image versions","reason":"done"}`,
				},
			}},
			"usage": map[string]any{"prompt_tokens": 520, "completion_tokens": 30, "cost": 0.00007},
		})
	}))
	defer srv.Close()

	tr := true
	fb := &fakeBackend{
		frames: []Frame{
			{RawJPEG: []byte("jpg1"), OutW: 1024, OutH: 687},
			{RawJPEG: []byte("jpg2"), OutW: 1024, OutH: 687, Changed: &tr},
		},
	}

	res, err := Run(context.Background(), Config{
		Engine:   EngineVLM,
		Provider: ProviderCustom,
		BaseURL:  srv.URL,
		Model:    DefaultVLMModel,
		APIKey:   "test-key",
	}, Task{
		Computer: "mac@node",
		Goal:     "search golang.org/x/image",
		Accept:   "versions visible",
		Stop:     "login or captcha",
		MaxSteps: 5,
	}, fb)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Status != "accepted" {
		t.Fatalf("want accepted, got %s (%s)", res.Status, res.Summary)
	}
	if len(fb.actions) != 1 || fb.actions[0].Kind != "type" || fb.actions[0].Text != "golang.org/x/image" || !fb.actions[0].Enter {
		t.Fatalf("unexpected actions: %+v", fb.actions)
	}
	if res.Steps != 2 {
		t.Fatalf("want 2 steps, got %d", res.Steps)
	}
}

func TestJevEmergencyStopAndRefinedClick(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch n {
		case 1:
			// Pass 1: low-confidence box -> triggers zoom+choice Pass 2
			_ = json.NewEncoder(w).Encode(map[string]any{
				"answers": map[string]any{
					"stop_hit":       map[string]any{"type": "noul", "noul": 0.02},
					"accept_hit":     map[string]any{"type": "noul", "noul": 0.03},
					"next_action":    map[string]any{"type": "choice", "choice": "click", "confidence": 0.95},
					"target_visible": map[string]any{"type": "noul", "noul": 0.92},
					"target_box":     map[string]any{"type": "box", "box": map[string]any{"top": 0.60, "bottom": 0.66, "left": 0.10, "right": 0.25}, "confidence": 0.62},
				},
				"usage": map[string]any{"input_tokens": 10000, "cost": 0.0004},
			})
		case 2:
			// Pass 2: zoomed Zone D choice picks D5 with 0.97 confidence
			_ = json.NewEncoder(w).Encode(map[string]any{
				"answers": map[string]any{
					"pick_mark": map[string]any{"type": "choice", "choice": "D5", "confidence": 0.97},
				},
				"usage": map[string]any{"input_tokens": 5000, "cost": 0.00017},
			})
		default:
			// Step 2: emergency stop triggered!
			_ = json.NewEncoder(w).Encode(map[string]any{
				"answers": map[string]any{
					"stop_hit":       map[string]any{"type": "noul", "noul": 0.91},
					"accept_hit":     map[string]any{"type": "noul", "noul": 0.05},
					"next_action":    map[string]any{"type": "choice", "choice": "click", "confidence": 0.5},
					"target_visible": map[string]any{"type": "noul", "noul": 0.5},
				},
				"usage": map[string]any{"input_tokens": 10000, "cost": 0.0004},
			})
		}
	}))
	defer srv.Close()

	tr := true
	fb := &fakeBackend{
		frames: []Frame{
			{RawJPEG: []byte("jpg1"), OutW: 1024, OutH: 687},
			{RawJPEG: []byte("jpg2"), OutW: 1024, OutH: 687, Changed: &tr},
		},
		zoomFrame: Frame{
			RawJPEG:    []byte("zraw"),
			MarkedJPEG: []byte("zmarked"),
			OutW:       533,
			OutH:       537,
			Marks:      []Mark{{Label: "D3", Zone: "D"}, {Label: "D5", Zone: "D"}},
		},
	}

	res, err := Run(context.Background(), Config{
		Engine:   EngineJev,
		Provider: ProviderCustom,
		BaseURL:  srv.URL,
		Model:    DefaultJevOpenRouterModel,
		APIKey:   "test-key",
	}, Task{
		Computer: "mac@node",
		Goal:     "open settings",
		Accept:   "settings open",
		Stop:     "login dialog appears",
		MaxSteps: 5,
	}, fb)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Status != "stopped" {
		t.Fatalf("want stopped, got %s", res.Status)
	}
	if len(fb.actions) != 1 || fb.actions[0].Mark != "D5" {
		t.Fatalf("expected refined click on D5, got %+v", fb.actions)
	}
	if !res.Trace[0].Refined {
		t.Fatalf("expected trace[0].Refined=true")
	}
}
