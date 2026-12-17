// Package cuauto implements a sub-model execution loop for ir-cu ("icu auto").
// A reasoning parent model provides a natural-language goal, an acceptance
// boundary (accept), and an emergency-stop boundary (stop); a fast low-cost
// executor model (OpenAI-compatible VLM such as qwen/qwen4-35b-a3b, or TypeSafe
// Jev Decisions API) drives ir-cu step by step until accepted, stopped, or
// max steps reached.
package cuauto

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	EngineVLM = "vlm"
	EngineJev = "jev"

	ProviderOpenRouter = "openrouter"
	ProviderTypeSafe   = "typesafe"
	ProviderOpenAI     = "openai"
	ProviderCustom     = "custom"

	DefaultVLMModel             = "qwen/qwen4-35b-a3b"
	DefaultJevOpenRouterModel   = "typesafe/jev-1.16"
	DefaultJevTypeSafeModel     = "jev-latest"
	DefaultOpenRouterChatURL    = "https://openrouter.ai/api/v1/chat/completions"
	DefaultOpenRouterDecideURL  = "https://openrouter.ai/api/v1/decisions"
	DefaultTypeSafeSystemOneURL = "https://api.typesafe.ai/v1/systemone"
	DefaultOpenAIChatURL        = "https://api.openai.com/v1/chat/completions"

	DefaultMaxSteps = 12
	MaxStepsCap     = 30
)

// Config selects the sub-model engine, upstream provider, model ID, and API key.
// APIKey must never be serialized to disk or written to logs.
type Config struct {
	Engine     string       `json:"engine"`              // "vlm" (default) or "jev"
	Provider   string       `json:"provider"`            // "openrouter", "typesafe", "openai", "custom"
	BaseURL    string       `json:"baseUrl,omitempty"`   // optional endpoint override
	Model      string       `json:"model,omitempty"`     // model slug
	APIKey     string       `json:"-"`                   // runtime secret value
	HTTPClient *http.Client `json:"-"`                   // optional HTTP client
}

// Normalized returns a copy with defaults filled in and validates required fields.
func (c Config) Normalized() (Config, error) {
	out := c
	out.Engine = strings.ToLower(strings.TrimSpace(out.Engine))
	if out.Engine == "" {
		out.Engine = EngineVLM
	}
	if out.Engine != EngineVLM && out.Engine != EngineJev {
		return out, fmt.Errorf("cuauto: unsupported engine %q (want vlm or jev)", out.Engine)
	}
	out.Provider = strings.ToLower(strings.TrimSpace(out.Provider))
	if out.Provider == "" {
		out.Provider = ProviderOpenRouter
	}
	out.BaseURL = strings.TrimSpace(out.BaseURL)
	if out.BaseURL == "" {
		switch {
		case out.Engine == EngineJev && out.Provider == ProviderTypeSafe:
			out.BaseURL = DefaultTypeSafeSystemOneURL
		case out.Engine == EngineJev && out.Provider == ProviderOpenRouter:
			out.BaseURL = DefaultOpenRouterDecideURL
		case out.Engine == EngineVLM && out.Provider == ProviderOpenAI:
			out.BaseURL = DefaultOpenAIChatURL
		case out.Engine == EngineVLM && out.Provider == ProviderOpenRouter:
			out.BaseURL = DefaultOpenRouterChatURL
		default:
			return out, fmt.Errorf("cuauto: baseUrl is required for engine=%s provider=%s", out.Engine, out.Provider)
		}
	}
	out.Model = strings.TrimSpace(out.Model)
	if out.Model == "" {
		switch {
		case out.Engine == EngineJev && out.Provider == ProviderTypeSafe:
			out.Model = DefaultJevTypeSafeModel
		case out.Engine == EngineJev:
			out.Model = DefaultJevOpenRouterModel
		default:
			out.Model = DefaultVLMModel
		}
	}
	if strings.TrimSpace(out.APIKey) == "" {
		return out, errors.New("cuauto: API key is empty")
	}
	if out.HTTPClient == nil {
		out.HTTPClient = &http.Client{Timeout: 45 * time.Second}
	}
	return out, nil
}

// Task is the high-level bounded instruction passed from the parent model.
type Task struct {
	Computer string            `json:"computer"`
	Window   string            `json:"window,omitempty"`
	Goal     string            `json:"goal"`
	Accept   string            `json:"accept"`
	Stop     string            `json:"stop"`
	Inputs   map[string]string `json:"inputs,omitempty"`
	MaxSteps int               `json:"max_steps,omitempty"`
}

func (t Task) validate() (Task, error) {
	out := t
	out.Goal = strings.TrimSpace(out.Goal)
	out.Accept = strings.TrimSpace(out.Accept)
	out.Stop = strings.TrimSpace(out.Stop)
	if out.Goal == "" {
		return out, errors.New("cuauto: goal is required")
	}
	if out.Accept == "" {
		return out, errors.New("cuauto: accept boundary is required")
	}
	if out.Stop == "" {
		return out, errors.New("cuauto: stop boundary is required")
	}
	if out.MaxSteps <= 0 {
		out.MaxSteps = DefaultMaxSteps
	}
	if out.MaxSteps > MaxStepsCap {
		out.MaxSteps = MaxStepsCap
	}
	return out, nil
}

// Mark represents a detected UI bounding box in output-image coordinates (from ir-cu state.json).
type Mark struct {
	Label  string `json:"label"`
	Zone   string `json:"zone"`
	X1     int    `json:"x1"`
	Y1     int    `json:"y1"`
	X2     int    `json:"x2"`
	Y2     int    `json:"y2"`
	CX     int    `json:"cx"`
	CY     int    `json:"cy"`
}

// Frame is a captured screen/window state from ir-cu.
type Frame struct {
	RawJPEG    []byte // clean unmarked JPEG (resized <= 1024px wide for fast inference)
	MarkedJPEG []byte // annotated JPEG (6 zones + numbered boxes)
	OutW       int
	OutH       int
	ZoomZone   string // non-empty when currently zoomed into A..F
	Marks      []Mark
	Changed    *bool
	CaptureMS  int64
}

// Action is one atomic UI operation executed by the CU backend.
type Action struct {
	Kind   string  `json:"kind"`             // click, double_click, right_click, type, key, scroll, wait, zoom, done, stop
	X      int     `json:"x,omitempty"`      // 0..1000 normalized
	Y      int     `json:"y,omitempty"`      // 0..1000 normalized
	HasXY  bool    `json:"has_xy,omitempty"`
	Mark   string  `json:"mark,omitempty"`   // e.g. "D5" (preferred over X,Y when set)
	Zone   string  `json:"zone,omitempty"`   // "A".."F" for zoom
	Text   string  `json:"text,omitempty"`   // for type
	Enter  bool    `json:"enter,omitempty"`  // press Enter after typing
	Key    string  `json:"key,omitempty"`    // key combo for ir-cu key
	DY     int     `json:"dy,omitempty"`     // scroll ticks (negative = down)
	WaitS  float64 `json:"wait_s,omitempty"` // wait seconds
	Reason string  `json:"reason,omitempty"`
}

func (a Action) Describe() string {
	switch a.Kind {
	case "click", "double_click", "right_click":
		if a.Mark != "" {
			return fmt.Sprintf("%s %s (%s)", a.Kind, a.Mark, a.Reason)
		}
		return fmt.Sprintf("%s %%%d,%d (%s)", a.Kind, a.X, a.Y, a.Reason)
	case "type":
		where := ""
		if a.Mark != "" {
			where = " at " + a.Mark
		} else if a.HasXY {
			where = fmt.Sprintf(" at %%%d,%d", a.X, a.Y)
		}
		ent := ""
		if a.Enter {
			ent = " +Enter"
		}
		return fmt.Sprintf("type %q%s%s (%s)", a.Text, where, ent, a.Reason)
	case "key":
		return fmt.Sprintf("key %s (%s)", a.Key, a.Reason)
	case "scroll":
		return fmt.Sprintf("scroll %%%d,%d dy=%d (%s)", a.X, a.Y, a.DY, a.Reason)
	case "zoom":
		return fmt.Sprintf("zoom %s (%s)", a.Zone, a.Reason)
	case "wait":
		return fmt.Sprintf("wait %.1fs (%s)", a.WaitS, a.Reason)
	default:
		return fmt.Sprintf("%s (%s)", a.Kind, a.Reason)
	}
}

// Decision is what an engine returns for one frame.
type Decision struct {
	StopHit    bool
	StopScore  float64
	StopReason string
	AcceptHit  bool
	AcceptProb float64
	Summary    string
	Action     Action
	Confidence float64
	ModelMS    int64
	CostUSD    float64
	TokensIn   int
	TokensOut  int
	Refined    bool // true when a second zoomed pass refined the click
	RawDebug   json.RawMessage
}

// StepTrace records one full observe-decide-act cycle.
type StepTrace struct {
	Step       int     `json:"step"`
	Action     string  `json:"action"`
	ModelMS    int64   `json:"model_ms"`
	ActMS      int64   `json:"act_ms"`
	CostUSD    float64 `json:"cost_usd"`
	Confidence float64 `json:"confidence,omitempty"`
	Refined    bool    `json:"refined,omitempty"`
	Changed    *bool   `json:"changed,omitempty"`
	Note       string  `json:"note,omitempty"`
}

// Result is returned to the parent model after the loop terminates.
type Result struct {
	Status     string      `json:"status"` // accepted, stopped, uncertain, max_steps, error
	Engine     string      `json:"engine"`
	Model      string      `json:"model"`
	Steps      int         `json:"steps"`
	Summary    string      `json:"summary"`
	TotalMS    int64       `json:"total_ms"`
	ModelMS    int64       `json:"model_ms"`
	TotalCost  float64     `json:"total_cost_usd"`
	Trace      []StepTrace `json:"trace"`
	FinalJPEG  []byte      `json:"-"`
}

// Backend abstracts ir-cu capture and execution (local or remote over ir sh/cp).
type Backend interface {
	Shot(ctx context.Context, window string) (Frame, error)
	Zoom(ctx context.Context, zone string) (Frame, error)
	Execute(ctx context.Context, window string, act Action) (Frame, error)
}

// Engine decides the next step given the current frame and task state.
type Engine interface {
	Decide(ctx context.Context, task Task, frame Frame, history []StepTrace, zoomFn func(context.Context, string) (Frame, error)) (Decision, error)
}
