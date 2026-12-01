//go:build windows

package recorder

import (
	"errors"
	"time"
	"unsafe"
)

// Direct3D 11, the device Windows Graphics Capture renders into and the staging textures frames are read back through. Vtable slots count the methods in d3d11.h's declaration order, IUnknown's three and ID3D11DeviceChild's four (GetDevice, GetPrivateData, SetPrivateData, SetPrivateDataInterface) first; NSGo's internal/platform/windows uses the same slots for CreateTexture2D, GetImmediateContext, GetDesc, Map, Unmap and CopyResource.
const (
	d3dCreateTexture2D       = 5  // ID3D11Device
	d3dGetImmediateContext   = 40 // ID3D11Device
	d3dTextureGetDesc        = 10 // ID3D11Texture2D: ID3D11Resource's GetType, SetEvictionPriority and GetEvictionPriority are 7 to 9
	d3dMap                   = 14 // ID3D11DeviceContext
	d3dUnmap                 = 15
	d3dCopySubresourceRegion = 46 // the method before CopyResource
)

const (
	d3dDriverHardware = 1
	d3dDriverWARP     = 5
	d3dBGRASupport    = 0x20
	d3dSDKVersion     = 7
	dxgiFormatBGRA    = 87 // DXGI_FORMAT_B8G8R8A8_UNORM
	d3dUsageStaging   = 3
	d3dCPURead        = 0x20000
	d3dMapRead        = 1
)

var (
	iidDXGIDevice   = parseGUID("54ec77fa-1377-44e6-8c32-88fd5f44c84c")
	iidD3DTexture2D = parseGUID("6f15aaf2-d208-4e89-9ab4-489535d34f9c")
)

// texture2DDesc is a D3D11_TEXTURE2D_DESC.
type texture2DDesc struct {
	width, height, mipLevels, arraySize, format uint32
	sampleCount, sampleQuality                  uint32
	usage, bindFlags, cpuAccess, misc           uint32
}

// d3dBox is a D3D11_BOX: right, bottom and back are exclusive.
type d3dBox struct{ left, top, front, right, bottom, back uint32 }

// mappedSubresource is a D3D11_MAPPED_SUBRESOURCE.
type mappedSubresource struct {
	data                 unsafe.Pointer
	rowPitch, depthPitch uint32
}

// createDevice creates a Direct3D 11 device that supports BGRA, on the hardware or else on WARP, the software rasterizer.
func createDevice() (*comObject, error) {
	if err := procD3D11CreateDevice.Find(); err != nil {
		return nil, err
	}
	var hr uintptr
	for _, driver := range []uintptr{d3dDriverHardware, d3dDriverWARP} {
		var device *comObject
		hr, _, _ = procD3D11CreateDevice.Call(0, driver, 0, d3dBGRASupport, 0, 0, d3dSDKVersion, uintptr(unsafe.Pointer(&device)), 0, 0)
		if !failed(hr) && device != nil {
			return device, nil
		}
	}
	return nil, hresultError("creating a Direct3D 11 device", hr)
}

// staging is a texture the CPU can read, holding one frame copied out of the capture.
type staging struct {
	tex  *comObject
	w, h int
	// t is the frame's time; full says the texture holds a frame not yet pushed.
	t    time.Duration
	full bool
}

// readback copies frames from capture textures into a ring of two staging textures and maps the one copied the tick before, so the CPU never waits for the copy it just queued.
type readback struct {
	device, ctx *comObject
	slots       [2]staging
	next        int
	// last is the slot pushed last while it still holds that frame, -1 otherwise: what is pushed again to cover time without new frames.
	last int
}

func newReadback(device *comObject) *readback {
	r := &readback{device: device, last: -1}
	device.call(d3dGetImmediateContext, uintptr(unsafe.Pointer(&r.ctx)))
	return r
}

func (r *readback) release() {
	for i := range r.slots {
		r.slots[i].tex.release()
		r.slots[i].tex = nil
	}
	r.ctx.release()
	r.ctx = nil
}

// copy queues a copy of b from src, a capture texture, into the next slot, which is made w by h first if it is another size, and records the frame's time.
func (r *readback) copy(src *comObject, b box, t time.Duration) error {
	s := &r.slots[r.next]
	if s.tex == nil || s.w != b.W || s.h != b.H {
		s.tex.release()
		s.tex = nil
		desc := texture2DDesc{width: uint32(b.W), height: uint32(b.H), mipLevels: 1, arraySize: 1, format: dxgiFormatBGRA,
			sampleCount: 1, usage: d3dUsageStaging, cpuAccess: d3dCPURead}
		if hr := r.device.call(d3dCreateTexture2D, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&s.tex))); failed(hr) {
			return hresultError("creating a staging texture", hr)
		}
		s.w, s.h = b.W, b.H
	}
	if r.last == r.next {
		r.last = -1
	}
	region := d3dBox{left: uint32(b.X), top: uint32(b.Y), right: uint32(b.X + b.W), bottom: uint32(b.Y + b.H), back: 1}
	r.ctx.call(d3dCopySubresourceRegion, s.tex.ptr(), 0, 0, 0, 0, src.ptr(), 0, uintptr(unsafe.Pointer(&region)))
	s.t, s.full = t, true
	r.next ^= 1
	return nil
}

// pending returns the slot copied before the latest one when it still holds a frame not pushed, which by now the GPU has finished.
func (r *readback) pending() (int, bool) {
	i := r.next // the slot after the latest one is the one before it
	return i, r.slots[i].full
}

// newest returns the slot copied latest when it holds a frame not pushed yet.
func (r *readback) newest() (int, bool) {
	i := r.next ^ 1
	return i, r.slots[i].full
}

// with maps slot i and calls f with its pixels, which f must not write or keep, then unmaps it.
func (r *readback) with(i int, f func(px []byte, w, h, stride int)) error {
	s := &r.slots[i]
	if s.tex == nil {
		return errors.New("recorder: no staging texture to read")
	}
	var m mappedSubresource
	if hr := r.ctx.call(d3dMap, s.tex.ptr(), 0, d3dMapRead, 0, uintptr(unsafe.Pointer(&m))); failed(hr) {
		return hresultError("reading a captured frame", hr)
	}
	defer r.ctx.call(d3dUnmap, s.tex.ptr(), 0)
	px := unsafe.Slice((*byte)(m.data), int(m.rowPitch)*(s.h-1)+s.w*4)
	f(px, s.w, s.h, int(m.rowPitch))
	return nil
}

// textureSize returns a texture's size in pixels.
func textureSize(tex *comObject) (int, int) {
	var desc texture2DDesc
	tex.call(d3dTextureGetDesc, uintptr(unsafe.Pointer(&desc)))
	return int(desc.width), int(desc.height)
}
