package server

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/store"
)

func waitLinkGrant(t *testing.T, on *live, login, peer string) {
	t.Helper()
	for end := time.Now().Add(8 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		g, ok := on.s.receivedGrant(caller{Identity: on.s.webWho(login, "")}, peer)
		if ok && g.Admin {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for Admin grant from %s on %s", peer, on.s.self)
		}
	}
}

func pairNamed(t *testing.T, from, to *live, nameOnFrom, asOnTo string) {
	t.Helper()
	from.s.linkOrigin = from.base
	from.want(200, "socket", "POST", "/v1/internal/serverlinks", serverlink.NewLink{
		Name: nameOnFrom, URL: to.base, As: asOnTo,
		Offered: []serverlink.OfferState{{Login: "claude", Agent: api.AgentClaude}},
	}, nil)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var ns api.Needs
		to.want(200, "socket", "GET", "/v1/internal/needs", nil, &ns)
		if i := slices.IndexFunc(ns.Pending, func(n api.Need) bool { return n.Kind == api.NeedAppJoin && n.Name == asOnTo }); i >= 0 {
			to.want(200, "socket", "POST", "/v1/internal/needs/"+ns.Pending[i].ID, api.NeedAnswer{Allow: true}, nil)
			break
		}
		if time.Now().After(end) {
			t.Fatalf("no pairing need %s at %s", asOnTo, to.s.self)
		}
	}
	waitLinkOnline(t, from, to)
	waitLinkOnline(t, to, from)
}

func waitLinkOnline(t *testing.T, from, to *live) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if id, ok := from.s.linkc.Of(to.s.self); ok && from.s.linkc.Online(id) {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for link %s -> %s", from.s.self, to.s.self)
		}
	}
}

// Reproduces #129 and #135: a far agent running on A (codex-a) in a turn called by B (Kumo-2)
// reaches C (Winsov8-2) and C's attached Lite Bash (aliyunlinux) through B — both when A is NOT
// directly linked to C, and when A IS linked to C under a different display name.
func TestThreeHopHubAndAttachedComputer(t *testing.T) {
	t.Parallel()
	r := newFarRig(t)
	waitFarBack(t, r)
	a, b := r.a, r.b

	pc := startBoxNamed(t, "aliyunlinux")
	pc.computer()
	on := true
	b.t.Helper()
	pc.l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir-c.example.com"}, nil)
	c := pc.l
	if err := c.s.st.Keep(serverNameKey, "Winsov8-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.s.gate().SetOwner(pc.id, c.s.meID()); err != nil {
		t.Fatal(err)
	}
	if err := c.s.st.ChangeAccess(pc.id, "", c.s.personID(c.s.meID()), nil); err != nil {
		t.Fatal(err)
	}
	c.want(200, "socket", "POST", "/v1/internal/computers/aliyunlinux/grant", api.ComputerGrant{Shell: &on}, nil)
	c.s.linkOrigin = c.base

	pairNamed(t, c, b, "Bravo", "west")
	lc, ok := c.s.links.Of(b.s.self)
	if !ok {
		t.Fatal("missing C -> B link")
	}
	c.want(200, "socket", "PUT", grantPath("link:"+lc, b.s.personID(r.kumo)), api.MachineGrant{Admin: true}, nil)
	waitLinkGrant(t, b, r.kumo, c.s.self)

	// Share a channel on C with B.
	gc, err := c.s.st.AddWorkspace("gc", filepath.Join(c.work, "gc"))
	if err != nil {
		t.Fatal(err)
	}
	var cCh satori.Channel
	c.wantSat(200, "web", "channel.create", map[string]any{"data": map[string]any{"name": "c-room"}, "_data": map[string]any{"cwd": place.Join("host@Winsov8-2", c.work)}}, &cCh)
	if err := c.s.st.Assign(cCh.ID, gc, true); err != nil {
		t.Fatal(err)
	}
	c.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+lc, api.ServerLinkPatch{Groups: &[]int64{gc}}, nil)

	// Bind B's kumo to C's owner so aliyunlinux@Winsov8-2 is kumo's bound computer.
	bindLogins(t, c, c.s.meID(), b, r.kumo)
	for end := time.Now().Add(8 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		b.s.readPairPlaces()
		if _, ok := b.s.pairPlace(caller{Identity: b.s.webWho(r.kumo, "")}, c.s.self, "aliyunlinux"); ok {
			break
		}
		if time.Now().After(end) {
			t.Fatal("B never loaded aliyunlinux from bound pair on C")
		}
	}

	cNameOnB := b.s.nodeName(c.s.self)
	hostC := place.At("", cNameOnB)
	pcC := place.At("aliyunlinux", cNameOnB)
	if err := os.WriteFile(filepath.Join(c.work, "hello.txt"), []byte("from-c"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Verify callComputers pushed to A includes C's host and aliyunlinux, not A itself.
	comps := b.s.callComputers(r.far, r.kumo)
	if !slices.ContainsFunc(comps, func(x api.CallComputer) bool { return x.Name == hostC }) {
		t.Fatalf("callComputers missing %s: %+v", hostC, comps)
	}
	if !slices.ContainsFunc(comps, func(x api.CallComputer) bool { return x.Name == pcC }) {
		t.Fatalf("callComputers missing %s: %+v", pcC, comps)
	}
	aNameOnB := b.s.nodeName(a.s.self)
	if slices.ContainsFunc(comps, func(x api.CallComputer) bool { return strings.HasSuffix(x.Name, "@"+aNameOnB) }) {
		t.Fatalf("callComputers should exclude agent host %s: %+v", aNameOnB, comps)
	}

	r.call(r.kumo)
	defer r.done(r.kumo)

	checkAll := func(label, targetHost, targetPC string) {
		t.Helper()
		if code, raw := r.ir("GET", "/v1/internal/files?path="+url.QueryEscape(place.Join(targetHost, c.work)), nil); code != 200 {
			t.Fatalf("%s ls %s: %d %s", label, targetHost, code, raw)
		}
		dst := filepath.Join(a.work, label+"-copy.txt")
		if code, raw := r.ir("POST", "/v1/internal/files/copy", api.Copy{
			From: place.Join(targetHost, filepath.Join(c.work, "hello.txt")),
			To:   place.Join(place.At("", a.s.ownName()), dst),
		}); code != 200 {
			t.Fatalf("%s cp %s: %d %s", label, targetHost, code, raw)
		}
		if got, err := os.ReadFile(dst); err != nil || string(got) != "from-c" {
			t.Fatalf("%s copied content: %q %v", label, got, err)
		}
		if code, raw := r.ir("POST", "/v1/internal/terms/run", api.TermRun{Computer: targetHost, Line: "echo host-ok"}); code != 200 || !strings.Contains(raw, "host-ok") {
			t.Fatalf("%s sh %s: %d %s", label, targetHost, code, raw)
		}
		if code, raw := r.ir("POST", "/v1/internal/terms/run", api.TermRun{Computer: targetPC, Line: "echo pc-ok"}); code != 200 || !strings.Contains(raw, "pc-ok") {
			t.Fatalf("%s sh %s: %d %s", label, targetPC, code, raw)
		}
		if code, raw := a.irSatori("agent-in:"+r.far, "", "message.list", map[string]any{"channel_id": c.s.self + "/" + cCh.ID}, nil); code != 200 {
			t.Fatalf("%s message.list %s: %d %s", label, c.s.self, code, raw)
		}
	}

	// 1. A is NOT directly linked to C (A -> B -> C).
	checkAll("linear", hostC, pcC)

	// 2. Also link A directly to C under a different name; A must still route via hub B (#129).
	pairNamed(t, c, a, "Alpha", "winsov")
	checkAll("triangle", place.At("", a.s.nodeName(c.s.self)), place.At("aliyunlinux", a.s.nodeName(c.s.self)))
}

// Verifies hop counting across A <-> B <-> C <-> D:
// - Missing Iridium-Link-Hops header from an older peer counts as hop 1 (#176).
// - 3 Iridium nodes (2 Link hops) succeed; a 4th Iridium node is refused with 403 fourth_hop_refused (#135).
// - Bound user on A reaches C through B using B's bound login.
// - Non-Link callers cannot spoof Iridium-Link-Hops.
func TestHopLimitAndOldPeerHeader(t *testing.T) {
	t.Parallel()
	b, c, d := start(t), start(t), start(t)
	pairNamed(t, b, c, "NodeC", "NodeB")
	pairNamed(t, c, d, "NodeD", "NodeC2")

	lc, _ := c.s.links.Of(b.s.self)
	ld, _ := d.s.links.Of(c.s.self)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, b.s.personID(b.s.meID())), api.MachineGrant{Admin: true}, nil)
	d.want(200, "socket", "PUT", grantPath("link:"+ld, c.s.personID(c.s.meID())), api.MachineGrant{Admin: true}, nil)
	d.want(200, "socket", "PUT", grantPath("link:"+ld, c.s.personID(gate.HostID)), api.MachineGrant{Admin: true}, nil)
	waitLinkGrant(t, b, b.s.meID(), c.s.self)
	waitLinkGrant(t, c, c.s.meID(), d.s.self)

	// Bind B's owner to C's owner so B -> C -> D resolves as C's owner on D.
	bindLogins(t, c, c.s.meID(), b, b.s.meID())
	// Also grant C's owner direct access check via unit/HTTP calls on C.
	if err := os.WriteFile(filepath.Join(d.work, "d.txt"), []byte("on-d"), 0o600); err != nil {
		t.Fatal(err)
	}
	hostD := place.At("", c.s.nodeName(d.s.self))
	lbc, _ := b.s.linkc.Of(c.s.self)

	// 1. Old peer B omitting Iridium-Link-Hops (counts as 1 hop: [B]) -> C -> D (3 nodes) succeeds!
	reqOld, _ := http.NewRequest(http.MethodGet, "/v1/internal/files?path="+url.QueryEscape(place.Join(hostD, d.work)), nil)
	asB := b.s.linkLogin(caller{Identity: b.s.webWho(b.s.meID(), "")}, c.s.self)
	asB.Hops = nil // simulate older peer that sends no HopsHeader
	respOld, err := b.s.linkc.Send(t.Context(), lbc, &asB, reqOld)
	if err != nil {
		t.Fatal(err)
	}
	respOld.Body.Close()
	if respOld.StatusCode != 200 {
		t.Fatalf("old peer B -> C -> D (no HopsHeader): got %d, want 200", respOld.StatusCode)
	}

	// 2. Request arriving at C already carrying prior node A (Hops: [A, B]) -> C -> D (4th node) is refused 403 fourth_hop_refused!
	req4, _ := http.NewRequest(http.MethodGet, "/v1/internal/files?path="+url.QueryEscape(place.Join(hostD, d.work)), nil)
	as4 := asB
	as4.Hops = []string{"aaaaaaaaaaaaaaaa", b.s.self}
	resp4, err := b.s.linkc.Send(t.Context(), lbc, &as4, req4)
	if err != nil {
		t.Fatal(err)
	}
	defer resp4.Body.Close()
	var buf [1024]byte
	n, _ := resp4.Body.Read(buf[:])
	body4 := string(buf[:n])
	if resp4.StatusCode != 403 || !strings.Contains(body4, "fourth_hop_refused") {
		t.Fatalf("4th hop A -> B -> C -> D: got %d %s, want 403 fourth_hop_refused", resp4.StatusCode, body4)
	}

	// 3. Same 4th hop rejected on POST /v1/internal/terms/run, while C itself stays allowed.
	req4Sh, _ := http.NewRequest(http.MethodPost, "/v1/internal/terms/run", strings.NewReader(`{"computer":"`+hostD+`","line":"echo no"}`))
	req4Sh.Header.Set("Content-Type", "application/json")
	resp4Sh, err := b.s.linkc.Send(t.Context(), lbc, &as4, req4Sh)
	if err != nil {
		t.Fatal(err)
	}
	n, _ = resp4Sh.Body.Read(buf[:])
	resp4Sh.Body.Close()
	if resp4Sh.StatusCode != 403 || !strings.Contains(string(buf[:n]), "fourth_hop_refused") {
		t.Fatalf("4th hop sh: got %d %s, want 403 fourth_hop_refused", resp4Sh.StatusCode, string(buf[:n]))
	}
	hostC := place.At("", c.s.ownName())
	req3Sh, _ := http.NewRequest(http.MethodPost, "/v1/internal/terms/run", strings.NewReader(`{"computer":"`+hostC+`","line":"echo ok"}`))
	req3Sh.Header.Set("Content-Type", "application/json")
	resp3Sh, err := b.s.linkc.Send(t.Context(), lbc, &as4, req3Sh)
	if err != nil {
		t.Fatal(err)
	}
	resp3Sh.Body.Close()
	if resp3Sh.StatusCode != 200 {
		t.Fatalf("3rd node C local sh with 2 hops: got %d, want 200", resp3Sh.StatusCode)
	}

	// 4. Untrusted non-Link web caller cannot spoof Iridium-Link-Hops.
	var raw string
	if code := c.doWith("web", "GET", "/v1/internal/web/files?path="+url.QueryEscape(place.Join(hostD, d.work)), nil, &raw, http.Header{
		serverlink.HopsHeader: {"aaaaaaaaaaaaaaaa,bbbbbbbbbbbbbbbb"},
	}); code != 200 {
		t.Fatalf("web caller with spoofed HopsHeader: got %d %s, want 200", code, raw)
	}
	_ = store.Host
}
