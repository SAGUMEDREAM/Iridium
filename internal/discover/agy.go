package discover

import (
	"cmp"
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/transcript"
)

// agy: <home>/conversations/<id>.db. Hosted sessions use the ACP record;
// subagents have no ACP session here, so Found reads their steps directly.
func (x *Index) agyDirs() []string {
	if x.o.AgyHome == "" {
		return nil
	}
	return []string{filepath.Join(x.o.AgyHome, "conversations")}
}

func (x *Index) agyIn(dir string) []onDisk {
	var out []onDisk
	for _, p := range filesIn(dir, ".db") {
		if id := strings.TrimSuffix(filepath.Base(p), ".db"); validID(id) {
			out = append(out, onDisk{id: id, agent: api.AgentAgy, path: p})
		}
	}
	return out
}

// glanceAgy is the summary agy keeps of the session: its title, its first folder, and its parent
// if a subagent's.
func (x *Index) glanceAgy(d onDisk) glimpse {
	var g glimpse
	db, err := transcript.AgyDB(filepath.Join(x.o.AgyHome, "conversation_summaries.db"))
	if err != nil {
		return g
	}
	defer db.Close()
	var title, uris, parent string
	err = db.QueryRow(`SELECT title, workspace_uris, parent_conversation_id FROM conversation_summaries WHERE conversation_id = ?`, d.id).Scan(&title, &uris, &parent)
	if err != nil {
		return g
	}
	g.title = cut(oneLine(title), transcript.TitleLen)
	var list []string
	if json.Unmarshal([]byte(uris), &list) == nil && len(list) > 0 {
		if u, err := url.Parse(list[0]); err == nil && u.Scheme == "file" {
			g.cwd = u.Path
		}
	}
	if parent != "" {
		g.sub, g.parent = true, parent
		// A background tool can keep working while the model is idle.
		_ = db.QueryRow(`SELECT killed OR (status='CASCADE_RUN_STATUS_IDLE' AND NOT not_fully_idle) FROM conversation_summaries WHERE conversation_id=?`, d.id).Scan(&g.done)
		if d.path != "" {
			call, role := transcript.AgyDispatch(d.path, parent)
			g.call = call
			g.title = cmp.Or(g.title, cut(oneLine(role), transcript.TitleLen))
		}
	}
	return g
}
