package desktop

import (
	"encoding/json"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/kumoSleeping/iridium/internal/computer/join"
	"github.com/kumoSleeping/iridium/internal/version"
)

// ConsoleProcSample mirrors procmon.Sample for #console telemetry.
type ConsoleProcSample struct {
	At           int64   `json:"at"`
	CPUPercent   float64 `json:"cpuPercent"`
	MemBytes     uint64  `json:"memBytes"`
	ReadBPS      uint64  `json:"readBps"`
	WriteBPS     uint64  `json:"writeBps"`
	PhysReadBPS  uint64  `json:"physReadBps,omitempty"`
	PhysWriteBPS uint64  `json:"physWriteBps,omitempty"`
	Procs        int     `json:"procs"`
}

// ConsoleProcTarget mirrors procmon.TargetSnapshot.
type ConsoleProcTarget struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Kind      string              `json:"kind"`
	State     string              `json:"state"`
	AutoStart bool                `json:"autoStart,omitempty"`
	Restart   string              `json:"restart,omitempty"`
	Cron      string              `json:"cron,omitempty"`
	Latest    ConsoleProcSample   `json:"latest"`
	History   []ConsoleProcSample `json:"history"`
}

// ConsoleProcSnapshot mirrors procmon.Snapshot.
type ConsoleProcSnapshot struct {
	At      int64               `json:"at"`
	Total   ConsoleProcSample   `json:"total"`
	History []ConsoleProcSample `json:"history"`
	Targets []ConsoleProcTarget `json:"targets"`
}

type ConsoleShellMod struct {
	On       bool     `json:"on"`
	Exec     bool     `json:"exec"`
	AllRoots bool     `json:"allRoots"`
	Roots    []string `json:"roots"`
}

type ConsoleICUMod struct {
	On           bool   `json:"on"`
	ActiveWindow string `json:"activeWindow,omitempty"`
	TCCOk        bool   `json:"tccOk"`
}

type ConsoleAgentMod struct {
	On          bool     `json:"on"`
	Picked      []string `json:"picked"`
	ActiveTurns int      `json:"activeTurns,omitempty"`
}

type ConsoleWebMod struct {
	On         bool   `json:"on"`
	Addr       string `json:"addr,omitempty"`
	ShowInRail bool   `json:"showInRail"`
	PublicOn   bool   `json:"publicOn"`
	PublicURL  string `json:"publicUrl,omitempty"`
}

type ConsoleMods struct {
	Shell ConsoleShellMod `json:"shell"`
	ICU   ConsoleICUMod   `json:"icu"`
	Agent ConsoleAgentMod `json:"agent"`
	Web   ConsoleWebMod   `json:"web"`
}

type ConsoleAgent struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
	Ready bool   `json:"ready"`
}

type ConsolePeer struct {
	URL    string `json:"url"`
	Name   string `json:"name"`
	Host   string `json:"host,omitempty"`
	Face   string `json:"face,omitempty"`
	RTT    int    `json:"rtt,omitempty"`
	Online bool   `json:"online,omitempty"`
	Shell  bool   `json:"shell"`
	ICU    bool   `json:"icu"`
	Agent  bool   `json:"agent"`
}

// ConsoleState is the payload pushed to mygo://localhost/#console.
type ConsoleState struct {
	Host    string               `json:"host"`
	Version string               `json:"version"`
	OS      string               `json:"os,omitempty"`
	Theme   string               `json:"theme,omitempty"`
	Lang    string               `json:"lang,omitempty"`
	Mod     ConsoleMods          `json:"mod"`
	Agents  []ConsoleAgent       `json:"agents"`
	Peers   []ConsolePeer        `json:"peers"`
	Proc    *ConsoleProcSnapshot `json:"proc,omitempty"`
}

// consoleMem holds in-memory console module flags and optional telemetry provider.
type consoleMem struct {
	mu       sync.Mutex
	inited   bool
	shellOn  bool
	execOn   bool
	allRoots bool
	roots    []string
	icuOn    bool
	icuWin   string
	agentOn  bool
	picked   []string
	publicOn bool
	peerICU  map[string]bool
	peerAg   map[string]bool
	procFn   func() *ConsoleProcSnapshot
}

func (m *consoleMem) initLocked(c Config) {
	if m.inited {
		return
	}
	m.inited = true
	m.execOn = true
	m.allRoots = true
	m.peerICU = map[string]bool{}
	m.peerAg = map[string]bool{}
	for _, s := range c.Servers {
		if s.Local {
			continue
		}
		if !s.Off {
			m.shellOn = true
			if s.NoShell {
				m.execOn = false
			}
			if len(s.Roots) > 0 {
				m.allRoots = false
				for _, r := range s.Roots {
					if !slices.Contains(m.roots, r) {
						m.roots = append(m.roots, r)
					}
				}
			}
		}
	}
}

func defaultConsoleAgents() []ConsoleAgent {
	return []ConsoleAgent{
		{ID: "claude", Name: "Claude", Color: "#d97757", Ready: true},
		{ID: "codex", Name: "Codex", Color: "#10a37f", Ready: true},
		{ID: "pi", Name: "pi", Color: "#6366f1", Ready: true},
		{ID: "agy", Name: "Antigravity", Color: "#8b5cf6", Ready: true},
		{ID: "dsh", Name: "DSH", Color: "#3b82f6", Ready: true},
	}
}

func localAddrHost(c Config) string {
	if l := c.local(); l != nil {
		if u, err := url.Parse(l.URL); err == nil && u.Host != "" {
			return u.Host
		}
	}
	return "127.0.0.1:7810"
}

// consoleState builds the current ConsoleState for #console (pre-injected on open and pushed on updates).
func (u *ui) consoleState(c Config) ConsoleState {
	u.console.mu.Lock()
	u.console.initLocked(c)
	roots := slices.Clone(u.console.roots)
	if roots == nil {
		roots = []string{}
	}
	picked := slices.Clone(u.console.picked)
	if picked == nil {
		picked = []string{}
	}
	mod := ConsoleMods{
		Shell: ConsoleShellMod{
			On:       u.console.shellOn,
			Exec:     u.console.execOn,
			AllRoots: u.console.allRoots,
			Roots:    roots,
		},
		ICU: ConsoleICUMod{
			On:           u.console.icuOn,
			ActiveWindow: u.console.icuWin,
			TCCOk:        tccGranted(),
		},
		Agent: ConsoleAgentMod{
			On:     u.console.agentOn,
			Picked: picked,
		},
		Web: ConsoleWebMod{
			On:         c.serverOn(),
			Addr:       localAddrHost(c),
			ShowInRail: !c.HideLocal,
			PublicOn:   u.console.publicOn,
		},
	}
	peerICU := make(map[string]bool, len(u.console.peerICU))
	for k, v := range u.console.peerICU {
		peerICU[k] = v
	}
	peerAg := make(map[string]bool, len(u.console.peerAg))
	for k, v := range u.console.peerAg {
		peerAg[k] = v
	}
	procFn := u.console.procFn
	u.console.mu.Unlock()

	rec, _ := RuntimeRecord()
	peers := make([]ConsolePeer, 0, len(c.Servers))
	for _, s := range c.Servers {
		if s.Local {
			continue
		}
		online := strings.HasPrefix(rec.Joins[s.URL], "已连接") || strings.HasPrefix(rec.Joins[s.URL], "可访问")
		peers = append(peers, ConsolePeer{
			URL:    s.URL,
			Name:   s.label(),
			Host:   hostOf(s.URL),
			Face:   s.Face,
			Online: online,
			Shell:  !s.Off,
			ICU:    peerICU[s.URL],
			Agent:  peerAg[s.URL],
		})
	}

	var proc *ConsoleProcSnapshot
	if procFn != nil {
		proc = procFn()
	}

	return ConsoleState{
		Host:    join.MachineName(),
		Version: version.Short(version.Version),
		OS:      runtime.GOOS,
		Theme:   c.Theme,
		Lang:    c.Lang,
		Mod:     mod,
		Agents:  defaultConsoleAgents(),
		Peers:   peers,
		Proc:    proc,
	}
}

func (u *ui) pushConsole(p *mygo.Page, c Config) {
	reply(p, map[string]any{
		"console": u.consoleState(c),
		"theme":   c.Theme,
		"lang":    c.Lang,
	})
}

// consoleAction handles ir:console:* messages from mygo://localhost/#console.
func (u *ui) consoleAction(p *mygo.Page, arg string) {
	sub, body, _ := strings.Cut(arg, ":")
	switch sub {
	case "hello":
		c, _ := loadConfig()
		u.pushConsole(p, c)
		u.tellChrome(p)
	case "tcc":
		showAccessibility()
	case "pickfolder":
		go u.consolePickFolder(p)
	case "mod":
		go u.consoleSetMod(p, body)
	case "peer":
		go u.consoleSetPeer(p, body)
	}
}

func (u *ui) consolePickFolder(p *mygo.Page) {
	dir, err := pickFolder(say("选择开放给远端的文件夹"))
	if err != nil || dir == "" {
		return
	}
	u.console.mu.Lock()
	c, _ := loadConfig()
	u.console.initLocked(c)
	u.console.allRoots = false
	if !slices.Contains(u.console.roots, dir) {
		u.console.roots = append(u.console.roots, dir)
	}
	roots := slices.Clone(u.console.roots)
	u.console.mu.Unlock()

	if c2, err := updateConfig(func(cfg *Config) {
		for i := range cfg.Servers {
			if !cfg.Servers[i].Local && !cfg.Servers[i].Off {
				cfg.Servers[i].Roots = slices.Clone(roots)
			}
		}
	}); err == nil {
		u.joins.Sync(c2)
		u.pushConsole(p, c2)
		return
	}
	c, _ = loadConfig()
	u.pushConsole(p, c)
}

func (u *ui) consoleSetMod(p *mygo.Page, body string) {
	var req struct {
		Mod        string   `json:"mod"`
		On         *bool    `json:"on"`
		Exec       *bool    `json:"exec"`
		AllRoots   *bool    `json:"allRoots"`
		Roots      []string `json:"roots"`
		Picked     []string `json:"picked"`
		ShowInRail *bool    `json:"showInRail"`
		PublicOn   *bool    `json:"publicOn"`
	}
	if json.Unmarshal([]byte(body), &req) != nil {
		return
	}
	c, _ := loadConfig()
	u.console.mu.Lock()
	u.console.initLocked(c)
	switch req.Mod {
	case "shell":
		if req.On != nil {
			u.console.shellOn = *req.On
		}
		if req.Exec != nil {
			u.console.execOn = *req.Exec
		}
		if req.AllRoots != nil {
			u.console.allRoots = *req.AllRoots
		}
		if req.Roots != nil {
			u.console.roots = slices.Clone(req.Roots)
		}
		execOn, allRoots, roots := u.console.execOn, u.console.allRoots, slices.Clone(u.console.roots)
		u.console.mu.Unlock()
		if c2, err := updateConfig(func(cfg *Config) {
			for i := range cfg.Servers {
				if cfg.Servers[i].Local {
					continue
				}
				cfg.Servers[i].NoShell = !execOn
				if allRoots {
					cfg.Servers[i].Roots = nil
				} else {
					cfg.Servers[i].Roots = slices.Clone(roots)
				}
			}
		}); err == nil {
			u.joins.Sync(c2)
			c = c2
		}
	case "icu":
		if req.On != nil {
			u.console.icuOn = *req.On
			if !*req.On {
				u.console.icuWin = ""
			}
		}
		u.console.mu.Unlock()
	case "agent":
		if req.On != nil {
			u.console.agentOn = *req.On
		}
		if req.Picked != nil {
			u.console.picked = slices.Clone(req.Picked)
		}
		u.console.mu.Unlock()
	case "web":
		if req.PublicOn != nil {
			u.console.publicOn = *req.PublicOn
		}
		u.console.mu.Unlock()
		if req.On != nil {
			if err := SetServer(*req.On); err == nil && *req.On {
				if c2, _ := loadConfig(); c2.local() != nil {
					if st, _ := u.here.get(); st != localRunning {
						u.here.set(localStarting, nil)
					}
					go u.startLocal(c2.local().URL, appLog())
				}
			}
		}
		if req.ShowInRail != nil {
			u.hideLocal(!*req.ShowInRail)
		}
		c, _ = loadConfig()
		u.redraw()
	default:
		u.console.mu.Unlock()
		return
	}
	u.pushConsole(p, c)
}

func (u *ui) consoleSetPeer(p *mygo.Page, body string) {
	var req struct {
		URL string `json:"url"`
		Cap string `json:"cap"`
		On  bool   `json:"on"`
	}
	if json.Unmarshal([]byte(body), &req) != nil || req.URL == "" {
		return
	}
	c, _ := loadConfig()
	u.console.mu.Lock()
	u.console.initLocked(c)
	switch req.Cap {
	case "shell":
		if req.On {
			u.console.shellOn = true
		}
		execOn, allRoots, roots := u.console.execOn, u.console.allRoots, slices.Clone(u.console.roots)
		u.console.mu.Unlock()
		if c2, err := updateConfig(func(cfg *Config) {
			if s := cfg.server(req.URL); s != nil && !s.Local {
				s.Off = !req.On
				s.NoShell = !execOn
				if allRoots {
					s.Roots = nil
				} else {
					s.Roots = slices.Clone(roots)
				}
			}
		}); err == nil {
			u.joins.Sync(c2)
			u.redraw()
			c = c2
		}
	case "icu":
		if req.On {
			u.console.icuOn = true
		}
		u.console.peerICU[req.URL] = req.On
		u.console.mu.Unlock()
	case "agent":
		if req.On {
			u.console.agentOn = true
		}
		u.console.peerAg[req.URL] = req.On
		u.console.mu.Unlock()
	default:
		u.console.mu.Unlock()
		return
	}
	u.pushConsole(p, c)
}
