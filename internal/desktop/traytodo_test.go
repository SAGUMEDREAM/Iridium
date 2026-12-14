package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			im.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTrayTodoApplyMac(t *testing.T) {
	base := testPNG(t)
	s := trayTodoState{base: base, tmpl: true}

	// Before the tray exists, count is recorded but title update waits for the tray.
	if was, title, icon, _ := s.apply(3, true, false); was != 0 || title != nil || icon != nil {
		t.Fatalf("before tray: was=%d title=%v icon=%v", was, title, icon != nil)
	}
	// Once tray exists, title is emitted and icon stays clean (never dotted).
	if was, title, icon, _ := s.apply(3, true, true); was != 3 || title == nil || *title != " 3" || icon != nil {
		t.Fatalf("tray ready: was=%d title=%v icon=%v", was, title, icon != nil)
	}
	// Same count does not re-emit title.
	if _, title, icon, _ := s.apply(3, true, true); title != nil || icon != nil {
		t.Fatalf("unchanged: title=%v icon=%v", title, icon != nil)
	}
	// Over 99 caps at " 99+", and staying above 99 does not re-emit.
	if _, title, icon, _ := s.apply(100, true, true); title == nil || *title != " 99+" || icon != nil {
		t.Fatalf("100: title=%v icon=%v", title, icon != nil)
	}
	if _, title, icon, _ := s.apply(120, true, true); title != nil || icon != nil {
		t.Fatalf("120: title=%v icon=%v", title, icon != nil)
	}
	// Back to 0 clears title.
	if _, title, icon, _ := s.apply(0, true, true); title == nil || *title != "" || icon != nil {
		t.Fatalf("zero: title=%v icon=%v", title, icon != nil)
	}
}

func TestTrayTodoApplyNonMac(t *testing.T) {
	base := testPNG(t)
	s := trayTodoState{base: base, tmpl: false}

	// Non-macOS draws dot on 0 -> >0, skips redraw while >0, restores base on 0, never sets title.
	if _, title, icon, _ := s.apply(1, false, true); title != nil || icon == nil || bytes.Equal(icon, base) {
		t.Fatalf("0->1: title=%v iconChanged=%v", title, icon != nil && !bytes.Equal(icon, base))
	}
	if _, title, icon, _ := s.apply(5, false, true); title != nil || icon != nil {
		t.Fatalf("1->5: title=%v icon=%v", title, icon != nil)
	}
	if _, title, icon, _ := s.apply(0, false, true); title != nil || !bytes.Equal(icon, base) {
		t.Fatalf("5->0: title=%v restoredBase=%v", title, bytes.Equal(icon, base))
	}
}
