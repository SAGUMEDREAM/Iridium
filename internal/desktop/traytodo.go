package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"runtime"
	"strconv"
	"sync"
)

// The tray's 待办 (otae-c #1146, #1148): while something needs me at any of the Iridiums the app
// reads (each one's side: its 需要你 rows and its asks of no row, as the sidebar's 待办 key counts
// them): on macOS, the count is shown as a number next to the clean menu bar icon (no dot); on
// Windows and Linux, a dot is drawn on the tray icon and 待办 N appears in the tray panel/menu.

type trayTodoState struct {
	sync.Mutex
	n      int
	base   []byte // the tray's icon without the dot
	tmpl   bool   // base is a template: the dot its colour, tinted with it
	dotted bool   // the icon has the dot
	title  string // macOS status bar title (" N", "" when 0)
}

// trayTodoTitle formats the macOS menu bar title beside the icon when todo items exist.
func trayTodoTitle(n int) string {
	if n <= 0 {
		return ""
	}
	if n > 99 {
		return " 99+"
	}
	return " " + strconv.Itoa(n)
}

// apply records n and computes what tray visual update is needed (title on macOS, dotted icon elsewhere).
func (s *trayTodoState) apply(n int, mac, hasTray bool) (was int, setTitle *string, setIcon []byte, tmpl bool) {
	s.Lock()
	defer s.Unlock()
	was = s.n
	s.n = n
	if !hasTray {
		return was, nil, nil, false
	}
	if mac {
		want := trayTodoTitle(n)
		if s.title != want {
			s.title = want
			setTitle = &want
		}
		return was, setTitle, nil, false
	}
	on := n > 0
	if s.base != nil && s.dotted != on {
		s.dotted = on
		if on {
			return was, nil, dotted(s.base, s.tmpl), s.tmpl
		}
		return was, nil, s.base, s.tmpl
	}
	return was, nil, nil, false
}

// todoAmber is --need (web/src/styles.css), oklch(0.78 0.15 72).
var todoAmber = color.NRGBA{242, 166, 53, 255}

// todoN is the count as the tray has it now.
func (u *ui) todoN() int {
	u.todo.Lock()
	defer u.todo.Unlock()
	return u.todo.n
}

// todoCount is what needs me across the Iridiums the app reads.
func (u *ui) todoCount() int {
	u.side.Lock()
	defer u.side.Unlock()
	n := 0
	for _, s := range u.side.sides {
		n += s.Side.Asks
		for _, r := range s.Side.Needs {
			if r.Asked || r.Mine || r.At == "me" {
				n++
			}
		}
	}
	return n
}

// todoTell takes the count again: updates the macOS menu bar number or the non-macOS icon dot and
// redraws the tray menu/panel when the count changed.
func (u *ui) todoTell() {
	n := u.todoCount()
	u.mu.Lock()
	t := u.tray
	u.mu.Unlock()
	was, setTitle, setIcon, tmpl := u.todo.apply(n, runtime.GOOS == "darwin", t != nil)
	if setTitle != nil {
		t.SetTitle(*setTitle)
	}
	if setIcon != nil {
		_ = t.SetIcon(setIcon, tmpl)
	}
	if n != was {
		c, _ := loadConfig()
		u.drawMenu(c)
	}
}

// trayIconSet keeps the tray's icon as it was made (no dot, empty title): todoTell updates it.
func (u *ui) trayIconSet(icon []byte, tmpl bool) {
	u.todo.Lock()
	u.todo.base, u.todo.tmpl, u.todo.dotted, u.todo.title = icon, tmpl, false, ""
	u.todo.Unlock()
}

// dotted is icon (a PNG) with a dot at its top right, a ring cut out round it so that it stands
// apart from the mark: amber, or on a template (mono) opaque, the menu bar tinting it as the mark.
// icon as it is if it is no PNG.
func dotted(icon []byte, mono bool) []byte {
	src, err := png.Decode(bytes.NewReader(icon))
	if err != nil {
		return icon
	}
	b := src.Bounds()
	out := image.NewNRGBA(b)
	draw.Draw(out, b, src, b.Min, draw.Src)
	w := float64(b.Dx())
	r := w * 0.18   // the dot
	gap := w * 0.06 // the ring cut round it
	cx, cy := w-r-w*0.02, r+w*0.02
	ink := todoAmber
	if mono {
		ink = color.NRGBA{0, 0, 0, 255}
	}
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			px := out.NRGBAAt(b.Min.X+x, b.Min.Y+y)
			// Edges smoothed over a pixel: the dot's, then the ring's.
			dot := math.Max(0, math.Min(1, r-d+0.5))
			cut := math.Max(0, math.Min(1, r+gap-d+0.5))
			if cut == 0 {
				continue
			}
			a := float64(px.A) / 255 * (1 - cut)
			na := dot + a*(1-dot)
			if na == 0 {
				out.SetNRGBA(b.Min.X+x, b.Min.Y+y, color.NRGBA{})
				continue
			}
			mix := func(p, q uint8) uint8 { return uint8(math.Round((float64(q)*dot + float64(p)*a*(1-dot)) / na)) }
			out.SetNRGBA(b.Min.X+x, b.Min.Y+y, color.NRGBA{mix(px.R, ink.R), mix(px.G, ink.G), mix(px.B, ink.B), uint8(math.Round(na * 255))})
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, out) != nil {
		return icon
	}
	return buf.Bytes()
}

// openInbox opens the standalone Inbox/Favorites window at the Inbox view.
func (u *ui) openInbox() {
	u.openHub("inbox")
}
