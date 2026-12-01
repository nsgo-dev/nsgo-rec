package x11

import (
	"image"
	"testing"
	"unsafe"
)

// TestLayout pins the mirrors to what offsetof gives for the X.Org headers (libX11 1.8, libXrandr 1.5, libXi 1.8, libXfixes 6) compiled for x86_64's LP64 ABI.
func TestLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("the mirrors describe 64-bit targets")
	}
	var (
		img Image
		shm ShmSegmentInfo
		res ScreenResources
		out OutputInfo
		crt CrtcInfo
		msk EventMask
		gec GenericEventCookie
		raw RawEvent
		cur CursorImage
		att WindowAttributes
		erv ErrorEvent
	)
	for _, tc := range []struct {
		name      string
		got, want uintptr
	}{
		{"XImage.format", unsafe.Offsetof(img.Format), 12},
		{"XImage.data", unsafe.Offsetof(img.Data), 16},
		{"XImage.byte_order", unsafe.Offsetof(img.ByteOrder), 24},
		{"XImage.depth", unsafe.Offsetof(img.Depth), 40},
		{"XImage.bytes_per_line", unsafe.Offsetof(img.BytesPerLine), 44},
		{"XImage.bits_per_pixel", unsafe.Offsetof(img.BitsPerPixel), 48},
		{"XImage.red_mask", unsafe.Offsetof(img.RedMask), 56},
		{"XImage.blue_mask", unsafe.Offsetof(img.BlueMask), 72},
		{"sizeof(XShmSegmentInfo)", unsafe.Sizeof(shm), 32},
		{"XShmSegmentInfo.shmid", unsafe.Offsetof(shm.ShmID), 8},
		{"XShmSegmentInfo.shmaddr", unsafe.Offsetof(shm.ShmAddr), 16},
		{"XShmSegmentInfo.readOnly", unsafe.Offsetof(shm.ReadOnly), 24},
		{"sizeof(XRRScreenResources)", unsafe.Sizeof(res), 64},
		{"XRRScreenResources.ncrtc", unsafe.Offsetof(res.NCrtc), 16},
		{"XRRScreenResources.crtcs", unsafe.Offsetof(res.Crtcs), 24},
		{"XRRScreenResources.noutput", unsafe.Offsetof(res.NOutput), 32},
		{"XRRScreenResources.outputs", unsafe.Offsetof(res.Outputs), 40},
		{"XRROutputInfo.crtc", unsafe.Offsetof(out.Crtc), 8},
		{"XRROutputInfo.name", unsafe.Offsetof(out.Name), 16},
		{"XRROutputInfo.nameLen", unsafe.Offsetof(out.NameLen), 24},
		{"XRROutputInfo.connection", unsafe.Offsetof(out.Connection), 48},
		{"XRRCrtcInfo.x", unsafe.Offsetof(crt.X), 8},
		{"XRRCrtcInfo.y", unsafe.Offsetof(crt.Y), 12},
		{"XRRCrtcInfo.width", unsafe.Offsetof(crt.Width), 16},
		{"XRRCrtcInfo.height", unsafe.Offsetof(crt.Height), 20},
		{"sizeof(XIEventMask)", unsafe.Sizeof(msk), 16},
		{"XIEventMask.mask_len", unsafe.Offsetof(msk.MaskLen), 4},
		{"XIEventMask.mask", unsafe.Offsetof(msk.Mask), 8},
		{"sizeof(XGenericEventCookie)", unsafe.Sizeof(gec), 56},
		{"XGenericEventCookie.extension", unsafe.Offsetof(gec.Extension), 32},
		{"XGenericEventCookie.evtype", unsafe.Offsetof(gec.EvType), 36},
		{"XGenericEventCookie.cookie", unsafe.Offsetof(gec.Cookie), 40},
		{"XGenericEventCookie.data", unsafe.Offsetof(gec.Data), 48},
		{"XIRawEvent.evtype", unsafe.Offsetof(raw.EvType), 36},
		{"XIRawEvent.time", unsafe.Offsetof(raw.Time), 40},
		{"XIRawEvent.deviceid", unsafe.Offsetof(raw.DeviceID), 48},
		{"XIRawEvent.detail", unsafe.Offsetof(raw.Detail), 56},
		{"sizeof(XFixesCursorImage)", unsafe.Sizeof(cur), 48},
		{"XFixesCursorImage.width", unsafe.Offsetof(cur.Width), 4},
		{"XFixesCursorImage.xhot", unsafe.Offsetof(cur.XHot), 8},
		{"XFixesCursorImage.yhot", unsafe.Offsetof(cur.YHot), 10},
		{"XFixesCursorImage.pixels", unsafe.Offsetof(cur.Pixels), 24},
		{"sizeof(XWindowAttributes)", unsafe.Sizeof(att), 136},
		{"XWindowAttributes.border_width", unsafe.Offsetof(att.BorderWidth), 16},
		{"XWindowAttributes.depth", unsafe.Offsetof(att.Depth), 20},
		{"XWindowAttributes.visual", unsafe.Offsetof(att.Visual), 24},
		{"XWindowAttributes.map_state", unsafe.Offsetof(att.MapState), 92},
		{"XErrorEvent.display", unsafe.Offsetof(erv.Display), 8},
		{"XErrorEvent.resourceid", unsafe.Offsetof(erv.ResourceID), 16},
		{"XErrorEvent.error_code", unsafe.Offsetof(erv.ErrorCode), 32},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestLongs(t *testing.T) {
	b := []byte{1, 0, 0, 0, 0, 0, 0, 0, 0x78, 0x56, 0x34, 0x12, 0, 0, 0, 0, 9}
	got := Longs(b, 3)
	if len(got) != 2 || got[0] != 1 || got[1] != 0x12345678 {
		t.Fatalf("Longs = %x, want [1 12345678] (the third item is truncated)", got)
	}
}

func TestBlendCursor(t *testing.T) {
	const w, h, stride = 4, 3, 4*4 + 8
	px := make([]byte, stride*h)
	for i := range px {
		px[i] = 100
	}
	// A 2×2 cursor hanging off the top-left corner: one opaque red pixel lands at (0,0), and the half-transparent premultiplied white pixel below it at (0,1).
	c := Cursor{Min: image.Pt(-1, -1), W: 2, H: 3, Pixels: []uint32{
		0xff000000, 0xff000000,
		0x00000000, 0xffff0000,
		0x00000000, 0x80808080,
	}}
	BlendCursor(px, stride, w, h, c)
	at := func(x, y int) [4]byte { return [4]byte(px[y*stride+4*x:]) }
	if got, want := at(0, 0), [4]byte{0, 0, 255, 100}; got != want {
		t.Errorf("(0,0) = %v, want opaque red %v", got, want)
	}
	if got, want := at(0, 1), [4]byte{178, 178, 178, 100}; got != want {
		t.Errorf("(0,1) = %v, want half white over 100, %v", got, want)
	}
	if got, want := at(1, 0), [4]byte{100, 100, 100, 100}; got != want {
		t.Errorf("(1,0) = %v, outside the cursor, want %v", got, want)
	}
	if px[4*w] != 100 {
		t.Error("the blend wrote into the stride padding")
	}
}

func TestLargest(t *testing.T) {
	displays := []image.Rectangle{image.Rect(0, 0, 1920, 1080), image.Rect(1920, 0, 3840, 1080)}
	for _, tc := range []struct {
		r    image.Rectangle
		want int
	}{
		{image.Rect(100, 100, 500, 500), 0},
		{image.Rect(1800, 0, 2400, 400), 1},
		{image.Rect(5000, 0, 5100, 100), -1},
	} {
		if got := Largest(tc.r, displays); got != tc.want {
			t.Errorf("Largest(%v) = %d, want %d", tc.r, got, tc.want)
		}
	}
}
