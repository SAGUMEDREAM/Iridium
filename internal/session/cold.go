package session

import (
	"os"
	"path/filepath"
	"time"

	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/storage"
)

const recordIdle = 30 * time.Minute

// trimRecord releases the index, the blocks and the Hub's serialized copy.
// Keep end, tailFrom and said for an unchanged list and a lazy read on reopen.
func (h *Hosted) trimRecord(now time.Time) {
	h.pubMu.Lock()
	defer h.pubMu.Unlock()
	// Draft filters can read session state under the hub lock. Take mu inside
	// the callback in the same order and check again for a concurrent start.
	h.m.o.Hub.EvictUnwatched("session:"+h.id, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.live || h.starting || h.restarting || !h.caught.Load() || len(h.tasks) > 0 || len(h.asks) > 0 {
			return false
		}
		if h.file == nil || now.Sub(h.recordUsed) < recordIdle {
			return false
		}
		h.file, h.tail = nil, nil
		return true
	}, "context:"+h.id)
}

// trimOutLog removes hold/<id>/out.log once a local session with a verified native transcript
// is archived and stopped, so completed holders do not retain multi-hundred-MB raw logs forever.
// Own-record agents (e.g. Agy) keep out.log so byte-offset deduplication in record.jsonl holds.
func (h *Hosted) trimOutLog(now time.Time) {
	outPath := filepath.Join(h.dir, hold.FileOutLog)
	if st, err := os.Lstat(outPath); err != nil || !st.Mode().IsRegular() {
		return
	}
	if !h.qmu.TryLock() {
		return
	}
	defer h.qmu.Unlock()
	if !h.startMu.TryLock() {
		return
	}
	defer h.startMu.Unlock()
	if !h.shownMu.TryLock() {
		return
	}
	defer h.shownMu.Unlock()
	h.mu.Lock()
	active := h.live || h.starting || h.restarting || !h.caught.Load() || h.meta.Machine != "" || len(h.queue) != 0 || h.removed.Load()
	cold := h.recordUsed.IsZero() && false || (!h.recordUsed.IsZero() && now.Sub(h.recordUsed) >= recordIdle) || (h.recordUsed.IsZero() && now.Sub(stSafeModTime(outPath)) >= recordIdle)
	agent := h.meta.Agent
	h.mu.Unlock()
	if active || !cold || h.shown() {
		return
	}
	path, err := h.findTranscript()
	if err != nil || !storage.Native(agent, h.discoveredAs(), path) {
		return
	}
	unlock, ok := tryHoldDirLock(h.dir)
	if !ok {
		return
	}
	defer unlock()
	root, err := os.OpenRoot(h.dir)
	if err != nil {
		return
	}
	defer root.Close()
	_ = root.Remove(hold.FileOutLog)
}

// tryHoldDirLock acquires the holder directory's lock file if one exists, ensuring no outliving
// holder process is still writing to dir. Returns a no-op unlock and true when no lock file exists.
func tryHoldDirLock(dir string) (func(), bool) {
	lock := filepath.Join(dir, hold.FileLock)
	st, err := os.Lstat(lock)
	if os.IsNotExist(err) {
		return func() {}, true
	}
	if err != nil || !st.Mode().IsRegular() {
		return nil, false
	}
	unlock, err := platform.TryLock(lock)
	if err != nil {
		return nil, false
	}
	return unlock, true
}

func stSafeModTime(path string) time.Time {
	if st, err := os.Lstat(path); err == nil {
		return st.ModTime()
	}
	return time.Now()
}
