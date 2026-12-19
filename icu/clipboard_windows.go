//go:build windows

package icu

import (
	"fmt"
	"unicode/utf16"
	"unsafe"
)

var (
	procGetClipboardData       = user32.NewProc("GetClipboardData")
	procIsClipboardFormatAvail = user32.NewProc("IsClipboardFormatAvailable")
	procGlobalSize             = kernel32.NewProc("GlobalSize")
)

const cfUnicodeText = 13

// ReadClipboard reads plain UTF-8 text from the Windows clipboard.
func ReadClipboard() (string, error) {
	if avail, _, _ := procIsClipboardFormatAvail.Call(cfUnicodeText); avail == 0 {
		return "", nil
	}
	if r, _, err := procOpenClipboard.Call(0); r == 0 {
		return "", fmt.Errorf("OpenClipboard: %v", err)
	}
	defer procCloseClipboard.Call()

	h, _, err := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", fmt.Errorf("GetClipboardData: %v", err)
	}
	szBytes, _, _ := procGlobalSize.Call(h)
	ptr, _, err := procGlobalLock.Call(h)
	if ptr == 0 {
		return "", fmt.Errorf("GlobalLock: %v", err)
	}
	defer procGlobalUnlock.Call(h)

	maxUnits := int(szBytes / 2)
	if maxUnits <= 0 {
		return "", nil
	}
	if maxUnits > 8<<20 {
		maxUnits = 8 << 20
	}
	buf := make([]uint16, maxUnits)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, uintptr(maxUnits*2))
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return string(utf16.Decode(buf[:n])), nil
}

// WriteClipboard writes plain UTF-8 text to the Windows clipboard.
func WriteClipboard(text string) error {
	return setClipboard(text)
}
