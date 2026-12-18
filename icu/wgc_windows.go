//go:build windows

package icu

import (
	"fmt"
	"image"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	combase = windows.NewLazySystemDLL("combase.dll")
	d3d11   = windows.NewLazySystemDLL("d3d11.dll")

	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoUninitialize         = combase.NewProc("RoUninitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procWinCreateString        = combase.NewProc("WindowsCreateString")
	procWinDeleteString        = combase.NewProc("WindowsDeleteString")

	procD3D11CreateDevice                    = d3d11.NewProc("D3D11CreateDevice")
	procCreateDirect3D11DeviceFromDXGIDevice = d3d11.NewProc("CreateDirect3D11DeviceFromDXGIDevice")
)

var (
	// IGraphicsCaptureItemInterop {3628e81b-3cac-4c60-b7f4-23ce0e0c3356}
	iidGraphicsCaptureItemInterop = windows.GUID{Data1: 0x3628e81b, Data2: 0x3cac, Data3: 0x4c60, Data4: [8]byte{0xb7, 0xf4, 0x23, 0xce, 0x0e, 0x0c, 0x33, 0x56}}
	// IGraphicsCaptureItem {79c3f95b-31f7-4ec2-a464-632ef5d30760}
	iidGraphicsCaptureItem = windows.GUID{Data1: 0x79c3f95b, Data2: 0x31f7, Data3: 0x4ec2, Data4: [8]byte{0xa4, 0x64, 0x63, 0x2e, 0xf5, 0xd3, 0x07, 0x60}}
	// IDirect3D11CaptureFramePoolStatics2 {589b103f-6bbc-5df5-a991-02e28b3b66d5}
	iidCaptureFramePoolStatics2 = windows.GUID{Data1: 0x589b103f, Data2: 0x6bbc, Data3: 0x5df5, Data4: [8]byte{0xa9, 0x91, 0x02, 0xe2, 0x8b, 0x3b, 0x66, 0xd5}}
	// IDirect3DDxgiInterfaceAccess {a9b3d012-3df2-4ee3-b8d1-8695ef457a3c}
	iidDXGIInterfaceAccess = windows.GUID{Data1: 0xa9b3d012, Data2: 0x3df2, Data3: 0x4ee3, Data4: [8]byte{0xb8, 0xd1, 0x86, 0x95, 0xef, 0x45, 0x7a, 0x3c}}
	// IDXGIDevice {54ec77fa-1377-44e6-8c32-88fd5f44c84c}
	iidDXGIDevice = windows.GUID{Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6, Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	// ID3D11Texture2D {6f15aaf2-d208-4e89-9ab4-489535d34f9c}
	iidD3D11Texture2D = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	// IClosable {30d5a829-7fa4-4026-83bb-d75bae4ea99e}
	iidClosable = windows.GUID{Data1: 0x30d5a829, Data2: 0x7fa4, Data3: 0x4026, Data4: [8]byte{0x83, 0xbb, 0xd7, 0x5b, 0xae, 0x4e, 0xa9, 0x9e}}
	// IGraphicsCaptureSession3 {f2cdd966-22ae-5ea1-9596-3a289344c3be} (Win11+: IsBorderRequired)
	iidCaptureSession3 = windows.GUID{Data1: 0xf2cdd966, Data2: 0x22ae, Data3: 0x5ea1, Data4: [8]byte{0x95, 0x96, 0x3a, 0x28, 0x93, 0x44, 0xc3, 0xbe}}
)

const (
	roInitMultithreaded = 1

	d3dDriverTypeHardware   = 1
	d3dCreateDeviceBGRA     = 0x20
	dxgiFormatB8G8R8A8Unorm = 87
	d3d11UsageStaging       = 3
	d3d11CPUAccessRead      = 0x20000
	d3d11MapRead            = 1

	// Verified COM/WinRT vtable slots.
	slotQueryInterface              = 0
	slotRelease                     = 2
	slotInteropCreateForWindow      = 3
	slotCaptureItemGetSize          = 7
	slotFramePoolCreateFreeThreaded = 6
	slotFramePoolTryGetNextFrame    = 7
	slotFramePoolCreateSession      = 10
	slotCaptureSessionStart         = 6
	slotCaptureSession3PutBorder    = 7
	slotCaptureFrameGetSurface      = 6
	slotDXGIAccessGetInterface      = 3
	slotClosableClose               = 6
	slotD3D11DeviceCreateTexture2D  = 5
	slotD3D11DeviceGetImmContext    = 40
	slotD3D11Tex2DGetDesc           = 10
	slotD3D11CtxMap                 = 14
	slotD3D11CtxUnmap               = 15
	slotD3D11CtxCopyResource        = 47
)

type wgcSizeInt32 struct {
	W, H int32
}

type d3d11Texture2DDesc struct {
	Width, Height     uint32
	MipLevels         uint32
	ArraySize         uint32
	Format            uint32
	SampleCount       uint32
	SampleQuality     uint32
	Usage             uint32
	BindFlags         uint32
	CPUAccessFlags    uint32
	MiscFlags         uint32
}

type d3d11MappedSubresource struct {
	Data       unsafe.Pointer
	RowPitch   uint32
	DepthPitch uint32
}

func closeAndRelease(o uiaObj) {
	if o == nil {
		return
	}
	var closable uiaObj
	if callUIA(o, slotQueryInterface, uintptr(unsafe.Pointer(&iidClosable)), uintptr(unsafe.Pointer(&closable))) == 0 && closable != nil {
		callUIA(closable, slotClosableClose)
		releaseUIA(closable)
	}
	releaseUIA(o)
}

func makeHString(s string) (uintptr, error) {
	u := utf16.Encode([]rune(s))
	if len(u) == 0 {
		return 0, nil
	}
	var hs uintptr
	hr, _, _ := procWinCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(&hs)))
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString: %#x", hr)
	}
	return hs, nil
}

func disableWGCBorder(sess uiaObj) {
	var sess3 uiaObj
	if callUIA(sess, slotQueryInterface, uintptr(unsafe.Pointer(&iidCaptureSession3)), uintptr(unsafe.Pointer(&sess3))) == 0 && sess3 != nil {
		callUIA(sess3, slotCaptureSession3PutBorder, 0)
		releaseUIA(sess3)
	}
}

// wgcWindowSession keeps one D3D11 + WGC frame pool alive for an HWND across
// repeated live-preview ticks, avoiding per-frame session recreation and yellow
// border flicker while returning the last frame immediately when static.
type wgcWindowSession struct {
	hwnd    windows.HWND
	w, h    int32
	dev     uiaObj
	ctx     uiaObj
	dxgiDev uiaObj
	rtDev   uiaObj
	item    uiaObj
	pool    uiaObj
	sess    uiaObj
	last    *image.RGBA
}

func openWGCWindowSession(h windows.HWND) (*wgcWindowSession, error) {
	if procRoGetActivationFactory.Find() != nil || procCreateDirect3D11DeviceFromDXGIDevice.Find() != nil {
		return nil, fmt.Errorf("WGC unavailable on this Windows build")
	}
	procRoInitialize.Call(roInitMultithreaded)

	s := &wgcWindowSession{hwnd: h}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()

	hr, _, _ := procD3D11CreateDevice.Call(0, d3dDriverTypeHardware, 0, d3dCreateDeviceBGRA, 0, 0, 7, uintptr(unsafe.Pointer(&s.dev)), 0, uintptr(unsafe.Pointer(&s.ctx)))
	if hr != 0 || s.dev == nil || s.ctx == nil {
		return nil, fmt.Errorf("D3D11CreateDevice: %#x", hr)
	}
	if callUIA(s.dev, slotQueryInterface, uintptr(unsafe.Pointer(&iidDXGIDevice)), uintptr(unsafe.Pointer(&s.dxgiDev))) != 0 || s.dxgiDev == nil {
		return nil, fmt.Errorf("QueryInterface(IDXGIDevice) failed")
	}
	hr, _, _ = procCreateDirect3D11DeviceFromDXGIDevice.Call(uintptr(unsafe.Pointer(s.dxgiDev)), uintptr(unsafe.Pointer(&s.rtDev)))
	if hr != 0 || s.rtDev == nil {
		return nil, fmt.Errorf("CreateDirect3D11DeviceFromDXGIDevice: %#x", hr)
	}

	itemName, err := makeHString("Windows.Graphics.Capture.GraphicsCaptureItem")
	if err != nil {
		return nil, err
	}
	defer procWinDeleteString.Call(itemName)

	var interop uiaObj
	hr, _, _ = procRoGetActivationFactory.Call(itemName, uintptr(unsafe.Pointer(&iidGraphicsCaptureItemInterop)), uintptr(unsafe.Pointer(&interop)))
	if hr != 0 || interop == nil {
		return nil, fmt.Errorf("RoGetActivationFactory(GraphicsCaptureItem): %#x", hr)
	}
	defer releaseUIA(interop)

	if callUIA(interop, slotInteropCreateForWindow, uintptr(h), uintptr(unsafe.Pointer(&iidGraphicsCaptureItem)), uintptr(unsafe.Pointer(&s.item))) != 0 || s.item == nil {
		return nil, fmt.Errorf("CreateForWindow failed")
	}
	var sz wgcSizeInt32
	if callUIA(s.item, slotCaptureItemGetSize, uintptr(unsafe.Pointer(&sz))) != 0 || sz.W < 1 || sz.H < 1 || int64(sz.W)*int64(sz.H) > 64<<20 {
		return nil, fmt.Errorf("invalid WGC item size %dx%d", sz.W, sz.H)
	}
	s.w, s.h = sz.W, sz.H

	poolName, err := makeHString("Windows.Graphics.Capture.Direct3D11CaptureFramePool")
	if err != nil {
		return nil, err
	}
	defer procWinDeleteString.Call(poolName)

	var poolStatics uiaObj
	hr, _, _ = procRoGetActivationFactory.Call(poolName, uintptr(unsafe.Pointer(&iidCaptureFramePoolStatics2)), uintptr(unsafe.Pointer(&poolStatics)))
	if hr != 0 || poolStatics == nil {
		return nil, fmt.Errorf("RoGetActivationFactory(FramePoolStatics2): %#x", hr)
	}
	defer releaseUIA(poolStatics)

	packedSize := uintptr(uint32(sz.W)) | uintptr(uint32(sz.H))<<32
	if callUIA(poolStatics, slotFramePoolCreateFreeThreaded, uintptr(unsafe.Pointer(s.rtDev)), dxgiFormatB8G8R8A8Unorm, 2, packedSize, uintptr(unsafe.Pointer(&s.pool))) != 0 || s.pool == nil {
		return nil, fmt.Errorf("CreateFreeThreaded failed")
	}
	if callUIA(s.pool, slotFramePoolCreateSession, uintptr(unsafe.Pointer(s.item)), uintptr(unsafe.Pointer(&s.sess))) != 0 || s.sess == nil {
		return nil, fmt.Errorf("CreateCaptureSession failed")
	}
	disableWGCBorder(s.sess)
	if callUIA(s.sess, slotCaptureSessionStart) != 0 {
		return nil, fmt.Errorf("StartCapture failed")
	}
	ok = true
	return s, nil
}

func (s *wgcWindowSession) Close() {
	if s == nil {
		return
	}
	closeAndRelease(s.sess)
	closeAndRelease(s.pool)
	releaseUIA(s.item)
	releaseUIA(s.rtDev)
	releaseUIA(s.dxgiDev)
	releaseUIA(s.ctx)
	releaseUIA(s.dev)
	s.sess, s.pool, s.item, s.rtDev, s.dxgiDev, s.ctx, s.dev = nil, nil, nil, nil, nil, nil, nil
	s.last = nil
}

func (s *wgcWindowSession) sameSize() bool {
	var sz wgcSizeInt32
	return callUIA(s.item, slotCaptureItemGetSize, uintptr(unsafe.Pointer(&sz))) == 0 && sz.W == s.w && sz.H == s.h
}

func (s *wgcWindowSession) grab() (*image.RGBA, error) {
	// Drain queued frames so we always decode the latest composed frame.
	var latest uiaObj
	for {
		var next uiaObj
		if callUIA(s.pool, slotFramePoolTryGetNextFrame, uintptr(unsafe.Pointer(&next))) != 0 || next == nil {
			break
		}
		if latest != nil {
			closeAndRelease(latest)
		}
		latest = next
	}
	if latest == nil {
		if s.last != nil {
			return s.last, nil
		}
		deadline := time.Now().Add(400 * time.Millisecond)
		for time.Now().Before(deadline) {
			if callUIA(s.pool, slotFramePoolTryGetNextFrame, uintptr(unsafe.Pointer(&latest))) == 0 && latest != nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if latest == nil {
			return nil, fmt.Errorf("WGC timed out waiting for frame")
		}
	}
	defer closeAndRelease(latest)

	img, err := readWGCFrame(s.dev, s.ctx, latest)
	if err != nil {
		return nil, err
	}
	s.last = img
	return img, nil
}

func readWGCFrame(dev, ctx, frame uiaObj) (*image.RGBA, error) {
	var surf uiaObj
	if callUIA(frame, slotCaptureFrameGetSurface, uintptr(unsafe.Pointer(&surf))) != 0 || surf == nil {
		return nil, fmt.Errorf("frame.Surface failed")
	}
	defer releaseUIA(surf)

	var access uiaObj
	if callUIA(surf, slotQueryInterface, uintptr(unsafe.Pointer(&iidDXGIInterfaceAccess)), uintptr(unsafe.Pointer(&access))) != 0 || access == nil {
		return nil, fmt.Errorf("QueryInterface(IDirect3DDxgiInterfaceAccess) failed")
	}
	defer releaseUIA(access)

	var srcTex uiaObj
	if callUIA(access, slotDXGIAccessGetInterface, uintptr(unsafe.Pointer(&iidD3D11Texture2D)), uintptr(unsafe.Pointer(&srcTex))) != 0 || srcTex == nil {
		return nil, fmt.Errorf("GetInterface(ID3D11Texture2D) failed")
	}
	defer releaseUIA(srcTex)

	var desc d3d11Texture2DDesc
	callUIA(srcTex, slotD3D11Tex2DGetDesc, uintptr(unsafe.Pointer(&desc)))
	if desc.Width == 0 || desc.Height == 0 || uint64(desc.Width)*uint64(desc.Height) > 64<<20 {
		return nil, fmt.Errorf("invalid WGC texture size %dx%d", desc.Width, desc.Height)
	}

	stagingDesc := desc
	stagingDesc.Usage = d3d11UsageStaging
	stagingDesc.BindFlags = 0
	stagingDesc.CPUAccessFlags = d3d11CPUAccessRead
	stagingDesc.MiscFlags = 0

	var staging uiaObj
	if callUIA(dev, slotD3D11DeviceCreateTexture2D, uintptr(unsafe.Pointer(&stagingDesc)), 0, uintptr(unsafe.Pointer(&staging))) != 0 || staging == nil {
		return nil, fmt.Errorf("CreateTexture2D(staging) failed")
	}
	defer releaseUIA(staging)

	callUIA(ctx, slotD3D11CtxCopyResource, uintptr(unsafe.Pointer(staging)), uintptr(unsafe.Pointer(srcTex)))

	var mapped d3d11MappedSubresource
	if callUIA(ctx, slotD3D11CtxMap, uintptr(unsafe.Pointer(staging)), 0, d3d11MapRead, 0, uintptr(unsafe.Pointer(&mapped))) != 0 || mapped.Data == nil {
		return nil, fmt.Errorf("ID3D11DeviceContext::Map failed")
	}
	defer callUIA(ctx, slotD3D11CtxUnmap, uintptr(unsafe.Pointer(staging)), 0)

	w, ht := int(desc.Width), int(desc.Height)
	pitch := int(mapped.RowPitch)
	if pitch < w*4 {
		return nil, fmt.Errorf("unexpected row pitch %d for width %d", pitch, w)
	}
	raw := unsafe.Slice((*byte)(mapped.Data), pitch*ht)
	img := image.NewRGBA(image.Rect(0, 0, w, ht))
	for y := 0; y < ht; y++ {
		srcRow := raw[y*pitch : y*pitch+w*4]
		dstRow := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := 0; x < w*4; x += 4 {
			dstRow[x] = srcRow[x+2]
			dstRow[x+1] = srcRow[x+1]
			dstRow[x+2] = srcRow[x]
			dstRow[x+3] = 255
		}
	}
	return img, nil
}

// captureWindowWGC captures a non-minimized window via Windows.Graphics.Capture
// (DWM composition frame), handling occluded GPU/Chromium/DirectX windows cleanly.
// Callers fall back to PrintWindow when WGC is unavailable or returns an error.
func captureWindowWGC(h windows.HWND) (*image.RGBA, error) {
	sess, err := openWGCWindowSession(h)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	return sess.grab()
}

// Keep syscall referenced on all Windows builds even if helper changes.
var _ = syscall.SyscallN
