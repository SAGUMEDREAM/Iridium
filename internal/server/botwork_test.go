//go:build linux || darwin

package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/passthrough"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/store"
)

const workRoute = "/v1/internal/bot-work"

func workBot(t *testing.T, l *live) (string, string) {
	t.Helper()
	app := l.newApp("build")
	for _, login := range []string{"main", "other"} {
		if ok, err := l.s.st.AddApprovedLogin(app.App.ID, login, login, time.Now()); !ok || err != nil {
			t.Fatal(err)
		}
	}
	return app.Token, l.s.loginID(app.App.ID, "main")
}

func TestBotWork(t *testing.T) {
	l := start(t)
	token, bot := workBot(t, l)
	spec := botWorkSpec{Access: "shell", Bot: bot, Target: atRef("")}
	l.want(400, "web", "POST", workRoute, spec, nil)
	spec.Channel = l.create(200, "web", api.NewSession{Cwd: atHost(l.work), Members: &api.ChannelSetup{People: []string{l.s.self + "/*", bot}}})
	var messages []struct {
		ID string `json:"id"`
	}
	l.wantSat(200, "web", "message.create", map[string]any{"channel_id": spec.Channel, "content": "build"}, &messages)
	spec.Message = messages[0].ID
	ws := l.satoriDial(nil)
	ws.send(satori.OpIdentify, satori.Identify{Token: token})
	var ready satori.Ready
	if op, err := ws.read(&ready); op != satori.OpReady || err != nil {
		t.Fatalf("identify: %v", err)
	}
	changed := func() {
		t.Helper()
		e := ws.event(func(e satori.Event) bool {
			return e.Type == "internal" && e.XData != nil && e.XData.Type == "bot-work-changed"
		})
		if e.Login == nil || e.Login.User.ID != "main" || e.Message != nil {
			t.Fatal("wrong notification")
		}
	}
	var panel botPanel
	l.want(200, "web", "GET", workRoute+"?options&channel_id="+spec.Channel, nil, &panel)
	if len(panel.Bots) != 1 || panel.Bots[0].ID != bot || len(panel.Targets) == 0 {
		t.Fatalf("options: %+v", panel)
	}
	var g botGrant
	l.want(200, "web", "POST", workRoute, spec, &g)
	changed()
	if g.Permanent || g.Expires.IsZero() {
		t.Fatalf("task: %+v", g)
	}
	call := func(code int, login, method, path string, body, out any) {
		t.Helper()
		if got := l.asLogin(token, login, method, workRoute+path, body, out); got != code {
			t.Fatalf("%s %s by %s: %d want %d", method, path, login, got, code)
		}
	}
	call(403, "main", "POST", "", spec, nil)
	var grants []botGrant
	call(200, "other", "GET", "", nil, &grants)
	if len(grants) != 0 {
		t.Fatal("visible to another login")
	}
	call(200, "main", "GET", "", nil, &grants)
	if len(grants) != 1 || grants[0].ID != g.ID {
		t.Fatalf("list: %+v", grants)
	}
	run := botOperation{Channel: spec.Channel, Message: spec.Message, Op: "run", Line: "printf 'ok'", Cwd: l.work}
	path := "/" + g.ID
	for _, login := range []string{"", "other"} {
		call(403, login, "POST", path, run, nil)
	}
	var duplicate botGrant
	l.want(200, "web", "POST", workRoute, spec, &duplicate)
	if g.ID != duplicate.ID || !duplicate.Expires.Equal(g.Expires) {
		t.Fatal("retry created or extended a grant")
	}
	mismatch := run
	mismatch.Channel = "another"
	call(403, "main", "POST", path, mismatch, nil)
	mismatch = run
	mismatch.Message = "99"
	call(403, "main", "POST", path, mismatch, nil)
	var screen api.TermScreen
	call(200, "main", "POST", path, run, &screen)
	if screen.Text != "ok" {
		t.Fatalf("run: %+v", screen)
	}
	file := botOperation{Channel: spec.Channel, Message: spec.Message, Op: "commit", FileRequest: passthrough.FileRequest{Path: filepath.Join(l.work, "file"), Base: "new", Data: []byte("hello")}}
	call(200, "main", "POST", path, file, nil)
	call(409, "main", "POST", path, file, nil)
	file.Op, file.Data, file.Base = "read", nil, ""
	var read passthrough.FileReply
	call(200, "main", "POST", path, file, &read)
	if string(read.Data) != "hello" {
		t.Fatalf("read: %+v", read)
	}
	call(403, "other", "DELETE", path, nil, nil)
	appID, _, _ := l.s.appLoginOf(bot)
	r := httptest.NewRequest("POST", workRoute+path, nil)
	r.SetPathValue("id", g.ID)
	r = r.WithContext(gate.NewContext(r.Context(), l.s.identity(appID, "main", "main")))
	_, _, admitted, done := l.s.admitBot(r)
	if done == nil {
		t.Fatal("not admitted")
	}
	defer done()
	call(200, "main", "DELETE", path, nil, nil)
	changed()
	if admitted.Context().Err() == nil {
		t.Fatal("end did not cancel active request")
	}
	call(403, "main", "POST", path, run, nil)
	var exp botGrant
	l.want(200, "web", "POST", workRoute, spec, &exp)
	changed()
	exp.Expires = time.Now().Add(-time.Minute)
	data, _ := json.Marshal(exp)
	if err := l.s.st.Keep(botWorkPrefix+exp.ID, string(data)); err != nil {
		t.Fatal(err)
	}
	call(403, "main", "POST", "/"+exp.ID, run, nil)
	var recalled botGrant
	l.want(200, "web", "POST", workRoute, spec, &recalled)
	changed()
	l.wantSat(200, "web", "message.delete", map[string]any{"channel_id": spec.Channel, "message_id": spec.Message}, nil)
	changed()
	call(403, "main", "POST", "/"+recalled.ID, run, nil)
	var active []botGrant
	l.want(200, "web", "GET", workRoute, nil, &active)
	for _, g := range active {
		if g.ID == recalled.ID {
			t.Fatal("recalled task still listed as active")
		}
	}
	spec.Permanent = true
	spec.Channel, spec.Message = "", ""
	var long botGrant
	l.want(200, "web", "POST", workRoute, spec, &long)
	run.Channel, run.Message = "", ""
	path = "/" + long.ID
	call(200, "main", "POST", path, run, nil)
	call(403, "main", "DELETE", path, nil, nil)
	app, login, _ := l.s.appLoginOf(bot)
	if _, err := l.s.st.DeleteLogin(app, login); err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.st.AddApprovedLogin(app, login, login, time.Now()); err != nil {
		t.Fatal(err)
	}
	call(403, "main", "POST", path, run, nil)
	l.want(200, "web", "DELETE", workRoute+path, nil, nil)
}

func TestBotWorkLink(t *testing.T) {
	a, b := start(t), start(t)
	_, node := pairBoth(t, a, b)
	link, _ := a.s.links.ByApp(b.s.self)
	snapshot, err := a.s.linkAccess(link)
	if err != nil {
		t.Fatal(err)
	}
	b.s.receivedAccess.Store(node, snapshot)
	token, bot := workBot(t, b)
	spec := botWorkSpec{Access: "shell", Bot: bot, Target: "host@" + b.s.nodeName(node), Permanent: true}
	var g botGrant
	b.want(200, "web", "POST", workRoute, spec, &g)
	op := botOperation{Op: "run", Cwd: a.work, Line: "pwd", Computer: "ignored"}
	var sc api.TermScreen
	path := workRoute + "/" + g.ID
	if got := b.asLogin(token, "main", "POST", path, op, &sc); got != 200 || sc.Text != a.work {
		t.Fatalf("remote: %d %+v", got, sc)
	}
	lid, _ := a.s.links.Of(b.s.self)
	if err := a.s.st.ChangeAccess("link:"+lid, g.By, "", &store.Access{All: true}); err != nil {
		t.Fatal(err)
	}
	if got := b.asLogin(token, "main", "POST", path, op, nil); got != 403 {
		t.Fatalf("remote after revoke: %d", got)
	}
}

func TestBotWorkComputer(t *testing.T) {
	box := startBox(t)
	l := box.l
	token, bot := workBot(t, l)
	var g botGrant
	spec := botWorkSpec{Access: "shell", Bot: bot, Target: atRef("box"), Permanent: true}
	l.want(200, "web", "POST", workRoute, spec, &g)
	op := botOperation{Op: "commit", FileRequest: passthrough.FileRequest{Path: filepath.Join(box.root, "result"), Base: "new", Data: []byte("ok")}}
	if got := l.asLogin(token, "main", "POST", workRoute+"/"+g.ID, op, nil); got != 200 {
		t.Fatalf("commit: %d", got)
	}
	if _, err := l.s.gate().SetOwner(box.id, l.addGuest("newowner")); err != nil {
		t.Fatal(err)
	}
	if got := l.asLogin(token, "main", "POST", workRoute+"/"+g.ID, op, nil); got != 403 {
		t.Fatalf("transfer: %d", got)
	}
	if err := l.s.gate().Revoke(box.id); err != nil {
		t.Fatal(err)
	}
	box.join("box")
	if got := l.asLogin(token, "main", "POST", workRoute+"/"+g.ID, op, nil); got != 403 {
		t.Fatalf("replacement: %d", got)
	}
}

func TestBotWorkGrantor(t *testing.T) {
	l := start(t)
	token, bot := workBot(t, l)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	user := l.addGuest("operator")
	set := func(admin bool) {
		t.Helper()
		if err := l.s.setHostAccess(user, store.Access{All: true, Admin: admin, Bash: admin}); err != nil {
			t.Fatal(err)
		}
	}
	set(true)
	var g botGrant
	spec := botWorkSpec{Access: "shell", Bot: bot, Target: atRef(""), Permanent: true}
	if got := l.asLogin(l.s.webToken, user, "POST", workRoute, spec, &g); got != 200 {
		t.Fatalf("create: %d", got)
	}
	set(false)
	if got := l.asLogin(token, "main", "POST", workRoute+"/"+g.ID, botOperation{Op: "run", Line: "true"}, nil); got != 403 {
		t.Fatalf("grantor lost Bash: %d", got)
	}
}

func TestBotWorkLinkedComputer(t *testing.T) {
	box := startBox(t)
	a, b := box.l, start(t)
	pairBoth(t, a, b)
	here, there := b.s.personID(b.s.meID()), a.s.personID(a.s.meID())
	for _, p := range []struct {
		s *Server
		b store.Bind
	}{
		{b.s, store.Bind{Here: here, Peer: a.s.self, There: there, State: store.BindBound}},
		{a.s, store.Bind{Here: there, Peer: b.s.self, There: here, State: store.BindBound}},
	} {
		if err := p.s.st.PutBind(p.b); err != nil {
			t.Fatal(err)
		}
	}
	b.s.readPairPlaces()
	token, bot := workBot(t, b)
	var g botGrant
	spec := botWorkSpec{Access: "shell", Bot: bot, Target: "box@" + b.s.nodeName(a.s.self), Permanent: true}
	b.want(200, "web", "POST", workRoute, spec, &g)
	if g.Computer != box.id {
		t.Fatal("missing device identity")
	}
	op := botOperation{Op: "commit", FileRequest: passthrough.FileRequest{Path: filepath.Join(box.root, "result"), Base: "new", Data: []byte("ok")}}
	path := workRoute + "/" + g.ID
	if got := b.asLogin(token, "main", "POST", path, op, nil); got != 200 {
		t.Fatalf("commit: %d", got)
	}
	if _, err := a.s.st.DropBind(there, here); err != nil {
		t.Fatal(err)
	}
	if got := b.asLogin(token, "main", "POST", path, op, nil); got != 403 {
		t.Fatalf("unbound: %d", got)
	}
}

func TestBotWorkLevels(t *testing.T) {
	l := start(t)
	token, bot := workBot(t, l)
	spec := botWorkSpec{Bot: bot, Target: atRef(""), Permanent: true, Access: "admin"}
	l.want(400, "web", "POST", workRoute, spec, nil)
	for _, level := range []string{"", "read", "write", "shell"} {
		spec.Access = level
		var g botGrant
		l.want(200, "web", "POST", workRoute, spec, &g)
		if level == "" && g.Access != "read" {
			t.Fatal("missing default")
		}
		route := workRoute + "/" + g.ID
		file := botOperation{Op: "read", FileRequest: passthrough.FileRequest{Path: filepath.Join(l.work, "test-"+level)}}
		check := func(op botOperation, code int) {
			t.Helper()
			if got := l.asLogin(token, "main", "POST", route, op, nil); got != code {
				t.Fatalf("%q %s: %d want %d", level, op.Op, got, code)
			}
		}
		check(file, 200)
		file.Op, file.Base, file.Data = "commit", "new", []byte("abc")
		commit, run := 403, 403
		if level == "shell" || level == "write" {
			commit = 200
		}
		if level == "shell" {
			run = 200
		}
		check(file, commit)
		check(botOperation{Op: "run", Line: "pwd", Cwd: l.work}, run)
		if level == "read" {
			change := spec
			change.Access = "shell"
			l.want(409, "web", "POST", workRoute, change, nil)
		}
		l.want(200, "web", "DELETE", route, nil, nil)
	}
}

func TestBotWorkLinkRevokedDuringRun(t *testing.T) {
	a, b := start(t), start(t)
	_, node := pairBoth(t, a, b)
	link, _ := a.s.links.ByApp(b.s.self)
	snapshot, err := a.s.linkAccess(link)
	if err != nil {
		t.Fatal(err)
	}
	b.s.receivedAccess.Store(node, snapshot)
	token, bot := workBot(t, b)
	spec := botWorkSpec{Bot: bot, Target: "host@" + b.s.nodeName(node), Permanent: true, Access: "shell"}
	var g botGrant
	b.want(200, "web", "POST", workRoute, spec, &g)
	done := make(chan int, 1)
	op := botOperation{Op: "run", Cwd: a.work, Line: "printf ready > started && sleep 12 && printf finished > finished"}
	go func() { done <- b.asLogin(token, "main", "POST", workRoute+"/"+g.ID, op, nil) }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(a.work, "started")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("command did not start")
		}
	}
	lid, _ := a.s.links.Of(b.s.self)
	a.want(200, "socket", "PUT", grantPath("link:"+lid, g.By), api.MachineGrant{All: true}, nil)
	select {
	case code := <-done:
		if code != 409 {
			t.Errorf("cancelled execution: %d, want 409", code)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("provider did not stop the command")
	}
	if _, err := os.Stat(filepath.Join(a.work, "finished")); !os.IsNotExist(err) {
		t.Fatal("command finished after revocation")
	}
}

// A machine grant must not change any of the Bot's other routes.
func TestBotWorkDoesNotGrantPanel(t *testing.T) {
	l := start(t)
	token, bot := workBot(t, l)
	var g botGrant
	l.want(200, "web", "POST", workRoute, botWorkSpec{Bot: bot, Target: atRef(""), Permanent: true, Access: "shell"}, &g)
	for _, r := range []struct{ method, path string }{
		{"GET", "/v1/internal/settings"},
		{"GET", "/v1/internal/serverlinks"},
		{"GET", "/v1/internal/secrets"},
		{"GET", "/v1/internal/harness"},
		{"POST", "/v1/internal/apps"},
		{"POST", "/v1/internal/needs/unrelated"},
		{"POST", "/v1/internal/terms/run"},
		{"POST", "/v1/internal/files/tool"},
		{"PUT", grantPath(store.Host, bot)},
		{"POST", workRoute},
	} {
		body := map[string]string{}
		if r.path == "/v1/internal/terms/run" {
			body["line"] = "pwd"
			body["computer"] = atRef("")
		}
		if code := l.asLogin(token, "main", r.method, r.path, body, nil); code != 403 {
			t.Errorf("%s %s: %d", r.method, r.path, code)
		}
	}
}
