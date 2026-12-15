package desktop

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// showLights shows the first n of w's own three buttons (close, minimise, zoom) and hides the rest
// (winChrome; main thread). mygo has them shown or hidden as the window is made only.
func showLights(w *mygo.Window, n int) {
	win := objc.ID(w.NativeHandle())
	if win == 0 {
		return
	}
	button, hidden := objc.RegisterName("standardWindowButton:"), objc.RegisterName("setHidden:")
	for i := 0; i < 3; i++ {
		if b := win.Send(button, uintptr(i)); b != 0 {
			b.Send(hidden, i >= n)
		}
	}
}
