package desktop

import (
	"math"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"
)

func TestValidTint(t *testing.T) {
	for s, want := range map[string]bool{"": true, "ink": true, "wave": true, "blue": true, "#12ab9F": true, "#12ab9": false, "pink": false, "url(x)": false} {
		if validTint(s) != want {
			t.Errorf("%q: %v", s, !want)
		}
	}
}

// The rail's picked key in 颜色 as the dock key is (web/src/styles.css): 黑白 ink on paper,
// either theme; a colour with what stands on it as web/src/tagcolor.ts inkOn has it.
func TestTintKey(t *testing.T) {
	now := time.Unix(0, 0)
	from, _, on := tintKey("ink", false, now)
	if from != mui.Oklch(0.3, 0, 0) || on != mui.Oklch(1, 0, 0) {
		t.Errorf("黑白 by day: %v on %v", from, on)
	}
	from, _, on = tintKey("", true, now)
	if from != mui.Oklch(0.96, 0, 0) || on != mui.Oklch(0.16, 0, 0) {
		t.Errorf("黑白 at night: %v on %v", from, on)
	}
	if _, _, on := tintKey("yellow", false, now); on != mui.Hex("#111111") {
		t.Errorf("on yellow: %v", on)
	}
	if _, _, on := tintKey("blue", true, now); on != mui.Hex("#ffffff") {
		t.Errorf("on blue: %v", on)
	}
	if _, _, on := tintKey("#f0f0f0", false, now); on != mui.Hex("#090909") {
		t.Errorf("on a light HEX: %v", on)
	}
}

// web/src/wavehue.ts's hue: held on each, then over to the next.
func TestWaveHue(t *testing.T) {
	for at, want := range map[float64]float64{0: 200, 23: 238, 23 * 4: 410, 23 * 5: 335} {
		if got := waveHue(at); math.Abs(got-want) > 1e-9 {
			t.Errorf("at %v: %v, not %v", at, got, want)
		}
	}
}
