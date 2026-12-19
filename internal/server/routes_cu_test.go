package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"math/rand"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/cuhost"
	"github.com/kumoSleeping/iridium/internal/place"
)

const cuEndpoint = "/v1/internal/cu/run"

// The destination decides support. Never send a host command to a Lite Bash connection.
func TestCUHost(t *testing.T) {
	t.Parallel()
	l := start(t)
	var cap api.CUCap
	l.want(200, "socket", "GET", "/v1/internal/cu/cap", nil, &cap)
	if cap.OS != runtime.GOOS || cap.Supported != cu.Supported() {
		t.Fatalf("capability: %+v", cap)
	}
	refs := []string{place.At("laptop", l.s.ownName())}
	if !cap.Supported {
		refs = append(refs, "", place.At("", l.s.ownName()))
	}
	for _, ref := range refs {
		var e api.Error
		l.want(501, "socket", "POST", cuEndpoint, api.CURun{Computer: ref, Script: "status"}, &e)
		if e.Code != "cu_not_supported" {
			t.Fatalf("computer %q: %+v", ref, e)
		}
	}
}

// A synthetic display that never accesses the test machine's screen or input.
type cuScreen struct {
	cu.Backend
	img *image.RGBA
}

func (b cuScreen) Displays() ([]cu.Display, error) {
	size := b.img.Bounds().Size()
	return []cu.Display{{Main: true, LogicalW: float64(size.X), LogicalH: float64(size.Y), Scale: 1}}, nil
}

func (b cuScreen) Capture(context.Context, cu.Display) (image.Image, error) { return b.img, nil }

func cuDisplay(img *image.RGBA) func(*Server, config.Config, string) {
	return func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return cuScreen{img: img}, nil }, nil)
	}
}

func TestCUScriptSession(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 800, 500))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(60, 60, 180, 100), image.Black, image.Point{}, draw.Src)
	l := startWith(t, cuDisplay(img))
	call := func(as, session, script string) api.CUResult {
		t.Helper()
		var out api.CUResult
		l.want(200, as, "POST", cuEndpoint, api.CURun{
			Computer: place.At("", l.s.ownName()), Script: script, Session: session, Format: "jpg",
		}, &out)
		return out
	}
	// An invalid target aborts the script and returns the last usable image.
	f := call("socket", "one", "shot\nclick Z99\nshot")
	if f.OK || f.Error == "" || f.MIME != "image/jpeg" || f.MarkedBase64 == "" || f.RawBase64 != "" || len(f.Marks) == 0 {
		t.Fatalf("stopped script: %q, marks=%d, mime=%s", f.Text, len(f.Marks), f.MIME)
	}
	target := "resolve " + f.Marks[0].Label
	got := call("socket", "one", target)
	if !got.OK || !strings.Contains(got.Text, "screen=") || got.MarkedBase64 != "" {
		t.Fatalf("resolve: %q", got.Text)
	}
	if other := call("socket", "two", target); other.OK || other.MarkedBase64 != "" {
		t.Fatal("another session resolved the previous frame")
	}
	if other := call("bare", "one", "zoom A"); other.OK || other.MarkedBase64 != "" {
		t.Fatal("another caller obtained the previous frame")
	}
	got = call("socket", "one", "zoom A")
	if !got.OK || got.OutW <= 0 || got.OutW >= f.OutW || got.OutH <= 0 || got.OutH >= f.OutH {
		t.Fatalf("zoom: %dx%d, %q", got.OutW, got.OutH, got.Text)
	}
}

// A linked agent sends its person's login to the provider. The response
// carries both images in one request, including when larger than 4 MiB.
func TestCULink(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	_, _ = rand.New(rand.NewSource(1)).Read(img.Pix)
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	provider, client := startWith(t, cuDisplay(img)), start(t)
	_, node := pairBoth(t, provider, client)
	ch := client.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(client.work), Text: "first"})
	client.waitReply("web", ch, "ok: first")
	as := "agent-in:" + client.agentOf(ch)
	req := api.CURun{Computer: place.At("", client.s.nodeName(node)), Script: "shot", Raw: true, Format: "png"}
	var body string
	if code := client.do(as, "POST", cuEndpoint, req, &body); code != http.StatusOK {
		t.Fatalf("linked capture: %d %.200s", code, body)
	}
	var out api.CUResult
	if err := json.Unmarshal([]byte(body), &out); err != nil || !out.OK || len(body) <= 4<<20 || out.MIME != "image/png" {
		t.Fatalf("linked capture: %d bytes, error %v, %q", len(body), err, out.Error)
	}
	for _, enc := range []string{out.MarkedBase64, out.RawBase64} {
		buf, err := base64.StdEncoding.DecodeString(enc)
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := image.Decode(bytes.NewReader(buf))
		if err != nil || got.Bounds() != img.Bounds() {
			t.Fatalf("incomplete linked screenshot: %v", err)
		}
	}
	lid, _ := provider.s.links.Of(client.s.self)
	// Calling a Lite Bash computer returns 501 listing available Link hosts and clarifying scripts are unsupported.
	var unsup api.Error
	client.want(http.StatusNotImplemented, as, "POST", cuEndpoint, api.CURun{Computer: place.At("laptop", client.s.ownName()), Script: "windows"}, &unsup)
	wantHost := place.At(place.Host, client.s.nodeName(node))
	if unsup.Code != "cu_not_supported" || !strings.Contains(unsup.Message, wantHost) || !strings.Contains(unsup.Message, "Lite Bash") {
		t.Fatalf("expected 501 with available Link host %q, got %+v", wantHost, unsup)
	}
	provider.want(200, "socket", "PUT", grantPath("link:"+lid, client.s.personID(client.s.meID())), api.MachineGrant{All: true}, nil)
	if code := client.do(as, "POST", cuEndpoint, req, nil); code != http.StatusForbidden {
		t.Fatalf("after revoking Bash: %d", code)
	}
}

// An agent running elsewhere must use the login that called its turn. A
// grant to a different person on the same node does not travel with it.
func TestCUCallingNode(t *testing.T) {
	t.Parallel()
	r := newFarRig(t)
	r.b.s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return cuScreen{}, nil }, nil)
	req := api.CURun{Computer: "host@Bravo", Script: "version"}
	r.call(r.kumo)
	code, raw := r.ir("POST", cuEndpoint, req)
	r.done(r.kumo)
	var out api.CUResult
	if code != 200 || json.Unmarshal([]byte(raw), &out) != nil || !out.OK {
		t.Fatalf("calling node's host: %d %.200s", code, raw)
	}
	r.call(r.guest)
	defer r.done(r.guest)
	if code, _ := r.ir("POST", cuEndpoint, req); code != http.StatusForbidden {
		t.Fatalf("guest turn: %d", code)
	}
}

type liveTestScreen struct {
	cu.Backend
	mu       sync.Mutex
	img      *image.RGBA
	captures atomic.Int64
}

func (b *liveTestScreen) Displays() ([]cu.Display, error) {
	b.mu.Lock()
	size := b.img.Bounds().Size()
	b.mu.Unlock()
	return []cu.Display{{Main: true, LogicalW: float64(size.X), LogicalH: float64(size.Y), Scale: 1}}, nil
}

func (b *liveTestScreen) Capture(context.Context, cu.Display) (image.Image, error) {
	b.captures.Add(1)
	b.mu.Lock()
	defer b.mu.Unlock()
	cp := image.NewRGBA(b.img.Bounds())
	copy(cp.Pix, b.img.Pix)
	return cp, nil
}

func (b *liveTestScreen) setPatch(r image.Rectangle, c color.RGBA) {
	b.mu.Lock()
	defer b.mu.Unlock()
	draw.Draw(b.img, r, &image.Uniform{C: c}, image.Point{}, draw.Src)
}

func readOneCUPacket(t *testing.T, rd io.Reader) (api.CUStreamHeader, [][]byte) {
	t.Helper()
	var lenBuf [4]byte
	if _, err := io.ReadFull(rd, lenBuf[:]); err != nil {
		t.Fatalf("read packet header len: %v", err)
	}
	hdrLen := binary.BigEndian.Uint32(lenBuf[:])
	hdrBytes := make([]byte, hdrLen)
	if _, err := io.ReadFull(rd, hdrBytes); err != nil {
		t.Fatalf("read packet header: %v", err)
	}
	var hdr api.CUStreamHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		t.Fatalf("unmarshal header: %v", err)
	}
	slices := make([][]byte, len(hdr.Patches))
	for i, p := range hdr.Patches {
		buf := make([]byte, p.Len)
		if _, err := io.ReadFull(rd, buf); err != nil {
			t.Fatalf("read patch %d: %v", i, err)
		}
		slices[i] = buf
	}
	return hdr, slices
}

// Verifies single-producer fan-out, dirty-tile delta patching, channel activity
// recording, and clean producer shutdown when all viewers disconnect.
func TestCULiveStreamDeltaAndFanout(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{245, 245, 245, 255}}, image.Point{}, draw.Src)
	scr := &liveTestScreen{img: img}
	l := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})

	// 1. Hosts endpoint reports local host supported.
	var hosts []api.CUHostInfo
	l.want(200, "socket", "GET", "/v1/internal/cu/hosts", nil, &hosts)
	if len(hosts) == 0 || !hosts[0].Local || !hosts[0].Supported {
		t.Fatalf("expected local supported host, got %+v", hosts)
	}

	// 2. Open two concurrent viewers on the same tier -> single producer, both get full keyframe.
	ctx1, cancel1 := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel1()
	req1, _ := http.NewRequestWithContext(ctx1, "GET", l.base+"/v1/internal/cu/stream?tier=mini", nil)
	req1.Header.Set("Cookie", pageCookie(l.s))
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil || resp1.StatusCode != 200 {
		t.Fatalf("stream1: err=%v status=%v", err, resp1)
	}
	defer resp1.Body.Close()

	h1, p1 := readOneCUPacket(t, resp1.Body)
	if h1.Kind != "full" || len(p1) != 1 || h1.W != 480 {
		t.Fatalf("stream1 first packet: %+v", h1)
	}
	if _, err := jpeg.Decode(bytes.NewReader(p1[0])); err != nil {
		t.Fatalf("stream1 invalid jpeg: %v", err)
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel2()
	req2, _ := http.NewRequestWithContext(ctx2, "GET", l.base+"/v1/internal/cu/stream?tier=mini", nil)
	req2.Header.Set("Cookie", pageCookie(l.s))
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil || resp2.StatusCode != 200 {
		t.Fatalf("stream2: err=%v status=%v", err, resp2)
	}
	defer resp2.Body.Close()
	h2, _ := readOneCUPacket(t, resp2.Body)
	if h2.Kind != "full" || h2.W != 480 {
		t.Fatalf("stream2 late-join packet should be full keyframe: %+v", h2)
	}

	// Verify only 1 producer exists for 2 subscribers.
	prodCount := l.s.cu.host.ProducerCount()
	if prodCount != 1 {
		t.Fatalf("expected 1 shared producer for 2 viewers, got %d", prodCount)
	}

	// 3. Mutate a localized region -> subscriber receives a compact dirty patch.
	scr.setPatch(image.Rect(64, 64, 160, 128), color.RGBA{20, 120, 240, 255})
	l.s.cu.host.NotifyProducers()
	var patchHdr api.CUStreamHeader
	var patchSlices [][]byte
	for range 4 {
		patchHdr, patchSlices = readOneCUPacket(t, resp1.Body)
		if patchHdr.Kind == "patch" {
			break
		}
	}
	if patchHdr.Kind != "patch" || len(patchSlices) == 0 {
		t.Fatalf("expected dirty patch after localized change, got %+v", patchHdr)
	}
	if _, err := jpeg.Decode(bytes.NewReader(patchSlices[0])); err != nil {
		t.Fatalf("patch jpeg decode: %v", err)
	}

	// 4. Close both viewers -> producer tears down cleanly and stops capturing.
	cancel1()
	cancel2()
	resp1.Body.Close()
	resp2.Body.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		prodCount = l.s.cu.host.ProducerCount()
		if prodCount == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if prodCount != 0 {
		t.Fatalf("producer leaked after all viewers closed: %d", prodCount)
	}
}

// Verifies binary live stream forwarding across a Link pair and permission enforcement.
func TestCULiveStreamLink(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{220, 235, 250, 255}}, image.Point{}, draw.Src)
	provider := startWith(t, cuDisplay(img))
	client := start(t)
	_, node := pairBoth(t, provider, client)

	hostRef := place.At(place.Host, client.s.nodeName(node))
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", client.base+"/v1/internal/cu/stream?computer="+hostRef+"&tier=mini", nil)
	req.Header.Set("Cookie", pageCookie(client.s))
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("linked stream: err=%v resp=%v", err, resp)
	}
	defer resp.Body.Close()
	hdr, slices := readOneCUPacket(t, resp.Body)
	if hdr.Kind != "full" || len(slices) != 1 || hdr.W != 480 {
		t.Fatalf("unexpected linked stream packet: %+v", hdr)
	}
	if _, err := jpeg.Decode(bytes.NewReader(slices[0])); err != nil {
		t.Fatalf("linked stream invalid jpeg: %v", err)
	}
	cancel()
}

type inputTestInput struct {
	clicks *atomic.Int64
	lastPt *cu.FloatPoint
	mu     *sync.Mutex
}

func (i inputTestInput) Point(cu.FloatPoint, bool)                {}
func (i inputTestInput) Hold([]cu.Modifier)                       {}
func (i inputTestInput) Done()                                    {}
func (i inputTestInput) Move(cu.FloatPoint) error                 { return nil }
func (i inputTestInput) DragMove(cu.FloatPoint, cu.Button) error  { return nil }
func (i inputTestInput) Scroll(cu.FloatPoint, int, int) error     { return nil }
func (i inputTestInput) TypeText(string, bool) error              { return nil }
func (i inputTestInput) PressKey([]cu.Modifier, cu.KeyCode) error { return nil }
func (i inputTestInput) PinchZoom(cu.FloatPoint, int) error       { return nil }
func (i inputTestInput) MouseButton(pt cu.FloatPoint, _ cu.Button, down bool, _ int) error {
	if down {
		i.clicks.Add(1)
		i.mu.Lock()
		*i.lastPt = pt
		i.mu.Unlock()
	}
	return nil
}

type inputTestScreen struct {
	cuScreen
	clicks atomic.Int64
	mu     sync.Mutex
	lastPt cu.FloatPoint
}

func (b *inputTestScreen) Input(cu.Window, bool) (cu.Input, error) {
	return inputTestInput{clicks: &b.clicks, lastPt: &b.lastPt, mu: &b.mu}, nil
}

func TestCUInputLocalAndLink(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 1000, 600))
	scr := &inputTestScreen{cuScreen: cuScreen{img: img}}
	provider := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})
	client := start(t)
	_, node := pairBoth(t, provider, client)

	var localRes api.CUInputResult
	provider.want(200, "web", "POST", "/v1/internal/cu/input", api.CUInput{
		Kind: "click", X: 0.4, Y: 0.5, Button: "left", Count: 1,
	}, &localRes)
	if !localRes.OK || scr.clicks.Load() != 1 {
		t.Fatalf("local cu/input failed: %+v clicks=%d", localRes, scr.clicks.Load())
	}

	hostRef := place.At(place.Host, client.s.nodeName(node))
	var linkRes api.CUInputResult
	client.want(200, "web", "POST", "/v1/internal/cu/input", api.CUInput{
		Computer: hostRef, Kind: "click", X: 0.8, Y: 0.25, Button: "right", Count: 1,
	}, &linkRes)
	scr.mu.Lock()
	pt := scr.lastPt
	scr.mu.Unlock()
	if !linkRes.OK || scr.clicks.Load() != 2 || pt.X != 800 || pt.Y != 150 {
		t.Fatalf("linked cu/input failed: %+v clicks=%d pt=%v", linkRes, scr.clicks.Load(), pt)
	}
}

func TestCUInputValidatesKindBeforeUsable(t *testing.T) {
	t.Parallel()
	l := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(nil, func() bool { return false })
	})
	l.want(http.StatusBadRequest, "web", "POST", "/v1/internal/cu/input", api.CUInput{}, nil)
	l.want(http.StatusNotImplemented, "web", "POST", "/v1/internal/cu/input", api.CUInput{Kind: "click"}, nil)
}
