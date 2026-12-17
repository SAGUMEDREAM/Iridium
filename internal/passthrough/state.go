package passthrough

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/platform"
)

// State shares small JSON values across calls, including drivers that start
// a new process per call. A missing key returns nil. A nil value reads.
func State(session, key string, value json.RawMessage) (json.RawMessage, error) {
	if session == "" || key == "" {
		return nil, errors.New("store and load require a session and a key")
	}
	dir := sessionDir(session)
	if err := privateDirs(dir); err != nil {
		return nil, err
	}
	unlock, err := platform.TryLock(filepath.Join(dir, "code.lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	file := filepath.Join(dir, "code.json")
	state := map[string]json.RawMessage{}
	data, err := os.ReadFile(file)
	if err == nil {
		if err = json.Unmarshal(data, &state); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if value == nil {
		return state[key], nil
	}
	if state == nil {
		return nil, errors.New("invalid session store")
	}
	state[key] = value
	data, err = json.Marshal(state)
	if err != nil {
		return nil, err
	}
	if len(data) > 1<<20 {
		return nil, errors.New("session store exceeds 1 MiB")
	}
	return nil, gate.WriteFileAtomic(file, data)
}
