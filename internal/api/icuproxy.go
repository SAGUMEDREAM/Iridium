package api

// ICUProxyRequest is POST /v1/internal/icu/proxy: runs a bounded natural-language computer-use
// task via the configured fast sub-model executor (default qwen/qwen4-35b-a3b; optional Jev).
type ICUProxyRequest struct {
	Computer string            `json:"computer"`
	Window   string            `json:"window,omitempty"`
	Goal     string            `json:"goal"`
	Accept   string            `json:"accept"`
	Stop     string            `json:"stop"`
	Inputs   map[string]string `json:"inputs,omitempty"`
	MaxSteps int               `json:"maxSteps,omitempty"`
	Engine   string            `json:"engine,omitempty"` // optional per-call override: "vlm" or "jev"
}

// ICUProxyStep is one step in an icu proxy execution trace.
type ICUProxyStep struct {
	Step       int     `json:"step"`
	Action     string  `json:"action"`
	ModelMS    int64   `json:"modelMs"`
	ActMS      int64   `json:"actMs"`
	CostUSD    float64 `json:"costUsd"`
	Confidence float64 `json:"confidence,omitempty"`
	Refined    bool    `json:"refined,omitempty"`
	Changed    *bool   `json:"changed,omitempty"`
	Note       string  `json:"note,omitempty"`
}

// ICUProxyReply is returned by POST /v1/internal/icu/proxy.
type ICUProxyReply struct {
	Status      string         `json:"status"` // accepted, stopped, uncertain, max_steps, error
	Engine      string         `json:"engine"`
	Model       string         `json:"model"`
	Steps       int            `json:"steps"`
	Summary     string         `json:"summary"`
	TotalMS     int64          `json:"totalMs"`
	ModelMS     int64          `json:"modelMs"`
	TotalCost   float64        `json:"totalCostUsd"`
	Trace       []ICUProxyStep `json:"trace,omitempty"`
	ImageBase64 string         `json:"imageBase64,omitempty"`
	ImageMIME   string         `json:"imageMime,omitempty"`
}

// ICUProxyTestRequest is POST /v1/internal/icu/proxy/test: tests a CUProxy configuration
// (saved config overlaid with any fields supplied in the request).
type ICUProxyTestRequest struct {
	Engine   string `json:"engine,omitempty"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	BaseURL  string `json:"baseUrl,omitempty"`
	Secret   string `json:"secret,omitempty"`
}

// ICUProxyTestReply is returned by POST /v1/internal/icu/proxy/test.
type ICUProxyTestReply struct {
	OK     bool   `json:"ok"`
	Engine string `json:"engine,omitempty"`
	Model  string `json:"model,omitempty"`
	Secret string `json:"secret,omitempty"`
	MS     int64  `json:"ms,omitempty"`
	Error  string `json:"error,omitempty"`
}
