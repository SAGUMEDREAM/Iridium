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
	s := trayTodoState{base: base}

	if title, icon, _ := s.apply(3, true, false); title == nil || *title != " 3" || icon != nil {
		t.Fatalf("tray ready: title=%v icon=%v", title, icon != nil)
	}
	// Same count does not re-emit title.
	if title, icon, _ := s.apply(3, true, false); title != nil || icon != nil {
		t.Fatalf("unchanged: title=%v icon=%v", title, icon != nil)
	}
	// Over 99 caps at " 99+", and staying above 99 does not re-emit.
	if title, icon, _ := s.apply(100, true, false); title == nil || *title != " 99+" || icon != nil {
		t.Fatalf("100: title=%v icon=%v", title, icon != nil)
	}
	if title, icon, _ := s.apply(120, true, false); title != nil || icon != nil {
		t.Fatalf("120: title=%v icon=%v", title, icon != nil)
	}
	// Back to 0 clears title.
	if title, icon, _ := s.apply(0, true, false); title == nil || *title != "" || icon != nil {
		t.Fatalf("zero: title=%v icon=%v", title, icon != nil)
	}
}

func TestTrayTodoApplyNonMac(t *testing.T) {
	base := testPNG(t)
	s := trayTodoState{base: base}

	// Non-macOS draws dot on 0 -> >0, skips redraw while >0, restores base on 0, never sets title.
	if title, icon, _ := s.apply(1, false, false); title != nil || icon == nil || bytes.Equal(icon, base) {
		t.Fatalf("0->1: title=%v iconChanged=%v", title, icon != nil && !bytes.Equal(icon, base))
	}
	if title, icon, _ := s.apply(5, false, false); title != nil || icon != nil {
		t.Fatalf("1->5: title=%v icon=%v", title, icon != nil)
	}
	if title, icon, _ := s.apply(0, false, false); title != nil || !bytes.Equal(icon, base) {
		t.Fatalf("5->0: title=%v restoredBase=%v", title, bytes.Equal(icon, base))
	}
}

// Changing style or appearance with the same pending items must not leave a stale number,
// a monochrome dot, or an invisible mark. Both styles clear when the last item goes away.
func TestMenuBarBadgeChanges(t *testing.T) {
	base := testPNG(t)
	s := trayTodoState{base: base}
	s.apply(2, true, false)
	s.badge = "dot"
	title, icon, tmpl := s.apply(2, true, false)
	if title == nil || *title != "" || tmpl {
		t.Fatal("switching to a red dot must clear the count and disable template tinting")
	}
	for _, dark := range []bool{false, true} {
		if dark {
			_, icon, _ = s.apply(2, true, true)
		}
		img, err := png.Decode(bytes.NewReader(icon))
		if err != nil {
			t.Fatal(err)
		}
		r, g, _, a := img.At(13, 3).RGBA()
		ink, _, _, _ := img.At(2, 10).RGBA()
		if r <= g || a == 0 || (ink > 0) != dark {
			t.Errorf("wrong colours on dark=%v", dark)
		}
	}
	s.badge = "off"
	if title, icon, tmpl := s.apply(2, true, true); title != nil || !tmpl || !bytes.Equal(base, icon) {
		t.Fatal("disabling the badge must restore the template without a number")
	}
	s.badge = "dot"
	s.apply(1, true, true)
	if _, icon, tmpl := s.apply(0, true, true); !tmpl || !bytes.Equal(base, icon) {
		t.Fatal("the last pending item left the dot behind")
	}
}
