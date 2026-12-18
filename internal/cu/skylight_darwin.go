//go:build darwin

package cu

import (
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

// SkyLight's private event routes, as Cua Driver (trycua/cua, MIT) uses them
// to reach a background window without the person's pointer or keyboard:
//
//   - SLEventPostToPid posts through the activity monitor, unlike the public
//     CGEventPostToPid, so Chromium and Catalyst accept the event as input.
//   - SLPSPostEventRecordTo hands one process AppKit's own "application
//     activated" record for one window: that window becomes key inside its
//     app, unraised, while the person's front app keeps its key window.
//
// Each is optional: without it the public route is used.
type darwinSL struct {
	postToPid   func(pid int32, ev uintptr)
	postRecord  func(psn *[8]byte, rec *[0xF8]byte) int32
	connID      func() uint32
	windowOwner func(cid, wid uint32, owner *uint32) int32
	connPSN     func(cid uint32, psn *[8]byte) int32
	frontPSN    func(psn *[8]byte) int32
}

var (
	slOnce sync.Once
	slAPI  darwinSL
)

func loadSL() *darwinSL {
	slOnce.Do(func() {
		lib, err := purego.Dlopen("/System/Library/PrivateFrameworks/SkyLight.framework/SkyLight", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			return
		}
		reg := func(fptr any, name string) {
			if sym, err := purego.Dlsym(lib, name); err == nil && sym != 0 {
				purego.RegisterFunc(fptr, sym)
			}
		}
		reg(&slAPI.postToPid, "SLEventPostToPid")
		reg(&slAPI.postRecord, "SLPSPostEventRecordTo")
		reg(&slAPI.connID, "CGSMainConnectionID")
		reg(&slAPI.windowOwner, "SLSGetWindowOwner")
		reg(&slAPI.connPSN, "SLSGetConnectionPSN")
		reg(&slAPI.frontPSN, "_SLPSGetFrontProcess")
	})
	return &slAPI
}

// windowPSN is the process serial number of the window's owner.
func (s *darwinSL) windowPSN(wid uint32) (psn [8]byte, ok bool) {
	if s.connID == nil || s.windowOwner == nil || s.connPSN == nil {
		return psn, false
	}
	var owner uint32
	if s.windowOwner(s.connID(), wid, &owner) != 0 || owner == 0 {
		return psn, false
	}
	return psn, s.connPSN(owner, &psn) == 0
}

// activation posts AppKit's application (de)activated record for wid to its
// own process alone (type 0x0d, subtype 1 or 2 at 0x8a, window at 0x3c).
func (s *darwinSL) activation(psn [8]byte, wid uint32, active bool) bool {
	var rec [0xF8]byte
	rec[0x04] = 0xF8
	rec[0x08] = 0x0D
	rec[0x3C], rec[0x3D], rec[0x3E], rec[0x3F] = byte(wid), byte(wid>>8), byte(wid>>16), byte(wid>>24)
	rec[0x8A] = 2
	if active {
		rec[0x8A] = 1
	}
	return s.postRecord(&psn, &rec) == 0
}

// keyWithoutRaise makes wid the key window of its app when that app is in
// the background, so it handles pointer events as a key window would. It
// reports whether it did; the caller undoes it once the gesture is over.
func (s *darwinSL) keyWithoutRaise(wid uint32) bool {
	if s.postRecord == nil || s.frontPSN == nil {
		return false
	}
	psn, ok := s.windowPSN(wid)
	if !ok {
		return false
	}
	var front [8]byte
	if s.frontPSN(&front) != 0 || front == psn {
		return false
	}
	if !s.activation(psn, wid, true) {
		return false
	}
	// AppKit updates its key-window routing before the first event arrives.
	time.Sleep(50 * time.Millisecond)
	return true
}

// release ends keyWithoutRaise: the app no longer believes it is active.
func (s *darwinSL) release(wid uint32) {
	if psn, ok := s.windowPSN(wid); ok {
		s.activation(psn, wid, false)
	}
}
