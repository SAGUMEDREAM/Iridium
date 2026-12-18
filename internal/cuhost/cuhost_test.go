package cuhost

import (
	"context"
	"crypto/sha256"
	"errors"
	"image"
	"image/color"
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
