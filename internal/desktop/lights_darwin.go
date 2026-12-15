package desktop

import (
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// A Mac's own three buttons (close, minimise, zoom) as winChrome has them: shown or hidden, at the
// window's top left or its top right. mygo has them shown or hidden, and where, as the window is
// made only, and lays them out again at its top left as the window resizes, leaves full screen,
// takes a title: at the right they are put back there in each frame drawn (mainWin.drawIn).

type (
	nsPoint struct{ X, Y float64 }
	nsSize  struct{ W, H float64 }
	nsRect  struct {
		Origin nsPoint
		Size   nsSize
	}
)

var (
	msgOnce      sync.Once
	msgRect      func(objc.ID, objc.SEL) nsRect
	msgSetOrigin func(objc.ID, objc.SEL, nsPoint)
)

// msgs are objc_msgSend for a rect returned and a point given; false: not had.
func msgs() bool {
	msgOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			return
		}
		send, err := purego.Dlsym(lib, "objc_msgSend")
		if err != nil {
			return
		}
		// A rect (32 bytes) comes back through objc_msgSend_stret on amd64.
		stret := send
		if runtime.GOARCH == "amd64" {
			if stret, err = purego.Dlsym(lib, "objc_msgSend_stret"); err != nil {
				return
			}
		}
		purego.RegisterFunc(&msgRect, stret)
		purego.RegisterFunc(&msgSetOrigin, send)
	})
	return msgRect != nil && msgSetOrigin != nil
}

// lightsOf are the window's (an NSWindow) three buttons; nil: not there.
func lightsOf(win uintptr) []objc.ID {
	w := objc.ID(win)
	if w == 0 {
		return nil
	}
	sel := objc.RegisterName("standardWindowButton:")
	var bs []objc.ID
	for i := range 3 {
		b := w.Send(sel, uintptr(i))
		if b == 0 {
			return nil
		}
		bs = append(bs, b)
	}
	return bs
}

// showLights shows the first n of the window's own buttons and hides the rest (main thread).
func showLights(win uintptr, n int) {
	hidden := objc.RegisterName("setHidden:")
	for i, b := range lightsOf(win) {
		b.Send(hidden, i >= n)
	}
}

// lightsSpan is the window's own three buttons' width, the close button's left to the zoom
// button's right, wherever they are; 0: not there.
func lightsSpan(win uintptr) float32 {
	bs := lightsOf(win)
	if bs == nil || !msgs() {
		return 0
	}
	frame := objc.RegisterName("frame")
	c, z := msgRect(bs[0], frame), msgRect(bs[2], frame)
	return float32(z.Origin.X + z.Size.W - c.Origin.X)
}

// placeLights puts the window's own buttons x from its left edge (the close button's frame), or,
// right, x from its right edge (the zoom button's), keeping their height and the room between
// them (main thread).
func placeLights(win uintptr, x float64, right bool) {
	bs := lightsOf(win)
	if bs == nil || !msgs() {
		return
	}
	frame := objc.RegisterName("frame")
	c, mini, z := msgRect(bs[0], frame), msgRect(bs[1], frame), msgRect(bs[2], frame)
	gap := mini.Origin.X - c.Origin.X
	if gap <= 0 {
		gap = 20
	}
	if right {
		// Their bar (the close button's view) is as wide as the window.
		bar := msgRect(bs[0].Send(objc.RegisterName("superview")), frame)
		x = bar.Size.W - x - (2*gap + z.Size.W)
	}
	set := objc.RegisterName("setFrameOrigin:")
	for i, b := range bs {
		msgSetOrigin(b, set, nsPoint{x + float64(i)*gap, c.Origin.Y})
	}
}
