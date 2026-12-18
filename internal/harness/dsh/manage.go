package dsh

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/harness"
)

// ComputerState reports dsh's configuration on this computer: whether a manual Desktop install path
// fallback is needed.
func (c *Channel) ComputerState() harness.ComputerState {
	var st harness.ComputerState
	if mc := c.inprocHost(); mc != nil {
		if ai, ok := mc.HostAgent(string(api.AgentDsh)); ok && ai.Version != "" {
			st.Version = ai.Version
		}
		return st
	}
	if c.o.StateDir != "" {
		inst, ok := DiscoverDesktop(DesktopDiscoverOptions{StateDir: c.o.StateDir})
		if !ok || inst.Source == "manual" {
			st.PathNeeded = true
			st.Path = LoadManualDesktopPath(c.o.StateDir)
		}
	}
	return st
}

// SetComputerConfig updates dsh's "sync new sessions" toggle (pushing it to the connected Desktop
// plugin when online for bidirectional sync) and/or the manual Desktop path.
func (c *Channel) SetComputerConfig(ctx context.Context, cfg harness.ComputerConfig) (harness.ComputerState, error) {
	if cfg.Path != nil {
		p := strings.TrimSpace(*cfg.Path)
		if p == "" {
			if err := SaveManualDesktopPath(c.o.StateDir, ""); err != nil {
				return harness.ComputerState{}, err
			}
			if inst, ok := LoadDesktopInstall(c.o.StateDir); ok && inst.Source == "manual" {
				_ = os.Remove(filepath.Join(c.o.StateDir, desktopInstallFile))
			}
		} else {
			inst, ok := ResolveDesktopRoot(p)
			if !ok {
				return harness.ComputerState{}, fmt.Errorf("%w: no DSH Desktop install at %s", harness.ErrBadRequest, p)
			}
			inst.Source = "manual"
			if err := SaveManualDesktopPath(c.o.StateDir, p); err != nil {
				return harness.ComputerState{}, err
			}
			if err := SaveDesktopInstall(c.o.StateDir, inst); err != nil {
				return harness.ComputerState{}, err
			}
		}
	}
	if cfg.Sync != nil {
		if mc := c.inprocHost(); mc != nil {
			pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			if _, err := desktopConfigSet(pctx, mc, desktopConfigSetParams{SyncNewSessions: cfg.Sync}); err != nil {
				c.o.Logf("dsh: desktop.config.set: %v", err)
			}
			cancel()
		}
	}
	return c.ComputerState(), nil
}

// SearchExternal queries this computer's DSH Desktop host on demand for sessions matching query.
func (c *Channel) SearchExternal(ctx context.Context, query string, limit int) ([]api.ExternalSession, error) {
	if c.o.Remote == nil {
		return nil, nil
	}
	query = strings.TrimSpace(query)
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	mc := c.inprocHost()
	if mc == nil {
		return nil, nil
	}
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rep, err := desktopSessions(qctx, mc, DesktopSessionsParams{Query: query, Limit: limit})
	if err != nil {
		return nil, nil
	}
	var out []api.ExternalSession
	seen := map[string]bool{}
	for _, s := range rep.Sessions {
		if s.ID == "" || s.Sub || seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		updated := s.UpdatedAt
		if updated == 0 {
			updated = s.Last
		}
		out = append(out, api.ExternalSession{
			ID:        s.ID,
			Agent:     api.AgentDsh,
			Cwd:       s.Cwd,
			Title:     s.Title,
			UpdatedAt: updated,
			Archived:  s.Archived,
		})
	}
	slices.SortFunc(out, func(a, b api.ExternalSession) int {
		if d := cmp.Compare(b.UpdatedAt, a.UpdatedAt); d != 0 {
			return d
		}
		return cmp.Compare(a.ID, b.ID)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// AdoptExternal refuses external wild session adoption (only hosted sessions are managed).
func (c *Channel) AdoptExternal(_ context.Context, _ api.ExternalSession) error {
	return fmt.Errorf("%w: external session adoption is disabled", harness.ErrBadRequest)
}
