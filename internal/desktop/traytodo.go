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

	"github.com/egoist/mygo"
)

// The rail counts all items waiting on this person even when the tray is hidden.
type trayTodoState struct {
	n int // protected by ui.mu

	// Only the main thread touches the native item and its drawing state.
	base         []byte
	badge        string
	dotted, dark bool
	title        string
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

// apply returns only the changes to the native item. A coloured dot needs a non-template
// image. Switch back to the original template as soon as the dot goes away.
func (s *trayTodoState) apply(n int, mac, dark bool) (setTitle *string, setIcon []byte, tmpl bool) {
	title := ""
	if mac && s.badge != "dot" && s.badge != "off" {
		title = trayTodoTitle(n)
	}
	if title != s.title {
		s.title = title
		setTitle = &title
	}
	on := n > 0 && (!mac || s.badge == "dot")
	if on != s.dotted || (on && mac && dark != s.dark) {
		s.dotted, s.dark = on, dark
		if on {
			return setTitle, dotted(s.base, mac, dark), false
		}
		return setTitle, s.base, mac
	}
	return setTitle, nil, false
}

// todoAmber is --need (web/src/styles.css), oklch(0.78 0.15 72).
var todoAmber = color.NRGBA{242, 166, 53, 255}

// todoN is the count as the tray has it now.
func (u *ui) todoN() int {
	u.mu.Lock()
	defer u.mu.Unlock()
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

// syncTray runs on the UI thread on startup and when the menu bar preferences change.
func (u *ui) syncTray(c Config) {
	mac := runtime.GOOS == "darwin"
	u.mu.Lock()
	t := u.tray
	if mac && c.HideMenuBarIcon {
		u.tray = nil
		u.mu.Unlock()
		if t != nil {
			t.Destroy()
		}
		return
	}
	u.mu.Unlock()
	if t == nil {
		path := "assets/tray.png"
		if mac {
			path = "assets/tray-mac.png"
		}
		icon, _ := assets.ReadFile(path)
		var err error
		t, err = mygo.NewTray(mygo.TrayOptions{ID: "iridium", Icon: icon, IconIsTemplate: mac, ToolTip: "Iridium"})
		if err != nil {
			appLog()("tray: %v", err)
			return
		}
		if runtime.GOOS != "linux" {
			t.OnClick(func() { u.trayClick(t, false) })
			t.OnRightClick(func() { u.trayClick(t, true) })
		}
		if mac {
			t.OnAppearanceChange(u.paintTray)
		}
		u.mu.Lock()
		u.tray = t
		u.todo = trayTodoState{n: u.todo.n, base: icon}
		u.mu.Unlock()
	}
	u.todo.badge = c.MenuBarBadge
	u.paintTray()
}

func (u *ui) paintTray() {
	u.mu.Lock()
	t, n := u.tray, u.todo.n
	u.mu.Unlock()
	if t == nil {
		return
	}
	mac := runtime.GOOS == "darwin"
	title, icon, tmpl := u.todo.apply(n, mac, mac && u.todo.badge == "dot" && t.Dark())
	if title != nil {
		t.SetTitle(*title)
	}
	if icon != nil {
		_ = t.SetIcon(icon, tmpl)
	}
}

func (u *ui) todoTell() {
	n := u.todoCount()
	u.mu.Lock()
	changed := n != u.todo.n && u.tray != nil
	u.todo.n = n
	u.mu.Unlock()
	if !changed {
		return
	}
	mygo.RunOnMain(u.paintTray)
	if runtime.GOOS != "darwin" {
		c, _ := loadConfig()
		u.drawMenu(c)
	}
}

// dotted cuts a transparent ring around the dot. On macOS tint the mark to match
// the menu bar itself, which can differ from the app's colour scheme.
func dotted(icon []byte, mac, dark bool) []byte {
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
	if mac {
		ink = color.NRGBA{255, 59, 48, 255}
		foreground := color.Black
		if dark {
			foreground = color.White
		}
		draw.DrawMask(out, b, image.NewUniform(foreground), image.Point{}, src, b.Min, draw.Src)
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
