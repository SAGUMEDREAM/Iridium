package discover

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

// agy's sessions are its stores' names; what the list shows of each, its summary (agy 1.5.9's
// conversation_summaries, the columns read).
func TestAgy(t *testing.T) {
	home := t.TempDir()
	conv := filepath.Join(home, "conversations")
	os.MkdirAll(conv, 0o700)
	const id, sub = "fe193cc1-bf3e-4586-af14-c94e24349ee2", "a8a6b307-6d16-436e-8571-9ab42cb1603a"
	for _, n := range []string{id + ".db", sub + ".db", id + ".db-wal", "notes.txt"} {
		os.WriteFile(filepath.Join(conv, n), nil, 0o600)
	}
	db, err := sql.Open("sqlite", filepath.Join(home, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"CREATE TABLE `conversation_summaries` (`conversation_id` text,`title` text NOT NULL DEFAULT \"\",`preview` text NOT NULL DEFAULT \"\",`last_modified_time` datetime NOT NULL,`workspace_uris` text NOT NULL,`parent_conversation_id` text NOT NULL DEFAULT \"\")",
		`INSERT INTO conversation_summaries VALUES ('` + id + `', 'Environment  Variables', 'x', '2026-11-16 08:50:08+00:00', '["file:///tmp/a%20b/c"]', '')`,
		`INSERT INTO conversation_summaries VALUES ('` + sub + `', 'Helper', 'x', '2026-11-16 08:50:08+00:00', '[]', '` + id + `')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	x := &Index{o: Options{AgyHome: home}}
	found := x.agyIn(conv)
	if len(found) != 2 {
		t.Fatalf("found %+v", found)
	}
	g := x.glanceAgy(onDisk{id: id, path: filepath.Join(conv, id+".db")})
	if g.title != "Environment Variables" || g.cwd != "/tmp/a b/c" || g.sub {
		t.Errorf("glimpse %+v", g)
	}
	if g := x.glanceAgy(onDisk{id: sub}); !g.sub || g.parent != id || g.cwd != "" {
		t.Errorf("subagent's glimpse %+v", g)
	}
	if g := x.glanceAgy(onDisk{id: "00000000-0000-0000-0000-000000000000"}); g.title != "" {
		t.Errorf("unknown's glimpse %+v", g)
	}
}

// Wire fields from an agy 1.5.32 child, with synthetic messages. ACP only
// acknowledged the launch; the child updated an earlier tool in the WAL
// after writing another message.
func TestAgySubagentRecord(t *testing.T) {
	home := t.TempDir()
	conv := filepath.Join(home, "conversations")
	if err := os.Mkdir(conv, 0700); err != nil {
		t.Fatal(err)
	}
	open := func(path string) *sql.DB {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	exec := func(db *sql.DB, q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	summary := open(filepath.Join(home, "conversation_summaries.db"))
	exec(summary, `CREATE TABLE conversation_summaries(conversation_id TEXT, title TEXT, workspace_uris TEXT, parent_conversation_id TEXT, status TEXT, not_fully_idle INTEGER, killed INTEGER)`)
	exec(summary, `INSERT INTO conversation_summaries VALUES ('child','','[]','parent','CASCADE_RUN_STATUS_RUNNING',1,0),('parent','Parent','[]','','CASCADE_RUN_STATUS_IDLE',0,0)`)
	openParent := open(filepath.Join(conv, "parent.db"))
	exec(openParent, "CREATE TABLE steps(idx INTEGER PRIMARY KEY)")
	path := filepath.Join(conv, "child.db")
	db := open(path)
	exec(db, "PRAGMA journal_mode=WAL")
	exec(db, "CREATE TABLE steps(idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, step_payload BLOB)")
	num := func(k protowire.Number, n int) []byte {
		return protowire.AppendVarint(protowire.AppendTag(nil, k, protowire.VarintType), uint64(n))
	}
	field := func(k protowire.Number, bs ...[]byte) []byte {
		return protowire.AppendBytes(protowire.AppendTag(nil, k, protowire.BytesType), bytes.Join(bs, nil))
	}
	step := func(i, kind, status int, fields ...[]byte) {
		b := bytes.Join([][]byte{num(1, kind), num(4, status), bytes.Join(fields, nil)}, nil)
		exec(db, "INSERT OR REPLACE INTO steps VALUES(?,?,?,?)", i, kind, status, b)
	}
	launch := field(3, field(1, []byte("launch")), field(2, []byte("invoke_subagent")), field(3, []byte(`{"Role":"Reviewer","TypeName":"self"}`)))
	step(0, 101, 3, field(114, field(1, []byte("Check imports")), field(4, field(12, field(1, field(1, []byte("parent")), launch)))))
	call := field(4, field(1, []byte("c1")), field(2, []byte("run_command")), field(3, []byte(`{"CommandLine":"go list"}`)))
	step(1, 132, 2, field(5, call, field(1, num(1, 11))))
	x := New(Options{AgyHome: home})
	defer x.Close()
	scan := func() {
		for _, d := range x.agyIn(conv) {
			x.look(d)
		}
	}
	scan()
	if _, f, ok := x.Found("parent"); !ok || f != nil {
		t.Fatal("a regular session uses its ACP record")
	}
	s, f, ok := x.Found("child")
	if !ok || f == nil || !s.Subagent || s.Parent != "parent" || s.Call != "launch" || s.Title != "Reviewer" || s.Done {
		t.Fatalf("child: %+v", s)
	}
	p, err := f.Latest()
	if err != nil || len(p.Blocks) != 2 || p.Blocks[0].Text != "Check imports" || p.Blocks[1].Name != "bash" || !strings.Contains(p.Blocks[1].Input, `"command": "go list"`) || p.Blocks[1].Result != nil {
		t.Fatalf("live %+v: %v", p, err)
	}
	x.changed = map[string]bool{}
	step(2, 15, 8, field(20, field(1, []byte("Part"))))
	if partial, err := f.After(p.End); err != nil || partial.End != p.End {
		t.Fatalf("advanced past unfinished response: %v %v", partial.End, err)
	}
	step(2, 15, 3, field(5, field(1, num(1, 12))), field(20, field(3, []byte("Check")), field(1, []byte("Partial report"))))
	scan()
	if !x.changed["child"] {
		t.Fatal("WAL update missed")
	}
	more, err := f.After(p.End)
	if err != nil || len(more.Blocks) != 2 || more.Blocks[0].Kind != "thinking" || more.Blocks[1].Text != "Partial report" {
		t.Fatalf("new message %+v: %v", more, err)
	}
	output := strings.Repeat("x", 3000)
	step(1, 132, 3, field(5, call, field(1, num(1, 11)), field(8, num(1, 13))), field(140, field(2, field(1, []byte(output)))))
	result, err := f.After(more.End)
	if err != nil || len(result.Blocks) != 1 || result.Blocks[0].Kind != "result" || result.Blocks[0].ID != "c1" || result.Blocks[0].Length != len(output) {
		t.Fatalf("late result: %+v %v", result, err)
	}
	if v, err := f.Full(result.Blocks[0].At); err != nil || v != output {
		t.Fatalf("full result length %d: %v", len(v), err)
	}
	p, err = f.Latest()
	if err != nil || len(p.Blocks) != 4 || p.Blocks[1].Result == nil || p.Blocks[1].Result.Time != 13000 {
		t.Fatalf("paired %+v: %v", p, err)
	}
	if earlier, err := f.Before(more.Start); err != nil || len(earlier.Blocks) != 2 || earlier.Blocks[1].Result != nil {
		t.Fatalf("page before response: %+v %v", earlier, err)
	}
	step(3, 132, 7, field(5, field(4, field(1, []byte("c2")), field(2, []byte("read_file")), field(3, []byte(`{"Path":"/missing"}`)))), field(31, field(2, []byte("no file"))))
	failure, err := f.After(p.End)
	if err != nil || len(failure.Blocks) != 1 || failure.Blocks[0].Result == nil || !failure.Blocks[0].Result.Error || failure.Blocks[0].Result.Text != "no file" {
		t.Fatalf("failed step: %+v %v", failure, err)
	}
	scan()
	exec(summary, `UPDATE conversation_summaries SET status='CASCADE_RUN_STATUS_IDLE',not_fully_idle=0 WHERE conversation_id='child'`)
	scan()
	if s, _, _ := x.Found("child"); !s.Done {
		t.Error("subagent still running")
	}
}
