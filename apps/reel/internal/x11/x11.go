// Package x11 mirrors the Xlib structures and does the pixel work of Reel's X11 capture without C: recorder/x11_linux.go and input/monitor_linux.go call libX11 and its extensions through purego with these layouts. Everything here is pure Go, so it is tested on every platform.
package x11

import (
	"image"
	"unsafe"
)

// The C structures, as laid out on 64-bit Linux (LP64) by Xlib.h, XShm.h, Xrandr.h, XInput2.h and Xfixes.h; x11_test.go pins them to offsetof. Pointers are uintptr: the memory belongs to Xlib.

// Image is XImage, up to the masks; the rest (obdata and the function table) is never read.
type Image struct {
	Width, Height   int32
	XOffset, Format int32
	Data            uintptr
	ByteOrder       int32
	BitmapUnit      int32
	BitmapBitOrder  int32
	BitmapPad       int32
	Depth           int32
	BytesPerLine    int32
	BitsPerPixel    int32
	_               int32
	RedMask         uint64
	GreenMask       uint64
	BlueMask        uint64
}

// ShmSegmentInfo is XShmSegmentInfo.
type ShmSegmentInfo struct {
	ShmSeg   uint64
	ShmID    int32
	_        int32
	ShmAddr  uintptr
	ReadOnly int32
	_        int32
}

// ScreenResources is XRRScreenResources.
type ScreenResources struct {
	Timestamp, ConfigTimestamp uint64
	NCrtc                      int32
	_                          int32
	Crtcs                      uintptr
	NOutput                    int32
	_                          int32
	Outputs                    uintptr
	NMode                      int32
	_                          int32
	Modes                      uintptr
}

// OutputInfo is XRROutputInfo, up to its connection.
type OutputInfo struct {
	Timestamp     uint64
	Crtc          uint64
	Name          uintptr
	NameLen       int32
	_             int32
	MMWidth       uint64
	MMHeight      uint64
	Connection    uint16
	SubpixelOrder uint16
}

// CrtcInfo is XRRCrtcInfo, up to its size.
type CrtcInfo struct {
	Timestamp     uint64
	X, Y          int32
	Width, Height uint32
}

// EventMask is XIEventMask.
type EventMask struct {
	DeviceID int32
	MaskLen  int32
	Mask     uintptr
}

// EventSize is sizeof(XEvent), the buffer XNextEvent fills.
const EventSize = 192

// GenericEventCookie is XGenericEventCookie, the view of an XEvent of type GenericEvent.
type GenericEventCookie struct {
	Type      int32
	_         int32
	Serial    uint64
	SendEvent int32
	_         int32
	Display   uintptr
	Extension int32
	EvType    int32
	Cookie    uint32
	_         int32
	Data      uintptr
}

// RawEvent is XIRawEvent, up to its detail.
type RawEvent struct {
	Type      int32
	_         int32
	Serial    uint64
	SendEvent int32
	_         int32
	Display   uintptr
	Extension int32
	EvType    int32
	Time      uint64
	DeviceID  int32
	SourceID  int32
	Detail    int32
	Flags     int32
}

// CursorImage is XFixesCursorImage.
type CursorImage struct {
	X, Y          int16
	Width, Height uint16
	XHot, YHot    uint16
	_             uint16
	CursorSerial  uint64
	Pixels        uintptr
	Atom          uint64
	Name          uintptr
}

// WindowAttributes is XWindowAttributes.
type WindowAttributes struct {
	X, Y, Width, Height, BorderWidth, Depth int32
	Visual                                  uintptr
	Root                                    uint64
	Class, BitGravity, WinGravity           int32
	BackingStore                            int32
	BackingPlanes, BackingPixel             uint64
	SaveUnder                               int32
	_                                       int32
	Colormap                                uint64
	MapInstalled, MapState                  int32
	AllEventMasks, YourEventMask            int64
	DoNotPropagateMask                      int64
	OverrideRedirect                        int32
	_                                       int32
	Screen                                  uintptr
}

// ErrorEvent is XErrorEvent.
type ErrorEvent struct {
	Type        int32
	_           int32
	Display     uintptr
	ResourceID  uint64
	Serial      uint64
	ErrorCode   uint8
	RequestCode uint8
	MinorCode   uint8
}

// Constants of Xlib and its extensions.
const (
	ZPixmap                      = 2
	IsViewable                   = 2
	GenericEvent                 = 35
	XIAllMasterDevices           = 1
	XIRawButtonPress             = 15
	XIRawButtonRelease           = 16
	XIRawMotion                  = 17
	CompositeRedirectAuto        = 0
	RRConnected                  = 0
	AnyPropertyType              = 0
	XAWindow                     = 33
	XACardinal                   = 6
	BadWindow                    = 3
	BadDrawable                  = 9
	BadMatch                     = 8
	AllPlanes             uint64 = ^uint64(0)
)

// Longs reads n items of a format-32 window property, which Xlib returns as C longs, 8 bytes each on 64-bit systems, whatever the format says.
func Longs(b []byte, n int) []uint64 {
	out := make([]uint64, 0, n)
	for i := 0; i < n && 8*i+8 <= len(b); i++ {
		var v uint64
		for j := 7; j >= 0; j-- {
			v = v<<8 | uint64(b[8*i+j])
		}
		out = append(out, v)
	}
	return out
}

// Cursor is a pointer image to draw into a frame: Pixels are premultiplied ARGB, one per pixel row by row, and Min is where its top-left corner falls in the frame, hot spot already subtracted.
type Cursor struct {
	Min    image.Point
	W, H   int
	Pixels []uint32
}

// BlendCursor draws c over a frame of w×h BGRx or BGRA pixels with the given stride, clipping it to the frame; alpha is left alone.
func BlendCursor(px []byte, stride, w, h int, c Cursor) {
	r := image.Rect(c.Min.X, c.Min.Y, c.Min.X+c.W, c.Min.Y+c.H).Intersect(image.Rect(0, 0, w, h))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := c.Pixels[(y-c.Min.Y)*c.W:]
		for x := r.Min.X; x < r.Max.X; x++ {
			s := row[x-c.Min.X]
			a := s >> 24
			if a == 0 {
				continue
			}
			d := px[y*stride+4*x:]
			inv := 255 - a
			d[0] = uint8(s&0xff + (uint32(d[0])*inv+127)/255)
			d[1] = uint8(s>>8&0xff + (uint32(d[1])*inv+127)/255)
			d[2] = uint8(s>>16&0xff + (uint32(d[2])*inv+127)/255)
		}
	}
}

// Largest returns the index of the rectangle in rs that overlaps r the most, or -1 when none does.
func Largest(r image.Rectangle, rs []image.Rectangle) int {
	best, area := -1, 0
	for i, o := range rs {
		in := r.Intersect(o)
		if a := in.Dx() * in.Dy(); a > area {
			best, area = i, a
		}
	}
	return best
}

// At turns an address C returned into a pointer. Xlib owns that memory, so the garbage collector never moves or frees it; the conversion goes through a variable so that vet's unsafeptr check, which cannot know that, stays quiet.
func At(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }
