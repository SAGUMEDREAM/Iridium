package desktop

import "github.com/ebitengine/purego/objc"

// A Mac's own three buttons (close, minimise, zoom) as winChrome has them: shown or hidden, where
// the system has them (mainWin.drawIn).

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

