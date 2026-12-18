//go:build darwin

package icu

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type darwinAXAPI struct {
	elementAtPosition func(app uintptr, x, y float32, out *uintptr) int32
	actionNames       func(el uintptr, out *uintptr) int32
	performAction     func(el uintptr, action uintptr) int32
	setTimeout        func(el uintptr, seconds float32) int32
	valueGet          func(v uintptr, typ uint32, out unsafe.Pointer) bool
}

var (
	axOnce sync.Once
	axAPI  *darwinAXAPI
	axErr  error
	// Apps already asked to build their accessibility tree.
	axAsked sync.Map
)

func loadAXAPI() (*darwinAXAPI, error) {
	axOnce.Do(func() {
		as, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			axErr = err
			return
		}
		api := &darwinAXAPI{}
		purego.RegisterLibFunc(&api.elementAtPosition, as, "AXUIElementCopyElementAtPosition")
		purego.RegisterLibFunc(&api.actionNames, as, "AXUIElementCopyActionNames")
		purego.RegisterLibFunc(&api.performAction, as, "AXUIElementPerformAction")
		purego.RegisterLibFunc(&api.setTimeout, as, "AXUIElementSetMessagingTimeout")
		purego.RegisterLibFunc(&api.valueGet, as, "AXValueGetValue")
		axAPI = api
	})
	return axAPI, axErr
}

// A click on a point never means pressing the page or window around it.
var axWholeRoles = map[string]bool{
	"AXApplication": true, "AXWindow": true, "AXSheet": true, "AXDrawer": true,
	"AXWebArea": true, "AXScrollArea": true, "AXSplitGroup": true, "AXBrowser": true,
	"AXLayoutArea": true, "AXTable": true, "AXOutline": true, "AXList": true,
}

// A click in a text field puts the caret where it lands: only a mouse event does that.
var axTextRoles = map[string]bool{"AXTextField": true, "AXTextArea": true, "AXComboBox": true}

// Controls a click means. Text inside one, or an image, says AXPress too,
// but the control is what the page listens on.
var axControlRoles = map[string]bool{
	"AXLink": true, "AXButton": true, "AXMenuItem": true, "AXMenuBarItem": true, "AXMenuButton": true,
	"AXCheckBox": true, "AXRadioButton": true, "AXPopUpButton": true, "AXDisclosureTriangle": true,
	"AXTab": true, "AXCell": true, "AXRow": true,
}

// Press performs AXPress on the control under pt in the bound window: the
// nearest control there, else the nearest element that takes AXPress, none
// of them bigger than a quarter of the window. Like Codex's computer use, this clicks without a pointer event,
// so it works the same in a covered window. False: none there; the caller
// sends mouse events instead.
func (b *darwinInput) Press(pt FloatPoint) (bool, error) {
	ax, err := loadAXAPI()
	if err != nil {
		return false, nil
	}
	vapi, err := loadVDispAPI()
	if err != nil || vapi.axGetWindow == nil {
		return false, nil
	}
	wapi, err := loadWinAPI()
	if err != nil {
		return false, nil
	}
	app := vapi.axCreateApplication(b.window.PID)
	if app == 0 {
		return false, nil
	}
	defer b.cg.cfRelease(app)
	ax.setTimeout(app, 1)
	str := func(s string) uintptr { return b.cfStr(wapi, s) }
	if _, asked := axAsked.LoadOrStore(b.window.PID, true); !asked {
		// Chromium and Electron build their tree only once an assistant asks.
		attr := str("AXManualAccessibility")
		yes := objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithBool:"), true)
		vapi.axSetAttr(app, attr, uintptr(yes))
		b.cg.cfRelease(attr)
	}
	var held []uintptr
	defer func() {
		for _, r := range held {
			b.cg.cfRelease(r)
		}
	}()
	attr := func(el uintptr, name string) uintptr {
		k := str(name)
		defer b.cg.cfRelease(k)
		var v uintptr
		if vapi.axCopyAttr(el, k, &v) != 0 || v == 0 {
			return 0
		}
		held = append(held, v)
		return v
	}
	// Hit-test the bound window itself: Gecko answers an app-wide hit test
	// from whichever of its windows has the point, covered or not.
	scope := app
	if wins := attr(app, "AXWindows"); wins != 0 {
		for i := range wapi.cfArrayGetCount(wins) {
			w := wapi.cfArrayGetValueAtIndex(wins, i)
			var id uint32
			if w != 0 && vapi.axGetWindow(w, &id) == 0 && id == b.window.ID {
				scope = w
				break
			}
		}
	}
	var el uintptr
	if ax.elementAtPosition(scope, float32(pt.X), float32(pt.Y), &el) != 0 || el == 0 {
		return false, nil
	}
	held = append(held, el)
	// The element must be in the bound window, not another window of the app.
	var wid uint32
	if w := attr(el, "AXWindow"); w == 0 || vapi.axGetWindow(w, &wid) != 0 || wid != b.window.ID {
		return false, nil
	}
	limit := b.window.LogicalW * b.window.LogicalH / 4
	var first uintptr
	for cur, depth := el, 0; cur != 0 && depth < 5; cur, depth = attr(cur, "AXParent"), depth+1 {
		role := b.goStr(wapi, attr(cur, "AXRole"))
		if axWholeRoles[role] || axTextRoles[role] {
			break
		}
		var at cgPoint
		var size cgSize
		pos, sz := attr(cur, "AXPosition"), attr(cur, "AXSize")
		if pos == 0 || sz == 0 || !ax.valueGet(pos, axValueCGPointType, unsafe.Pointer(&at)) || !ax.valueGet(sz, axValueCGSizeType, unsafe.Pointer(&size)) {
			return false, nil
		}
		if size.W*size.H > limit || pt.X < at.X-1 || pt.Y < at.Y-1 || pt.X > at.X+size.W+1 || pt.Y > at.Y+size.H+1 {
			break
		}
		if !b.axCan(ax, wapi, cur, "AXPress") {
			continue
		}
		if axControlRoles[role] {
			first = cur
			break
		}
		if first == 0 {
			first = cur
		}
	}
	if first == 0 {
		return false, nil
	}
	k := str("AXPress")
	defer b.cg.cfRelease(k)
	if ax.performAction(first, k) != 0 {
		return false, nil
	}
	b.Point(pt, true)
	b.Point(pt, false)
	return true, nil
}

func (b *darwinInput) axCan(ax *darwinAXAPI, wapi *darwinWinAPI, el uintptr, action string) bool {
	var names uintptr
	if ax.actionNames(el, &names) != 0 || names == 0 {
		return false
	}
	defer b.cg.cfRelease(names)
	for i := range wapi.cfArrayGetCount(names) {
		if b.goStr(wapi, wapi.cfArrayGetValueAtIndex(names, i)) == action {
			return true
		}
	}
	return false
}
