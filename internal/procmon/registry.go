// Package procmon samples registered process trees without starting helpers.
package procmon

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"
)

type Kind string

const (
	KindInternal Kind = "internal"
	KindService  Kind = "service"
)

type TargetSpec struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Kind      Kind         `json:"kind"`
	RootPID   int          `json:"rootPid,omitempty"`
	PIDs      func() []int `json:"-"`
	State     string       `json:"state,omitempty"`
	AutoStart bool         `json:"autoStart,omitempty"`
	Restart   string       `json:"restart,omitempty"`
	Cron      string       `json:"cron,omitempty"`
}

// Sample uses Unix milliseconds and bytes per second. One saturated CPU is
// 100%. A target includes all descendants. Total counts shared PIDs once.
type Sample struct {
	At           int64   `json:"at"`
	CPUPercent   float64 `json:"cpuPercent"`
	MemBytes     uint64  `json:"memBytes"`
	ReadBPS      uint64  `json:"readBps"`
	WriteBPS     uint64  `json:"writeBps"`
	PhysReadBPS  uint64  `json:"physReadBps,omitempty"`
	PhysWriteBPS uint64  `json:"physWriteBps,omitempty"`
	Procs        int     `json:"procs"`
}

type TargetSnapshot struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      Kind     `json:"kind"`
	State     string   `json:"state"`
	AutoStart bool     `json:"autoStart,omitempty"`
	Restart   string   `json:"restart,omitempty"`
	Cron      string   `json:"cron,omitempty"`
	Latest    Sample   `json:"latest"`
	History   []Sample `json:"history"`
}

type Snapshot struct {
	At      int64            `json:"at"`
	Total   Sample           `json:"total"`
	History []Sample         `json:"history"`
	Targets []TargetSnapshot `json:"targets"`
}

type Options struct {
	HistorySize                int
	FastInterval, SlowInterval time.Duration
}

type history struct {
	points []Sample
	next   int
}

func (h *history) push(s Sample, limit int) {
	if len(h.points) < limit {
		h.points = append(h.points, s)
		return
	}
	h.points[h.next] = s
	h.next = (h.next + 1) % limit
}

func (h history) copy() []Sample {
	out := make([]Sample, 0, len(h.points))
	out = append(out, h.points[h.next:]...)
	return append(out, h.points[:h.next]...)
}

type target struct {
	spec    TargetSpec
	history history
}

// Registry has one sampling goroutine. Neither native calls nor dynamic PID
// callbacks run under the lock used by Snapshot and SetTarget.
type Registry struct {
	opts                    Options
	mu                      sync.Mutex
	targets                 map[string]*target
	total                   history
	active, started, closed bool
	wake                    chan struct{}
	stop                    chan struct{}
	done                    chan struct{}
	// Owned by the sampling goroutine.
	prev map[int]counters
	last time.Time
}

func NewRegistry(opts Options) *Registry {
	if opts.HistorySize <= 0 {
		opts.HistorySize = 60
	}
	if opts.FastInterval <= 0 {
		opts.FastInterval = 2 * time.Second
	}
	if opts.SlowInterval <= 0 {
		opts.SlowInterval = 15 * time.Second
	}
	return &Registry{opts: opts, targets: make(map[string]*target), wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
}

func (r *Registry) SetTarget(spec TargetSpec) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := &target{spec: spec}
	if old := r.targets[spec.ID]; old != nil {
		t.history = old.history
	}
	r.targets[spec.ID] = t
}

func (r *Registry) RemoveTarget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.targets, id)
}

func (r *Registry) SetActive(fast bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active == fast {
		return
	}
	r.active = fast
	if r.started {
		select {
		case r.wake <- struct{}{}:
		default:
		}
	}
}

func (r *Registry) interval() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active {
		return r.opts.FastInterval
	}
	return r.opts.SlowInterval
}

// Start is idempotent. A stopped registry cannot be restarted.
func (r *Registry) Start(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started || r.closed {
		return
	}
	r.started = true
	go func() {
		defer close(r.done)
		if ctx.Err() != nil {
			return
		}
		sample := func() {
			var reader processReader
			r.collect(time.Now(), reader.read)
		}
		sample()
		timer := time.NewTimer(r.interval())
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-r.stop:
				return
			case <-r.wake:
			case <-timer.C:
				if ctx.Err() != nil {
					return
				}
				sample()
			}
			timer.Reset(r.interval())
		}
	}()
}

func (r *Registry) Close() {
	r.mu.Lock()
	if !r.closed {
		close(r.stop)
		r.closed = true
	}
	started := r.started
	r.mu.Unlock()
	if started {
		<-r.done
	}
}

func (r *Registry) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := Snapshot{History: r.total.copy(), Targets: make([]TargetSnapshot, 0, len(r.targets))}
	if n := len(s.History); n > 0 {
		s.Total = s.History[n-1]
		s.At = s.Total.At
	}
	for _, id := range slices.Sorted(maps.Keys(r.targets)) {
		t := r.targets[id]
		spec := t.spec
		ts := TargetSnapshot{ID: id, Name: spec.Name, Kind: spec.Kind, State: spec.State, AutoStart: spec.AutoStart, Restart: spec.Restart, Cron: spec.Cron, History: t.history.copy()}
		if n := len(ts.History); n > 0 {
			ts.Latest = ts.History[n-1]
		}
		if ts.State == "" {
			ts.State = "stopped"
			if ts.Latest.Procs > 0 {
				ts.State = "running"
			}
		}
		s.Targets = append(s.Targets, ts)
	}
	return s
}

type counters struct {
	start, cpuNS, mem                uint64
	read, write, physRead, physWrite uint64
	hasIO                            bool
	children                         []int
}

func rate(now, prev uint64, seconds float64) uint64 {
	if now <= prev {
		return 0
	}
	return uint64(float64(now-prev) / seconds)
}

func (s *Sample) add(c counters, previous map[int]counters, pid int, seconds float64) {
	prev, ok := previous[pid]
	s.Procs++
	s.MemBytes += c.mem
	if seconds <= 0 || !ok || c.start != prev.start {
		return
	}
	if c.cpuNS > prev.cpuNS {
		s.CPUPercent += float64(c.cpuNS-prev.cpuNS) * 100 / (seconds * 1e9)
	}
	if c.hasIO && prev.hasIO {
		s.ReadBPS += rate(c.read, prev.read, seconds)
		s.WriteBPS += rate(c.write, prev.write, seconds)
		s.PhysReadBPS += rate(c.physRead, prev.physRead, seconds)
		s.PhysWriteBPS += rate(c.physWrite, prev.physWrite, seconds)
	}
}

func (r *Registry) collect(now time.Time, read func(int) (counters, bool)) {
	r.mu.Lock()
	targets := maps.Clone(r.targets)
	r.mu.Unlock()

	elapsed := now.Sub(r.last).Seconds()
	total := Sample{At: now.UnixMilli()}
	samples := make(map[string]Sample, len(targets))
	current := make(map[int]counters)
	for id, t := range targets {
		spec := t.spec
		s := Sample{At: total.At}
		queue := []int{spec.RootPID}
		if spec.PIDs != nil {
			queue = append(queue, spec.PIDs()...)
		}
		seen := make(map[int]bool)
		for len(queue) > 0 {
			pid := queue[0]
			queue = queue[1:]
			if pid <= 0 || seen[pid] {
				continue
			}
			seen[pid] = true
			c, ok := current[pid]
			if !ok {
				c, ok = read(pid)
				if !ok {
					continue
				}
				current[pid] = c
				total.add(c, r.prev, pid, elapsed)
			}
			s.add(c, r.prev, pid, elapsed)
			queue = append(queue, c.children...)
		}
		samples[id] = s
	}
	r.prev, r.last = current, now
	r.mu.Lock()
	defer r.mu.Unlock()
	r.total.push(total, r.opts.HistorySize)
	for id, t := range targets {
		if r.targets[id] == t {
			t.history.push(samples[id], r.opts.HistorySize)
		}
	}
}
