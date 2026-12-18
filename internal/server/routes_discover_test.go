package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestWorkspacesAndFolders(t *testing.T) {
	t.Parallel()
	s, _, work := setupWith(t, nil)
	root := filepath.Dir(work)
	s.FolderRoots = []string{root}
	srv := httptest.NewServer(s.Handler(false))
	defer srv.Close()
	c, base := logged(s, srv.Client()), srv.URL

	// The picker: folders only, sorted, no hidden ones; a new folder.
	os.MkdirAll(filepath.Join(work, "Zed"), 0o700)
	os.MkdirAll(filepath.Join(work, "alpha"), 0o700)
	os.MkdirAll(filepath.Join(work, ".git"), 0o700)
	os.WriteFile(filepath.Join(work, "README"), nil, 0o600)
	var fl api.Folders
	if code := call(t, c, "GET", base+"/v1/internal/folders?path="+url.QueryEscape(atHost(work)), nil, &fl); code != 200 || !slices.Equal(fl.Folders, []string{"alpha", "Zed"}) || fl.Parent != atHost(root) {
		t.Fatalf("folders: %d %+v", code, fl)
	}
	var made api.FolderReply
	proj := filepath.Join(work, "proj")
	if code := call(t, c, "POST", base+"/v1/internal/folders", api.NewFolder{Path: atHost(work), Name: "proj"}, &made); code != 200 || made.Path != atHost(filepath.Join(work, "proj")) {
		t.Fatalf("new folder: %d %+v", code, made)
	}
	if code := call(t, c, "POST", base+"/v1/internal/folders", api.NewFolder{Path: atHost(work), Name: "proj"}, nil); code != http.StatusConflict {
		t.Errorf("new folder twice: %d", code)
	}
	if code := call(t, c, "GET", base+"/v1/internal/folders?path="+url.QueryEscape(atHost("/")), nil, nil); code != http.StatusForbidden {
		t.Errorf("outside the home: %d", code)
	}

	if code := call(t, c, "POST", base+"/v1/internal/workspaces", map[string]string{"path": proj}, nil); code != http.StatusNotFound {
		t.Errorf("a workspace made by hand: %d", code)
	}
	created, code := createAt(t, c, base, api.NewSession{Agent: api.AgentClaude, Cwd: made.Path, Text: "hi"})
	if code != 200 {
		t.Fatalf("new session: %d", code)
	}
	agent := agentAt(t, c, base, created)
	var list []api.Workspace
	var sessions []api.Session
	grouped := func() bool {
		if len(list) != 1 || len(sessions) != 2 {
			return false
		}
		ids := []string{sessions[0].ID, sessions[1].ID}
		return slices.Contains(ids, created) && slices.Contains(ids, agent) && sessions[0].Workspace == list[0].ID && sessions[1].Workspace == list[0].ID
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		list, _ = s.m.Workspaces()
		sessions = sessionsAt(t, c, base)
		if grouped() {
			break
		}
	}
	if !grouped() || list[0].Name != "proj" || list[0].Path != proj {
		t.Fatalf("the channel's and its agent's group: %+v %+v", list, sessions)
	}
	if code := call(t, c, "PATCH", base+"/v1/internal/guilds/"+strconv.FormatInt(list[0].ID, 10), api.GuildPatch{Name: new("Project"), Position: new(0)}, nil); code != 200 {
		t.Errorf("rename: %d", code)
	}
	list, _ = s.m.Workspaces()
	if len(list) != 1 || list[0].Name != "Project" {
		t.Errorf("workspaces: %+v", list)
	}
	// PUT /v1/internal/guilds/order persists mixed local and linked group keys and rejects invalid ones.
	mixedKeys := []string{"wbee/7", "w" + strconv.FormatInt(list[0].ID, 10)}
	if code := call(t, c, "PUT", base+"/v1/internal/guilds/order", api.GuildOrder{Keys: mixedKeys}, nil); code != 200 {
		t.Errorf("PUT guilds/order: %d", code)
	}
	if gs, err := s.m.Guilds(); err != nil || !slices.Equal(gs.Order, mixedKeys) {
		t.Errorf("Guilds().Order: %+v err=%v, want %v", gs.Order, err, mixedKeys)
	}
	if code := call(t, c, "PUT", base+"/v1/internal/guilds/order", api.GuildOrder{Keys: []string{"w0"}}, nil); code != 400 {
		t.Errorf("PUT guilds/order bad key: %d, want 400", code)
	}
	// Opened on the page: the agent's session is a person's; its channel is no session.
	sessions = sessionsAt(t, c, base)
	if len(sessions) != 2 {
		t.Fatalf("rows: %+v", sessions)
	}
	for _, row := range sessions {
		switch row.ID {
		case agent:
			if !row.Own || row.Channel {
				t.Errorf("a session opened on the page not own: %+v", row)
			}
		case created:
			if !row.Channel || row.Own {
				t.Errorf("the channel as listed: %+v", row)
			}
		default:
			t.Errorf("a row of neither: %+v", row)
		}
	}
	yes, name := true, "named"
	if code := patchAt(t, c, base, created, api.SessionPatch{Pinned: &yes, Name: &name}); code != 200 {
		t.Fatalf("patch: %d", code)
	}
	if code := patchAt(t, c, base, "00000000-0000-4000-8000-000000000000", api.SessionPatch{Pinned: &yes}); code != http.StatusUnprocessableEntity {
		t.Errorf("patch of no session: %d", code)
	}
}
