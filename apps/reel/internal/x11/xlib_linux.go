//go:build linux

package x11

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// Lib is libX11 and the extensions Reel uses, loaded once. A nil function field means its library is missing.
type Lib struct {
	OpenDisplay          func(name uintptr) uintptr
	CloseDisplay         func(d uintptr) int32
	DefaultRootWindow    func(d uintptr) uint64
	DefaultScreen        func(d uintptr) int32
	Sync                 func(d uintptr, discard int32) int32
	Flush                func(d uintptr) int32
	Free                 func(p uintptr) int32
	InternAtom           func(d uintptr, name string, onlyIfExists int32) uint64
	GetWindowProperty    func(d uintptr, w, prop uint64, off, length int64, del int32, reqType uint64, actualType *uint64, actualFormat *int32, nitems, after *uint64, data *uintptr) int32
	GetWindowAttributes  func(d uintptr, w uint64, a *WindowAttributes) int32
	TranslateCoordinates func(d uintptr, src, dst uint64, x, y int32, dx, dy *int32, child *uint64) int32
	QueryPointer         func(d uintptr, w uint64, root, child *uint64, rx, ry, wx, wy *int32, mask *uint32) int32
	QueryExtension       func(d uintptr, name string, opcode, event, err *int32) int32
	ConnectionNumber     func(d uintptr) int32
	Pending              func(d uintptr) int32
	NextEvent            func(d uintptr, ev *[EventSize]byte) int32
	GetEventData         func(d uintptr, cookie *GenericEventCookie) int32
	FreeEventData        func(d uintptr, cookie *GenericEventCookie)
	FreePixmap           func(d uintptr, p uint64) int32
	setErrorHandler      func(h uintptr) uintptr

	// MIT-SHM, from libXext.
	ShmQueryExtension func(d uintptr) int32
	ShmCreateImage    func(d uintptr, visual uintptr, depth uint32, format int32, data uintptr, info *ShmSegmentInfo, w, h uint32) uintptr
	ShmAttach         func(d uintptr, info *ShmSegmentInfo) int32
	ShmDetach         func(d uintptr, info *ShmSegmentInfo) int32
	ShmGetImage       func(d uintptr, drawable uint64, img uintptr, x, y int32, planes uint64) int32

	// RandR, from libXrandr.
	RRGetScreenResourcesCurrent func(d uintptr, w uint64) *ScreenResources
	RRFreeScreenResources       func(r *ScreenResources)
	RRGetOutputInfo             func(d uintptr, r *ScreenResources, output uint64) *OutputInfo
	RRFreeOutputInfo            func(o *OutputInfo)
	RRGetCrtcInfo               func(d uintptr, r *ScreenResources, crtc uint64) *CrtcInfo
	RRFreeCrtcInfo              func(c *CrtcInfo)

	// XFixes.
	FixesGetCursorImage func(d uintptr) *CursorImage

	// Composite.
	CompositeRedirectWindow   func(d uintptr, w uint64, update int32)
	CompositeUnredirectWindow func(d uintptr, w uint64, update int32)
	CompositeNameWindowPixmap func(d uintptr, w uint64) uint64

	// XInput 2.
	XIQueryVersion func(d uintptr, major, minor *int32) int32
	XISelectEvents func(d uintptr, w uint64, masks *EventMask, n int32) int32

	destroyImageOffset uintptr
}

var (
	libOnce sync.Once
	lib     *Lib
	libErr  error
)

// Load returns libX11 and whichever of its extensions are installed, or an error when libX11 itself is missing.
func Load() (*Lib, error) {
	libOnce.Do(func() { lib, libErr = load() })
	return lib, libErr
}

func open(names ...string) uintptr {
	for _, n := range names {
		if h, err := purego.Dlopen(n, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			return h
		}
	}
	return 0
}

// bind registers each named symbol into its field when the library has all of them, and leaves them nil otherwise.
func bind(h uintptr, fns map[string]any) bool {
	if h == 0 {
		return false
	}
	for name := range fns {
		if _, err := purego.Dlsym(h, name); err != nil {
			return false
		}
	}
	for name, fn := range fns {
		purego.RegisterLibFunc(fn, h, name)
	}
	return true
}

func load() (*Lib, error) {
	l := &Lib{}
	x := open("libX11.so.6", "libX11.so")
	if !bind(x, map[string]any{
		"XOpenDisplay": &l.OpenDisplay, "XCloseDisplay": &l.CloseDisplay, "XDefaultRootWindow": &l.DefaultRootWindow,
		"XDefaultScreen": &l.DefaultScreen, "XSync": &l.Sync, "XFlush": &l.Flush, "XFree": &l.Free, "XInternAtom": &l.InternAtom,
		"XGetWindowProperty": &l.GetWindowProperty, "XGetWindowAttributes": &l.GetWindowAttributes,
		"XTranslateCoordinates": &l.TranslateCoordinates, "XQueryPointer": &l.QueryPointer, "XQueryExtension": &l.QueryExtension,
		"XConnectionNumber": &l.ConnectionNumber, "XPending": &l.Pending, "XNextEvent": &l.NextEvent,
		"XGetEventData": &l.GetEventData, "XFreeEventData": &l.FreeEventData, "XFreePixmap": &l.FreePixmap,
		"XSetErrorHandler": &l.setErrorHandler,
	}) {
		return nil, errors.New("x11: libX11.so.6 is not installed")
	}
	if !bind(open("libXext.so.6", "libXext.so"), map[string]any{
		"XShmQueryExtension": &l.ShmQueryExtension, "XShmCreateImage": &l.ShmCreateImage, "XShmAttach": &l.ShmAttach,
		"XShmDetach": &l.ShmDetach, "XShmGetImage": &l.ShmGetImage,
	}) {
		l.ShmGetImage = nil
	}
	if !bind(open("libXrandr.so.2", "libXrandr.so"), map[string]any{
		"XRRGetScreenResourcesCurrent": &l.RRGetScreenResourcesCurrent, "XRRFreeScreenResources": &l.RRFreeScreenResources,
		"XRRGetOutputInfo": &l.RRGetOutputInfo, "XRRFreeOutputInfo": &l.RRFreeOutputInfo, "XRRGetCrtcInfo": &l.RRGetCrtcInfo,
		"XRRFreeCrtcInfo": &l.RRFreeCrtcInfo,
	}) {
		l.RRGetScreenResourcesCurrent = nil
	}
	if !bind(open("libXfixes.so.3", "libXfixes.so"), map[string]any{"XFixesGetCursorImage": &l.FixesGetCursorImage}) {
		l.FixesGetCursorImage = nil
	}
	if !bind(open("libXcomposite.so.1", "libXcomposite.so"), map[string]any{
		"XCompositeRedirectWindow": &l.CompositeRedirectWindow, "XCompositeUnredirectWindow": &l.CompositeUnredirectWindow,
		"XCompositeNameWindowPixmap": &l.CompositeNameWindowPixmap,
	}) {
		l.CompositeNameWindowPixmap = nil
	}
	if !bind(open("libXi.so.6", "libXi.so"), map[string]any{"XIQueryVersion": &l.XIQueryVersion, "XISelectEvents": &l.XISelectEvents}) {
		l.XISelectEvents = nil
	}
	// XDestroyImage is a macro calling the image's own destroy function: f.destroy_image, the second pointer of the function table after obdata, at 96 on LP64.
	l.destroyImageOffset = 96
	l.installErrorHandler()
	return l, nil
}

// Errors from Xlib are delivered to one process-wide handler. Reel's handler records the error code for the connections it opened, so that a window closing mid-recording is an error instead of Xlib's default exit, and hands every other connection's errors (GTK's) to the handler that was there before.
var (
	ownMu    sync.Mutex
	own      = map[uintptr]*atomic.Uint32{}
	prevHook uintptr
)

func (l *Lib) installErrorHandler() {
	cb := purego.NewCallback(func(d, ev uintptr) uintptr {
		ownMu.Lock()
		code := own[d]
		ownMu.Unlock()
		if code != nil {
			code.Store(uint32((*ErrorEvent)(At(ev)).ErrorCode))
			return 0
		}
		if prevHook != 0 {
			r, _, _ := purego.SyscallN(prevHook, d, ev)
			return r
		}
		return 0
	})
	prevHook = l.setErrorHandler(cb)
}

// Display is a connection of Reel's own to the X server. It is not safe for concurrent use: each Display belongs to one goroutine.
type Display struct {
	L    *Lib
	D    uintptr
	Root uint64
	err  *atomic.Uint32
}

// Open connects to the X server of $DISPLAY.
func Open() (*Display, error) {
	l, err := Load()
	if err != nil {
		return nil, err
	}
	d := l.OpenDisplay(0)
	if d == 0 {
		return nil, errors.New("x11: cannot open the display")
	}
	code := &atomic.Uint32{}
	ownMu.Lock()
	own[d] = code
	ownMu.Unlock()
	return &Display{L: l, D: d, Root: l.DefaultRootWindow(d), err: code}, nil
}

// Close closes the connection.
func (d *Display) Close() {
	d.L.CloseDisplay(d.D)
	ownMu.Lock()
	delete(own, d.D)
	ownMu.Unlock()
}

// Err waits for the server to process every request sent so far and returns the code of the last error since the previous Err, or 0.
func (d *Display) Err() uint8 {
	d.L.Sync(d.D, 0)
	return uint8(d.err.Swap(0))
}

// Atom interns name.
func (d *Display) Atom(name string) uint64 { return d.L.InternAtom(d.D, name, 0) }

// Property reads a window property of any type, returning its bytes, item count and format (8, 16 or 32; 32-bit items are C longs, see Longs). It returns no items when the window has no such property.
func (d *Display) Property(w, prop uint64) (data []byte, n int, format int32) {
	var typ, nitems, after uint64
	var p uintptr
	if d.L.GetWindowProperty(d.D, w, prop, 0, 1<<20, 0, AnyPropertyType, &typ, &format, &nitems, &after, &p) != 0 || p == 0 {
		return nil, 0, 0
	}
	defer d.L.Free(p)
	size := int(nitems)
	switch format {
	case 16:
		size *= 2
	case 32:
		size *= 8
	}
	return append([]byte(nil), unsafe.Slice((*byte)(At(p)), size)...), int(nitems), format
}

// Monitor is a RandR output that shows part of the root window.
type Monitor struct {
	Name string
	Rect image.Rectangle
}

// Monitors lists the connected outputs with a CRTC, in root window pixels; without RandR it is the whole root window, named "".
func (d *Display) Monitors() []Monitor {
	if d.L.RRGetScreenResourcesCurrent == nil {
		var a WindowAttributes
		d.L.GetWindowAttributes(d.D, d.Root, &a)
		return []Monitor{{Rect: image.Rect(0, 0, int(a.Width), int(a.Height))}}
	}
	res := d.L.RRGetScreenResourcesCurrent(d.D, d.Root)
	if res == nil {
		return nil
	}
	defer d.L.RRFreeScreenResources(res)
	var out []Monitor
	for _, o := range unsafe.Slice((*uint64)(At(res.Outputs)), res.NOutput) {
		info := d.L.RRGetOutputInfo(d.D, res, o)
		if info == nil {
			continue
		}
		if info.Connection == RRConnected && info.Crtc != 0 {
			name := string(unsafe.Slice((*byte)(At(info.Name)), info.NameLen))
			if c := d.L.RRGetCrtcInfo(d.D, res, info.Crtc); c != nil {
				if c.Width > 0 && c.Height > 0 {
					out = append(out, Monitor{Name: name, Rect: image.Rect(int(c.X), int(c.Y), int(c.X)+int(c.Width), int(c.Y)+int(c.Height))})
				}
				d.L.RRFreeCrtcInfo(c)
			}
		}
		d.L.RRFreeOutputInfo(info)
	}
	return out
}

// Cursor returns the pointer's image placed relative to origin, a point in root window pixels, or false without XFixes.
func (d *Display) Cursor(origin image.Point) (Cursor, bool) {
	if d.L.FixesGetCursorImage == nil {
		return Cursor{}, false
	}
	ci := d.L.FixesGetCursorImage(d.D)
	if ci == nil {
		return Cursor{}, false
	}
	defer d.L.Free(uintptr(unsafe.Pointer(ci)))
	w, h := int(ci.Width), int(ci.Height)
	longs := unsafe.Slice((*uint64)(At(ci.Pixels)), w*h)
	px := make([]uint32, len(longs))
	for i, v := range longs {
		px[i] = uint32(v)
	}
	return Cursor{Min: image.Pt(int(ci.X)-int(ci.XHot)-origin.X, int(ci.Y)-int(ci.YHot)-origin.Y), W: w, H: h, Pixels: px}, true
}

// Shm is a shared memory XImage that XShmGetImage fills.
type Shm struct {
	d    *Display
	info *ShmSegmentInfo
	img  uintptr
	// W, H and Depth are the image's size and depth.
	W, H  int
	Depth int32
}

// NewShm makes a w×h ZPixmap image of depth and visual in a new shared memory segment, removed from the system as soon as both sides have attached it so that nothing leaks if the process dies.
func (d *Display) NewShm(visual uintptr, depth int32, w, h int) (*Shm, error) {
	if d.L.ShmGetImage == nil || d.L.ShmQueryExtension(d.D) == 0 {
		return nil, errors.New("x11: the X server has no MIT-SHM")
	}
	info := new(ShmSegmentInfo)
	img := d.L.ShmCreateImage(d.D, visual, uint32(depth), ZPixmap, 0, info, uint32(w), uint32(h))
	if img == 0 {
		return nil, errors.New("x11: XShmCreateImage failed")
	}
	s := &Shm{d: d, info: info, img: img, W: w, H: h, Depth: depth}
	size := int(s.image().BytesPerLine) * h
	id, err := shmget(size)
	if err != nil {
		s.destroyImage()
		return nil, err
	}
	addr, err := shmat(id)
	if err != nil {
		shmrm(id)
		s.destroyImage()
		return nil, err
	}
	info.ShmID = int32(id)
	info.ShmAddr = addr
	s.image().Data = addr
	d.L.ShmAttach(d.D, info)
	code := d.Err()
	shmrm(id)
	if code != 0 {
		shmdt(addr)
		s.destroyImage()
		return nil, fmt.Errorf("x11: XShmAttach failed with error %d", code)
	}
	runtime.KeepAlive(info)
	return s, nil
}

func (s *Shm) image() *Image { return (*Image)(At(s.img)) }

// Grab fills the image from drawable at (x, y) and returns its pixels, rows Stride bytes apart; the slice is valid until the next Grab or Close. It reports the X error code when the drawable is gone or smaller than the image.
func (s *Shm) Grab(drawable uint64, x, y int) ([]byte, uint8) {
	s.d.L.ShmGetImage(s.d.D, drawable, s.img, int32(x), int32(y), AllPlanes)
	if code := s.d.Err(); code != 0 {
		return nil, code
	}
	return unsafe.Slice((*byte)(At(s.info.ShmAddr)), s.Stride()*s.H), 0
}

// Stride is the bytes between rows.
func (s *Shm) Stride() int { return int(s.image().BytesPerLine) }

// BGRx reports that the image is 32 bits per pixel with red, green and blue in the byte order B, G, R, x, which is what Grab's caller knows how to encode.
func (s *Shm) BGRx() bool {
	i := s.image()
	return i.BitsPerPixel == 32 && i.ByteOrder == 0 && i.RedMask == 0xff0000 && i.GreenMask == 0xff00 && i.BlueMask == 0xff
}

// Close detaches and frees the image.
func (s *Shm) Close() {
	s.d.L.ShmDetach(s.d.D, s.info)
	s.d.L.Sync(s.d.D, 0)
	shmdt(s.info.ShmAddr)
	s.image().Data = 0
	s.destroyImage()
}

func (s *Shm) destroyImage() {
	fn := *(*uintptr)(At(s.img + s.d.L.destroyImageOffset))
	purego.SyscallN(fn, s.img)
}

// System V shared memory, which MIT-SHM requires.

var attached sync.Map // segment address → []byte from unix.SysvShmAttach

func shmget(size int) (int, error) {
	return unix.SysvShmGet(unix.IPC_PRIVATE, size, unix.IPC_CREAT|0o600)
}

func shmat(id int) (uintptr, error) {
	b, err := unix.SysvShmAttach(id, 0, 0)
	if err != nil {
		return 0, err
	}
	addr := uintptr(unsafe.Pointer(unsafe.SliceData(b)))
	attached.Store(addr, b)
	return addr, nil
}

func shmdt(addr uintptr) {
	if b, ok := attached.LoadAndDelete(addr); ok {
		unix.SysvShmDetach(b.([]byte))
	}
}

func shmrm(id int) { unix.SysvShmCtl(id, unix.IPC_RMID, nil) }
