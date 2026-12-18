package procmon

import (
	"testing"
	"time"
)

func TestOverlappingTreesAndPIDReuse(t *testing.T) {
	r := NewRegistry(Options{HistorySize: 2})
	r.SetTarget(TargetSpec{ID: "a", RootPID: 1})
	r.SetTarget(TargetSpec{ID: "b", PIDs: func() []int { return []int{2, 2} }})
	processes := map[int]counters{
		1: {start: 1, mem: 100, children: []int{2}},
		2: {start: 2, mem: 200, hasIO: true, read: 10},
	}
	read := func(pid int) (counters, bool) { c, ok := processes[pid]; return c, ok }
	now := time.Unix(100, 0)
	r.collect(now, read)
	processes[2] = counters{start: 2, mem: 250, cpuNS: 1e9, hasIO: true, read: 210}
	r.collect(now.Add(2*time.Second), read)
	s := r.Snapshot()
	if s.Total.Procs != 2 || s.Total.MemBytes != 350 || s.Total.CPUPercent != 50 || s.Total.ReadBPS != 100 || s.Targets[0].Latest != s.Total || s.Targets[1].Latest.Procs != 1 {
		t.Fatalf("overlapping roots: %+v", s)
	}
	processes[2] = counters{start: 3, mem: 300, cpuNS: 2e9, hasIO: true, read: 800}
	r.collect(now.Add(4*time.Second), read)
	next := r.Snapshot()
	if next.Total.CPUPercent != 0 || next.Total.ReadBPS != 0 || next.Total.MemBytes != 400 || len(next.History) != 2 || next.History[0] != s.Total || next.History[1] != next.Total || s.History[0].MemBytes != 300 {
		t.Fatalf("PID reuse or history rotation: %+v", next)
	}
}
