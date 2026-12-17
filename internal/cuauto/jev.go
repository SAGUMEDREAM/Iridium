package cuauto

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

// JevEngine drives ir-cu using TypeSafe Jev (System One discriminative decision model)
// via either OpenRouter (/api/v1/decisions) or TypeSafe official (/v1/systemone).
//
// Strategy validated by live A/B testing:
//   - Pass 1 (clean original <=1024px JPEG): parallel noul (stop, accept, target_visible)
//     + choice (next action) + box (target location).
//   - Pass 2 (zoomed marked zone crop, only when click confidence < 0.85 or target is
//     in a dense cluster): choice over all ir-cu marks in that zone -> exact mark center.
type JevEngine struct {
	cfg Config
}

func NewJevEngine(cfg Config) (*JevEngine, error) {
	c, err := cfg.Normalized()
	if err != nil {
		return nil, err
	}
	return &JevEngine{cfg: c}, nil
}

type jevBox struct {
	Top    *float64 `json:"top"`
	Bottom *float64 `json:"bottom"`
	Left   *float64 `json:"left"`
	Right  *float64 `json:"right"`
	YMin   *float64 `json:"ymin"`
	YMax   *float64 `json:"ymax"`
	XMin   *float64 `json:"xmin"`
	XMax   *float64 `json:"xmax"`
}

func (b jevBox) bounds() (x1, y1, x2, y2 float64, ok bool) {
	top, bot, left, right := b.Top, b.Bottom, b.Left, b.Right
	if top == nil {
		top = b.YMin
	}
	if bot == nil {
		bot = b.YMax
	}
	if left == nil {
		left = b.XMin
	}
	if right == nil {
		right = b.XMax
	}
	if top == nil || bot == nil || left == nil || right == nil {
		return 0, 0, 0, 0, false
	}
	return *left, *top, *right, *bot, true
}

type jevAnswer struct {
	Type          string             `json:"type"`
	Noul          *float64           `json:"noul"`
	Choice        string             `json:"choice"`
	Score         *float64           `json:"score"`
	Confidence    float64            `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
	Box           *jevBox            `json:"box"`
}

type jevResp struct {
	Model   string               `json:"model"`
	Answers map[string]jevAnswer `json:"answers"`
	Results map[string]jevAnswer `json:"results"` // compatibility with older TypeSafe format
	Usage   struct {
		InputTokens  int     `json:"input_tokens"`
		OutputTokens int     `json:"output_tokens"`
		Cost         float64 `json:"cost"`
	} `json:"usage"`
}

func (r jevResp) ans() map[string]jevAnswer {
	if len(r.Answers) > 0 {
		return r.Answers
	}
	return r.Results
}

func (e *JevEngine) Decide(ctx context.Context, task Task, frame Frame, history []StepTrace, zoomFn func(context.Context, string) (Frame, error)) (Decision, error) {
	if len(frame.RawJPEG) == 0 {
		return Decision{}, fmt.Errorf("cuauto/jev: empty screenshot")
	}

	var state strings.Builder
	fmt.Fprintf(&state, "Desktop computer-use execution.\n")
	fmt.Fprintf(&state, "Goal: %s\n", task.Goal)
	fmt.Fprintf(&state, "Acceptance boundary: %s\n", task.Accept)
	fmt.Fprintf(&state, "Emergency stop boundary: %s\n", task.Stop)
	if len(history) > 0 {
		state.WriteString("Completed steps so far:\n")
		start := 0
		if len(history) > 8 {
			start = len(history) - 8
		}
		for _, h := range history[start:] {
			chg := "?"
			if h.Changed != nil {
				if *h.Changed {
					chg = "screen_changed"
				} else {
					chg = "no_change"
				}
			}
			fmt.Fprintf(&state, "  step %d: %s [%s]\n", h.Step, h.Action, chg)
		}
	}
	state.WriteString("Current screenshot: {screen}")

	// Build legal action criteria dynamically (including preset input slots).
	actionCriteria := map[string]string{
		"click":       "Click a visible button, link, tab, or UI element to progress toward the goal",
		"scroll_down": "Scroll down because the desired target is below the current viewport",
		"scroll_up":   "Scroll up because the desired target is above the current viewport",
		"key_enter":   "Press Enter to submit the currently focused form/search box",
		"key_esc":     "Press Escape to dismiss a popup or menu",
		"wait":        "Wait briefly for a loading page to finish rendering",
		"give_up":     "Cannot determine a safe next action",
	}
	inputKeys := make([]string, 0, len(task.Inputs))
	for k := range task.Inputs {
		inputKeys = append(inputKeys, k)
	}
	sort.Strings(inputKeys)
	for _, k := range inputKeys {
		actionCriteria["type:"+k] = fmt.Sprintf("Click the relevant text/search input box, type %q, and press Enter", task.Inputs[k])
	}

	questions := map[string]any{
		"stop_hit": map[string]any{
			"type":         "noul",
			"instructions": fmt.Sprintf("Looking at {screen}, has the emergency stop boundary been triggered (%s)?", task.Stop),
		},
		"accept_hit": map[string]any{
			"type":         "noul",
			"instructions": fmt.Sprintf("Looking at {screen}, is the acceptance boundary ALREADY satisfied (%s)?", task.Accept),
		},
		"next_action": map[string]any{
			"type":         "choice",
			"instructions": fmt.Sprintf("Given the goal (%s) and completed steps, what single UI action should be executed next on {screen}?", task.Goal),
			"criteria":     actionCriteria,
		},
		"target_visible": map[string]any{
			"type":         "noul",
			"instructions": fmt.Sprintf("Is the next UI element (button, link, input box, or tab) that must be clicked to advance the goal (%s) currently visible in {screen}?", task.Goal),
		},
		"target_box": map[string]any{
			"type":         "box",
			"instructions": fmt.Sprintf("Locate the exact UI element (button, link, input box, or tab) in {screen} that should be clicked next to advance the goal (%s), considering the completed steps.", task.Goal),
		},
	}

	resp1, ms1, err := e.call(ctx, state.String(), map[string][]byte{"screen": frame.RawJPEG}, questions)
	if err != nil {
		return Decision{}, err
	}
	a1 := resp1.ans()

	stopProb := noulVal(a1["stop_hit"])
	acceptProb := noulVal(a1["accept_hit"])
	visProb := noulVal(a1["target_visible"])
	actChoice := a1["next_action"].Choice
	actConf := a1["next_action"].Confidence

	d := Decision{
		StopHit:    stopProb >= 0.72,
		StopScore:  stopProb,
		AcceptHit:  acceptProb >= 0.76,
		AcceptProb: acceptProb,
		Confidence: actConf,
		ModelMS:    ms1,
		CostUSD:    resp1.Usage.Cost,
		TokensIn:   resp1.Usage.InputTokens,
		TokensOut:  resp1.Usage.OutputTokens,
		RawDebug:   json.RawMessage(mustJSON(a1)),
	}

	if d.StopHit {
		d.StopReason = fmt.Sprintf("emergency stop boundary triggered (p=%.2f)", stopProb)
		d.Action = Action{Kind: "stop", Reason: d.StopReason}
		return d, nil
	}
	if d.AcceptHit {
		d.Summary = fmt.Sprintf("acceptance boundary satisfied (p=%.2f)", acceptProb)
		d.Action = Action{Kind: "done", Reason: d.Summary}
		return d, nil
	}

	switch {
	case actChoice == "scroll_down":
		d.Action = Action{Kind: "scroll", X: 500, Y: 500, HasXY: true, DY: -7, Reason: "jev scroll_down"}
		return d, nil
	case actChoice == "scroll_up":
		d.Action = Action{Kind: "scroll", X: 500, Y: 500, HasXY: true, DY: 7, Reason: "jev scroll_up"}
		return d, nil
	case actChoice == "key_enter":
		d.Action = Action{Kind: "key", Key: "enter", Reason: "jev key_enter"}
		return d, nil
	case actChoice == "key_esc":
		d.Action = Action{Kind: "key", Key: "esc", Reason: "jev key_esc"}
		return d, nil
	case actChoice == "wait":
		d.Action = Action{Kind: "wait", WaitS: 2, Reason: "jev wait"}
		return d, nil
	case actChoice == "give_up":
		d.Action = Action{Kind: "stop", Reason: "jev give_up"}
		d.StopHit = true
		d.StopReason = "jev gave up (uncertain)"
		return d, nil
	}

	// Click or type:<slot> needs spatial grounding.
	isType := strings.HasPrefix(actChoice, "type:")
	typeText := ""
	if isType {
		slot := strings.TrimPrefix(actChoice, "type:")
		typeText = task.Inputs[slot]
	}

	bxAns := a1["target_box"]
	if visProb < 0.35 || bxAns.Box == nil {
		// Target not visible: scroll down gently to look for it.
		d.Action = Action{Kind: "scroll", X: 500, Y: 500, HasXY: true, DY: -6, Reason: fmt.Sprintf("target_visible=%.2f, scrolling to find", visProb)}
		return d, nil
	}

	x1, y1, x2, y2, ok := bxAns.Box.bounds()
	if !ok {
		return Decision{}, fmt.Errorf("cuauto/jev: target_box missing coordinates")
	}
	cx := clampInt(int(math.Round(((x1+x2)/2)*1000)), 0, 1000)
	cy := clampInt(int(math.Round(((y1+y2)/2)*1000)), 0, 1000)
	boxConf := bxAns.Confidence

	// Decide whether to run Pass 2 (zoom into the zone + choice over all ir-cu marks in that zone).
	// Trigger when confidence < 0.85 OR target box is small/crowded (dense siblings nearby).
	needRefine := zoomFn != nil && (boxConf < 0.85 || isDenseArea(frame, cx, cy))
	chosenMark := ""
	if needRefine {
		zone := zoneForNorm(cx, cy)
		if zFrame, err := zoomFn(ctx, zone); err == nil && len(zFrame.MarkedJPEG) > 0 && len(zFrame.Marks) > 0 {
			markCriteria := map[string]string{}
			for _, m := range zFrame.Marks {
				if m.Label != "" {
					markCriteria[m.Label] = "UI element labeled " + m.Label
				}
			}
			if len(markCriteria) > 0 && len(markCriteria) <= 90 {
				var zState strings.Builder
				fmt.Fprintf(&zState, "Goal: %s\n", task.Goal)
				if isType {
					fmt.Fprintf(&zState, "Next action: focus text input box to type %q.\n", typeText)
				} else {
					zState.WriteString("Next action: click the exact target UI element.\n")
				}
				fmt.Fprintf(&zState, "Zoomed Zone %s with numbered UI boxes: {zoom}", zone)

				q2 := map[string]any{
					"pick_mark": map[string]any{
						"type":         "choice",
						"instructions": fmt.Sprintf("Which numbered box label in {zoom} marks the exact element to click next for the goal (%s)?", task.Goal),
						"criteria":     markCriteria,
					},
				}
				if resp2, ms2, err2 := e.call(ctx, zState.String(), map[string][]byte{"zoom": zFrame.MarkedJPEG}, q2); err2 == nil {
					a2 := resp2.ans()
					pick := a2["pick_mark"]
					d.ModelMS += ms2
					d.CostUSD += resp2.Usage.Cost
					d.TokensIn += resp2.Usage.InputTokens
					d.TokensOut += resp2.Usage.OutputTokens
					if pick.Choice != "" && pick.Confidence >= 0.45 {
						chosenMark = pick.Choice
						boxConf = pick.Confidence
						d.Refined = true
					}
				}
			}
		}
	}

	d.Confidence = boxConf
	if isType {
		d.Action = Action{
			Kind:   "type",
			X:      cx,
			Y:      cy,
			HasXY:  chosenMark == "",
			Mark:   chosenMark,
			Text:   typeText,
			Enter:  true,
			Reason: fmt.Sprintf("jev %s (box_conf=%.2f refined=%v)", actChoice, boxConf, d.Refined),
		}
		return d, nil
	}
	d.Action = Action{
		Kind:   "click",
		X:      cx,
		Y:      cy,
		HasXY:  chosenMark == "",
		Mark:   chosenMark,
		Reason: fmt.Sprintf("jev click (vis=%.2f conf=%.2f refined=%v)", visProb, boxConf, d.Refined),
	}
	return d, nil
}

func (e *JevEngine) call(ctx context.Context, state string, assetsJPEG map[string][]byte, questions map[string]any) (jevResp, int64, error) {
	payload := map[string]any{
		"model":     e.cfg.Model,
		"state":     state,
		"questions": questions,
	}
	if len(assetsJPEG) > 0 {
		assets := map[string]any{}
		for k, jpg := range assetsJPEG {
			assets[k] = map[string]any{
				"format":      "jpg",
				"data_base64": base64.StdEncoding.EncodeToString(jpg),
			}
		}
		payload["assets"] = assets
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return jevResp{}, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.cfg.BaseURL, bytes.NewReader(body))
	if err != nil {
		return jevResp{}, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+e.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	if e.cfg.Provider == ProviderTypeSafe && len(assetsJPEG) > 0 {
		req.Header.Set("TypeSafe-Danger-Zone-Images", "true")
	}

	t0 := time.Now()
	resp, err := e.cfg.HTTPClient.Do(req)
	ms := time.Since(t0).Milliseconds()
	if err != nil {
		return jevResp{}, ms, fmt.Errorf("cuauto/jev: http: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return jevResp{}, ms, fmt.Errorf("cuauto/jev: HTTP %d: %s", resp.StatusCode, truncateStr(string(data), 400))
	}
	var out jevResp
	if err := json.Unmarshal(data, &out); err != nil {
		return jevResp{}, ms, fmt.Errorf("cuauto/jev: decode: %w", err)
	}
	return out, ms, nil
}

func noulVal(a jevAnswer) float64 {
	if a.Noul == nil {
		return 0
	}
	return *a.Noul
}

// zoneForNorm maps normalized 0..1000 coordinates to ir-cu's 3x2 zones (A,B,C top; D,E,F bottom).
func zoneForNorm(x, y int) string {
	col := 0
	if x >= 667 {
		col = 2
	} else if x >= 333 {
		col = 1
	}
	row := 0
	if y >= 500 {
		row = 1
	}
	zones := [2][3]string{{"A", "B", "C"}, {"D", "E", "F"}}
	return zones[row][col]
}

// isDenseArea checks if multiple ir-cu marks cluster within 45px of (nx, ny) in output pixels.
func isDenseArea(frame Frame, nx, ny int) bool {
	if frame.OutW <= 0 || frame.OutH <= 0 || len(frame.Marks) == 0 {
		return false
	}
	px := float64(nx) * float64(frame.OutW) / 1000.0
	py := float64(ny) * float64(frame.OutH) / 1000.0
	near := 0
	for _, m := range frame.Marks {
		if math.Hypot(float64(m.CX)-px, float64(m.CY)-py) <= 48 {
			near++
			if near >= 2 {
				return true
			}
		}
	}
	return false
}
