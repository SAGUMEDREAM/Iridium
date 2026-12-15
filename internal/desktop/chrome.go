package desktop

import (
	"fmt"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"
)

// The windows' frame (kumo, 2026-11-22): no title bar on any system. The window's keys are drawn
// by the page itself at its top right, its top bar's icon keys (web/src/winkey.tsx, the picker's
// in web/src/appwin). Three: minimise (QGI and kumo, 2026-11-23), full screen (a Mac's own, its
// green button's; Windows' maximise), close. On a Mac the main window's keys are the system's own
// three, at its top left over the rail, as QQ's (kumo, 2026-12-15: lit); the other windows' are
// hidden there.
// The page's top bar drags the window (chromeJS); on Windows and Linux, where the window has no
// frame of its own, mygo resizes it from its edges.

// bare is o with no title bar: on a Mac a titled window whose bar and buttons are hidden (a
// frameless one misbehaved there: docs/app.md "窗口框架"), elsewhere a frameless one, the
// system's shadow and snapping kept.
func bare(o mygo.WindowOptions) mygo.WindowOptions { return bareOn(runtime.GOOS, o) }

func bareOn(goos string, o mygo.WindowOptions) mygo.WindowOptions {
	if goos == "darwin" {
		o.TitleBarStyle = mygo.TitleBarHidden
		o.HideWindowButtons = true
	} else {
		o.Frameless = true
	}
	return o
}

// lit is o as bare has it, but on a Mac with the system's own three buttons shown at its top left,
// over the rail: the windows with a rail's (kumo, 2026-12-15, as QQ's). They sit across the
// rail's width as far from either side as a title bar has them from the window's edge (7 to the
// close button's frame), 16 down (a page's top bar's middle, a rail's at the top's); the rail's
// first Iridium below them (railView). Hidden, or close alone, as winChrome has them.
func lit(o mygo.WindowOptions) mygo.WindowOptions { return litOn(runtime.GOOS, o) }

// lightsX is the close button's frame from the window's left edge, as lit has it (7), and its
// zoom button's from the right as they stand there.
var lightsX = float64(int(railWidth(runtime.GOOS)-54) / 2)

func litOn(goos string, o mygo.WindowOptions) mygo.WindowOptions {
	o = bareOn(goos, o)
	if goos == "darwin" {
		o.HideWindowButtons = false
		// The three buttons' frames: 14 wide, 20 apart, 54 from the close's left to the zoom's right.
		o.TrafficLightPosition = &mygo.Point{X: int(railWidth(goos)-54) / 2, Y: 16} // lightsX
	}
	return o
}

// winChrome is where a window's keys are, as its rail is (kumo #185): as the system has them (a
// Mac's own three at its top left, over the rail; elsewhere the page's at its top right), but in
// the portrait layout with the rail at the left or the right, at the other side from the rail
// (rail at the left: a Mac's own moved to the window's top right, elsewhere the page's there; at
// the right: the page's at the left, a Mac's own as they are). The rail hidden, the key that brings it back is at the window's
// top left; at the top and hidden in the portrait layout, the window's top has that key and close
// alone.
type winChrome struct {
	Lights   int    // a Mac's own buttons shown: 3, 1 (close alone), 0
	OverPage bool   // they stand over the page, not over the rail
	Right    bool   // they stand at the window's top right (over the page)
	Keys     string // the page's own: right, left, close (close alone, at the right), "" none
	Expand   bool   // the rail hidden: the key bringing it back, at the window's top left
}

// chromeFor is the window's keys on goos with its rail at at (left, right, top), hidden or not,
// the page in the portrait layout (web/src/ui.tsx PHONE) or not.
func chromeFor(goos, at string, hidden, portrait bool) winChrome {
	mac := goos == "darwin"
	if portrait && at == "top" && hidden {
		if mac {
			return winChrome{Lights: 1, OverPage: true, Expand: true}
		}
		return winChrome{Keys: "close", Expand: true}
	}
	side := "" // the system's
	if portrait && at == "left" {
		side = "right"
	} else if portrait && at == "right" {
		side = "left"
	}
	ch := winChrome{Expand: hidden}
	switch {
	case mac && side == "right":
		ch.Lights, ch.OverPage, ch.Right = 3, true, true
	case mac:
		ch.Lights, ch.OverPage = 3, hidden || at == "right"
	case side == "left":
		ch.Keys = "left"
	default:
		ch.Keys = "right"
	}
	return ch
}

// portrait: is a page w by h (CSS pixels) in the portrait layout (web/src/ui.tsx PHONE: at most
// 519 wide, or 767 and no wider than 4/5 of its height)?
func portrait(w, h float32) bool {
	return w <= 519 || w <= 767 && h > 0 && w/h <= 0.8
}

// lightsRoom is what a Mac's own n buttons take at a window's top left, b its title bar's room
// (all three's): from the window's edge to the last one's right, and as much again after it.
func lightsRoom(n int, b mui.TitleBar) float32 {
	switch {
	case b.Left <= 0 || n == 0: // full screen: none
		return 0
	case n == 1:
		return b.Left - 40 + 7
	default:
		return b.Left + 7
	}
}

// pageChrome is what a page is told of its window's keys: where its own go (keys: right, left,
// close, "" none) and the room at its top bar's left end and right end the window's own take over
// it (inset, right; CSS pixels).
type pageChrome struct {
	Keys  string  `json:"keys"`
	Inset float32 `json:"inset"`
	Right float32 `json:"right"`
}

// tellChrome tells p its window's keys as they are now (pageChrome), if it is in a window with a
// rail.
func (u *ui) tellChrome(p *mygo.Page) {
	if p == nil {
		return
	}
	m := u.mainOf(p.Window())
	if m == nil {
		return
	}
	m.toldMu.Lock()
	ch, ok := m.told, m.toldAny
	m.toldMu.Unlock()
	if ok {
		reply(p, map[string]any{"chrome": ch})
	}
}

// setChrome keeps ch as m's pages' (main thread), and tells them if it changed.
func (u *ui) setChrome(m *mainWin, ch pageChrome) {
	m.toldMu.Lock()
	same := m.toldAny && m.told == ch
	m.told, m.toldAny = ch, true
	m.toldMu.Unlock()
	if same || m.win == nil {
		return
	}
	go func() {
		for _, p := range u.pagesIn(m.win) {
			reply(p, map[string]any{"chrome": ch})
		}
	}()
}

// winKey is a window key pressed in a page: min, full (a Mac's full screen), max
// (maximised or back), close, reload. The keys are the window's the page is in.
func (u *ui) winKey(p *mygo.Page, key string) {
	if p == nil || p.Window() == nil {
		return
	}
	w, name := p.Window(), u.nameOf(p)
	switch key {
	case "min":
		w.Minimize()
	case "max":
		w.ToggleMaximize()
	case "full":
		w.ToggleFullScreen()
	case "close":
		appLog()("window %q closed by its page's key", name)
		if name != "ask" {
			w.Close()
		}
	case "reload":
		u.reload(p)
	}
}

// followMax tells the pages in w (pages: those there now) whether w is full screen (a Mac) or
// maximised, as it changes: their key is drawn as it is.
func followMax(w *mygo.Window, pages func() []*mygo.Page) {
	tell := func() {
		go func() {
			full := w.IsMaximized()
			if runtime.GOOS == "darwin" {
				full = w.IsFullScreen()
			}
			for _, p := range pages() {
				reply(p, map[string]any{"max": full})
			}
		}()
	}
	w.OnMaximize(tell)
	w.OnUnmaximize(tell)
	w.OnRestore(tell)
	w.OnEnterFullScreen(tell)
	w.OnLeaveFullScreen(tell)
}

// reload loads the page in w again (⌘R, Ctrl+R, F5; kumo, 2026-11-22).
func (u *ui) reload(p *mygo.Page) {
	if p != nil && u.nameOf(p) != "ask" {
		appLog()("reload %q", u.nameOf(p))
		go p.Reload()
	}
}

// closePage is ⌘W, Ctrl+W (kumo, 2026-11-22): the page in front shut, not the window; only from
// the page's first one (nothing open) the window. The page says which (appkey.tsx closePage); one
// that cannot (not loaded yet, a login page) closes the window. Pages from before v0.2.53 had no
// __irClosePage and were taken back to their first page by the address; none is left.
func (u *ui) closePage(p *mygo.Page) {
	if p == nil {
		return
	}
	switch u.nameOf(p) {
	case homeName:
		// The app's own page: back to the Iridium shown before, else the window closes.
		m := u.mainOf(p.Window())
		go func() {
			c, _ := loadConfig()
			u.mu.Lock()
			here := m != nil && m.panes[c.current()] != nil
			u.mu.Unlock()
			switch {
			case here:
				u.showServerIn(m, c.current(), "", nil)
			case m != nil:
				m.win.Close()
			}
		}()
		return
	case hubName:
		if p.Window() != nil {
			go p.Window().Close()
		}
		return
	case "ask", "":
		return
	}
	go func() {
		v, err := p.Eval(`if(window.__irClosePage){window.__irClosePage();return "page"}
window._wails.invoke("ir:win:close");return "window"`)
		appLog()("close page in %q: %v %v", u.nameOf(p), v, err)
	}()
}

// retitle names address's windows here (Server.Title; "": Iridium), the app's own name for it.
func (u *ui) retitle(address, title string) {
	title = strings.TrimSpace(strings.Join(strings.Fields(title), " "))
	if utf8.RuneCountInString(title) > 40 {
		title = string([]rune(title)[:40])
	}
	if _, err := updateConfig(func(c *Config) {
		if s := c.server(address); s != nil {
			s.Title = title
		}
	}); err != nil {
		return
	}
	u.mu.Lock()
	var ws []*mygo.Window
	for _, p := range u.panes {
		if u.shows[p.name] == address {
			ws = append(ws, p.win)
		}
	}
	u.mu.Unlock()
	for _, w := range ws {
		w.SetTitle(windowTitle(title))
	}
	u.redraw()
}

// windowTitle is a window's title: its Iridium's name here, else Iridium.
func windowTitle(title string) string {
	if title == "" {
		return "Iridium"
	}
	return title
}

// chromeJS is put in every page a window shows: its top bar drags the window (mygo's --app-region;
// a double click there does as the system's title bar does). The top bar is what the page marks
// data-app-drag (the keys, fields and links in it excepted). A page that draws no window keys of
// its own (data-win-keys; an Iridium from before) gets a strip of its own above it instead, which
// drags the window, the keys at its right, the page moved down under it: nothing of the page is
// covered (kumo, 2026-11-23: keys laid over the page's own top right hid its app key). Only once
// the page has been drawn without keys for a few seconds: a page still starting, its keys a
// moment away, had the strip come and go over it (kumo, 2026-11-24).
var chromeJS = css(`[data-app-drag]{--app-region:drag}`) + fmt.Sprintf(`(function(){
var mac=%t,H=32,miss=0;
function inv(m){var w=window._wails;if(w&&w.invoke)w.invoke(m)}
function plain(){var have=document.querySelector("[data-win-keys]:not([data-win-keys=app])"),ours=document.getElementById("ir-strip");
if(have){miss=0;if(ours){ours.remove();document.documentElement.style.removeProperty("--ir-strip")}return}
if(ours||!document.body||!document.getElementById("root")||!document.getElementById("root").children.length){miss=0;return}
if(++miss<4)return;
var d=document.createElement("div");d.id="ir-strip";d.setAttribute("data-app-drag","");
d.style.cssText="position:fixed;top:0;left:0;right:0;height:"+H+"px;z-index:2147483647;display:flex;justify-content:flex-end;align-items:center;gap:2px;padding-right:6px;box-sizing:border-box;background:Canvas;color:CanvasText";
var k=document.createElement("span");k.setAttribute("data-win-keys","app");k.style.cssText="display:flex;gap:2px";
[["min","\u2013"],[mac?"full":"max",mac?"\u2922":"\u25a1"],["close","\u2715"]].forEach(function(x){var b=document.createElement("button");b.type="button";b.setAttribute("aria-label",x[0]);b.textContent=x[1];
b.style.cssText="width:28px;height:24px;border-radius:6px;border:0;padding:0;cursor:default;background:none;color:inherit;opacity:.6;font:13px system-ui";b.onclick=function(){inv("ir:win:"+x[0])};k.appendChild(b)});
d.appendChild(k);document.body.appendChild(d);document.documentElement.style.setProperty("--ir-strip",H+"px")}
setInterval(plain,1000);
})();
`, runtime.GOOS == "darwin") + css(`#root{box-sizing:border-box;padding-top:var(--ir-strip,0px)}`)
