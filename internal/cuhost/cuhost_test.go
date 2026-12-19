package cuhost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"sync"
	"testing"
	"time"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
)

type mockBackend struct {
	mu           sync.Mutex
	captureDelay time.Duration
	events       []string
	lastPt       cu.FloatPoint
	lastKey      string
}

func (m *mockBackend) Permissions() cu.Permissions {
	return cu.Permissions{ScreenRecording: true, Accessibility: true}
}

func (m *mockBackend) Displays() ([]cu.Display, error) {
	return []cu.Display{{
		Index: 0, ID: 1, Main: true,
		LogicalW: 1000, LogicalH: 600, PixelW: 1000, PixelH: 600, Scale: 1,
	}}, nil
}

func (m *mockBackend) Capture(ctx context.Context, _ cu.Display) (image.Image, error) {
	if m.captureDelay > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(m.captureDelay):
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 200, 120))
	img.SetRGBA(10, 10, color.RGBA{255, 120, 40, 255})
	return img, nil
}

func (m *mockBackend) Input(_ cu.Window, _ bool) (cu.Input, error) {
	return &mockInput{b: m}, nil
}

type mockInput struct {
	b *mockBackend
}

func (i *mockInput) record(ev string, pt cu.FloatPoint) {
	i.b.mu.Lock()
	i.b.events = append(i.b.events, ev)
	i.b.lastPt = pt
	i.b.mu.Unlock()
}

func (i *mockInput) Point(cu.FloatPoint, bool)   {}
func (i *mockInput) Hold([]cu.Modifier)          {}
func (i *mockInput) Done()                       {}
func (i *mockInput) Move(pt cu.FloatPoint) error { i.record("move", pt); return nil }
func (i *mockInput) DragMove(pt cu.FloatPoint, _ cu.Button) error {
	i.record("drag", pt)
	return nil
}
func (i *mockInput) MouseButton(pt cu.FloatPoint, btn cu.Button, down bool, _ int) error {
	dir := "up"
	if down {
		dir = "down"
	}
	i.record(string(btn)+"_"+dir, pt)
	return nil
}
func (i *mockInput) Scroll(pt cu.FloatPoint, _, _ int) error { i.record("scroll", pt); return nil }
func (i *mockInput) TypeText(text string, _ bool) error {
	i.b.mu.Lock()
	i.b.events = append(i.b.events, "type:"+text)
	i.b.mu.Unlock()
	return nil
}
func (i *mockInput) PressKey(_ []cu.Modifier, key cu.KeyCode) error {
	i.b.mu.Lock()
	i.b.events = append(i.b.events, "key:"+string(key))
	i.b.lastKey = string(key)
	i.b.mu.Unlock()
	return nil
}
func (i *mockInput) PinchZoom(cu.FloatPoint, int) error { return nil }

func TestStreamCaptureDoesNotCauseErrBusyOnRun(t *testing.T) {
	mb := &mockBackend{captureDelay: 90 * time.Millisecond}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })

	sub, unsub := h.Subscribe("host@test", 0, Tier("high"))
	defer unsub()

	// Wait until the stream producer starts and delivers or is actively capturing frames.
	select {
	case <-sub.Notify():
		_ = sub.Take()
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for initial stream frame")
	}

	key := sha256.Sum256([]byte("s1"))
	dir := t.TempDir()
	for attempt := range 6 {
		h.NotifyProducers()
		time.Sleep(15 * time.Millisecond)
		res, err := h.Run(context.Background(), key, dir, api.CURun{Script: "status"})
		if err != nil {
			t.Fatalf("attempt %d: Run failed during active preview stream: %v", attempt, err)
		}
		if !res.OK {
			t.Fatalf("attempt %d: Run not OK: %+v", attempt, res)
		}
	}
}

func TestConcurrentScriptsStillReturnErrBusy(t *testing.T) {
	mb := &mockBackend{}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })

	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		_, err := h.Run(context.Background(), sha256.Sum256([]byte("a")), t.TempDir(), api.CURun{Script: "sleep 0.8"})
		done <- err
	}()
	<-started
	time.Sleep(60 * time.Millisecond)

	_, err := h.Run(context.Background(), sha256.Sum256([]byte("b")), t.TempDir(), api.CURun{Script: "status"})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy for concurrent script, got %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("first script failed: %v", err)
	}
}

func TestDirectInputAndHighTier(t *testing.T) {
	high := Tier("high")
	if high.Name != "high" || high.ActiveInterval >= Tier("large").ActiveInterval {
		t.Fatalf("unexpected high tier: %+v", high)
	}

	mb := &mockBackend{}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })
	ctx := context.Background()

	res, err := h.Input(ctx, api.CUInput{Kind: "click", X: 0.25, Y: 0.5, Button: "right", Count: 1})
	if err != nil || !res.OK {
		t.Fatalf("direct click: res=%+v err=%v", res, err)
	}
	mb.mu.Lock()
	pt := mb.lastPt
	mb.mu.Unlock()
	if pt.X != 250 || pt.Y != 300 {
		t.Fatalf("unexpected click coords: got %v, want (250,300)", pt)
	}

	// Stateful drag: down -> move -> up
	for _, step := range []api.CUInput{
		{Kind: "down", X: 0.1, Y: 0.1},
		{Kind: "move", X: 0.4, Y: 0.6},
		{Kind: "up", X: 0.4, Y: 0.6},
	} {
		if r, err := h.Input(ctx, step); err != nil || !r.OK {
			t.Fatalf("drag step %s failed: %+v %v", step.Kind, r, err)
		}
	}

	if r, err := h.Input(ctx, api.CUInput{Kind: "key", Key: "enter"}); err != nil || !r.OK {
		t.Fatalf("direct key failed: %+v %v", r, err)
	}
	mb.mu.Lock()
	lastKey := mb.lastKey
	mb.mu.Unlock()
	if lastKey != "enter" {
		t.Fatalf("expected enter key, got %q", lastKey)
	}
}

type mutableMockBackend struct {
	mockBackend
	img *image.RGBA
}

func (m *mutableMockBackend) Capture(_ context.Context, _ cu.Display) (image.Image, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := image.NewRGBA(m.img.Bounds())
	copy(cp.Pix, m.img.Pix)
	return cp, nil
}

func decodeWirePacket(t *testing.T, wire []byte) (api.CUStreamHeader, [][]byte) {
	t.Helper()
	if len(wire) < 4 {
		t.Fatalf("wire too short: %d", len(wire))
	}
	hdrLen := int(binary.BigEndian.Uint32(wire[:4]))
	var hdr api.CUStreamHeader
	if err := json.Unmarshal(wire[4:4+hdrLen], &hdr); err != nil {
		t.Fatalf("unmarshal header: %v", err)
	}
	off := 4 + hdrLen
	patches := make([][]byte, 0, len(hdr.Patches))
	for _, p := range hdr.Patches {
		patches = append(patches, wire[off:off+p.Len])
		off += p.Len
	}
	return hdr, patches
}

func TestStreamLateSubscriberGetsCurrentFrameAfterPatches(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 480, 300))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{20, 100, 230, 255}}, image.Point{}, draw.Src)
	mb := &mutableMockBackend{img: img}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })

	spec := Tier("high")
	sub1, unsub1 := h.Subscribe("host@test", 0, spec)
	defer unsub1()

	// Sub 1 gets initial full blue frame.
	select {
	case <-sub1.Notify():
		pkt := sub1.Take()
		if pkt == nil || !pkt.Full {
			t.Fatalf("sub1 initial packet: %+v", pkt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for sub1 initial frame")
	}

	// Mutate a small rectangle to green so the producer emits a delta patch (not a full keyframe).
	mb.mu.Lock()
	draw.Draw(mb.img, image.Rect(64, 64, 160, 128), &image.Uniform{C: color.RGBA{20, 220, 80, 255}}, image.Point{}, draw.Src)
	mb.mu.Unlock()
	h.NotifyProducers()

	select {
	case <-sub1.Notify():
		pkt := sub1.Take()
		if pkt == nil || pkt.Full {
			t.Fatalf("expected delta patch for sub1, got %+v", pkt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for sub1 delta patch")
	}

	// Sub 2 joins after the patch; it must receive an up-to-date full frame
	// containing the green patch, never the stale pre-patch blue frame.
	sub2, unsub2 := h.Subscribe("host@test", 0, spec)
	defer unsub2()

	select {
	case <-sub2.Notify():
		pkt := sub2.Take()
		if pkt == nil || !pkt.Full {
			t.Fatalf("expected full frame for late-joining sub2, got %+v", pkt)
		}
		hdr, patches := decodeWirePacket(t, pkt.Wire)
		if hdr.Kind != "full" || len(patches) != 1 {
			t.Fatalf("unexpected sub2 packet header: %+v", hdr)
		}
		decoded, err := jpeg.Decode(bytes.NewReader(patches[0]))
		if err != nil {
			t.Fatalf("decode sub2 jpeg: %v", err)
		}
		r, g, b, _ := decoded.At(96, 96).RGBA()
		if uint8(g>>8) < 160 || uint8(b>>8) > 130 || uint8(r>>8) > 100 {
			t.Fatalf("late subscriber got stale frame at patched pixel: r=%d g=%d b=%d", r>>8, g>>8, b>>8)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for sub2 full frame")
	}
}
