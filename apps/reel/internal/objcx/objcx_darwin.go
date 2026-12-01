//go:build darwin

package objcx

import (
	"fmt"
	"math"
	"structs"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

// ---- Frameworks, classes and symbols ----

var (
	libsMu sync.Mutex
	libs   = map[string]uintptr{}
)

// Framework loads the system framework name, such as "ScreenCaptureKit", once and returns its handle; later calls return the same handle. Loading a framework registers its Objective-C classes, so load it before Class names one of them.
func Framework(name string) (uintptr, error) {
	libsMu.Lock()
	defer libsMu.Unlock()
	if h, ok := libs[name]; ok {
		return h, nil
	}
	h, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return 0, fmt.Errorf("objcx: load %s: %w", name, err)
	}
	libs[name] = h
	return h, nil
}

// Symbol reads the object an exported constant points to, such as AVFileTypeMPEG4 (an NSString *) from AVFoundation's handle.
func Symbol(lib uintptr, name string) (objc.ID, error) {
	p, err := purego.Dlsym(lib, name)
	if err != nil {
		return 0, fmt.Errorf("objcx: symbol %s: %w", name, err)
	}
	return **(**objc.ID)(unsafe.Pointer(&p)), nil
}

// Sel returns the selector name.
func Sel(name string) objc.SEL { return objc.RegisterName(name) }

// Class returns the class name as a receiver for class methods. A class that is not loaded is a programming error, as the framework defining it should have been loaded with Framework first, so Class panics then.
func Class(name string) objc.ID {
	c := objc.GetClass(name)
	if c == 0 {
		panic("objcx: class " + name + " is not loaded")
	}
	return objc.ID(c)
}

// New returns [[name alloc] init], retained; the caller releases it with Release.
func New(name string) objc.ID {
	return Class(name).Send(Sel("alloc")).Send(Sel("init"))
}

// Retain retains obj and returns it; a zero obj is returned unchanged.
func Retain(obj objc.ID) objc.ID {
	if obj == 0 {
		return 0
	}
	return obj.Send(Sel("retain"))
}

// Release releases obj; a zero obj is ignored.
func Release(obj objc.ID) {
	if obj != 0 {
		obj.Send(Sel("release"))
	}
}

var (
	classMu sync.Mutex
	classes = map[string]objc.Class{}
)

// RegisterClass registers an NSObject subclass called name, conforming to the protocols named (a protocol the system does not know is skipped), with methods, and returns it. It registers each name once per process and returns the same class on later calls, as purego has a fixed number of callback slots and the runtime refuses a second class with one name; keep per-instance Go state in a map keyed by self rather than in new classes.
func RegisterClass(name string, protocols []string, methods []objc.MethodDef) (objc.Class, error) {
	classMu.Lock()
	defer classMu.Unlock()
	if c, ok := classes[name]; ok {
		return c, nil
	}
	var protos []*objc.Protocol
	for _, p := range protocols {
		if proto := objc.GetProtocol(p); proto != nil {
			protos = append(protos, proto)
		}
	}
	c, err := objc.RegisterClass(name, objc.GetClass("NSObject"), protos, nil, methods)
	if err != nil {
		return 0, fmt.Errorf("objcx: register %s: %w", name, err)
	}
	classes[name] = c
	return c, nil
}

// ---- Foundation values ----

// String returns an autoreleased NSString holding s.
func String(s string) objc.ID {
	return Class("NSString").Send(Sel("stringWithUTF8String:"), s)
}

// GoString returns the contents of the NSString s, "" for nil.
func GoString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[*byte](s, Sel("UTF8String"))
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// FileURL returns an autoreleased file NSURL for path.
func FileURL(path string) objc.ID {
	return Class("NSURL").Send(Sel("fileURLWithPath:"), String(path))
}

// URLPath returns the file system path of the file NSURL url, "" for nil.
func URLPath(url objc.ID) string {
	if url == 0 {
		return ""
	}
	return GoString(url.Send(Sel("path")))
}

// Array returns an autoreleased NSArray of objs.
func Array(objs ...objc.ID) objc.ID {
	a := Class("NSMutableArray").Send(Sel("arrayWithCapacity:"), uint(len(objs)))
	for _, o := range objs {
		a.Send(Sel("addObject:"), o)
	}
	return a
}

// Items returns the elements of the NSArray a, nil for nil. They are owned by a.
func Items(a objc.ID) []objc.ID {
	if a == 0 {
		return nil
	}
	n := objc.Send[uint](a, Sel("count"))
	out := make([]objc.ID, n)
	for i := range n {
		out[i] = a.Send(Sel("objectAtIndex:"), i)
	}
	return out
}

// Number returns an autoreleased NSNumber holding the integer n.
func Number(n int64) objc.ID {
	return Class("NSNumber").Send(Sel("numberWithLongLong:"), n)
}

// NSError is an NSError read into Go.
type NSError struct {
	Domain      string
	Code        int
	Description string
}

func (e *NSError) Error() string {
	return fmt.Sprintf("%s (%s %d)", e.Description, e.Domain, e.Code)
}

// Error reads the NSError err as a *NSError, or returns nil for a nil err.
func Error(err objc.ID) error {
	if err == 0 {
		return nil
	}
	return &NSError{
		Domain:      GoString(err.Send(Sel("domain"))),
		Code:        objc.Send[int](err, Sel("code")),
		Description: GoString(err.Send(Sel("localizedDescription"))),
	}
}

// ---- CoreGraphics and CoreMedia values ----

// CGPoint is CoreGraphics' CGPoint on 64-bit Apple platforms.
type CGPoint struct {
	_    structs.HostLayout
	X, Y float64
}

// CGSize is CoreGraphics' CGSize on 64-bit Apple platforms.
type CGSize struct {
	_    structs.HostLayout
	W, H float64
}

// CGRect is CoreGraphics' CGRect on 64-bit Apple platforms.
type CGRect struct {
	_      structs.HostLayout
	Origin CGPoint
	Size   CGSize
}

// Rect returns a CGRect.
func Rect(x, y, w, h float64) CGRect {
	return CGRect{Origin: CGPoint{X: x, Y: y}, Size: CGSize{W: w, H: h}}
}

// CMTime is CoreMedia's CMTime.
type CMTime struct {
	_         structs.HostLayout
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

const (
	cmTimeValid      = 1 << 0
	cmTimeIndefinite = 1<<2 | 1<<3 | 1<<4 // positive infinity, negative infinity, indefinite
	cmTimeScale      = 600
)

// Time returns the valid CMTime value/timescale.
func Time(value int64, timescale int32) CMTime {
	return CMTime{Value: value, Timescale: timescale, Flags: cmTimeValid}
}

// TimeOf returns d as a CMTime with a timescale of 600, which represents every common frame rate exactly; durations finer than 1/600 s are rounded.
func TimeOf(d time.Duration) CMTime {
	return Time(int64(math.Round(d.Seconds()*cmTimeScale)), cmTimeScale)
}

// Duration returns t as a time.Duration, and false when t is invalid or not finite.
func (t CMTime) Duration() (time.Duration, bool) {
	if t.Flags&cmTimeValid == 0 || t.Flags&cmTimeIndefinite != 0 || t.Timescale == 0 {
		return 0, false
	}
	return time.Duration(math.Round(float64(t.Value) / float64(t.Timescale) * float64(time.Second))), true
}

// CMTimeRange is CoreMedia's CMTimeRange.
type CMTimeRange struct {
	_        structs.HostLayout
	Start    CMTime
	Duration CMTime
}

// TimeRange returns the CMTimeRange from start lasting d.
func TimeRange(start, d time.Duration) CMTimeRange {
	return CMTimeRange{Start: TimeOf(start), Duration: TimeOf(d)}
}

// ---- Dispatch queues ----

var (
	dispatchOnce    sync.Once
	dispatchErr     error
	queueCreate     func(label string, attr uintptr) uintptr
	dispatchAsync   func(queue uintptr, block objc.Block)
	dispatchRelease func(obj uintptr)
)

func loadDispatch() {
	sys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		dispatchErr = fmt.Errorf("objcx: load libSystem: %w", err)
		return
	}
	purego.RegisterLibFunc(&queueCreate, sys, "dispatch_queue_create")
	purego.RegisterLibFunc(&dispatchAsync, sys, "dispatch_async")
	purego.RegisterLibFunc(&dispatchRelease, sys, "dispatch_release")
}

// Queue is a serial dispatch queue, for APIs that deliver callbacks or samples on a queue the caller names, such as a delegate queue. The zero Queue is not usable; NewQueue makes one.
type Queue struct{ q uintptr }

// NewQueue creates a serial dispatch queue labelled label, as crash reports and Instruments show it.
func NewQueue(label string) (Queue, error) {
	dispatchOnce.Do(loadDispatch)
	if dispatchErr != nil {
		return Queue{}, dispatchErr
	}
	q := queueCreate(label, 0)
	if q == 0 {
		return Queue{}, fmt.Errorf("objcx: dispatch_queue_create %q failed", label)
	}
	return Queue{q}, nil
}

// Ptr returns the dispatch_queue_t, to pass to an API that takes one.
func (q Queue) Ptr() uintptr { return q.q }

// Async runs fn on the queue after what is queued on it already, inside an autorelease pool. It never waits.
func (q Queue) Async(fn func()) {
	b := apple.NewBlock(func(objc.Block) { apple.WithAutoreleasePool(fn) })
	dispatchAsync(q.q, b)
	b.Release()
}

// Release drops the caller's reference to the queue; it lives on until the work and the APIs holding it are done.
func (q Queue) Release() {
	if q.q != 0 {
		dispatchRelease(q.q)
	}
}

// ---- Clocks, the pointer and window bounds ----

// Uptime returns NSProcessInfo's systemUptime, the time since the system started not counting sleep: the clock NSEvent.timestamp is on. Foundation must be loaded.
func Uptime() time.Duration {
	var up float64
	apple.WithAutoreleasePool(func() {
		up = objc.Send[float64](Class("NSProcessInfo").Send(Sel("processInfo")), Sel("systemUptime"))
	})
	return time.Duration(math.Round(up * float64(time.Second)))
}

var (
	cgOnce           sync.Once
	cgErr            error
	cgEventCreate    func(source uintptr) uintptr
	cgEventLocation  func(event uintptr) CGPoint
	cgWindowList     func(option, window uint32) uintptr
	cgRectFromDict   func(dict uintptr, rect *CGRect) bool
	cfRelease        func(obj uintptr)
	cgWindowBoundKey objc.ID
)

func loadCG() {
	cg, err := Framework("CoreGraphics")
	if err != nil {
		cgErr = err
		return
	}
	cf, err := Framework("CoreFoundation")
	if err != nil {
		cgErr = err
		return
	}
	if cgWindowBoundKey, err = Symbol(cg, "kCGWindowBounds"); err != nil {
		cgErr = err
		return
	}
	purego.RegisterLibFunc(&cgEventCreate, cg, "CGEventCreate")
	purego.RegisterLibFunc(&cgEventLocation, cg, "CGEventGetLocation")
	purego.RegisterLibFunc(&cgWindowList, cg, "CGWindowListCopyWindowInfo")
	purego.RegisterLibFunc(&cgRectFromDict, cg, "CGRectMakeWithDictionaryRepresentation")
	purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
}

// LoadCoreGraphics loads the CoreGraphics functions EventLocation, CursorLocation and WindowBounds call, once; they must not be called before it succeeds.
func LoadCoreGraphics() error {
	cgOnce.Do(loadCG)
	return cgErr
}

// EventLocation returns the location of the CGEventRef event in global points, origin at the top-left corner of the main display, as NSGo's desktop coordinates are.
func EventLocation(event uintptr) CGPoint { return cgEventLocation(event) }

// CursorLocation returns where the pointer is now, in the coordinates EventLocation uses, and false when the system gives no event to read it from. Any thread may call it.
func CursorLocation() (CGPoint, bool) {
	ev := cgEventCreate(0)
	if ev == 0 {
		return CGPoint{}, false
	}
	defer cfRelease(ev)
	return cgEventLocation(ev), true
}

// kCGWindowListOptionIncludingWindow lists only the window named.
const kCGWindowListOptionIncludingWindow = 1 << 3

// WindowBounds returns the frame of the window id, a CGWindowID, in the coordinates EventLocation uses, and false when the window no longer exists. It does not need the Screen Recording permission.
func WindowBounds(id uint32) (CGRect, bool) {
	list := cgWindowList(kCGWindowListOptionIncludingWindow, id)
	if list == 0 {
		return CGRect{}, false
	}
	defer cfRelease(list)
	var r CGRect
	ok := false
	apple.WithAutoreleasePool(func() {
		for _, info := range Items(objc.ID(list)) {
			if bounds := info.Send(Sel("objectForKey:"), cgWindowBoundKey); bounds != 0 && cgRectFromDict(uintptr(bounds), &r) {
				ok = true
				return
			}
		}
	})
	return r, ok
}
