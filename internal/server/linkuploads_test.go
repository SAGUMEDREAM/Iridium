package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// Files into another Iridium's channel and out of it (docs/link.md "附件"): B's page uploads into
// A's channel through B (the task "<node>/<id>", the file "<node>/<ref>") and sends it with its
// words; A keeps it with the message; B reads it back by the channel's file route, whole, as a
// thumbnail, its info, as A's words carry it (node); one no message carries is not read. B's
// own files named in words said there (an ir: link, _data.paths) are uploaded there with them.
func TestLinkRemoteUploads(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	node, room, _ := remoteRoom(t, a, b)
	here := node + "/" + room
	esc := url.PathEscape

	raw := func(method, path string, body []byte) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequest(method, b.base+path, bytes.NewReader(body))
		resp, err := b.web.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		got, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, got
	}
	upload := func(name string, body []byte) api.FileRef {
		t.Helper()
		var u api.Upload
		b.want(200, "web", "POST", "/v1/internal/sessions/"+esc(here)+"/uploads", api.NewUpload{Name: name, Size: int64(len(body))}, &u)
		if !strings.HasPrefix(u.ID, node+"/") || u.Session != here {
			t.Fatalf("the upload: %+v", u)
		}
		if code, got := raw("PUT", "/v1/internal/uploads/"+esc(u.ID)+"?offset=0", body); code != 200 {
			t.Fatalf("its chunk: %d %s", code, got)
		}
		var st api.Upload
		b.want(200, "web", "GET", "/v1/internal/uploads/"+esc(u.ID), nil, &st)
		if st.Received != int64(len(body)) || st.ID != u.ID {
			t.Fatalf("how far: %+v", st)
		}
		sum := sha256.Sum256(body)
		b.want(200, "web", "POST", "/v1/internal/uploads/"+esc(u.ID)+"/complete", api.CompleteUpload{Sha256: hex.EncodeToString(sum[:])}, &u)
		if u.File == nil || !strings.HasPrefix(u.File.Ref, node+"/") || u.File.Path != "" {
			t.Fatalf("done: %+v", u.File)
		}
		return *u.File
	}
	var img bytes.Buffer
	_ = png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	pic := img.Bytes()
	f := upload("pic.png", pic)
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": here, "content": "a pic", "_data": map[string]any{"attachments": []string{f.Ref}}}, nil)

	// At A: the message with its file.
	var ml satori.BidiList[satori.Message]
	a.wantSat(200, "web", "message.list", map[string]any{"channel_id": room}, &ml)
	j := slices.IndexFunc(ml.Data, func(m satori.Message) bool { return strings.Contains(m.Content, "a pic") })
	if j < 0 || !strings.Contains(ml.Data[j].Content, `title="pic.png"`) {
		t.Fatalf("at A: %+v", ml.Data)
	}

	// At B: the file A's message carries, said to be A's, read through B.
	ml = satori.BidiList[satori.Message]{}
	b.wantSat(200, "web", "message.list", map[string]any{"channel_id": here}, &ml)
	j = slices.IndexFunc(ml.Data, func(m satori.Message) bool { return strings.Contains(m.Content, "a pic") })
	if j < 0 {
		t.Fatalf("at B: %+v", ml.Data)
	}
	content := ml.Data[j].Content
	m := regexp.MustCompile(`<img [^>]*src="(internal:[^"]*/([^"/]+))"[^>]*/>`).FindStringSubmatch(content)
	if m == nil || !strings.Contains(m[0], `node="`+node+`"`) || strings.Contains(m[0], " path=") {
		t.Fatalf("its file at B: %s", content)
	}
	// Its URL is B's reader's own, the node in its session and ref (satori nodefiles.go): read
	// by Satori's proxy as it is given, whole.
	ref, _ := url.PathUnescape(m[2])
	if ref != f.Ref {
		t.Fatalf("ref %s, uploaded as %s", ref, f.Ref)
	}
	var proxied string
	if code := b.do("web", "GET", "/v1/proxy/"+m[1], nil, &proxied); code != 200 || proxied != string(pic) {
		t.Fatalf("by its URL %s: %d %d bytes", m[1], code, len(proxied))
	}
	base := "/v1/internal/sessions/" + esc(here) + "/files/" + esc(ref)
	var got string
	if code := b.do("web", "GET", base, nil, &got); code != 200 || got != string(pic) {
		t.Fatalf("the file: %d %d bytes", code, len(got))
	}
	if code := b.do("web", "GET", base+"/thumb?size=64", nil, nil); code != 200 {
		t.Fatalf("its thumbnail: %d", code)
	}
	var info api.FileRef
	b.want(200, "web", "GET", base+"/info", nil, &info)
	if info.Ref != ref || info.Name != "pic.png" || info.Path != "" {
		t.Fatalf("info: %+v", info)
	}
	// One uploaded and never sent: not read from A.
	lone := upload("lone.txt", []byte("not sent"))
	if code := b.do("web", "GET", "/v1/internal/sessions/"+esc(here)+"/files/"+esc(lone.Ref), nil, nil); code == 200 {
		t.Fatal("a file no message carries read")
	}
	// Taken back: the task there gone.
	var u api.Upload
	b.want(200, "web", "POST", "/v1/internal/sessions/"+esc(here)+"/uploads", api.NewUpload{Name: "x", Size: 3}, &u)
	b.want(200, "web", "DELETE", "/v1/internal/uploads/"+esc(u.ID), nil, nil)
	if code := b.do("web", "GET", "/v1/internal/uploads/"+esc(u.ID), nil, nil); code == 200 {
		t.Fatalf("a task taken back: %d", code)
	}
	// An app of B's: none of it.
	if code := b.do(b.newApp("qq").Token, "POST", "/v1/internal/sessions/"+esc(here)+"/uploads", api.NewUpload{Name: "x", Size: 1}, nil); code != 403 {
		t.Fatalf("an app's upload: %d", code)
	}

	// B's own files, said there: an ir: link of B's (its picture), a path of B's (ir on the socket).
	p := filepath.Join(b.work, "mine.png")
	if err := os.WriteFile(p, pic, 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := b.s.files.Link("", p)
	if err != nil {
		t.Fatal(err)
	}
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": here, "content": "mine ![shot](" + l.Link + ")"}, nil)
	q := filepath.Join(b.work, "notes.txt")
	if err := os.WriteFile(q, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.wantSat(200, "socket", "message.create", map[string]any{"channel_id": here, "content": "notes", "_data": map[string]any{"paths": []string{q}}}, nil)
	ml = satori.BidiList[satori.Message]{}
	a.wantSat(200, "web", "message.list", map[string]any{"channel_id": room}, &ml)
	for _, want := range []struct{ words, title string }{{"mine", "mine.png"}, {"notes", "notes.txt"}} {
		j := slices.IndexFunc(ml.Data, func(m satori.Message) bool { return strings.HasPrefix(m.Content, want.words) })
		if j < 0 || !strings.Contains(ml.Data[j].Content, `title="`+want.title+`"`) || strings.Contains(ml.Data[j].Content, "ir:") {
			t.Fatalf("%s at A: %+v", want.words, ml.Data)
		}
	}
	// A path of B's from the page: refused.
	if code := b.sat("web", "message.create", map[string]any{"channel_id": here, "content": "x", "_data": map[string]any{"paths": []string{q}}}, nil); code == 200 {
		t.Fatal("a path from the page")
	}
}
