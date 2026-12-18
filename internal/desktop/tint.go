package desktop

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	mui "github.com/egoist/mygo/ui"
)

// 侧栏 (Config.RailTint; kumo #327, #490, #564): the rail's ground in the colours of the phone's
// dock key and the sheet's grip (--wave-a to --wave-deep, web/src/mobiledock.tsx,
// web/src/styles.css), what stands on it in --wave-on; 黑白 the rail as it was (#542). Its own
// setting, apart from 颜色 (the pages'), so every look of before can be had again (#564).

// validTint: "" or "ink" 黑白, "wave" 流动, a tag's preset, "#rrggbb".
func validTint(s string) bool {
	_, preset := tagColors[s]
	return s == "" || s == "ink" || s == "wave" || preset || hexColor.MatchString(s)
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// tagColors are web/src/styles.css's --tag-*, oklch, day and night.
var tagColors = map[string][2][3]float32{
	"red":    {{0.63, 0.2, 25}, {0.68, 0.19, 25}},
	"orange": {{0.7, 0.17, 55}, {0.74, 0.16, 55}},
	"yellow": {{0.8, 0.15, 90}, {0.83, 0.14, 90}},
	"green":  {{0.66, 0.16, 150}, {0.72, 0.15, 150}},
	"blue":   {{0.62, 0.16, 250}, {0.68, 0.14, 250}},
	"purple": {{0.6, 0.17, 305}, {0.68, 0.15, 305}},
}

// tintKey is what tint draws a picked key in at now: the gradient's ends and what stands on it.
func tintKey(tint string, dark bool, now time.Time) (from, to, on mui.Color) {
	switch {
	case tint == "wave":
		h := float32(waveHue(float64(now.UnixMilli()) / 1000))
		if dark {
			return mui.Oklch(0.78, 0.08, h), mui.Oklch(0.58, 0.1, h), mui.Hex("#ffffff")
		}
		return mui.Oklch(0.76, 0.08, h), mui.Oklch(0.56, 0.1, h), mui.Hex("#ffffff")
	case tint == "" || tint == "ink" || !validTint(tint):
		if dark {
			return mui.Oklch(0.96, 0, 0), mui.Oklch(0.84, 0, 0), mui.Oklch(0.16, 0, 0)
		}
		return mui.Oklch(0.3, 0, 0), mui.Oklch(0.16, 0, 0), mui.Oklch(1, 0, 0)
	}
	// One colour: a shade lighter and darker, a tenth see-through.
	var base mui.Color
	if t, ok := tagColors[tint]; ok {
		l := t[0]
		if dark {
			l = t[1]
		}
		base = mui.Oklch(l[0], l[1], l[2])
	} else {
		base = mui.Hex(tint)
	}
	return base.MixOklab(mui.Hex("#ffffff"), 0.14).Alpha(0.9), base.MixOklab(mui.Hex("#000000"), 0.14).Alpha(0.9), inkOn(tint)
}

// inkOn is what stands on tint (web/src/tagcolor.ts inkOn): dark on the light presets and a light
// HEX, else white.
func inkOn(tint string) mui.Color {
	if len(tint) == 7 && tint[0] == '#' {
		c := mui.Hex(tint)
		lin := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 10.0/255 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		if 0.2126*lin(c.R)+0.7152*lin(c.G)+0.0722*lin(c.B) > 0.18 {
			return mui.Hex("#090909")
		}
		return mui.Hex("#ffffff")
	}
	if tint == "yellow" || tint == "orange" {
		return mui.Hex("#111111")
	}
	return mui.Hex("#ffffff")
}

// waveHue is web/src/wavehue.ts's: the hue at t (s), held a while on each of teal, blue,
// lavender, rose, peach and back, drifting a little, then over to the next, eased.
func waveHue(t float64) float64 {
	hues := []float64{200, 238, 285, 335, 410}
	round := append(append([]float64{}, hues...), 335, 285, 238)
	const hold, move = 16.0, 7.0
	all := hold + move
	n := math.Floor(t / all)
	u := t/all - n
	i := (int(n)%len(round) + len(round)) % len(round)
	a, b := round[i], round[(i+1)%len(round)]
	k := max(0, min(1, (u*all-hold)/move))
	e := k * k * (3 - 2*k)
	return a + (b-a)*(0.1*u+0.9*e)
}

// waving: the rail is drawn again each second while 颜色 is 流动 (waveRail).
var waving atomic.Bool

// cachedRailTint mirrors Config.railTint() in memory so waveRail never reads app.json every second.
var cachedRailTint atomic.Value // string

func setRailTintCache(tint string) {
	cachedRailTint.Store(tint)
}

func railTintCached() string {
	if v, ok := cachedRailTint.Load().(string); ok && v != "" {
		return v
	}
	return "wave"
}

// invalidateRails triggers a repaint on open main windows without reloading app.json; returns false
// when no main windows are open.
func (u *ui) invalidateRails() bool {
	u.mu.Lock()
	ms := slices.Clone(u.mains)
	u.mu.Unlock()
	open := false
	for _, m := range ms {
		if m.win != nil {
			open = true
			m.win.Invalidate()
		}
	}
	return open
}

// waveRail draws the rails again each second while 颜色 is 流动, its hue drifting as the pages'.
func (u *ui) waveRail() {
	if !waving.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer waving.Store(false)
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for range t.C {
			if railTintCached() != "wave" {
				return
			}
			if !u.invalidateRails() {
				return
			}
		}
	}()
}

// railFrame is 头像框 (kumo #507): the rim round the Iridium shown, the theme's (white by day,
// black at night) or the tag colour chosen, as the theme has it.
func railFrame(r *railState) mui.Color {
	if t, ok := tagColors[r.frame]; ok {
		l := t[0]
		if r.pal.dark {
			l = t[1]
		}
		return mui.Oklch(l[0], l[1], l[2])
	}
	if hexColor.MatchString(r.frame) {
		return mui.Hex(r.frame)
	}
	if r.pal.dark {
		return mui.Hex("#000000")
	}
	return mui.Hex("#ffffff")
}

// inkTint: is tint 黑白, the default? The rail is then as it was, light by day and dark at night
// (kumo #542, after #516 had it black by day).
func inkTint(tint string) bool { return tint == "" || tint == "ink" || !validTint(tint) }

// lookPreview is a colour turned to on a page's wheel, 侧栏's or 头像框's, drawn on the rail as it
// is turned and kept nowhere (kumo #544): "" each, the one chosen (Config.RailTint, Config.FaceRim).
var lookPreview struct {
	sync.Mutex
	tint, frame string
}

// previewLook takes a page's ir:preview (what:colour; colour "": the wheel closed) and draws the
// rails again with it.
func (u *ui) previewLook(arg string) {
	what, c, _ := strings.Cut(arg, ":")
	if c != "" && !hexColor.MatchString(c) {
		return
	}
	lookPreview.Lock()
	switch what {
	case "rail":
		lookPreview.tint = c
	case "frame":
		lookPreview.frame = c
	}
	lookPreview.Unlock()
	u.railRefresh()
}

// previewed is tint and frame as the rail is to show them: a wheel's colour being turned, else
// the ones chosen.
func previewed(tint, frame string) (string, string) {
	lookPreview.Lock()
	defer lookPreview.Unlock()
	if lookPreview.tint != "" {
		tint = lookPreview.tint
	}
	if lookPreview.frame != "" {
		frame = lookPreview.frame
	}
	return tint, frame
}

// railGround is the rail's own ground in r's 颜色, the sheet's grip's colours (kumo #327, #490):
// --wave-a to --wave-deep along it (angle); 黑白, its own grey.
func railGround(el mui.Element, r *railState, angle float32) {
	if inkTint(r.tint) {
		return
	}
	from, to, _ := tintKey(r.tint, r.pal.dark, time.Now())
	el.Gradient(from.Over(r.pal.bg), to.Over(r.pal.bg), angle)
}

// body is the palette of what stands on the rail's ground (railGround): its glyphs, its round
// keys' fills, its line, in what stands on the grip's colours (--wave-on); its white cards (the
// picked keys, the Iridium shown), menus and tips keep r.pal, the pages'.
func (r *railState) body() railPalette {
	if inkTint(r.tint) {
		return r.pal
	}
	from, _, on := tintKey(r.tint, r.pal.dark, time.Now())
	b := r.pal
	b.bg = from.Over(r.pal.bg)
	b.ink, b.ink2, b.ink3 = on, on.Alpha(0.78), on.Alpha(0.55)
	b.fill, b.fill2, b.edge = on.Alpha(0.14), on.Alpha(0.22), on.Alpha(0.12)
	return b
}
