package cuauto

import (
	"context"
	"fmt"
	"strings"
)

// Ping sends a minimal text-only probe to verify that the configured endpoint,
// model slug, and API key work cleanly.
func Ping(ctx context.Context, cfg Config) (model string, ms int64, err error) {
	c, err := cfg.Normalized()
	if err != nil {
		return "", 0, err
	}
	if c.Engine == EngineJev {
		eng, err := NewJevEngine(c)
		if err != nil {
			return "", 0, err
		}
		resp, dt, err := eng.call(ctx, "Status check: system ready.", map[string][]byte{}, map[string]any{
			"ok": map[string]any{
				"type":         "noul",
				"instructions": "Does the state say system ready?",
			},
		})
		if err != nil {
			return c.Model, dt, err
		}
		m := strings.TrimSpace(resp.Model)
		if m == "" {
			m = c.Model
		}
		return m, dt, nil
	}

	eng, err := NewVLMEngine(c)
	if err != nil {
		return "", 0, err
	}
	payload := map[string]any{
		"model":       c.Model,
		"temperature": 0,
		"max_tokens":  8,
		"messages": []map[string]any{
			{"role": "user", "content": "Reply with OK."},
		},
	}
	if c.Provider == ProviderOpenRouter {
		payload["reasoning"] = map[string]any{"effort": "none"}
	}
	_, dt, _, err := eng.postChat(ctx, payload)
	if err != nil && strings.Contains(err.Error(), "400") {
		delete(payload, "reasoning")
		_, dt, _, err = eng.postChat(ctx, payload)
	}
	if err != nil {
		return c.Model, dt, fmt.Errorf("%w", err)
	}
	return c.Model, dt, nil
}
