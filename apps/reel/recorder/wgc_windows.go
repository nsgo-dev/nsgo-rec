//go:build windows

package recorder

import (
	"errors"
	"time"
	"unsafe"
)

// Windows.Graphics.Capture through its ABI interfaces (windows.graphics.capture.h, windows.graphics.capture.interop.h, windows.graphics.directx.direct3d11.interop.h). A WinRT interface's vtable starts with IInspectable's six methods (IUnknown's three, GetIids, GetRuntimeClassName, GetTrustLevel), then the interface's own in IDL order, property getters before setters. The slots NSGo's internal/platform/windows/capture_composited.go uses (CreateForWindow, Size, CreateFreeThreaded, TryGetNextFrame, CreateCaptureSession, StartCapture, put_IsCursorCaptureEnabled, Surface, ContentSize, Close, GetInterface) are the same here.
const (
	wgcInteropCreateForWindow  = 3 // IGraphicsCaptureItemInterop: IUnknown, then CreateForWindow, CreateForMonitor
	wgcInteropCreateForMonitor = 4
	wgcItemSize                = 7 // IGraphicsCaptureItem: DisplayName 6, Size 7, add_Closed 8, remove_Closed 9
	wgcPoolStaticsFreeThreaded = 6 // IDirect3D11CaptureFramePoolStatics2: CreateFreeThreaded
	wgcPoolRecreate            = 6 // IDirect3D11CaptureFramePool: Recreate 6, TryGetNextFrame 7, add_FrameArrived 8, remove_FrameArrived 9, CreateCaptureSession 10
	wgcPoolTryGetNextFrame     = 7
	wgcPoolCreateSession       = 10
	wgcSessionStart            = 6 // IGraphicsCaptureSession: StartCapture
	wgcSession2SetCursor       = 7 // IGraphicsCaptureSession2: get_IsCursorCaptureEnabled 6, put 7
	wgcSession3SetBorder       = 7 // IGraphicsCaptureSession3: get_IsBorderRequired 6, put 7
	wgcFrameSurface            = 6 // IDirect3D11CaptureFrame: Surface 6, SystemRelativeTime 7, ContentSize 8
	wgcFrameTime               = 7
	wgcFrameContentSize        = 8
	wgcClosableClose           = 6 // IClosable
	wgcAccessGetInterface      = 3 // IDirect3DDxgiInterfaceAccess: IUnknown, then GetInterface
)

var (
	iidCaptureItemInterop  = parseGUID("3628e81b-3cac-4c60-b7f4-23ce0e0c3356")
	iidCaptureItem         = parseGUID("79c3f95b-31f7-4ec2-a464-632ef5d30760")
	iidCapturePoolStatics2 = parseGUID("589b103f-6bbc-5df5-a991-02e28b3b66d5")
	iidCaptureSession2     = parseGUID("2c39ae40-7d2e-5044-804e-8b6799d4cf9e")
	iidCaptureSession3     = parseGUID("f2cdd966-22ae-5ea1-9596-3a289344c3be")
	iidClosable            = parseGUID("30d5a829-7fa4-4026-83bb-d75bae4ea99e")
	iidDxgiInterfaceAccess = parseGUID("a9b3d012-3df2-4ee3-b8d1-8695f457d3c1")
)

// wgcBuffers is how many frames the pool holds: one the loop reads while the system renders the next.
const wgcBuffers = 2

// wgcCapture is one capture session on a monitor or a window, with the device it renders into. Every method runs on the capture loop's thread, which entered the WinRT multithreaded apartment.
type wgcCapture struct {
	device  *comObject // ID3D11Device
	winrt   *comObject // IDirect3DDevice
	item    *comObject // IGraphicsCaptureItem
	pool    *comObject // IDirect3D11CaptureFramePool
	session *comObject // IGraphicsCaptureSession
	// poolW and poolH are the size the pool's textures were made at.
	poolW, poolH int32
}

// openCapture prepares a capture of the monitor hmonitor, or of the window hwnd when it is not zero, drawing the pointer when cursor is true and asking for no yellow border where the system allows it. start begins it.
func openCapture(hmonitor, hwnd uintptr, cursor bool) (_ *wgcCapture, err error) {
	c := &wgcCapture{}
	defer func() {
		if err != nil {
			c.close()
		}
	}()
	if c.device, err = createDevice(); err != nil {
		return nil, err
	}
	dxgi := c.device.query(&iidDXGIDevice)
	if dxgi == nil {
		return nil, errors.New("recorder: the Direct3D device has no DXGI device")
	}
	hr, _, _ := procCreateDirect3D11DeviceFromDXGIDevice.Call(dxgi.ptr(), uintptr(unsafe.Pointer(&c.winrt)))
	dxgi.release()
	if failed(hr) {
		return nil, hresultError("wrapping the Direct3D device for capture", hr)
	}

	interop, err := activationFactory("Windows.Graphics.Capture.GraphicsCaptureItem", &iidCaptureItemInterop)
	if err != nil {
		return nil, err
	}
	if hwnd != 0 {
		hr = interop.call(wgcInteropCreateForWindow, hwnd, uintptr(unsafe.Pointer(&iidCaptureItem)), uintptr(unsafe.Pointer(&c.item)))
	} else {
		hr = interop.call(wgcInteropCreateForMonitor, hmonitor, uintptr(unsafe.Pointer(&iidCaptureItem)), uintptr(unsafe.Pointer(&c.item)))
	}
	interop.release()
	if failed(hr) {
		return nil, hresultError("choosing what to capture", hr)
	}
	var size [2]int32
	if hr := c.item.call(wgcItemSize, uintptr(unsafe.Pointer(&size))); failed(hr) || size[0] <= 0 || size[1] <= 0 {
		return nil, errors.New("recorder: the capture has no size")
	}

	statics, err := activationFactory("Windows.Graphics.Capture.Direct3D11CaptureFramePool", &iidCapturePoolStatics2)
	if err != nil {
		return nil, err
	}
	hr = statics.call(wgcPoolStaticsFreeThreaded, c.winrt.ptr(), dxgiFormatBGRA, wgcBuffers, sizeArg(size[0], size[1]), uintptr(unsafe.Pointer(&c.pool)))
	statics.release()
	if failed(hr) {
		return nil, hresultError("creating the capture frame pool", hr)
	}
	c.poolW, c.poolH = size[0], size[1]
	if hr := c.pool.call(wgcPoolCreateSession, c.item.ptr(), uintptr(unsafe.Pointer(&c.session))); failed(hr) {
		return nil, hresultError("creating the capture session", hr)
	}
	if s2 := c.session.query(&iidCaptureSession2); s2 != nil {
		s2.call(wgcSession2SetCursor, boolArg(cursor))
		s2.release()
	}
	// Windows 11 lets an app drop the yellow border; on Windows 10 the interface is missing or refuses, and the border stays.
	if s3 := c.session.query(&iidCaptureSession3); s3 != nil {
		s3.call(wgcSession3SetBorder, 0)
		s3.release()
	}
	return c, nil
}

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// start begins capturing; frames arrive in the pool from then on.
func (c *wgcCapture) start() error {
	if hr := c.session.call(wgcSessionStart); failed(hr) {
		return hresultError("starting the capture", hr)
	}
	return nil
}

// wgcFrame is a frame taken from the pool, which close returns to it.
type wgcFrame struct {
	obj *comObject // IDirect3D11CaptureFrame
	// t is SystemRelativeTime, on the QueryPerformanceCounter clock.
	t time.Duration
	// w and h are its content size: the item's size when the frame was rendered, which for a window that changed size differs from the pool's.
	w, h int32
}

// latest takes every frame waiting in the pool, returns the newest and closes the others; nil when none arrived since the last call.
func (c *wgcCapture) latest() (*wgcFrame, error) {
	var newest *wgcFrame
	for {
		var obj *comObject
		if hr := c.pool.call(wgcPoolTryGetNextFrame, uintptr(unsafe.Pointer(&obj))); failed(hr) {
			newest.close()
			return nil, hresultError("taking a captured frame", hr)
		}
		if obj == nil {
			return newest, nil
		}
		newest.close()
		f := &wgcFrame{obj: obj}
		// TimeSpan counts 100 nanoseconds.
		var ticks int64
		obj.call(wgcFrameTime, uintptr(unsafe.Pointer(&ticks)))
		f.t = time.Duration(ticks) * 100
		var size [2]int32
		obj.call(wgcFrameContentSize, uintptr(unsafe.Pointer(&size)))
		f.w, f.h = size[0], size[1]
		newest = f
	}
}

// texture returns the frame's ID3D11Texture2D, which the caller releases.
func (f *wgcFrame) texture() (*comObject, error) {
	var surface *comObject
	if hr := f.obj.call(wgcFrameSurface, uintptr(unsafe.Pointer(&surface))); failed(hr) {
		return nil, hresultError("getting the captured surface", hr)
	}
	defer surface.release()
	access := surface.query(&iidDxgiInterfaceAccess)
	if access == nil {
		return nil, errors.New("recorder: the captured surface has no texture")
	}
	defer access.release()
	var tex *comObject
	if hr := access.call(wgcAccessGetInterface, uintptr(unsafe.Pointer(&iidD3DTexture2D)), uintptr(unsafe.Pointer(&tex))); failed(hr) {
		return nil, hresultError("getting the captured texture", hr)
	}
	return tex, nil
}

func (f *wgcFrame) close() {
	if f != nil {
		closeObject(f.obj)
	}
}

// resize makes the pool's textures w by h, for a window whose size changed; frames already taken keep theirs.
func (c *wgcCapture) resize(w, h int32) error {
	if w <= 0 || h <= 0 || (w == c.poolW && h == c.poolH) {
		return nil
	}
	if hr := c.pool.call(wgcPoolRecreate, c.winrt.ptr(), dxgiFormatBGRA, wgcBuffers, sizeArg(w, h)); failed(hr) {
		return hresultError("resizing the capture frame pool", hr)
	}
	c.poolW, c.poolH = w, h
	return nil
}

// close ends the session and releases everything, in the reverse of the order it was made in.
func (c *wgcCapture) close() {
	closeObject(c.session)
	closeObject(c.pool)
	c.item.release()
	closeObject(c.winrt)
	c.device.release()
	*c = wgcCapture{}
}

// closeObject calls IClosable.Close where o has it, then releases o.
func closeObject(o *comObject) {
	if o == nil {
		return
	}
	if cl := o.query(&iidClosable); cl != nil {
		cl.call(wgcClosableClose)
		cl.release()
	}
	o.release()
}
