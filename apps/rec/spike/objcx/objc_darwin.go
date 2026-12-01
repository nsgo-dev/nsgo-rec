//go:build darwin

package objcx

import (
	"fmt"
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// CGRect matches CoreGraphics' CGRect on 64-bit Apple platforms.
type CGRect struct {
	_    structs.HostLayout
	X, Y float64
	W, H float64
}

// CMTime matches CoreMedia's CMTime.
type CMTime struct {
	_         structs.HostLayout
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

// Seconds converts t like CMTimeGetSeconds for valid, finite times.
func (t CMTime) Seconds() float64 {
	if t.Timescale == 0 || t.Flags&1 == 0 {
		return -1
	}
	return float64(t.Value) / float64(t.Timescale)
}

// Time builds a valid CMTime.
func Time(value int64, timescale int32) CMTime {
	return CMTime{Value: value, Timescale: timescale, Flags: 1}
}

// CMTimeRange matches CoreMedia's CMTimeRange.
type CMTimeRange struct {
	_               structs.HostLayout
	Start, Duration CMTime
}

var (
	loadOnce    sync.Once
	poolPush    func() uintptr
	poolPop     func(uintptr)
	threadID    func(uintptr, *uint64) int32
	pthreadSelf func() uintptr
	isMainNP    func() int32
	queueLabel  func(uintptr) *byte
	queueCreate func(string, uintptr) uintptr
	libs        = map[string]uintptr{}
	libsMu      sync.Mutex
)

func load() {
	sys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	rt, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&poolPush, rt, "objc_autoreleasePoolPush")
	purego.RegisterLibFunc(&poolPop, rt, "objc_autoreleasePoolPop")
	purego.RegisterLibFunc(&threadID, sys, "pthread_threadid_np")
	purego.RegisterLibFunc(&pthreadSelf, sys, "pthread_self")
	purego.RegisterLibFunc(&isMainNP, sys, "pthread_main_np")
	purego.RegisterLibFunc(&queueLabel, sys, "dispatch_queue_get_label")
	purego.RegisterLibFunc(&queueCreate, sys, "dispatch_queue_create")
}

// Framework loads a system framework once and returns its handle.
func Framework(name string) uintptr {
	loadOnce.Do(load)
	libsMu.Lock()
	defer libsMu.Unlock()
	if h, ok := libs[name]; ok {
		return h
	}
	h, err := purego.Dlopen(fmt.Sprintf("/System/Library/Frameworks/%s.framework/%s", name, name), purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	libs[name] = h
	return h
}

// Symbol reads an exported object pointer such as an NSString constant.
func Symbol(lib uintptr, name string) objc.ID {
	p, err := purego.Dlsym(lib, name)
	if err != nil {
		panic(err)
	}
	return **(**objc.ID)(unsafe.Pointer(&p))
}

// Pool runs fn inside an autorelease pool on a locked OS thread.
func Pool(fn func()) {
	loadOnce.Do(load)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p := poolPush()
	defer poolPop(p)
	fn()
}

// Sel registers a selector.
func Sel(name string) objc.SEL { return objc.RegisterName(name) }

// Class returns a class as an ID receiver.
func Class(name string) objc.ID {
	c := objc.GetClass(name)
	if c == 0 {
		panic("objcx: no class " + name)
	}
	return objc.ID(c)
}

// String makes an autoreleased NSString.
func String(s string) objc.ID {
	return Class("NSString").Send(Sel("stringWithUTF8String:"), s)
}

// GoString reads an NSString.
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

// Describe returns [obj description], or "nil".
func Describe(obj objc.ID) string {
	if obj == 0 {
		return "nil"
	}
	return GoString(obj.Send(Sel("description")))
}

// FileURL makes an NSURL for a path.
func FileURL(path string) objc.ID {
	return Class("NSURL").Send(Sel("fileURLWithPath:"), String(path))
}

// Array builds an NSArray from ids.
func Array(ids ...objc.ID) objc.ID {
	a := Class("NSMutableArray").Send(Sel("array"))
	for _, id := range ids {
		a.Send(Sel("addObject:"), id)
	}
	return a
}

// Items returns an NSArray's elements.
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

// NewQueue makes a serial dispatch queue.
func NewQueue(label string) uintptr {
	loadOnce.Do(load)
	return queueCreate(label, 0)
}

// Thread describes the calling thread: its kernel thread ID, whether it is the process's main thread, and the current dispatch queue's label.
func Thread() string {
	loadOnce.Do(load)
	var tid uint64
	threadID(0, &tid)
	label := ""
	if p := queueLabel(0); p != nil {
		n := 0
		for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
			n++
		}
		label = string(unsafe.Slice(p, n))
	}
	return fmt.Sprintf("tid=%d main=%v queue=%q", tid, isMainNP() == 1, label)
}

// IsMainThread reports whether the calling thread is the process's main thread.
func IsMainThread() bool {
	loadOnce.Do(load)
	return isMainNP() == 1
}

// Error formats an NSError.
func Error(err objc.ID) error {
	if err == 0 {
		return nil
	}
	return fmt.Errorf("%s (domain=%s code=%d)", GoString(err.Send(Sel("localizedDescription"))),
		GoString(err.Send(Sel("domain"))), objc.Send[int](err, Sel("code")))
}
