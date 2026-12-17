package cu

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/uimark"
)

const (
	DefaultLimit    = 0 // 0 = unlimited marks; only cap when caller explicitly sets --limit.
	DefaultMaxWidth = 1600
	DefaultQuality  = 88

	takeoverThresholdPt  = 45.0 // Abort if human moved real mouse >45pt.
	globalTurbulenceDiff = 0.35 // Fallback screen-switch threshold when backend lacks window z-order.
)

// Options configures one Engine instance.
type Options struct {
	Memory     *MemorySession // Keep frames here. SessionDir is then only for virtual display metadata.
	SessionDir string
	Format     string // "auto", "webp", "jpg", "png"
	Quality    int
	Limit      int
	MaxWidth   int
	KeepRaw    bool // Also save unmarked raw image (default false: marked image only).
	NoZones    bool // Disable 6-zone (A-F) color partitioning; use plain numeric marks 1..N.
	NoOverlay  bool // Skip drawing cursor/last-action markers (uimark boxes still drawn).
	Force      bool // Bypass automatic pre-action turbulence / mouse-takeover interception.
}

// MemorySession holds only the current full-resolution capture and the coordinates
// used to act on it. Its owner serializes scripts that use the same screen.
type MemorySession struct {
	state *FrameState
	full  image.Image
}

// ImageBytes estimates the retained pixel storage for the server's cache.
func (m *MemorySession) ImageBytes() int {
	if m.full == nil {
		return 0
	}
	b := m.full.Bounds()
	return 4 * b.Dx() * b.Dy()
}

// Frame is the last image encoded by this invocation, separate from the
// full-resolution capture retained for the next command.
type Frame struct {
	Raw, Marked []byte
	Size        Size
	Marks       []Mark
}

// Engine ties Backend, uimark detection, session state, auto-interception, and wait/diff together.
type Engine struct {
	frame         Frame
	pending       bool
	backend       Backend
	opts          Options
	lastFullImg   image.Image
	lastCaptureAt time.Time
	lastState     *FrameState
	skipEncode    bool
	reuseFresh    bool
}

// SetScriptFastMode configures fast chained-script execution: skips intermediate disk encoding
// and reuses <250ms fresh captures between immediately back-to-back script steps (cross-app
// OS window z-order checks still run live on every step).
func (e *Engine) SetScriptFastMode(skipEncode, reuseFresh bool) {
	e.skipEncode = skipEncode
	e.reuseFresh = reuseFresh
}

// Frame returns only the image produced by this invocation. An info command
// must never return a previous screenshot from the session.
func (e *Engine) Frame() Frame { return e.frame }

// FlushLastFrame renders an intermediate step when the rest of the script
// produced no screenshot.
func (e *Engine) FlushLastFrame() (string, error) {
	if !e.pending {
		return "", nil
	}
	st := e.lastState
	prev := &FrameState{Seq: st.Seq - 1}
	res, err := e.commitFrame(st.Display, st.Window, st.Background, e.lastFullImg, st.CropPx.toImage(), st.ZoomZone, prev, st.LastAction, "", nil, "flushed", false, "", 0)
	return res.Marked, err
}

func (e *Engine) loadFullImage(path string) (image.Image, error) {
	if e.lastFullImg != nil {
		return e.lastFullImg, nil
	}
	img, err := LoadImageFile(path)
	if err != nil {
		return nil, err
	}
	e.lastFullImg = img
	return img, nil
}

// NewEngine creates an Engine with normalized defaults.
func NewEngine(b Backend, opts Options) (*Engine, error) {
	if opts.Limit < 0 {
		opts.Limit = 0
	}
	if opts.MaxWidth <= 0 {
		opts.MaxWidth = DefaultMaxWidth
	}
	if opts.Quality <= 0 {
		opts.Quality = DefaultQuality
	}
	fmtName, err := ResolveFormat(opts.Format)
	if err != nil {
		return nil, err
	}
	opts.Format = fmtName
	if opts.Memory != nil {
		return &Engine{backend: b, opts: opts, lastState: opts.Memory.state, lastFullImg: opts.Memory.full}, nil
	}
	if opts.SessionDir == "" {
		dir, err := DefaultSessionDir("", "default")
		if err != nil {
			return nil, err
		}
		opts.SessionDir = dir
	}
	return &Engine{backend: b, opts: opts}, nil
}

func (e *Engine) loadState() (*FrameState, error) {
	if e.opts.Memory != nil {
		return e.lastState, nil
	}
	return LoadState(e.opts.SessionDir)
}

// Status reports OS permissions, displays, cursor, and encoder status.
func (e *Engine) Status() (StatusResult, error) {
	displays, err := e.backend.Displays()
	if err != nil {
		return StatusResult{}, err
	}
	var cursor *FloatPoint
	if p, err := e.backend.CursorPos(); err == nil {
		cursor = &p
	}
	return StatusResult{
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		Permissions: e.backend.Permissions(),
		Displays:    displays,
		Cursor:      cursor,
		WebPEncoder: FindWebPEncoder(),
		SessionDir:  e.opts.SessionDir,
	}, nil
}

// Windows lists visible application windows for background targeting.
func (e *Engine) Windows() ([]Window, error) {
	wb, ok := e.backend.(WindowBackend)
	if !ok {
		return nil, fmt.Errorf("background window mode is not supported on %s", runtime.GOOS)
	}
	return wb.Windows()
}

// DisplayUp starts (or returns) the session's isolated virtual display.
func (e *Engine) DisplayUp(width, height int, hiDPI, pip bool) (VirtualDisplayInfo, error) {
	vb, ok := e.backend.(VirtualDisplayBackend)
	if !ok {
		return VirtualDisplayInfo{}, fmt.Errorf("virtual display is not supported on %s", runtime.GOOS)
	}
	if width <= 0 {
		width = 1600
	}
	if height <= 0 {
		height = 1000
	}
	return vb.StartVirtualDisplay(e.opts.SessionDir, width, height, hiDPI, pip)
}

// DisplayStatus reports whether the session's virtual display is active.
func (e *Engine) DisplayStatus() (VirtualDisplayInfo, error) {
	vb, ok := e.backend.(VirtualDisplayBackend)
	if !ok {
		return VirtualDisplayInfo{}, fmt.Errorf("virtual display is not supported on %s", runtime.GOOS)
	}
	return vb.VirtualDisplayStatus(e.opts.SessionDir)
}

// DisplayDown pulls every window currently on the virtual display back to the main screen,
// then stops the virtual display daemon.
func (e *Engine) DisplayDown() (VirtualDisplayInfo, error) {
	vb, ok := e.backend.(VirtualDisplayBackend)
	if !ok {
		return VirtualDisplayInfo{}, fmt.Errorf("virtual display is not supported on %s", runtime.GOOS)
	}
	if vd, err := vb.VirtualDisplayStatus(e.opts.SessionDir); err == nil && vd.Active && vd.Display != nil {
		if wb, ok := e.backend.(WindowBackend); ok {
			if mainDisp, err := e.pickDisplay(0); err == nil {
				if wins, err := wb.Windows(); err == nil {
					for _, w := range wins {
						if windowOnDisplay(w, *vd.Display) {
							tx, ty, tw, th := mainDisp.OriginX+100, mainDisp.OriginY+80, w.LogicalW, w.LogicalH
							if orig, ok := vd.SavedWindows[w.ID]; ok {
								tx, ty, tw, th = orig.OriginX, orig.OriginY, orig.LogicalW, orig.LogicalH
							}
							_, _ = e.moveWindowAndWait(vb, wb, w, tx, ty, tw, th)
						}
					}
				}
			}
		}
	}
	if err := vb.StopVirtualDisplay(e.opts.SessionDir); err != nil {
		return VirtualDisplayInfo{}, err
	}
	return VirtualDisplayInfo{Active: false}, nil
}

// DisplayMove moves a window (by ID or app/title match) onto the active virtual display
// and remembers its original frame so DisplayPull/DisplayDown can restore it.
func (e *Engine) DisplayMove(query string) (Window, error) {
	vb, ok := e.backend.(VirtualDisplayBackend)
	if !ok {
		return Window{}, fmt.Errorf("virtual display is not supported on %s", runtime.GOOS)
	}
	wb, ok := e.backend.(WindowBackend)
	if !ok {
		return Window{}, fmt.Errorf("window listing is not supported on %s", runtime.GOOS)
	}
	vd, err := vb.VirtualDisplayStatus(e.opts.SessionDir)
	if err != nil {
		return Window{}, err
	}
	if !vd.Active || vd.Display == nil {
		return Window{}, fmt.Errorf("no active virtual display; run `ir cu display up` first")
	}
	wins, err := wb.Windows()
	if err != nil {
		return Window{}, err
	}
	win, err := resolveWindowQuery(wins, query)
	if err != nil {
		return Window{}, err
	}
	if vd.SavedWindows == nil {
		vd.SavedWindows = map[uint32]SavedWindowPos{}
	}
	if _, exists := vd.SavedWindows[win.ID]; !exists {
		vd.SavedWindows[win.ID] = SavedWindowPos{
			WindowID: win.ID,
			App:      win.App,
			OriginX:  win.OriginX,
			OriginY:  win.OriginY,
			LogicalW: win.LogicalW,
			LogicalH: win.LogicalH,
		}
		_ = SaveVirtualDisplayMeta(e.opts.SessionDir, &vd)
	}
	padX, padTop, padBottom := 20.0, 44.0, 20.0
	targetW := math.Min(win.LogicalW, vd.Display.LogicalW-padX*2)
	targetH := math.Min(win.LogicalH, vd.Display.LogicalH-padTop-padBottom)
	if targetW < 400 {
		targetW = vd.Display.LogicalW - padX*2
	}
	if targetH < 300 {
		targetH = vd.Display.LogicalH - padTop - padBottom
	}
	tx := vd.Display.OriginX + padX
	ty := vd.Display.OriginY + padTop
	moved, err := e.moveWindowAndWait(vb, wb, win, tx, ty, targetW, targetH)
	if err != nil {
		return Window{}, err
	}
	return moved, nil
}

// DisplayPull moves a window back to its original position on the main display and waits
// until macOS reports the updated coordinates.
func (e *Engine) DisplayPull(query string) (Window, error) {
	vb, ok := e.backend.(VirtualDisplayBackend)
	if !ok {
		return Window{}, fmt.Errorf("virtual display is not supported on %s", runtime.GOOS)
	}
	wb, ok := e.backend.(WindowBackend)
	if !ok {
		return Window{}, fmt.Errorf("window listing is not supported on %s", runtime.GOOS)
	}
	wins, err := wb.Windows()
	if err != nil {
		return Window{}, err
	}
	win, err := resolveWindowQuery(wins, query)
	if err != nil {
		return Window{}, err
	}
	mainDisp, err := e.pickDisplay(0)
	if err != nil {
		return Window{}, err
	}
	tx, ty, tw, th := mainDisp.OriginX+100, mainDisp.OriginY+80, win.LogicalW, win.LogicalH
	if vd, err := vb.VirtualDisplayStatus(e.opts.SessionDir); err == nil && vd.SavedWindows != nil {
		if orig, ok := vd.SavedWindows[win.ID]; ok {
			tx, ty, tw, th = orig.OriginX, orig.OriginY, orig.LogicalW, orig.LogicalH
			delete(vd.SavedWindows, win.ID)
			_ = SaveVirtualDisplayMeta(e.opts.SessionDir, &vd)
		}
	}
	return e.moveWindowAndWait(vb, wb, win, tx, ty, tw, th)
}

func (e *Engine) moveWindowAndWait(vb VirtualDisplayBackend, wb WindowBackend, win Window, tx, ty, tw, th float64) (Window, error) {
	if err := vb.MoveWindow(win, tx, ty, tw, th); err != nil {
		return Window{}, err
	}
	deadline := time.Now().Add(600 * time.Millisecond)
	latest := win
	latest.OriginX, latest.OriginY, latest.LogicalW, latest.LogicalH = tx, ty, tw, th
	for time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		wins, err := wb.Windows()
		if err != nil {
			continue
		}
		for _, w := range wins {
			if w.ID == win.ID {
				latest = w
				if math.Abs(w.OriginX-tx) <= 40 && math.Abs(w.OriginY-ty) <= 60 {
					return w, nil
				}
				break
			}
		}
	}
	return latest, nil
}

func windowOnDisplay(w Window, d Display) bool {
	cx := w.OriginX + w.LogicalW/2
	cy := w.OriginY + w.LogicalH/2
	return cx >= d.OriginX && cx < d.OriginX+d.LogicalW && cy >= d.OriginY && cy < d.OriginY+d.LogicalH
}

// ShotVirtualDisplay captures the session's active virtual display.
func (e *Engine) ShotVirtualDisplay(ctx context.Context) (StepResult, error) {
	vd, err := e.DisplayStatus()
	if err != nil {
		return StepResult{}, err
	}
	if !vd.Active || vd.Display == nil {
		return StepResult{}, fmt.Errorf("no active virtual display; run `ir cu display up` first")
	}
	return e.Shot(ctx, vd.DisplayIndex)
}

// Shot captures displayIndex (full-screen mode), runs uimark detection, writes marked image, and persists state.
func (e *Engine) Shot(ctx context.Context, displayIndex int) (StepResult, error) {
	start := time.Now()
	disp, err := e.pickDisplay(displayIndex)
	if err != nil {
		return StepResult{}, err
	}
	img, err := e.backend.Capture(ctx, disp)
	if err != nil {
		return StepResult{}, err
	}
	prev, _ := e.loadState()
	return e.commitFrame(disp, nil, false, img, image.Rectangle{}, "", prev, nil, "", nil, "", false, "", time.Since(start).Milliseconds())
}

// ShotWindow captures a single window without bringing it to the foreground and binds the session
// to that window. Clicking works directly in place (or transparently on the virtual display if
// the window was explicitly moved there).
func (e *Engine) ShotWindow(ctx context.Context, query string) (StepResult, error) {
	start := time.Now()
	wb, ok := e.backend.(WindowBackend)
	if !ok {
		return StepResult{}, fmt.Errorf("background window mode is not supported on %s", runtime.GOOS)
	}
	wins, err := wb.Windows()
	if err != nil {
		return StepResult{}, err
	}
	win, err := resolveWindowQuery(wins, query)
	if err != nil {
		return StepResult{}, err
	}
	img, err := wb.CaptureWindow(ctx, win)
	if err != nil {
		return StepResult{}, err
	}
	win = refreshWindowMetrics(win, img)
	disp := e.displayForWindow(win)
	prev, _ := e.loadState()
	return e.commitFrame(disp, &win, true, img, image.Rectangle{}, "", prev, nil, "", nil, "", false, "", time.Since(start).Milliseconds())
}

// Zoom crops a 1:1 hi-res region from the cached full-res raw capture, re-runs landmark detection
// on the zoomed patch, and updates state so subsequent labels click cleanly.
// Target may be a zone letter ("A".."F", cropped with 8% boundary overlap) or any mark/point.
func (e *Engine) Zoom(target string, size int) (StepResult, error) {
	start := time.Now()
	if size <= 0 {
		size = 640
	}
	st, err := e.loadState()
	if err != nil {
		return StepResult{}, err
	}
	if st == nil || e.lastFullImg == nil && st.FullRawPath == "" {
		return StepResult{}, fmt.Errorf("no cached raw screenshot; run `ir cu shot` first")
	}
	fullImg, err := e.loadFullImage(st.FullRawPath)
	if err != nil {
		return StepResult{}, fmt.Errorf("load cached raw image: %w", err)
	}
	b := fullImg.Bounds()

	if z, ok := ParseZoneName(target); ok {
		r := ZoneRect(b, z, 0.08)
		center := r.Min.Add(r.Size().Div(2))
		res := fromPixelPoint(st, Point{X: center.X, Y: center.Y})
		act := &ActionRecord{Op: "zoom", Target: z.Name, OutPt: &res.OutPt, Screen: res.Screen}
		return e.commitFrame(st.Display, st.Window, st.Background, fullImg, r, z.Name, st, act, "", nil, "zoom", false, "", time.Since(start).Milliseconds())
	}

	var cur *FloatPoint
	if p, err := e.backend.CursorPos(); err == nil {
		cur = &p
	}
	res, err := ResolveTarget(st, target, cur)
	if err != nil {
		return StepResult{}, err
	}
	halfW := size / 2
	halfH := max(1, (size*3)/8)
	r := image.Rect(res.PixelPt.X-halfW, res.PixelPt.Y-halfH, res.PixelPt.X+halfW, res.PixelPt.Y+halfH)
	if r.Min.X < b.Min.X {
		r = r.Add(image.Pt(b.Min.X-r.Min.X, 0))
	}
	if r.Max.X > b.Max.X {
		r = r.Add(image.Pt(b.Max.X-r.Max.X, 0))
	}
	if r.Min.Y < b.Min.Y {
		r = r.Add(image.Pt(0, b.Min.Y-r.Min.Y))
	}
	if r.Max.Y > b.Max.Y {
		r = r.Add(image.Pt(0, b.Max.Y-r.Max.Y))
	}
	r = r.Intersect(b)
	zoomZone := ""
	if !e.opts.NoZones {
		zoomZone = zoneForPoint(b, image.Pt(res.PixelPt.X, res.PixelPt.Y)).Name
	}
	act := &ActionRecord{Op: "zoom", Target: target, OutPt: &res.OutPt, Screen: res.Screen}
	return e.commitFrame(st.Display, st.Window, st.Background, fullImg, r, zoomZone, st, act, "", nil, "zoom", false, "", time.Since(start).Milliseconds())
}

// Resolve translates target syntax into coordinates without performing any input.
func (e *Engine) Resolve(target string) (ResolveResult, error) {
	st, err := e.loadState()
	if err != nil {
		return ResolveResult{}, err
	}
	var cur *FloatPoint
	if p, err := e.backend.CursorPos(); err == nil {
		cur = &p
	}
	res, err := ResolveTarget(st, target, cur)
	if err != nil {
		return ResolveResult{}, err
	}
	dispIdx := 0
	if st != nil {
		dispIdx = st.Display.Index
	}
	return ResolveResult{
		Target:  target,
		OutPt:   res.OutPt,
		PixelPt: res.PixelPt,
		Screen:  res.Screen,
		Display: dispIdx,
	}, nil
}

// Click moves/targets and clicks (left/right/middle, single or double), waits, and captures.
// Automatically tracks scrolled targets via pixel matching and intercepts cross-app accidents.
func (e *Engine) Click(ctx context.Context, target string, btn Button, double bool, wait WaitSpec) (StepResult, error) {
	st, res, disp, win, baseImg, baseThumb, track, intercepted, err := e.prepareTargetAction(ctx, target, true, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	if err := e.checkWindowClickAllowed(st, win, &disp); err != nil {
		return StepResult{}, err
	}
	op := "click"
	if double {
		op = "double_click"
	} else if btn == ButtonRight {
		op = "right_click"
	} else if btn == ButtonMiddle {
		op = "middle_click"
	}
	act := buildTargetAction(op, target, res, track)

	restore := e.enterVirtualDisplayContext(disp, win, &res.Screen, true)
	if disp.Main && win != nil {
		e.ensureWindowFrontmost(ctx, win)
	}
	bg := st != nil && st.Background && win != nil
	if userMoved, err := e.moveHuman(ctx, res.Screen, disp.Main && !bg); err != nil {
		restore()
		return StepResult{}, err
	} else if userMoved {
		restore()
		img, capErr := e.captureActive(ctx, disp, win, bg)
		if capErr != nil {
			return StepResult{}, capErr
		}
		changed := true
		return e.commitFrame(disp, win, bg, img, image.Rectangle{}, "", st, nil, "", &changed, "intercepted", true, "user_moved_mouse", 0)
	}
	if err := e.singleClick(ctx, res.Screen, btn, 1); err != nil {
		restore()
		return StepResult{}, err
	}
	if double {
		if err := sleepCtx(ctx, 60*time.Millisecond); err != nil {
			restore()
			return StepResult{}, err
		}
		if err := e.singleClick(ctx, res.Screen, btn, 2); err != nil {
			restore()
			return StepResult{}, err
		}
	}
	if !disp.Main {
		_ = sleepCtx(ctx, 80*time.Millisecond)
	}
	restore()
	method := "hid_mouse"
	if !disp.Main {
		method = "vdisplay_mouse"
	}
	roiPt := res.PixelPt
	baseROI := ROIThumbnail(baseImg, &roiPt)
	return e.waitAndCommit(ctx, disp, win, bg, st, baseThumb, baseROI, &roiPt, act, method, wait, false, "")
}

// moveHuman moves the cursor along a fast 5-step ease-out quadratic Bezier curve (~60ms total)
// with a subtle natural arc so game engines and web hover states register naturally while
// aborting immediately if a human grabs the physical mouse mid-glide.
func (e *Engine) moveHuman(ctx context.Context, dst FloatPoint, checkTakeover bool) (bool, error) {
	from, err := e.backend.CursorPos()
	if err != nil || dist(from, dst) < 8 {
		if err := e.backend.Move(dst); err != nil {
			return false, err
		}
		return false, sleepCtx(ctx, 35*time.Millisecond)
	}
	dx := dst.X - from.X
	dy := dst.Y - from.Y
	d := math.Hypot(dx, dy)
	// Subtle perpendicular arc (3..16pt) for human-like curvature.
	arc := math.Min(16, math.Max(3, d*0.035))
	if (int(dst.X)+int(dst.Y))%2 == 0 {
		arc = -arc
	}
	ctrl := FloatPoint{
		X: (from.X+dst.X)/2 - (dy/d)*arc,
		Y: (from.Y+dst.Y)/2 + (dx/d)*arc,
	}
	const steps = 5
	expected := from
	for i := 1; i <= steps; i++ {
		if checkTakeover && !e.opts.Force && i > 1 {
			if cur, err := e.backend.CursorPos(); err == nil && dist(cur, expected) > takeoverThresholdPt {
				return true, nil
			}
		}
		u := float64(i) / float64(steps)
		// Ease-out cubic: brisk travel, gentle deceleration into the button.
		t := 1 - (1-u)*(1-u)*(1-u)
		omt := 1 - t
		pt := FloatPoint{
			X: omt*omt*from.X + 2*omt*t*ctrl.X + t*t*dst.X,
			Y: omt*omt*from.Y + 2*omt*t*ctrl.Y + t*t*dst.Y,
		}
		if i == steps {
			pt = dst
		}
		if err := e.backend.Move(pt); err != nil {
			return false, err
		}
		expected = pt
		delay := 12 * time.Millisecond
		if i == steps {
			delay = 35 * time.Millisecond
		}
		if err := sleepCtx(ctx, delay); err != nil {
			return false, err
		}
	}
	return false, nil
}

func (e *Engine) singleClick(ctx context.Context, pt FloatPoint, btn Button, clickState int) error {
	if err := e.backend.MouseButton(pt, btn, true, clickState); err != nil {
		return err
	}
	if err := sleepCtx(ctx, 55*time.Millisecond); err != nil {
		_ = e.backend.MouseButton(pt, btn, false, clickState)
		return err
	}
	return e.backend.MouseButton(pt, btn, false, clickState)
}

func (e *Engine) ensureWindowFrontmost(ctx context.Context, win *Window) {
	if win == nil || win.PID <= 0 {
		return
	}
	vb, ok := e.backend.(VirtualDisplayBackend)
	if !ok {
		return
	}
	if vb.FrontmostPID() != win.PID {
		_ = vb.ActivatePID(win.PID)
		_ = sleepCtx(ctx, 70*time.Millisecond)
	}
}

// Hover moves to target and waits for hover effects/tooltips without stealing focus or
// triggering pre-action interception (still retargets visually if the target scrolled).
func (e *Engine) Hover(ctx context.Context, target string, wait WaitSpec) (StepResult, error) {
	st, res, disp, win, baseImg, baseThumb, track, intercepted, err := e.prepareTargetAction(ctx, target, false, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	act := buildTargetAction("hover", target, res, track)
	restore := e.enterVirtualDisplayContext(disp, win, nil, false)
	if _, err := e.moveHuman(ctx, res.Screen, false); err != nil {
		restore()
		return StepResult{}, err
	}
	// Keep cursor on hover target until tooltip screenshot is captured, then restore on virtual display.
	roiPt := res.PixelPt
	baseROI := ROIThumbnail(baseImg, &roiPt)
	out, err := e.waitAndCommit(ctx, disp, win, st != nil && st.Background && win != nil, st, baseThumb, baseROI, &roiPt, act, "hid_mouse", wait, false, "")
	restore()
	return out, err
}

// Drag smoothly drags from targetA to targetB with linear interpolation and human takeover detection.
func (e *Engine) Drag(ctx context.Context, targetA, targetB string, wait WaitSpec) (StepResult, error) {
	st, from, disp, win, _, baseThumb, track, intercepted, err := e.prepareTargetAction(ctx, targetA, true, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	if err := e.checkWindowClickAllowed(st, win, &disp); err != nil {
		return StepResult{}, err
	}
	var cur *FloatPoint
	if p, err := e.backend.CursorPos(); err == nil {
		cur = &p
	}
	to, err := ResolveTarget(st, targetB, cur)
	if err != nil {
		return StepResult{}, err
	}
	act := buildTargetAction("drag", targetA, to, track)
	act.Target2 = targetB

	restore := e.enterVirtualDisplayContext(disp, win, &from.Screen, true)
	if disp.Main && win != nil {
		e.ensureWindowFrontmost(ctx, win)
	}
	if err := e.backend.Move(from.Screen); err != nil {
		restore()
		return StepResult{}, err
	}
	if err := sleepCtx(ctx, 45*time.Millisecond); err != nil {
		restore()
		return StepResult{}, err
	}
	if err := e.backend.MouseButton(from.Screen, ButtonLeft, true, 1); err != nil {
		restore()
		return StepResult{}, err
	}
	if err := sleepCtx(ctx, 45*time.Millisecond); err != nil {
		_ = e.backend.MouseButton(from.Screen, ButtonLeft, false, 1)
		restore()
		return StepResult{}, err
	}

	const steps = 12
	expected := from.Screen
	interrupted := false
	intReason := ""
	for i := 1; i <= steps; i++ {
		if !e.opts.Force {
			if curPos, err := e.backend.CursorPos(); err == nil {
				if dist(curPos, expected) > takeoverThresholdPt {
					interrupted = true
					intReason = "user_moved_mouse"
					_ = e.backend.MouseButton(curPos, ButtonLeft, false, 1)
					break
				}
			}
		}
		t := float64(i) / float64(steps)
		pt := FloatPoint{
			X: from.Screen.X + (to.Screen.X-from.Screen.X)*t,
			Y: from.Screen.Y + (to.Screen.Y-from.Screen.Y)*t,
		}
		if err := e.backend.DragMove(pt, ButtonLeft); err != nil {
			_ = e.backend.MouseButton(pt, ButtonLeft, false, 1)
			restore()
			return StepResult{}, err
		}
		expected = pt
		if err := sleepCtx(ctx, 12*time.Millisecond); err != nil {
			_ = e.backend.MouseButton(pt, ButtonLeft, false, 1)
			restore()
			return StepResult{}, err
		}
	}
	if !interrupted {
		_ = sleepCtx(ctx, 40*time.Millisecond)
		if err := e.backend.MouseButton(to.Screen, ButtonLeft, false, 1); err != nil {
			restore()
			return StepResult{}, err
		}
	}
	if !disp.Main {
		_ = sleepCtx(ctx, 80*time.Millisecond)
	}
	restore()
	method := "hid_mouse"
	if !disp.Main {
		method = "vdisplay_mouse"
	}
	bg := st != nil && st.Background && win != nil
	return e.waitAndCommit(ctx, disp, win, bg, st, baseThumb, nil, nil, act, method, wait, interrupted, intReason)
}

// Scroll moves the pointer to target and pulses scroll ticks smoothly.
func (e *Engine) Scroll(ctx context.Context, target string, dx, dy int, wait WaitSpec) (StepResult, error) {
	if dx == 0 && dy == 0 {
		return StepResult{}, fmt.Errorf("at least one of --dx or --dy must be non-zero")
	}
	st, res, disp, win, _, baseThumb, _, intercepted, err := e.prepareTargetAction(ctx, target, false, false)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	// On the main display, HID scroll events always hit the topmost window under res.Screen.
	// If the bound target window is covered by another window (e.g. Iridium or another tab window),
	// intercept instead of silently scrolling the covering window or tempting callers to steal focus.
	bg := st != nil && st.Background && win != nil
	if disp.Main && win != nil && !e.opts.Force {
		if wb, ok := e.backend.(WindowBackend); ok {
			if liveWins, werr := wb.Windows(); werr == nil && len(liveWins) > 0 {
				if top := topWindowAt(liveWins, res.Screen); top != nil && top.ID != win.ID {
					img, capErr := e.captureActive(ctx, disp, win, bg)
					if capErr != nil {
						return StepResult{}, capErr
					}
					changed := false
					reason := fmt.Sprintf("window_occluded_by:%s(id=%d); do not steal foreground with activate — use virtual display (display up + display move) or scroll when unobstructed", top.App, top.ID)
					return e.commitFrame(disp, win, bg, img, image.Rectangle{}, "", st, nil, "", &changed, "intercepted", true, reason, 0)
				}
			}
		}
	}
	act := &ActionRecord{Op: "scroll", Target: target, OutPt: &res.OutPt, Screen: res.Screen}
	restore := e.enterVirtualDisplayContext(disp, win, nil, false)
	if err := e.backend.Move(res.Screen); err != nil {
		restore()
		return StepResult{}, err
	}
	if err := sleepCtx(ctx, 30*time.Millisecond); err != nil {
		restore()
		return StepResult{}, err
	}
	remX, remY := dx, dy
	for remX != 0 || remY != 0 {
		sx := clampStep(remX, 2)
		sy := clampStep(remY, 2)
		if err := e.backend.Scroll(res.Screen, sx, sy); err != nil {
			restore()
			return StepResult{}, err
		}
		remX -= sx
		remY -= sy
		if remX != 0 || remY != 0 {
			if err := sleepCtx(ctx, 25*time.Millisecond); err != nil {
				restore()
				return StepResult{}, err
			}
		}
	}
	restore()
	method := "hid_scroll"
	if !disp.Main {
		method = "vdisplay_scroll"
	}
	return e.waitAndCommit(ctx, disp, win, st != nil && st.Background && win != nil, st, baseThumb, nil, nil, act, method, wait, false, "")
}

// Pinch moves to target and sends in-app zoom steps (Cmd +/- or Ctrl+wheel).
func (e *Engine) Pinch(ctx context.Context, target string, delta int, wait WaitSpec) (StepResult, error) {
	if delta == 0 {
		return StepResult{}, fmt.Errorf("--delta must be non-zero")
	}
	st, res, disp, win, _, baseThumb, _, intercepted, err := e.prepareTargetAction(ctx, target, false, false)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	act := &ActionRecord{Op: "pinch", Target: target, OutPt: &res.OutPt, Screen: res.Screen}
	restore := e.enterVirtualDisplayContext(disp, win, &res.Screen, true)
	if err := e.backend.Move(res.Screen); err != nil {
		restore()
		return StepResult{}, err
	}
	if err := sleepCtx(ctx, 30*time.Millisecond); err != nil {
		restore()
		return StepResult{}, err
	}
	if err := e.backend.PinchZoom(res.Screen, delta); err != nil {
		restore()
		return StepResult{}, err
	}
	restore()
	return e.waitAndCommit(ctx, disp, win, st != nil && st.Background && win != nil, st, baseThumb, nil, nil, act, "hid_pinch", wait, false, "")
}

// Type injects text (Unicode/paste), temporarily activating the top window on a virtual display
// and restoring the user's main-display focus immediately afterward.
func (e *Engine) Type(ctx context.Context, text string, paste bool, wait WaitSpec) (StepResult, error) {
	st, disp, win, baseThumb, intercepted, err := e.prepareScreenAction(ctx, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	if err := e.checkWindowClickAllowed(st, win, &disp); err != nil {
		return StepResult{}, err
	}
	act := &ActionRecord{Op: "type", Text: text}
	restore := e.enterVirtualDisplayContext(disp, win, nil, true)
	if disp.Main && win != nil {
		e.ensureWindowFrontmost(ctx, win)
	}
	if err := e.backend.TypeText(text, paste); err != nil {
		restore()
		return StepResult{}, err
	}
	restore()
	method := "hid_type"
	if !disp.Main {
		method = "vdisplay_type"
	}
	return e.waitAndCommit(ctx, disp, win, st != nil && st.Background && win != nil, st, baseThumb, nil, nil, act, method, wait, false, "")
}

// Key presses a key combination such as "mod+l", "cmd+shift+p", or "enter".
func (e *Engine) Key(ctx context.Context, combo string, wait WaitSpec) (StepResult, error) {
	mods, key, err := ParseKeyCombo(combo)
	if err != nil {
		return StepResult{}, err
	}
	st, disp, win, baseThumb, intercepted, err := e.prepareScreenAction(ctx, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	if err := e.checkWindowClickAllowed(st, win, &disp); err != nil {
		return StepResult{}, err
	}
	act := &ActionRecord{Op: "key", Key: combo}
	restore := e.enterVirtualDisplayContext(disp, win, nil, true)
	if disp.Main && win != nil {
		e.ensureWindowFrontmost(ctx, win)
	}
	if err := e.backend.PressKey(mods, key); err != nil {
		restore()
		return StepResult{}, err
	}
	restore()
	method := "hid_key"
	if !disp.Main {
		method = "vdisplay_key"
	}
	return e.waitAndCommit(ctx, disp, win, st != nil && st.Background && win != nil, st, baseThumb, nil, nil, act, method, wait, false, "")
}

// Wait observes the screen without injecting input until change+settle or fixed duration.
func (e *Engine) Wait(ctx context.Context, wait WaitSpec) (StepResult, error) {
	st, disp, win, baseThumb, _, err := e.prepareScreenAction(ctx, false)
	if err != nil {
		return StepResult{}, err
	}
	act := &ActionRecord{Op: "wait"}
	return e.waitAndCommit(ctx, disp, win, st != nil && st.Background && win != nil, st, baseThumb, nil, nil, act, "", wait, false, "")
}

func buildTargetAction(op, target string, res ResolvedTarget, track *TrackResult) *ActionRecord {
	act := &ActionRecord{Op: op, Target: target, OutPt: &res.OutPt, Screen: res.Screen}
	if track != nil && track.Shifted {
		act.Retargeted = true
		d := track.DeltaPx
		act.RetargetDelta = &d
		act.RetargetScore = track.Score
	}
	return act
}

func isMarkTarget(raw string) bool {
	t := strings.TrimSpace(raw)
	if t == "" || strings.EqualFold(t, "here") || strings.HasPrefix(t, "@") || strings.HasPrefix(t, "%") {
		return false
	}
	if _, isZone := ParseZoneName(t); isZone {
		return false
	}
	return true
}

func (e *Engine) prepareTargetAction(ctx context.Context, target string, checkGuard, trackDrift bool) (*FrameState, ResolvedTarget, Display, *Window, image.Image, []byte, *TrackResult, *StepResult, error) {
	st, err := e.loadState()
	if err != nil {
		return nil, ResolvedTarget{}, Display{}, nil, nil, nil, nil, nil, err
	}
	disp, win, err := e.resolveContextSpace(st)
	if err != nil {
		return nil, ResolvedTarget{}, Display{}, nil, nil, nil, nil, nil, err
	}
	if st != nil && win != nil {
		cp := *win
		st.Window = &cp
	}

	var cur *FloatPoint
	if p, err := e.backend.CursorPos(); err == nil {
		cur = &p
	}
	res, err := ResolveTarget(st, target, cur)
	if err != nil {
		return nil, ResolvedTarget{}, Display{}, nil, nil, nil, nil, nil, err
	}

	baseImg, baseThumb, intercepted, err := e.runPreActionGuard(ctx, disp, win, st, cur, &res.Screen, checkGuard)
	if err != nil {
		return nil, ResolvedTarget{}, Display{}, nil, nil, nil, nil, nil, err
	}
	if intercepted != nil {
		return st, res, disp, win, nil, nil, nil, intercepted, nil
	}

	// Visual scroll-drift retargeting: compare cached raw patch around res.PixelPt against live baseImg.
	var track *TrackResult
	if trackDrift && isMarkTarget(target) && baseImg != nil && st != nil && (e.lastFullImg != nil || st.FullRawPath != "") {
		if prevImg, err := e.loadFullImage(st.FullRawPath); err == nil {
			tr := TrackTarget(prevImg, baseImg, res.PixelPt)
			track = &tr
			if !tr.Found && !e.opts.Force && checkGuard {
				bg := st.Background && win != nil
				changed := true
				ic, err := e.commitFrame(disp, win, bg, baseImg, image.Rectangle{}, "", st, nil, "", &changed, "intercepted", true, "target_scrolled_away", 0)
				if err != nil {
					return nil, ResolvedTarget{}, Display{}, nil, nil, nil, nil, nil, err
				}
				return st, res, disp, win, nil, nil, track, &ic, nil
			}
			if tr.Found && tr.Shifted {
				res = fromPixelPoint(st, tr.NewPx)
			}
		}
	}

	return st, res, disp, win, baseImg, baseThumb, track, nil, nil
}

func (e *Engine) prepareScreenAction(ctx context.Context, checkGuard bool) (*FrameState, Display, *Window, []byte, *StepResult, error) {
	st, err := e.loadState()
	if err != nil {
		return nil, Display{}, nil, nil, nil, err
	}
	disp, win, err := e.resolveContextSpace(st)
	if err != nil {
		return nil, Display{}, nil, nil, nil, err
	}
	var cur *FloatPoint
	if p, err := e.backend.CursorPos(); err == nil {
		cur = &p
	}
	_, baseThumb, intercepted, err := e.runPreActionGuard(ctx, disp, win, st, cur, nil, checkGuard)
	if err != nil {
		return nil, Display{}, nil, nil, nil, err
	}
	return st, disp, win, baseThumb, intercepted, nil
}

// runPreActionGuard automatically intercepts cross-app accidents without false-blocking
// live in-app updates:
//  1. Human moved the real mouse (>45pt) on the main display -> user_moved_mouse.
//  2. The top-most window/PID covering targetScreen changed since the last shot (another app
//     popped up or focus switched away) -> app_changed_before_action.
//     Same-app clicks are allowed even if the app is streaming/animating internally.
func (e *Engine) runPreActionGuard(ctx context.Context, disp Display, win *Window, st *FrameState, cur *FloatPoint, targetScreen *FloatPoint, checkGuard bool) (image.Image, []byte, *StepResult, error) {
	bg := st != nil && st.Background && win != nil

	// 1. Human mouse takeover check (main display foreground mode only, after at least one previous action).
	if checkGuard && !e.opts.Force && !bg && disp.Main && st != nil && st.CursorScr != nil && st.LastAction != nil && cur != nil {
		if dist(*cur, *st.CursorScr) > takeoverThresholdPt {
			img, err := e.captureActive(ctx, disp, win, bg)
			if err != nil {
				return nil, nil, nil, err
			}
			changed := true
			res, err := e.commitFrame(disp, win, bg, img, image.Rectangle{}, "", st, nil, "", &changed, "intercepted", true, "user_moved_mouse", 0)
			if err != nil {
				return nil, nil, nil, err
			}
			return nil, nil, &res, nil
		}
	}

	// 2. Cross-app guard via OS window z-order: only intercept if another app now owns targetScreen.
	hasWindowGuard := false
	if checkGuard && !e.opts.Force && targetScreen != nil && st != nil && len(st.WindowsSnap) > 0 {
		if wb, ok := e.backend.(WindowBackend); ok {
			if liveWins, err := wb.Windows(); err == nil && len(liveWins) > 0 {
				hasWindowGuard = true
				prevTop := topWindowAt(st.WindowsSnap, *targetScreen)
				liveTop := topWindowAt(liveWins, *targetScreen)
				if prevTop != nil && (liveTop == nil || liveTop.PID != prevTop.PID) {
					img, err := e.captureActive(ctx, disp, win, bg)
					if err != nil {
						return nil, nil, nil, err
					}
					changed := true
					reason := fmt.Sprintf("app_changed_before_action:%s", prevTop.App)
					if liveTop != nil {
						reason = fmt.Sprintf("app_changed_before_action:%s->%s", prevTop.App, liveTop.App)
					}
					res, err := e.commitFrame(disp, win, bg, img, image.Rectangle{}, "", st, nil, "", &changed, "intercepted", true, reason, 0)
					if err != nil {
						return nil, nil, nil, err
					}
					return nil, nil, &res, nil
				}
			}
		}
	}

	// 3. In chained scripts, reuse a fresh (<250ms) in-memory capture from the immediately
	// preceding step to avoid spawning a redundant screencapture subprocess (cross-app z-order
	// guard above still runs live).
	if e.reuseFresh && e.lastFullImg != nil && time.Since(e.lastCaptureAt) < 250*time.Millisecond && st != nil && len(st.PrevThumb) == thumbW*thumbH {
		return e.lastFullImg, st.PrevThumb, nil, nil
	}
	// Otherwise capture a fresh baseline for post-action wait/diff and visual tracking.
	img, err := e.captureActive(ctx, disp, win, bg)
	if err != nil {
		if st != nil && len(st.PrevThumb) == thumbW*thumbH {
			return nil, st.PrevThumb, nil, nil
		}
		return nil, nil, nil, err
	}
	th, _, _ := Thumbnail(img)
	if checkGuard && !e.opts.Force && !hasWindowGuard && st != nil && len(st.PrevThumb) == thumbW*thumbH {
		if DiffRatio(st.PrevThumb, th) >= globalTurbulenceDiff {
			changed := true
			res, err := e.commitFrame(disp, win, bg, img, image.Rectangle{}, "", st, nil, "", &changed, "intercepted", true, "screen_changed_before_action", 0)
			if err != nil {
				return nil, nil, nil, err
			}
			return nil, nil, &res, nil
		}
	}
	return img, th, nil, nil
}

func topWindowAt(wins []Window, pt FloatPoint) *Window {
	for i := range wins {
		w := &wins[i]
		if pt.X >= w.OriginX && pt.X < w.OriginX+w.LogicalW && pt.Y >= w.OriginY && pt.Y < w.OriginY+w.LogicalH {
			return w
		}
	}
	return nil
}

func (e *Engine) resolveContextSpace(st *FrameState) (Display, *Window, error) {
	dispIdx := 0
	if st != nil {
		dispIdx = st.Display.Index
	}
	disp, err := e.pickDisplay(dispIdx)
	if err != nil {
		return Display{}, nil, err
	}
	if st != nil && st.Background && st.Window != nil {
		wb, ok := e.backend.(WindowBackend)
		if !ok {
			return disp, st.Window, nil
		}
		wins, err := wb.Windows()
		if err != nil {
			return disp, st.Window, nil
		}
		// Refresh live window geometry by exact ID first; if the app recreated its window
		// (e.g. splash -> main window or fullscreen transition), re-bind seamlessly by PID/App.
		var pidFallback, appFallback *Window
		for i := range wins {
			w := wins[i]
			if w.ID == st.Window.ID {
				w.PixelW = st.Window.PixelW
				w.PixelH = st.Window.PixelH
				w.Scale = st.Window.Scale
				return disp, &w, nil
			}
			if w.PID == st.Window.PID && (pidFallback == nil || w.LogicalW*w.LogicalH > pidFallback.LogicalW*pidFallback.LogicalH) {
				cp := w
				pidFallback = &cp
			}
			if strings.EqualFold(w.App, st.Window.App) && (appFallback == nil || w.LogicalW*w.LogicalH > appFallback.LogicalW*appFallback.LogicalH) {
				cp := w
				appFallback = &cp
			}
		}
		if fb := pidFallback; fb != nil {
			fb.PixelW, fb.PixelH, fb.Scale = st.Window.PixelW, st.Window.PixelH, st.Window.Scale
			return disp, fb, nil
		}
		if fb := appFallback; fb != nil {
			fb.PixelW, fb.PixelH, fb.Scale = st.Window.PixelW, st.Window.PixelH, st.Window.Scale
			return disp, fb, nil
		}
		return disp, nil, fmt.Errorf("bound background window %d (%s) is no longer open; run `ir cu shot --window ...` again", st.Window.ID, st.Window.App)
	}
	return disp, nil, nil
}

func (e *Engine) captureActive(ctx context.Context, disp Display, win *Window, bg bool) (image.Image, error) {
	if bg && win != nil {
		wb, ok := e.backend.(WindowBackend)
		if !ok {
			return nil, fmt.Errorf("background window mode unsupported")
		}
		return wb.CaptureWindow(ctx, *win)
	}
	return e.backend.Capture(ctx, disp)
}

func (e *Engine) waitAndCommit(ctx context.Context, disp Display, win *Window, bg bool, prev *FrameState, baseThumb, baseROI []byte, roiCenter *Point, act *ActionRecord, method string, wait WaitSpec, interrupted bool, interruptReason string) (StepResult, error) {
	captureFn := func(c context.Context) (image.Image, error) {
		return e.captureActive(c, disp, win, bg)
	}
	wres, err := WaitForScreenROI(ctx, captureFn, baseThumb, baseROI, roiCenter, wait)
	if err != nil {
		// If the action closed the bound window (e.g. Cmd+Q or close button), report cleanly instead of failing.
		if bg && win != nil {
			if wb, ok := e.backend.(WindowBackend); ok {
				if wins, werr := wb.Windows(); werr == nil {
					stillOpen := false
					for _, w := range wins {
						if w.ID == win.ID {
							stillOpen = true
							break
						}
					}
					if !stillOpen {
						// Do not flush a pre-action frame as the result of closing a window.
						e.pending = false
						e.frame = Frame{}
						seq := 1
						if prev != nil {
							seq = prev.Seq + 1
						}
						changed := true
						return StepResult{
							Seq:           seq,
							Display:       disp.Index,
							Screen:        disp,
							Window:        win,
							Background:    true,
							InputMethod:   method,
							Action:        act,
							Changed:       &changed,
							SettledReason: "window_closed",
						}, nil
					}
				}
			}
		}
		return StepResult{}, err
	}
	changed := wres.Changed
	return e.commitFrame(disp, win, bg, wres.Img, image.Rectangle{}, "", prev, act, method, &changed, wres.SettledReason, interrupted, interruptReason, wres.ElapsedMS)
}

func (e *Engine) displayForWindow(win Window) Display {
	displays, err := e.backend.Displays()
	if err == nil {
		for _, d := range displays {
			if windowOnDisplay(win, d) {
				return d
			}
		}
		if len(displays) > 0 {
			return displays[0]
		}
	}
	d, _ := e.pickDisplay(0)
	return d
}

func (e *Engine) pickDisplay(index int) (Display, error) {
	displays, err := e.backend.Displays()
	if err != nil {
		return Display{}, err
	}
	if len(displays) == 0 {
		return Display{}, fmt.Errorf("no active displays found")
	}
	if index < 0 || index >= len(displays) {
		return Display{}, fmt.Errorf("display %d out of range (0..%d)", index, len(displays)-1)
	}
	return displays[index], nil
}

func (e *Engine) commitFrame(
	disp Display,
	win *Window,
	bg bool,
	fullImg image.Image,
	cropRect image.Rectangle,
	zoomZone string,
	prev *FrameState,
	act *ActionRecord,
	method string,
	changed *bool,
	settledReason string,
	interrupted bool,
	interruptReason string,
	elapsedMS int64,
) (StepResult, error) {
	fb := fullImg.Bounds()
	var winCopy *Window
	if win != nil {
		w := refreshWindowMetrics(*win, fullImg)
		winCopy = &w
	} else if fb.Dx() > 0 && fb.Dy() > 0 {
		disp.PixelW = fb.Dx()
		disp.PixelH = fb.Dy()
		if disp.LogicalW > 0 {
			disp.Scale = math.Round(float64(disp.PixelW)/disp.LogicalW*100) / 100
		}
	}
	if cropRect.Empty() {
		cropRect = fb
	} else {
		cropRect = cropRect.Intersect(fb)
	}

	viewImg := fullImg
	if cropRect != fb {
		viewImg = CropImage(fullImg, cropRect)
	}
	render := !e.skipEncode || interrupted
	var outImg *image.RGBA
	if render {
		outImg = ResizeMaxWidth(viewImg, e.opts.MaxWidth)
	} else {
		outImg = ResizeMaxWidthFast(viewImg, e.opts.MaxWidth)
	}
	ob := outImg.Bounds()

	detStart := time.Now()
	var markedImg *image.RGBA
	var marks []Mark
	var zoneCounts map[string]int
	cropW := max(1, cropRect.Dx())
	cropH := max(1, cropRect.Dy())

	if e.opts.NoZones {
		lim := e.opts.Limit
		if lim <= 0 {
			lim = 100000
		}
		rects := uimark.Detect(outImg, lim)
		if render {
			markedImg = uimark.Overlay(outImg, rects)
		}
		marks = make([]Mark, len(rects))
		for i, r := range rects {
			c := r.Min.Add(r.Size().Div(2))
			marks[i] = Mark{
				ID:     i + 1,
				Label:  fmt.Sprintf("%d", i+1),
				Box:    rectFromImage(r),
				Center: Point{X: c.X, Y: c.Y},
				RawBox: Rect{
					X1: cropRect.Min.X + r.Min.X*cropW/max(1, ob.Dx()),
					Y1: cropRect.Min.Y + r.Min.Y*cropH/max(1, ob.Dy()),
					X2: cropRect.Min.X + r.Max.X*cropW/max(1, ob.Dx()),
					Y2: cropRect.Min.Y + r.Max.Y*cropH/max(1, ob.Dy()),
				},
			}
		}
	} else {
		zmarks := DetectZoned(outImg, e.opts.Limit, zoomZone)
		if render {
			markedImg = OverlayZoned(outImg, zmarks, zoomZone)
		}
		marks = make([]Mark, len(zmarks))
		zoneCounts = make(map[string]int, len(Zones))
		for i, zm := range zmarks {
			r := zm.Rect
			c := r.Min.Add(r.Size().Div(2))
			marks[i] = Mark{
				ID:     i + 1,
				Zone:   zm.Zone.Name,
				Label:  zm.Label,
				Box:    rectFromImage(r),
				Center: Point{X: c.X, Y: c.Y},
				RawBox: Rect{
					X1: cropRect.Min.X + r.Min.X*cropW/max(1, ob.Dx()),
					Y1: cropRect.Min.Y + r.Min.Y*cropH/max(1, ob.Dy()),
					X2: cropRect.Min.X + r.Max.X*cropW/max(1, ob.Dx()),
					Y2: cropRect.Min.Y + r.Max.Y*cropH/max(1, ob.Dy()),
				},
			}
			zoneCounts[zm.Zone.Name]++
		}
	}
	detectMS := time.Since(detStart).Milliseconds()

	seq := 1
	if prev != nil {
		seq = prev.Seq + 1
	}

	st := &FrameState{
		Seq:        seq,
		Display:    disp,
		Window:     winCopy,
		Background: bg,
		ZoomZone:   zoomZone,
		CropPx:     rectFromImage(cropRect),
		OutSize:    Size{W: ob.Dx(), H: ob.Dy()},
		Format:     e.opts.Format,
		Limit:      e.opts.Limit,
		MaxWidth:   e.opts.MaxWidth,
		LastAction: act,
	}
	if wb, ok := e.backend.(WindowBackend); ok {
		if wins, err := wb.Windows(); err == nil {
			st.WindowsSnap = wins
		}
	}

	var curOut *Point
	if p, err := e.backend.CursorPos(); err == nil {
		pCopy := p
		st.CursorScr = &pCopy
		if !bg {
			op, _ := screenToPoints(st, p)
			if op.X >= 0 && op.X < ob.Dx() && op.Y >= 0 && op.Y < ob.Dy() {
				curOut = &op
			}
		}
	}
	st.Cursor = curOut

	var actOut *Point
	if act != nil && (act.Op == "click" || act.Op == "double_click" || act.Op == "right_click" || act.Op == "middle_click" || act.Op == "drag" || act.Op == "hover") {
		op, _ := screenToPoints(st, act.Screen)
		if op.X >= 0 && op.X < ob.Dx() && op.Y >= 0 && op.Y < ob.Dy() {
			actOut = &op
			act.OutPt = &op
		}
	}
	if render && !e.opts.NoOverlay && markedImg != nil {
		DrawMarkers(markedImg, curOut, actOut)
	}

	st.Marks = marks

	th, tw, thH := Thumbnail(fullImg)
	st.PrevThumb, st.PrevThumbW, st.PrevThumbH = th, tw, thH

	if err := e.saveFrame(st, fullImg, outImg, markedImg, cropRect == fb); err != nil {
		return StepResult{}, err
	}
	if cropRect == fb {
		e.lastFullImg = fullImg
		e.lastCaptureAt = time.Now()
	}
	e.lastState = st
	e.pending = !render

	return StepResult{
		Seq:             seq,
		Display:         disp.Index,
		Screen:          disp,
		Window:          winCopy,
		Background:      bg,
		ZoomZone:        zoomZone,
		Zones:           zoneCounts,
		InputMethod:     method,
		CropPx:          st.CropPx,
		Out:             st.OutSize,
		Raw:             st.RawPath,
		Marked:          st.MarkedPath,
		MarksCount:      len(marks),
		Cursor:          curOut,
		Action:          act,
		Changed:         changed,
		SettledReason:   settledReason,
		Interrupted:     interrupted,
		InterruptReason: interruptReason,
		ElapsedMS:       elapsedMS,
		DetectMS:        detectMS,
	}, nil
}

func (e *Engine) saveFrame(st *FrameState, full image.Image, raw, marked *image.RGBA, fullView bool) error {
	if mem := e.opts.Memory; mem != nil {
		e.frame = Frame{}
		if marked != nil {
			var a, b bytes.Buffer
			if err := encodeImage(&a, marked, st.Format, e.opts.Quality); err != nil {
				return fmt.Errorf("encode marked image: %w", err)
			}
			if e.opts.KeepRaw {
				if err := encodeImage(&b, raw, st.Format, e.opts.Quality); err != nil {
					return fmt.Errorf("encode raw image: %w", err)
				}
			}
			e.frame = Frame{Marked: a.Bytes(), Raw: b.Bytes(), Size: st.OutSize, Marks: st.Marks}
		}
		// Subsequent steps use the action's location, never the typed text.
		if st.LastAction != nil {
			st.LastAction.Text = ""
		}
		mem.state, mem.full = st, full
		return nil
	}

	dir := e.opts.SessionDir
	st.FullRawPath = filepath.Join(dir, "full.jpg")
	if marked != nil {
		rawPath, markedPath, latestRaw, latestMarked := framePaths(dir, st.Seq, st.Format)
		if err := EncodeImage(marked, markedPath, st.Format, e.opts.Quality); err != nil {
			return fmt.Errorf("encode marked image: %w", err)
		}
		_ = copyFile(markedPath, latestMarked)
		st.MarkedPath = markedPath
		if e.opts.KeepRaw {
			if err := EncodeImage(raw, rawPath, st.Format, e.opts.Quality); err != nil {
				return fmt.Errorf("encode raw image: %w", err)
			}
			_ = copyFile(rawPath, latestRaw)
			st.RawPath = rawPath
		}
		if fullView {
			if err := SaveFastCache(full, st.FullRawPath); err != nil {
				return err
			}
		}
		pruneOldFrames(dir)
	}
	return SaveState(dir, st)
}

func resolveWindowQuery(wins []Window, query string) (Window, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return Window{}, fmt.Errorf("empty window query")
	}
	var num uint32
	if _, err := fmt.Sscanf(q, "%d", &num); err == nil && fmt.Sprintf("%d", num) == q {
		for _, w := range wins {
			if w.ID == num {
				return w, nil
			}
		}
		return Window{}, fmt.Errorf("window id %d not found", num)
	}
	ql := strings.ToLower(q)
	for _, w := range wins {
		if strings.ToLower(w.App) == ql {
			return w, nil
		}
	}
	for _, w := range wins {
		if strings.Contains(strings.ToLower(w.App), ql) || strings.Contains(strings.ToLower(w.Title), ql) {
			return w, nil
		}
	}
	return Window{}, fmt.Errorf("no visible window matching %q (run `ir cu windows` to list)", query)
}

func refreshWindowMetrics(w Window, img image.Image) Window {
	b := img.Bounds()
	if b.Dx() > 0 && b.Dy() > 0 {
		w.PixelW = b.Dx()
		w.PixelH = b.Dy()
		if w.LogicalW > 0 {
			w.Scale = math.Round(float64(w.PixelW)/w.LogicalW*100) / 100
		}
	}
	return w
}

// checkWindowClickAllowed updates disp to the display currently hosting win (so clicks on a
// window moved to the virtual display transparently restore main cursor/focus), while allowing
// direct in-place clicks on the main display by default.
func (e *Engine) checkWindowClickAllowed(st *FrameState, win *Window, disp *Display) error {
	if st == nil || !st.Background || win == nil {
		return nil
	}
	displays, err := e.backend.Displays()
	if err == nil {
		for _, d := range displays {
			if windowOnDisplay(*win, d) {
				*disp = d
				break
			}
		}
	}
	return nil
}

// enterVirtualDisplayContext saves the user's main-display cursor and frontmost app,
// optionally pre-activates the target window on the virtual display so the very first click
// lands directly on controls (instead of wasting a click on activation), and returns a single
// restore function that snaps both cursor and focus back to the main display.
func (e *Engine) enterVirtualDisplayContext(disp Display, win *Window, pt *FloatPoint, activateTarget bool) func() {
	if disp.Main {
		return func() {}
	}
	vb, ok := e.backend.(VirtualDisplayBackend)
	if !ok {
		return func() {}
	}
	origCursor, cursorErr := e.backend.CursorPos()
	origPID := vb.FrontmostPID()

	var targetPID int32
	if activateTarget {
		if win != nil {
			targetPID = win.PID
		} else if wb, ok := e.backend.(WindowBackend); ok {
			if wins, err := wb.Windows(); err == nil {
				if pt != nil {
					if top := topWindowAt(wins, *pt); top != nil {
						targetPID = top.PID
					}
				}
				if targetPID == 0 {
					for _, w := range wins {
						if windowOnDisplay(w, disp) {
							targetPID = w.PID
							break
						}
					}
				}
			}
		}
		if targetPID > 0 && targetPID != origPID {
			_ = vb.ActivatePID(targetPID)
			time.Sleep(50 * time.Millisecond)
		}
	}

	return func() {
		if cursorErr == nil {
			_ = vb.WarpCursor(origCursor)
		}
		if activateTarget && origPID > 0 {
			if cur := vb.FrontmostPID(); cur != origPID {
				_ = vb.ActivatePID(origPID)
			}
		}
	}
}

func dist(a, b FloatPoint) float64 {
	dx := a.X - b.X
	dy := a.Y - b.Y
	return math.Hypot(dx, dy)
}

func clampStep(rem, maxStep int) int {
	if rem > maxStep {
		return maxStep
	}
	if rem < -maxStep {
		return -maxStep
	}
	return rem
}
