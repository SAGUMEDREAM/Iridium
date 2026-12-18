package desktop

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	mui "github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"github.com/kumoSleeping/iridium/internal/axnotice"
	"github.com/kumoSleeping/iridium/internal/macapp"
)

// Minimal monochrome accessibility figure matching web Lucide stroke weight (1.6).
var iconAccessibility = mui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9.5"/><circle cx="12" cy="7.6" r="1.15" fill="currentColor" stroke="none"/><path d="M7.6 10.7c1.45.45 2.9.68 4.4.68s2.95-.23 4.4-.68"/><path d="M12 11.4v2.9"/><path d="M9.6 17.7 12 14.3l2.4 3.4"/></svg>`))

// Ask about this process, not a helper or a previous build with the same name.
// AXIsProcessTrusted does not request access or display a system prompt.
var accessibilityCheck = sync.OnceValue(func() func() bool {
	lib, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	sym, err := purego.Dlsym(lib, "AXIsProcessTrusted")
	if err != nil {
		return nil
	}
	var check func() bool
	purego.RegisterFunc(&check, sym)
	return check
})

func openAccessibilitySettings() {
	if err := mygo.Shell.OpenExternal("x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"); err != nil {
		mygo.Dialog.Message(mygo.MessageOptions{Title: say("辅助功能授权"), Message: say("请前往「系统设置 → 隐私与安全性 → 辅助功能」。")})
	}
}

// forgetAccess drops what the system kept of Iridium's Accessibility access: kept for another
// build, its code requirement no longer matched, it stays in the list, switched on or off, and a
// drag onto it changes nothing (tccd: "Failed to match existing code requirement"; kumo #379).
// Dropped, the next drag adds it anew for this build.
func forgetAccess() { _ = exec.Command("tccutil", "reset", "Accessibility", macapp.ID).Run() }

func scaleIcon(src image.Image, size int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

// The menu click and window callbacks run on the main thread.
var accessibilityWindow *mygo.Window

// A failed agent command can come from the local daemon or a joined executor.
// Only the explicit menu/settings action opens System Settings or takes focus.
func watchAccessibility() func() {
	check := accessibilityCheck()
	exe, _ := os.Executable()
	if check == nil || macapp.Of(exe) == "" {
		return func() {}
	}
	var dismissed time.Time
	return axnotice.Listen(func() {
		mygo.RunOnMain(func() {
			if accessibilityWindow != nil || time.Since(dismissed) < time.Minute || check() {
				return
			}
			openAccessPanel(false, func() { dismissed = time.Now() })
		})
	})
}

func showAccessibility() { mygo.RunOnMain(func() { openAccessPanel(true, nil) }) }

func tccGranted() bool {
	if check := accessibilityCheck(); check != nil {
		return check()
	}
	return true
}

func openAccessPanel(manual bool, onClose func()) {
	if accessibilityWindow != nil {
		accessibilityWindow.Show()
		accessibilityWindow.Focus()
		openAccessibilitySettings()
		return
	}
	exe, _ := os.Executable()
	app := macapp.Of(exe)
	files, err := transfer.FileData(app)
	if err != nil {
		mygo.Dialog.Message(mygo.MessageOptions{Title: say("辅助功能授权"), Message: say("请从 Iridium.app 启动后再授权。")})
		return
	}
	icon, err := png.Decode(bytes.NewReader(macapp.Icon))
	if err != nil {
		mygo.Shell.ShowItemInFolder(app)
		openAccessibilitySettings()
		return
	}
	// Render native drag preview at 1:1 DIPs (transfer.DragOptions).
	preview := scaleIcon(icon, 64)
	cfg, _ := loadConfig()
	pal := railDay
	if railDark(cfg) {
		pal = railNight
	}
	check := accessibilityCheck()
	if check != nil && !check() {
		forgetAccess()
	}
	panel := &accessPanel{
		app:          app,
		files:        files,
		preview:      preview,
		pal:          pal,
		trusted:      check != nil && check(),
		openSettings: openAccessibilitySettings,
		showInFinder: func() { mygo.Shell.ShowItemInFolder(app) },
	}
	area := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	const width, height = 308, 278
	// The system's own buttons, as the main window has them (kumo #367).
	w := mygo.NewWindow(lit(mygo.WindowOptions{
		Title: say("辅助功能授权"), AlwaysOnTop: true,
		DisableResize: true, DisableMaximize: true, DisableMinimize: true, DisableFullScreen: true,
		Width: width, Height: height, UseContentSize: true,
		X: area.X + 24, Y: area.Y + max(0, (area.Height-height)/2),
		Content: mui.View(panel.draw),
	}))
	panel.dragOver = func(r mui.Rect) bool {
		// AppKit tracks the native file drag outside the usual hover events.
		point := mygo.Screen.CursorScreenPoint()
		bounds := w.ContentBounds()
		return r.Contains(float32(point.X-bounds.X), float32(point.Y-bounds.Y))
	}
	panel.close = func() { w.Close() }
	panel.invalidate = func() { w.Invalidate() }
	panel.onDragDone = func(res transfer.Result) {
		if !res.Canceled && check != nil {
			if current := check(); current != panel.trusted {
				panel.trusted = current
			}
			// Dropped and still not trusted a moment later: said so (kumo #367), and what the
			// system kept dropped again, for the next drag to take.
			if !panel.trusted {
				time.AfterFunc(4*time.Second, func() {
					if check() {
						return
					}
					forgetAccess()
					w.Update(func() { panel.failed = !panel.trusted })
				})
			}
		}
		w.Invalidate()
	}
	accessibilityWindow = w
	closed := make(chan struct{})
	w.OnClosed(func() {
		accessibilityWindow = nil
		if onClose != nil {
			onClose()
		}
		close(closed)
	})
	if check != nil {
		go func(last bool) {
			t := time.NewTicker(time.Second)
			defer t.Stop()
			for {
				select {
				case <-closed:
					return
				case <-t.C:
					if current := check(); current != last {
						last = current
						w.Update(func() { panel.trusted = current })
					}
				}
			}
		}(panel.trusted)
	}
	if manual {
		w.Show()
		openAccessibilitySettings()
	} else {
		w.ShowInactive()
	}
}

type accessPanel struct {
	app          string
	files        transfer.Data
	preview      image.Image
	pal          railPalette
	trusted      bool
	failed       bool // dropped, and not trusted after it
	dragging     bool
	dragOver     func(mui.Rect) bool
	close        func()
	openSettings func()
	showInFinder func()
	invalidate   func()
	onDragDone   func(transfer.Result)
}

func (a *accessPanel) draw(c *mui.Context) {
	p := a.pal
	c.SetTheme(p.theme())

	root := mui.Column(c).Fill().Background(p.paper).Padding(26, 22, 16, 22).AlignItems(mui.Center).TextColor(p.ink).DragWindow()
	if root.Shortcut(0, mui.KeyEscape) || root.Shortcut(mui.Super, mui.KeyW) {
		if a.close != nil {
			a.close()
		}
	}
	root.Children(func() {
		// Hero stage: fixed 112px height so waiting -> granted never shifts the layout.
		hint := false
		if a.trusted {
			a.drawGrantedHero(c, p)
		} else {
			hint = a.drawDragHero(c, p)
		}

		title := say("拖入辅助功能")
		if a.trusted {
			title = say("已获辅助功能授权")
		}
		mui.Text(c, title).Margin(12, 0, 0, 0).FontSize(16).Bold().TextColor(p.ink).SingleLine()

		if hint {
			mui.Text(c, say("请将 Iridium 拖入真实的系统设置的“辅助功能”列表")).FontSize(10.5).TextColor(p.ink2).SingleLine()
		} else if a.failed && !a.trusted {
			mui.Text(c, say("未生效，请再拖入一次")).FontSize(10.5).TextColor(p.err).SingleLine()
		}
		mui.Spacer(c).Grow(1)

		// Footer: Iridium Choice pair (left plain ink-3, right lifted white card) + quiet `also` link.
		if a.trusted {
			a.drawLiftedKey(c.Key("done"), say("完成"), p, true, func() {
				if a.close != nil {
					a.close()
				}
			})
			a.drawQuietLink(c.Key("also-open"), say("打开系统设置"), p, func() {
				if a.openSettings != nil {
					go a.openSettings()
				}
			})
		} else {
			mui.Row(c).FillWidth().Gap(10).AlignItems(mui.Center).Children(func() {
				a.drawPlainKey(c.Key("close"), say("关闭"), p, func() {
					if a.close != nil {
						a.close()
					}
				})
				a.drawLiftedKey(c.Key("open"), say("打开系统设置"), p, false, func() {
					if a.openSettings != nil {
						go a.openSettings()
					}
				})
			})
			a.drawQuietLink(c.Key("also-finder"), say("在访达中显示"), p, func() {
				if a.showInFinder != nil {
					go a.showInFinder()
				}
			})
		}
	})
}

func (a *accessPanel) drawDragHero(c *mui.Context, p railPalette) bool {
	hint := false
	mui.Row(c.Key("hero-drag")).FillWidth().Height(112).AlignItems(mui.Center).Justify(mui.Center).Children(func() {
		// Left: lifted draggable Iridium.app tile.
		tile := mui.Column(c.Key("drag-tile")).Size(76, 76).Radius(20).AlignItems(mui.Center).Justify(mui.Center).Cursor(mui.CursorGrab)
		railPickedSurface(tile, p)
		hoverTarget := float32(0)
		if tile.Hovered() && !a.dragging {
			hoverTarget = 1
		}
		lift := tile.Spring("lift", hoverTarget)
		if lift > 0.001 {
			tile.Translate(0, -2.5*lift).Scale(1+0.03*lift, 1+0.03*lift)
			hoverShadow := mui.RGBA(0, 0, 0, 0.09*lift)
			if p.dark {
				hoverShadow = mui.RGBA(0, 0, 0, 0.42*lift)
			}
			tile.Shadow(0, 6, 18, -2, hoverShadow)
		}
		if a.dragging {
			tile.Opacity(0.42)
		}
		tile.DragDataFrom(func() transfer.Data {
			a.dragging = true
			if a.invalidate != nil {
				a.invalidate()
			}
			return a.files
		}, transfer.DragOptions{
			Operations: transfer.Copy,
			Preview:    a.preview,
			Hotspot:    image.Pt(32, 32),
			Done: func(res transfer.Result) {
				a.dragging = false
				if a.onDragDone != nil {
					a.onDragDone(res)
				}
			},
		})
		tile.Children(func() {
			mui.Icon(c, irLetters).Size(54, 54).TextColor(p.ink)
		})

		// Middle: gliding monochrome dots + right chevron communicating drag direction without prose.
		trail := mui.Box(c.Key("trail")).Size(56, 76)
		phase := trail.Loop("glide", 1800*time.Millisecond, mui.Linear)
		trail.Draw(func(pt *mui.Painter, r mui.Rect) {
			cy := r.Y + r.H/2
			// Wave sweeps left-to-right; offset at phase=0 keeps the chevron crisp on static captures.
			wave := func(pos float32) float32 {
				d := float32(math.Mod(float64(pos-(phase+0.68)+2), 1))
				if d > 0.5 {
					d = 1 - d
				}
				return 0.16 + 0.38*float32(math.Exp(-float64(d*d)*18))
			}
			dotXs := []float32{r.X + 11, r.X + 20, r.X + 29}
			for i, cx := range dotXs {
				alpha := wave(float32(i) * 0.25)
				pt.Fill(mui.Rect{X: cx - 1.5, Y: cy - 1.5, W: 3, H: 3}, p.ink.Alpha(alpha), 1.5)
			}
			var chev mui.Path
			tipX := r.X + 44
			chev.MoveTo(tipX-4.5, cy-4.5).LineTo(tipX, cy).LineTo(tipX-4.5, cy+4.5)
			pt.StrokePath(&chev, 1.6, p.ink.Alpha(wave(0.85)))
		})

		// Right: recessed dashed Accessibility destination silhouette.
		slot := mui.Column(c.Key("target")).Size(76, 76).Radius(20).AlignItems(mui.Center).Justify(mui.Center).Cursor(mui.CursorPointer)
		hint = a.dragging && a.dragOver != nil && a.dragOver(slot.Bounds())
		slotHover := slot.Hovered() || hint
		slot.Draw(func(pt *mui.Painter, r mui.Rect) {
			alpha := float32(0.18)
			if p.dark {
				alpha = 0.24
			}
			if a.dragging || slotHover {
				alpha += 0.12
			}
			pt.StrokeDashed(mui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, p.ink.Alpha(alpha), 19, 1.25)
		})
		slot.Children(func() {
			col := p.ink3
			if slotHover || a.dragging {
				col = p.ink2
			}
			mui.Icon(c, iconAccessibility).Size(28, 28).TextColor(col)
		})
		if slot.Clicked() && a.openSettings != nil {
			go a.openSettings()
		}
	})
	return hint
}

func (a *accessPanel) drawGrantedHero(c *mui.Context, p railPalette) {
	stage := mui.Column(c.Key("hero-granted")).FillWidth().Height(112).AlignItems(mui.Center).Justify(mui.Center)
	// Hairline monotone curve and soft ink halo homologous to web/src/welcome.tsx StartPage.
	stage.Draw(func(pt *mui.Painter, r mui.Rect) {
		haloAlpha := float32(0.07)
		if p.dark {
			haloAlpha = 0.11
		}
		pt.FillRadialGradient(r, mui.RadialGradient{
			Radius: min(r.W, r.H) * 0.48,
			Stops: []mui.GradientStop{
				{Color: p.ink.Alpha(haloAlpha), At: 0},
				{Color: p.ink.Alpha(0), At: 1},
			},
		}, 0)
		sx, sy := r.W/320, r.H/96
		px := func(x float32) float32 { return r.X + x*sx }
		py := func(y float32) float32 { return r.Y + y*sy }
		var curve mui.Path
		curve.MoveTo(px(8), py(68)).
			CubeTo(px(58), py(68), px(76), py(58), px(112), py(52)).
			CubeTo(px(136), py(48), px(146), py(48), px(160), py(48)).
			CubeTo(px(174), py(48), px(186), py(44), px(212), py(36)).
			CubeTo(px(244), py(26), px(272), py(28), px(312), py(24))
		pt.StrokePathGradient(&curve, 1.4, mui.LinearGradient{
			Angle: 90,
			Stops: []mui.GradientStop{
				{Color: p.ink.Alpha(0), At: 0},
				{Color: p.ink.Alpha(0.16), At: 0.22},
				{Color: p.ink.Alpha(0.28), At: 0.50},
				{Color: p.ink.Alpha(0.16), At: 0.78},
				{Color: p.ink.Alpha(0), At: 1},
			},
		})
	})
	stage.Children(func() {
		wrap := mui.Box(c).Size(76, 76)
		wrap.Children(func() {
			tile := mui.Column(c).Size(76, 76).Radius(20).AlignItems(mui.Center).Justify(mui.Center)
			railPickedSurface(tile, p)
			tile.Children(func() {
				mui.Icon(c, irLetters).Size(54, 54).TextColor(p.ink)
			})
			mui.Column(c).Absolute().Right(-5).Bottom(-5).Size(26, 26).Radius(13).
				Background(p.paper).AlignItems(mui.Center).Justify(mui.Center).Children(func() {
				mui.Column(c).Size(21, 21).Radius(10.5).Background(p.plus).
					AlignItems(mui.Center).Justify(mui.Center).Children(func() {
					mui.Icon(c, iconTrayCheck).Size(11.5, 11.5).TextColor(mui.Hex("#ffffff"))
				})
			})
		})
	})
}

func (a *accessPanel) drawLiftedKey(c *mui.Context, label string, p railPalette, full bool, run func()) {
	b := mui.ButtonBase(c).Height(40).PaddingX(14).Radius(12).Center().Label(label).Cursor(mui.CursorPointer)
	if full {
		b.FillWidth()
	} else {
		b.Grow(1).Shrink(0)
	}
	railPickedSurface(b, p)
	hover := float32(0)
	if b.Hovered() {
		hover = 1
	}
	lift := b.Spring("lift", hover)
	if lift > 0.001 {
		b.Translate(0, -1*lift)
	}
	b.Children(func() {
		mui.Text(c, label).FontSize(13).Bold().TextColor(p.ink).NoWrap()
	})
	if b.Clicked() && run != nil {
		run()
	}
}

func (a *accessPanel) drawPlainKey(c *mui.Context, label string, p railPalette, run func()) {
	b := mui.ButtonBase(c).Height(40).PaddingX(10).Grow(1).Radius(12).Center().Label(label).Cursor(mui.CursorPointer)
	col := p.ink3
	if b.Hovered() {
		col = p.ink2
	}
	b.Children(func() {
		mui.Text(c, label).FontSize(13).TextColor(col).NoWrap()
	})
	if b.Clicked() && run != nil {
		run()
	}
}

func (a *accessPanel) drawQuietLink(c *mui.Context, label string, p railPalette, run func()) {
	b := mui.ButtonBase(c).Height(22).Margin(8, 0, 0, 0).PaddingX(8).Radius(6).Center().Label(label).Cursor(mui.CursorPointer)
	col := p.ink3
	if b.Hovered() {
		col = p.ink2
	}
	b.Children(func() {
		mui.Text(c, label).FontSize(11.5).TextColor(col).SingleLine()
	})
	if b.Clicked() && run != nil {
		run()
	}
}
