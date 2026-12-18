package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/storage"
)

type ArchivePreview struct {
	ID     string    `json:"id"`
	Agent  api.Agent `json:"agent"`
	At     int64     `json:"at"`
	Bytes  int64     `json:"bytes"`
	Native bool      `json:"native"`
}

type ArchiveSpace struct {
	Output        int64            `json:"output"` // out.log bytes included in Active and Archived
	Candidates    []ArchivePreview `json:"candidates,omitempty"`
	Active        storage.Volume   `json:"active"`
	Archived      storage.Volume   `json:"archived"`
	Eligible      storage.Volume   `json:"eligible"`
	OutLogs       storage.Volume   `json:"outLogs"`
	OutLogSamples []string         `json:"outLogSamples,omitempty"`
	HoldOnly      int              `json:"holdOnly"`
	Incomplete    bool             `json:"holdIncomplete,omitempty"`
	entries       []archiveEntry
	outLogEntries []outLogEntry
}
type archiveEntry struct {
	h      *Hosted
	as     string
	stamps map[string]int64
	files  []storage.Entry
}
type outLogEntry struct {
	h    *Hosted
	file storage.Entry
}

var archiveID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,160}$`)

// ArchiveSpace never materializes transcripts. Only explicitly hidden local
// hosted sessions are deletion candidates; undiscovered history is not consent.
func (m *Manager) ArchiveSpace(ctx context.Context, a api.Agent, before int64, protected map[string]bool) (ArchiveSpace, error) {
	var out ArchiveSpace
	vis, err := m.o.Store.Visibility()
	if err != nil {
		return out, err
	}
	m.mu.Lock()
	list := make([]*Hosted, 0, len(m.hosted))
	for _, h := range m.hosted {
		list = append(list, h)
	}
	m.mu.Unlock()
	uses := map[string]int{}
	for _, h := range list {
		for _, k := range h.keys() {
			uses[k]++
		}
	}
	for _, h := range list {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		h.mu.Lock()
		mt, live := h.meta, h.live || h.starting || len(h.queue) > 0
		h.mu.Unlock()
		if !archiveID.MatchString(h.id) || h.dir != filepath.Join(m.holdRoot(), h.id) {
			continue
		}
		dir, err := storage.Inspect(ctx, h.dir, true)
		if err != nil {
			out.Incomplete = true
			continue
		}
		if info, err := os.Lstat(filepath.Join(h.dir, hold.FileOutLog)); err == nil && info.Mode().IsRegular() {
			out.Output += info.Size()
		}
		if live || h.shownIn(vis) {
			out.Active.Add(dir.Bytes)
			continue
		}
		out.Archived.Add(dir.Bytes)
		if mt.Machine != "" || a != "" && a != mt.Agent || h.removed.Load() {
			continue
		}
		// Archived & stopped sessions with a verified native transcript may safely drop hold/<id>/out.log.
		// Active sessions and own-record harnesses (e.g. Agy) are never queued here.
		if path, perr := h.findTranscript(); perr == nil && storage.Native(mt.Agent, h.discoveredAs(), path) {
			if lf, lerr := storage.Inspect(ctx, filepath.Join(h.dir, hold.FileOutLog), false); lerr == nil && lf.Bytes > 0 {
				out.OutLogs.Add(lf.Bytes)
				out.outLogEntries = append(out.outLogEntries, outLogEntry{h: h, file: lf})
			}
		}
		x := archiveEntry{h: h, as: h.discoveredAs(), stamps: map[string]int64{}, files: []storage.Entry{dir}}
		keys := h.keys()
		for _, id := range keys {
			row, ok := vis.Row(string(mt.Agent), id)
			if !ok || row.Shown || row.At <= 0 || row.At > before || row.QuietUntil > time.Now().UnixMilli() || protected[id] || uses[id] != 1 || !archiveID.MatchString(id) {
				break
			}
			x.stamps[id] = row.At
		}
		if len(x.stamps) != len(keys) {
			continue
		}
		path, err := h.findTranscript()
		if err != nil {
			continue
		}
		size := dir.Bytes
		if storage.Native(mt.Agent, x.as, path) {
			file, err := storage.Inspect(ctx, path, false)
			if err != nil {
				continue
			}
			x.files = append(x.files, file)
			size += file.Bytes
		} else {
			out.HoldOnly++
		}
		out.Candidates = append(out.Candidates, ArchivePreview{ID: h.id, Agent: mt.Agent, At: x.stamps[h.id], Bytes: size, Native: len(x.files) == 2})
		out.Eligible.Add(size)
		out.entries = append(out.entries, x)
	}
	if len(out.outLogEntries) > 0 {
		sorted := slices.Clone(out.outLogEntries)
		slices.SortFunc(sorted, func(a, b outLogEntry) int { return cmp.Compare(b.file.Bytes, a.file.Bytes) })
		limit := min(len(sorted), 5)
		out.OutLogSamples = make([]string, 0, limit)
		for _, e := range sorted[:limit] {
			out.OutLogSamples = append(out.OutLogSamples, fmt.Sprintf("hold/%s/out.log (%.1f MB)", e.h.id, float64(e.file.Bytes)/(1024*1024)))
		}
	}
	return out, nil
}

// CleanOutLogs removes hold/<id>/out.log for archived, stopped local sessions captured in plan
// whose native transcript is verified on disk.
func (m *Manager) CleanOutLogs(ctx context.Context, plan ArchiveSpace) (int, error) {
	n := 0
	for _, x := range plan.outLogEntries {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if err := m.cleanOneOutLog(ctx, x); err != nil {
			return n, fmt.Errorf("%s: %w", x.h.id, err)
		}
		n++
	}
	return n, nil
}

func (m *Manager) cleanOneOutLog(ctx context.Context, x outLogEntry) error {
	h := x.h
	if h.m != m {
		return ErrNotFound
	}
	if !h.qmu.TryLock() {
		return errors.New("input in progress")
	}
	defer h.qmu.Unlock()
	h.startMu.Lock()
	defer h.startMu.Unlock()
	h.shownMu.Lock()
	defer h.shownMu.Unlock()
	h.mu.Lock()
	active := h.live || h.starting || h.meta.Machine != "" || len(h.queue) != 0 || h.removed.Load()
	h.mu.Unlock()
	if active || h.shown() {
		return errors.New("session state changed")
	}
	if !x.file.Current(ctx) {
		return errors.New("out.log changed; rescan required")
	}
	lock := filepath.Join(h.dir, hold.FileLock)
	if st, err := os.Lstat(lock); err == nil {
		if !st.Mode().IsRegular() {
			return errors.New("invalid holder lock")
		}
		unlock, err := platform.TryLock(lock)
		if err != nil {
			return err
		}
		defer unlock()
	} else if !os.IsNotExist(err) {
		return err
	}
	root, err := os.OpenRoot(h.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(hold.FileOutLog); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// PurgeArchives uses only the captured plan. New archives cannot join it.
// On partial failure stop, rediscover the committed subset and require a rescan.
func (m *Manager) PurgeArchives(ctx context.Context, plan ArchiveSpace) (n int, err error) {
	defer func() {
		if sc, ok := m.o.Discovery.(scanner); ok {
			sc.Scan()
		}
		m.PublishListNow()
	}()
	for _, x := range plan.entries {
		if err = ctx.Err(); err != nil {
			return
		}
		if err = m.purgeOne(ctx, x); err != nil {
			return n, fmt.Errorf("%s: %w", x.h.id, err)
		}
		n++
	}
	return
}

func (m *Manager) purgeOne(ctx context.Context, x archiveEntry) error {
	h := x.h
	if h.m != m {
		return ErrNotFound
	}
	if !h.qmu.TryLock() {
		return errors.New("input in progress")
	}
	defer h.qmu.Unlock()
	h.startMu.Lock()
	defer h.startMu.Unlock()
	h.shownMu.Lock()
	defer h.shownMu.Unlock()
	h.mu.Lock()
	active := h.live || h.starting || h.meta.Machine != "" || len(h.queue) != 0 || h.removed.Load()
	h.mu.Unlock()
	if active || h.discoveredAs() != x.as {
		return errors.New("session state changed")
	}
	if f := m.finder(); f != nil {
		if err := f.Free(x.as); err != nil {
			return err
		}
	}
	if path, err := h.findTranscript(); err != nil || len(x.files) == 2 && path != x.files[1].Path || len(x.files) == 1 && storage.Native(h.meta.Agent, x.as, path) {
		return errors.New("transcript changed")
	}
	for _, f := range x.files {
		if !f.Current(ctx) {
			return errors.New("files changed; rescan required")
		}
	}
	// A holder may outlive the daemon. Never move its directory while it has the lock.
	lock := filepath.Join(h.dir, hold.FileLock)
	if st, err := os.Lstat(lock); err == nil {
		if !st.Mode().IsRegular() {
			return errors.New("invalid holder lock")
		}
		unlock, err := platform.TryLock(lock)
		if err != nil {
			return err
		}
		defer unlock()
	} else if !os.IsNotExist(err) {
		return err
	}
	h.pubMu.Lock()
	defer h.pubMu.Unlock()
	staged := []string{}
	err := m.o.Store.DropArchive(string(h.meta.Agent), x.stamps, HeldKey, len(x.files) == 1, func() error {
		for _, f := range x.files {
			// Sibling renames stay on the same volume, even for native transcripts.
			tmp := filepath.Join(filepath.Dir(f.Path), ".iridium-delete-"+newUUID())
			if err := os.Rename(f.Path, tmp); err != nil {
				return err
			}
			staged = append(staged, tmp)
		}
		return nil
	})
	if err != nil {
		for i, p := range staged {
			err = errors.Join(err, os.Rename(p, x.files[i].Path))
		}
		return err
	}
	h.retireLocked()
	for _, p := range staged {
		err = errors.Join(err, os.RemoveAll(p))
	}
	return err
}
