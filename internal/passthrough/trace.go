package passthrough

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/platform"
)

// TraceStep is one native host operation executed inside an ir_code program.
// The server uses these recorded steps to project ir_code calls as standard
// read/edit/write/bash/icu tool steps in user-facing views while keeping
// Code Mode internal to the model.
type TraceStep struct {
	Name     string `json:"name"`
	Input    string `json:"input"`
	Output   string `json:"output,omitempty"`
	Error    bool   `json:"error,omitempty"`
	HasImage bool   `json:"hasImage,omitempty"`
	Started  int64  `json:"started,omitempty"`
	Ended    int64  `json:"ended,omitempty"`
}

// CodeTrace records the actual host operations performed by one ir_code run.
type CodeTrace struct {
	Hash     string      `json:"hash"`
	Started  int64       `json:"started"`
	Ended    int64       `json:"ended"`
	Steps    []TraceStep `json:"steps,omitempty"`
	RunError string      `json:"runError,omitempty"`
}

const maxTraceFileBytes = 4 << 20

// CodeHash returns a stable digest for matching an ir_code script to its trace.
func CodeHash(code string) string {
	return Hash([]byte(strings.TrimSpace(code)))
}

// RecordTrace appends one ir_code execution trace to the session's private dir.
func RecordTrace(session string, trace CodeTrace) error {
	if session == "" || trace.Hash == "" {
		return nil
	}
	dir := sessionDir(session)
	if err := privateDirs(dir); err != nil {
		return err
	}
	unlock, err := platform.TryLock(filepath.Join(dir, "trace.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	file := filepath.Join(dir, "code-trace.jsonl")
	line, err := json.Marshal(trace)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if info, err := os.Stat(file); err == nil && info.Size()+int64(len(line)) > maxTraceFileBytes {
		if data, err := os.ReadFile(file); err == nil {
			keep := trimTraceLines(data, maxTraceFileBytes/2)
			keep = append(keep, line...)
			return gate.WriteFileAtomic(file, keep)
		}
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(line)
	cerr := f.Close()
	return errors.Join(werr, cerr)
}

func trimTraceLines(data []byte, target int) []byte {
	if len(data) <= target {
		return data
	}
	cut := len(data) - target
	if nl := bytes.IndexByte(data[cut:], '\n'); nl >= 0 {
		return append([]byte(nil), data[cut+nl+1:]...)
	}
	return nil
}

type cachedTraces struct {
	size   int64
	mod    time.Time
	traces []CodeTrace
}

var (
	traceMu    sync.Mutex
	traceCache = map[string]cachedTraces{}
)

// LoadTraces reads recorded ir_code execution traces for session, cached by file stat.
func LoadTraces(session string) []CodeTrace {
	if session == "" {
		return nil
	}
	file := filepath.Join(sessionDir(session), "code-trace.jsonl")
	info, err := os.Stat(file)
	if err != nil || info.Size() == 0 {
		return nil
	}
	traceMu.Lock()
	if hit, ok := traceCache[file]; ok && hit.size == info.Size() && hit.mod.Equal(info.ModTime()) {
		traceMu.Unlock()
		return hit.traces
	}
	traceMu.Unlock()

	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []CodeTrace
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 2<<20)
	for sc.Scan() {
		var tr CodeTrace
		if json.Unmarshal(sc.Bytes(), &tr) == nil && tr.Hash != "" {
			out = append(out, tr)
		}
	}
	traceMu.Lock()
	if len(traceCache) > 64 {
		clear(traceCache)
	}
	traceCache[file] = cachedTraces{size: info.Size(), mod: info.ModTime(), traces: out}
	traceMu.Unlock()
	return out
}
