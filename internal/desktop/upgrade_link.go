package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/computer/join"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/procmon"
)

var (
	upgradeMu   sync.Mutex
	upgradeBusy bool
)

func defaultPickedAgents() []string {
	return []string{"claude", "codex", "pi", "agy", "dsh"}
}

func (c Config) pickedAgents() []string {
	if len(c.PickedAgents) > 0 {
		return slices.Clone(c.PickedAgents)
	}
	return defaultPickedAgents()
}

func readJoinToken(address string) string {
	base, err := join.BaseDir()
	if err != nil {
		return ""
	}
	p := filepath.Join(base, "tokens", join.Key(address))
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// syncPeerLinks upgrades any legacy paired computer token (`tokens/<key>`) in-place into an
// outbound bidirectional Link (`POST <peer>/v1/internal/exec/upgrade` -> local `POST /v1/internal/serverlinks`)
// whenever Agent hosting (`AgentOn`) and a peer's `Link` pill are enabled.
func syncPeerLinks(ctx context.Context, cfgPath string, c Config, logf func(string, ...any)) {
	if !c.AgentOn || c.effectiveServerMode() == "off" {
		return
	}
	var targets []Server
	for _, s := range c.Servers {
		if !s.Local && s.Link {
			targets = append(targets, s)
		}
	}
	if len(targets) == 0 {
		return
	}

	upgradeMu.Lock()
	if upgradeBusy {
		upgradeMu.Unlock()
		return
	}
	upgradeBusy = true
	upgradeMu.Unlock()
	defer func() {
		upgradeMu.Lock()
		upgradeBusy = false
		upgradeMu.Unlock()
	}()

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return
	}
	sockHC := socketClient(cfg.SocketPath(), 10*time.Second)
	defer sockHC.CloseIdleConnections()

	// 1. Fetch local node ID and existing outbound serverlinks from our local daemon socket.
	var appsResp struct {
		Node string `json:"node"`
	}
	rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	req, _ := http.NewRequestWithContext(rctx, http.MethodGet, "http://ir/v1/internal/apps", nil)
	resp, err := sockHC.Do(req)
	cancel()
	if err != nil {
		return
	}
	_ = json.NewDecoder(resp.Body).Decode(&appsResp)
	resp.Body.Close()
	if appsResp.Node == "" {
		return
	}

	var existing []struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	lctx, lcancel := context.WithTimeout(ctx, 5*time.Second)
	lreq, _ := http.NewRequestWithContext(lctx, http.MethodGet, "http://ir/v1/internal/serverlinks", nil)
	lresp, err := sockHC.Do(lreq)
	lcancel()
	if err != nil {
		return
	}
	_ = json.NewDecoder(lresp.Body).Decode(&existing)
	lresp.Body.Close()

	linkedURL := map[string]bool{}
	for _, e := range existing {
		if norm, nerr := normalize(e.URL); nerr == nil {
			linkedURL[norm] = true
		}
		linkedURL[e.URL] = true
	}

	offeredKinds := c.pickedAgents()
	extHC := &http.Client{Timeout: 15 * time.Second}

	for _, s := range targets {
		if linkedURL[s.URL] {
			continue
		}
		compTok := readJoinToken(s.URL)
		if compTok == "" {
			continue
		}
		upBody, _ := json.Marshal(map[string]any{
			"node":    appsResp.Node,
			"name":    s.computerName(),
			"offered": offeredKinds,
		})
		uctx, ucancel := context.WithTimeout(ctx, 12*time.Second)
		ureq, err := http.NewRequestWithContext(uctx, http.MethodPost, s.URL+"/v1/internal/exec/upgrade", bytes.NewReader(upBody))
		if err != nil {
			ucancel()
			continue
		}
		ureq.Header.Set("Content-Type", "application/json")
		ureq.Header.Set("Authorization", "Bearer "+compTok)
		uresp, err := extHC.Do(ureq)
		ucancel()
		if err != nil {
			continue
		}
		var upReply struct {
			Node  string `json:"node"`
			Name  string `json:"name"`
			Owner string `json:"owner"`
			App   string `json:"app"`
			Token string `json:"token"`
		}
		err = json.NewDecoder(uresp.Body).Decode(&upReply)
		uresp.Body.Close()
		if err != nil || uresp.StatusCode != http.StatusOK || upReply.Token == "" {
			continue
		}

		type offerItem struct {
			Agent string `json:"agent"`
		}
		type userItem struct {
			Who   string `json:"who"`
			Admin bool   `json:"admin"`
			Bash  bool   `json:"bash"`
			All   bool   `json:"all"`
		}
		offers := make([]offerItem, 0, len(offeredKinds))
		for _, k := range offeredKinds {
			offers = append(offers, offerItem{Agent: k})
		}
		var users []userItem
		if upReply.Owner != "" {
			users = append(users, userItem{Who: upReply.Owner, Admin: true, Bash: true, All: true})
		}
		linkPayload := map[string]any{
			"url":     s.URL,
			"token":   upReply.Token,
			"all":     true,
			"offered": offers,
			"users":   users,
		}
		if s.Title != "" {
			linkPayload["name"] = s.Title
		}
		newLinkBody, _ := json.Marshal(linkPayload)
		nctx, ncancel := context.WithTimeout(ctx, 10*time.Second)
		nreq, _ := http.NewRequestWithContext(nctx, http.MethodPost, "http://ir/v1/internal/serverlinks", bytes.NewReader(newLinkBody))
		nreq.Header.Set("Content-Type", "application/json")
		nresp, nerr := sockHC.Do(nreq)
		ncancel()
		if nerr == nil {
			nresp.Body.Close()
			if nresp.StatusCode == http.StatusOK && logf != nil {
				logf("runtime: upgraded %s in-place to outbound Agent Link", s.URL)
			}
		}
	}
}

func (u *ui) syncProcTargets(reg *procmon.Registry) {
	c, _ := loadConfig()
	rec, ok := RuntimeRecord()

	icuState := "sleeping"
	if !c.icuEnabled() {
		icuState = "off"
	} else if ok && rec.ICUState != "" {
		icuState = rec.ICUState
	}

	agentState := "sleeping"
	if !c.AgentOn && c.effectiveServerMode() != "link" {
		agentState = "off"
	} else if ok && rec.ServerPID > 0 {
		agentState = "running"
	}

	webState := "off"
	if c.serverOn() {
		webState = "running"
	}

	reg.SetTarget(procmon.TargetSpec{
		ID:    "ir:runtime",
		Name:  "监测底座",
		Kind:  procmon.KindInternal,
		State: "running",
		PIDs: func() []int {
			pids := []int{os.Getpid()}
			if r, ok := RuntimeRecord(); ok && r.PID > 0 && r.PID != os.Getpid() {
				pids = append(pids, r.PID)
			}
			return pids
		},
	})
	reg.SetTarget(procmon.TargetSpec{
		ID:    "ir:icu",
		Name:  "Computer Use",
		Kind:  procmon.KindInternal,
		State: icuState,
	})
	reg.SetTarget(procmon.TargetSpec{
		ID:    "ir:agents",
		Name:  "Agent 驱动",
		Kind:  procmon.KindInternal,
		State: agentState,
		PIDs: func() []int {
			cfg, _ := loadConfig()
			if cfg.effectiveServerMode() == "link" {
				if r, ok := RuntimeRecord(); ok && r.ServerPID > 0 {
					return []int{r.ServerPID}
				}
			}
			return nil
		},
	})
	reg.SetTarget(procmon.TargetSpec{
		ID:    "ir:server",
		Name:  "网页服务",
		Kind:  procmon.KindInternal,
		State: webState,
		PIDs: func() []int {
			cfg, _ := loadConfig()
			if cfg.serverOn() {
				if r, ok := RuntimeRecord(); ok && r.ServerPID > 0 {
					return []int{r.ServerPID}
				}
			}
			return nil
		},
	})
}

// initProcmon starts the default process-tree telemetry registry in the desktop UI and wires
// live 2s console snapshots while #console is open (15s low-overhead background tick otherwise).
func (u *ui) initProcmon() {
	reg := procmon.NewRegistry(procmon.Options{})
	u.proc = reg
	u.syncProcTargets(reg)

	u.console.mu.Lock()
	u.console.procFn = func() *ConsoleProcSnapshot {
		u.syncProcTargets(reg)
		return convertProcSnapshot(reg.Snapshot())
	}
	u.console.mu.Unlock()

	pctx, cancel := context.WithCancel(context.Background())
	u.procStop = cancel
	reg.Start(pctx)
	go u.loopConsoleTelemetry(pctx)
}

func convertProcSample(s procmon.Sample) ConsoleProcSample {
	return ConsoleProcSample{
		At:           s.At,
		CPUPercent:   s.CPUPercent,
		MemBytes:     s.MemBytes,
		ReadBPS:      s.ReadBPS,
		WriteBPS:     s.WriteBPS,
		PhysReadBPS:  s.PhysReadBPS,
		PhysWriteBPS: s.PhysWriteBPS,
		Procs:        s.Procs,
	}
}

func convertProcSnapshot(snap procmon.Snapshot) *ConsoleProcSnapshot {
	hist := make([]ConsoleProcSample, len(snap.History))
	for i, s := range snap.History {
		hist[i] = convertProcSample(s)
	}
	targets := make([]ConsoleProcTarget, len(snap.Targets))
	for i, t := range snap.Targets {
		th := make([]ConsoleProcSample, len(t.History))
		for j, s := range t.History {
			th[j] = convertProcSample(s)
		}
		targets[i] = ConsoleProcTarget{
			ID:        t.ID,
			Name:      t.Name,
			Kind:      string(t.Kind),
			State:     t.State,
			AutoStart: t.AutoStart,
			Restart:   t.Restart,
			Cron:      t.Cron,
			Latest:    convertProcSample(t.Latest),
			History:   th,
		}
	}
	return &ConsoleProcSnapshot{
		At:      snap.At,
		Total:   convertProcSample(snap.Total),
		History: hist,
		Targets: targets,
	}
}

func (u *ui) openConsolePages() []*pane {
	u.mu.Lock()
	defer u.mu.Unlock()
	var out []*pane
	for _, m := range u.mains {
		if m.shown == "" && (m.view == "console" || m.view == "prefs") && m.home != nil {
			out = append(out, m.home)
		}
	}
	return out
}

func (u *ui) loopConsoleTelemetry(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	wasOpen := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			panes := u.openConsolePages()
			open := len(panes) > 0
			if open != wasOpen {
				wasOpen = open
				if u.proc != nil {
					u.proc.SetActive(open)
				}
			}
			if !open {
				continue
			}
			c, err := loadConfig()
			if err != nil {
				continue
			}
			for _, hp := range panes {
				if p := hp.page(); p != nil {
					u.pushConsole(p, c)
				}
			}
		}
	}
}
