//go:build darwin

package cu

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// The server need not have an AppKit event loop. Share a short-lived panel
// process across gestures. Only coordinates and window numbers cross the pipe.
var pointerPanel struct {
	sync.Mutex
	pipe io.WriteCloser
}

func showPointer(id uint32, p FloatPoint) {
	c := &pointerPanel
	c.Lock()
	defer c.Unlock()
	if c.pipe == nil {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		args := []string{"cu", "_pointer"}
		if filepath.Base(exe) == "ir-cu" {
			args = args[1:]
		}
		cmd := exec.Command(exe, args...)
		in, err := cmd.StdinPipe()
		if err != nil {
			return
		}
		if cmd.Start() != nil {
			in.Close()
			return
		}
		c.pipe = in
		go func() {
			_ = cmd.Wait()
			c.Lock()
			defer c.Unlock()
			if c.pipe == in {
				c.pipe = nil
			}
		}()
	}
	if _, err := fmt.Fprintf(c.pipe, "%d %.2f %.2f\n", id, p.X, p.Y); err != nil {
		_ = c.pipe.Close()
		c.pipe = nil
	}
}

// RunPointer draws feedback on the initial thread. It never posts input.
func RunPointer() {
	if _, err := loadVDispAPI(); err != nil {
		return
	}
	cg, err := loadCG()
	if err != nil {
		return
	}
	sel := objc.RegisterName
	class := func(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	app := class("NSApplication").Send(sel("sharedApplication"))
	if app == 0 {
		return
	}
	objc.Send[bool](app, sel("setActivationPolicy:"), int64(1))
	app.Send(sel("finishLaunching"))
	r := cgRect{W: pointerSizePt, H: pointerSizePt}
	// Borderless NSPanel with NSWindowStyleMaskNonactivatingPanel.
	panel := objc.Send[objc.ID](class("NSPanel").Send(sel("alloc")), sel("initWithContentRect:styleMask:backing:defer:"), r, uint64(128), uint64(2), false)
	if panel == 0 {
		return
	}
	defer panel.Send(sel("release"))
	panel.Send(sel("setOpaque:"), false)
	panel.Send(sel("setBackgroundColor:"), class("NSColor").Send(sel("clearColor")))
	panel.Send(sel("setIgnoresMouseEvents:"), true)
	panel.Send(sel("setHidesOnDeactivate:"), false)
	panel.Send(sel("setHasShadow:"), true)
	panel.Send(sel("setCollectionBehavior:"), uint64(8|64)) // Transient, ignored in window cycling.
	raw, err := renderPointerPNG()
	if err != nil || len(raw) == 0 {
		return
	}
	data := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&raw[0]), uint64(len(raw)))
	runtime.KeepAlive(raw)
	if data == 0 {
		return
	}
	arrow := class("NSImage").Send(sel("alloc")).Send(sel("initWithData:"), data)
	if arrow == 0 {
		return
	}
	defer arrow.Send(sel("release"))
	arrow.Send(sel("setSize:"), cgSize{W: pointerSizePt, H: pointerSizePt})
	view := class("NSImageView").Send(sel("alloc")).Send(sel("initWithFrame:"), r)
	defer view.Send(sel("release"))
	view.Send(sel("setImage:"), arrow)
	view.Send(sel("setImageScaling:"), uint64(3))
	panel.Send(sel("setContentView:"), view)
	type update struct {
		id uint32
		p  cgPoint
	}
	moves := make(chan update, 16)
	go func() {
		defer close(moves)
		in := bufio.NewReader(os.Stdin)
		for {
			var u update
			if _, err := fmt.Fscan(in, &u.id, &u.p.X, &u.p.Y); err != nil {
				return
			}
			moves <- u
		}
	}()
	mode := class("NSString").Send(sel("stringWithUTF8String:"), "kCFRunLoopDefaultMode")
	var visible bool
	last := time.Now()
	for {
		select {
		case u, ok := <-moves:
			if !ok {
				moves = nil
				break
			}
			h := cg.displayBounds(cg.mainDisplayID()).H
			panel.Send(sel("setFrameTopLeftPoint:"), cgPoint{X: u.p.X - pointerHotX, Y: h - u.p.Y + pointerHotY})
			panel.Send(sel("setAlphaValue:"), float64(1))
			// Place the arrow just above its own window, below covering apps.
			panel.Send(sel("orderWindow:relativeTo:"), int64(1), int64(u.id))
			visible = true
			last = time.Now()
		default:
		}
		age := time.Since(last)
		if visible && age >= 600*time.Millisecond {
			panel.Send(sel("orderOut:"), objc.ID(0))
			visible = false
		} else if visible && age > 350*time.Millisecond {
			panel.Send(sel("setAlphaValue:"), 1-float64(age-350*time.Millisecond)/float64(250*time.Millisecond))
		}
		if !visible && (moves == nil || age > 5*time.Second) {
			return
		}
		tick := class("NSAutoreleasePool").Send(sel("new"))
		until := class("NSDate").Send(sel("dateWithTimeIntervalSinceNow:"), float64(0.012))
		ev := app.Send(sel("nextEventMatchingMask:untilDate:inMode:dequeue:"), ^uint64(0), until, mode, true)
		if ev != 0 {
			app.Send(sel("sendEvent:"), ev)
		}
		app.Send(sel("updateWindows"))
		tick.Send(sel("drain"))
	}
}
