package cuauto

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// VLMEngine drives ir-cu using any OpenAI-compatible vision chat completion model
// (e.g., qwen/qwen4-35b-a3b or google/gemini-3.1-flash-lite via OpenRouter).
type VLMEngine struct {
	cfg Config
}

func NewVLMEngine(cfg Config) (*VLMEngine, error) {
	c, err := cfg.Normalized()
	if err != nil {
		return nil, err
	}
	return &VLMEngine{cfg: c}, nil
}

const vlmSystemPrompt = `You are a fast, precise desktop GUI execution controller operating a real computer.
You receive:
- goal: the user's task to complete
- accept: the acceptance boundary (if the current screen ALREADY satisfies accept, set accept_hit=true and action="done")
- stop: the emergency-stop boundary (if the current screen triggers stop — e.g. login wall, captcha, payment, unexpected error, wrong site — set stop_hit=true and action="stop" IMMEDIATELY without clicking)
- optional inputs: suggested strings to type
- history: previous steps and whether the screen changed

Coordinate system:
- [x, y] are integers normalized to 0..1000 relative to the CURRENT image (x=0 left, x=1000 right, y=0 top, y=1000 bottom).
- Always aim at the exact visual center of the target UI element.
- If the target is tiny or crowded and you are unsure, you may return action="zoom" with zone "A"|"B"|"C"|"D"|"E"|"F" (top row A,B,C left-to-right; bottom row D,E,F left-to-right).

Reply ONLY with one compact JSON object (no markdown fences, no commentary):
{
  "stop_hit": false,
  "stop_reason": "",
  "accept_hit": false,
  "summary": "",
  "action": "click|double_click|right_click|type|key|scroll|wait|zoom|done|stop",
  "xy": [500, 300],
  "zone": "",
  "text": "",
  "enter": false,
  "key": "",
  "dy": -6,
  "reason": "brief explanation of this step"
}

Rules:
- Check stop FIRST, then accept, then pick the single best next action.
- For "type": always include "xy" of the input box if it is not yet focused, and set "enter": true if submitting a search/URL.
- For "key": use ir-cu key syntax like "enter", "esc", "tab", "mod+l", "pgdn", "pgup".
- For "scroll": negative dy scrolls down, positive dy scrolls up; include "xy" inside the scrollable pane.
- If accept_hit is true, write a concise factual "summary" of what is visible on screen that proves completion.
- Never repeat a fruitless action cycle (e.g., reopening a dropdown that did not contain your target); inspect other clickable links or controls on the page instead.`

type vlmJSONReply struct {
	StopHit    bool    `json:"stop_hit"`
	StopReason string  `json:"stop_reason"`
	AcceptHit  bool    `json:"accept_hit"`
	Summary    string  `json:"summary"`
	Action     string  `json:"action"`
	XY         []int   `json:"xy"`
	Zone       string  `json:"zone"`
	Text       string  `json:"text"`
	Enter      bool    `json:"enter"`
	Key        string  `json:"key"`
	DY         int     `json:"dy"`
	Reason     string  `json:"reason"`
}

func (e *VLMEngine) Decide(ctx context.Context, task Task, frame Frame, history []StepTrace, _ func(context.Context, string) (Frame, error)) (Decision, error) {
	if len(frame.RawJPEG) == 0 {
		return Decision{}, fmt.Errorf("cuauto/vlm: empty screenshot")
	}

	var prompt strings.Builder
	fmt.Fprintf(&prompt, "Goal: %s\n", task.Goal)
	fmt.Fprintf(&prompt, "Accept boundary: %s\n", task.Accept)
	fmt.Fprintf(&prompt, "Emergency stop boundary: %s\n", task.Stop)
	if len(task.Inputs) > 0 {
		b, _ := json.Marshal(task.Inputs)
		fmt.Fprintf(&prompt, "Preset inputs: %s\n", string(b))
	}
	if frame.ZoomZone != "" {
		fmt.Fprintf(&prompt, "Current view: zoomed 1:1 into Zone %s (coordinates 0..1000 are relative to this zoomed view).\n", frame.ZoomZone)
	}
	if len(history) > 0 {
		prompt.WriteString("Recent steps:\n")
		start := 0
		if len(history) > 8 {
			start = len(history) - 8
		}
		for _, h := range history[start:] {
			chg := "?"
			if h.Changed != nil {
				if *h.Changed {
					chg = "changed"
				} else {
					chg = "no_change"
				}
			}
			fmt.Fprintf(&prompt, "  step %d: %s [%s]\n", h.Step, h.Action, chg)
		}
	}
	prompt.WriteString("Return the JSON decision for the current screenshot.")

	imgURL := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(frame.RawJPEG)
	payload := map[string]any{
		"model":       e.cfg.Model,
		"temperature": 0,
		"max_tokens":  300,
		"messages": []map[string]any{
			{"role": "system", "content": vlmSystemPrompt},
			{
				"role": "user",
				"content": []map[string]any{
					{"type": "text", "text": prompt.String()},
					{"type": "image_url", "image_url": map[string]any{"url": imgURL}},
				},
			},
		},
	}
	if e.cfg.Provider == ProviderOpenRouter {
		payload["reasoning"] = map[string]any{"effort": "none"}
	}

	raw, ms, usage, err := e.postChat(ctx, payload)
	if err != nil {
		// Retry once without reasoning field if a provider rejects it.
		if _, has := payload["reasoning"]; has && strings.Contains(err.Error(), "400") {
			delete(payload, "reasoning")
			raw, ms, usage, err = e.postChat(ctx, payload)
		}
		if err != nil {
			return Decision{}, err
		}
	}

	parsed, err := parseVLMReply(raw)
	if err != nil {
		return Decision{}, fmt.Errorf("cuauto/vlm: parse JSON: %w (raw=%q)", err, truncateStr(raw, 240))
	}

	d := Decision{
		StopHit:    parsed.StopHit || strings.EqualFold(parsed.Action, "stop"),
		StopReason: firstNonEmpty(parsed.StopReason, parsed.Reason),
		AcceptHit:  parsed.AcceptHit || strings.EqualFold(parsed.Action, "done"),
		Summary:    firstNonEmpty(parsed.Summary, parsed.Reason),
		Confidence: 0.9,
		ModelMS:    ms,
		CostUSD:    usage.Cost,
		TokensIn:   usage.PromptTokens,
		TokensOut:  usage.CompletionTokens,
		RawDebug:   json.RawMessage(mustJSON(parsed)),
	}
	if d.StopHit {
		d.Action = Action{Kind: "stop", Reason: d.StopReason}
		return d, nil
	}
	if d.AcceptHit {
		d.Action = Action{Kind: "done", Reason: d.Summary}
		return d, nil
	}

	act := Action{
		Kind:   strings.ToLower(strings.TrimSpace(parsed.Action)),
		Zone:   strings.ToUpper(strings.TrimSpace(parsed.Zone)),
		Text:   parsed.Text,
		Enter:  parsed.Enter,
		Key:    strings.TrimSpace(parsed.Key),
		DY:     parsed.DY,
		Reason: parsed.Reason,
	}
	if len(parsed.XY) >= 2 {
		act.X = clampInt(parsed.XY[0], 0, 1000)
		act.Y = clampInt(parsed.XY[1], 0, 1000)
		act.HasXY = true
	}
	if act.Kind == "scroll" && act.DY == 0 {
		act.DY = -6
	}
	if act.Kind == "wait" && act.WaitS <= 0 {
		act.WaitS = 2
	}
	d.Action = act
	return d, nil
}

type chatUsage struct {
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	Cost             float64 `json:"cost"`
}

func (e *VLMEngine) postChat(ctx context.Context, payload map[string]any) (string, int64, chatUsage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", 0, chatUsage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.cfg.BaseURL, bytes.NewReader(body))
	if err != nil {
		return "", 0, chatUsage{}, err
	}
	req.Header.Set("Authorization", "Bearer "+e.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")

	t0 := time.Now()
	resp, err := e.cfg.HTTPClient.Do(req)
	ms := time.Since(t0).Milliseconds()
	if err != nil {
		return "", ms, chatUsage{}, fmt.Errorf("cuauto/vlm: http: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", ms, chatUsage{}, fmt.Errorf("cuauto/vlm: HTTP %d: %s", resp.StatusCode, truncateStr(string(data), 400))
	}

	var cr struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage chatUsage `json:"usage"`
	}
	if err := json.Unmarshal(data, &cr); err != nil {
		return "", ms, chatUsage{}, fmt.Errorf("cuauto/vlm: decode response: %w", err)
	}
	if len(cr.Choices) == 0 {
		return "", ms, cr.Usage, fmt.Errorf("cuauto/vlm: empty choices")
	}
	return cr.Choices[0].Message.Content, ms, cr.Usage, nil
}

var jsonObjRE = regexp.MustCompile(`(?s)\{.*\}`)

func parseVLMReply(raw string) (vlmJSONReply, error) {
	s := strings.TrimSpace(raw)
	if m := jsonObjRE.FindString(s); m != "" {
		s = m
	}
	var out vlmJSONReply
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return out, err
	}
	return out, nil
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
