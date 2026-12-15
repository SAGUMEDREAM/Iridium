package desktop

import (
	"github.com/egoist/mygo"
)

// The app's windows on the screens: one left where no screen is any more is brought back.

// onScreen: is enough of r on a screen there now to take hold of it (its top strip, which drags
// it: 120 by 40 points of it)? A zero place (X and Y 0) is mygo's centred, always on one.
func onScreen(r mygo.Rectangle) bool {
	if r.X == 0 && r.Y == 0 {
		return true
	}
	top := mygo.Rectangle{X: r.X, Y: r.Y, Width: r.Width, Height: 40}
	for _, d := range mygo.Screen.Displays() {
		wa := d.WorkArea
		w := min(top.X+top.Width, wa.X+wa.Width) - max(top.X, wa.X)
		h := min(top.Y+top.Height, wa.Y+wa.Height) - max(top.Y, wa.Y)
		if w >= 120 && h >= 20 {
			return true
		}
	}
	return false
}

// keepOnScreen brings back every window of the app left off the screens there now: as the
// screens change (one taken away), and as the app starts.
func (u *ui) keepOnScreen() {
	u.mu.Lock()
	ws := append([]*mygo.Window(nil), u.wins...)
	u.mu.Unlock()
	wa := mygo.Screen.PrimaryDisplay().WorkArea
	for _, w := range ws {
		r := w.Bounds()
		if onScreen(r) || wa.Width == 0 {
			continue
		}
		r.Width, r.Height = min(r.Width, wa.Width), min(r.Height, wa.Height)
		r.X, r.Y = wa.X+(wa.Width-r.Width)/2, wa.Y+(wa.Height-r.Height)/2
		w.SetBounds(r)
	}
}
