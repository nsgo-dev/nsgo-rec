//go:build darwin

package input

import (
	"cmp"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/objcx"
)

// NSEventType values from AppKit's NSEvent.h for the mouse events the monitor watches.
const (
	nsLeftMouseDown     = 1
	nsLeftMouseUp       = 2
	nsRightMouseDown    = 3
	nsRightMouseUp      = 4
	nsMouseMoved        = 5
	nsLeftMouseDragged  = 6
	nsRightMouseDragged = 7
	nsOtherMouseDown    = 25
	nsOtherMouseUp      = 26
	nsOtherMouseDragged = 27
)

// monitorMask is the NSEventMask of every type above.
const monitorMask uint64 = 1<<nsLeftMouseDown | 1<<nsLeftMouseUp | 1<<nsRightMouseDown | 1<<nsRightMouseUp | 1<<nsMouseMoved |
	1<<nsLeftMouseDragged | 1<<nsRightMouseDragged | 1<<nsOtherMouseDown | 1<<nsOtherMouseUp | 1<<nsOtherMouseDragged

var (
	loadOnce sync.Once
	loadErr  error
)

func load() error {
	loadOnce.Do(func() {
		for _, name := range []string{"Foundation", "AppKit"} {
			if _, loadErr = objcx.Framework(name); loadErr != nil {
				return
			}
		}
		loadErr = objcx.LoadCoreGraphics()
	})
	return loadErr
}

// Supported reports whether Start can watch the pointer here; an NSEvent global monitor works on every macOS Reel runs on.
func Supported() bool { return true }

// Start begins watching the pointer with an NSEvent global monitor, installed on the main thread after what is queued there already, so the first events after Start may be missed while the main thread is busy. A global monitor sees no event sent to this app's own windows, which keeps clicks on Reel's recording bar out of the track, and needs no permission for mouse events.
func Start() (Monitor, error) {
	if err := load(); err != nil {
		return nil, err
	}
	m := &macMonitor{}
	apple.OnMain(m.install)
	return m, nil
}

// macMonitor is a Monitor on an NSEvent global monitor. Only the main thread touches handle; mu guards the rest.
type macMonitor struct {
	handle objc.ID

	mu      sync.Mutex
	events  []Raw
	stopped bool
}

// install adds the global monitor on the main thread, unless Stop came first.
func (m *macMonitor) install() {
	m.mu.Lock()
	stopped := m.stopped
	m.mu.Unlock()
	if stopped {
		return
	}
	apple.WithAutoreleasePool(func() {
		handler := apple.NewBlock(func(_ objc.Block, ev objc.ID) { m.add(ev) })
		m.handle = objcx.Retain(objcx.Class("NSEvent").Send(objcx.Sel("addGlobalMonitorForEventsMatchingMask:handler:"), monitorMask, handler))
		handler.Release()
	})
}

// remove removes the global monitor on the main thread; as OnMain keeps order, it runs after install.
func (m *macMonitor) remove() {
	if m.handle == 0 {
		return
	}
	apple.WithAutoreleasePool(func() {
		objcx.Class("NSEvent").Send(objcx.Sel("removeMonitor:"), m.handle)
		objcx.Release(m.handle)
	})
	m.handle = 0
}

// add records the NSEvent ev, on the main thread.
func (m *macMonitor) add(ev objc.ID) {
	r := Raw{Host: seconds(objc.Send[float64](ev, objcx.Sel("timestamp")))}
	switch t := objc.Send[uint](ev, objcx.Sel("type")); t {
	case nsMouseMoved:
		r.Kind = Move
	case nsLeftMouseDown, nsRightMouseDown, nsOtherMouseDown:
		r.Kind = Down
		r.Count = uint8(min(objc.Send[int](ev, objcx.Sel("clickCount")), math.MaxUint8))
	case nsLeftMouseUp, nsRightMouseUp, nsOtherMouseUp:
		r.Kind = Up
	case nsLeftMouseDragged, nsRightMouseDragged, nsOtherMouseDragged:
		r.Kind = Drag
	default:
		return
	}
	if r.Kind != Move {
		r.Button = button(objc.Send[int](ev, objcx.Sel("buttonNumber")))
	}
	cg := ev.Send(objcx.Sel("CGEvent"))
	if cg == 0 {
		return
	}
	p := objcx.EventLocation(uintptr(cg))
	r.P = geom.Point{X: p.X, Y: p.Y}
	m.mu.Lock()
	if !m.stopped {
		m.events = append(m.events, r)
	}
	m.mu.Unlock()
}

// button maps NSEvent.buttonNumber to Primary, Secondary or Other.
func button(n int) uint8 {
	switch n {
	case 0:
		return Primary
	case 1:
		return Secondary
	}
	return Other
}

// seconds converts an NSTimeInterval.
func seconds(s float64) time.Duration { return time.Duration(math.Round(s * float64(time.Second))) }

func (m *macMonitor) Now() time.Duration { return objcx.Uptime() }

func (m *macMonitor) Mark() {
	r := Raw{Host: m.Now(), Kind: Mark, P: geom.Point{X: math.NaN(), Y: math.NaN()}}
	if p, ok := objcx.CursorLocation(); ok {
		r.P = geom.Point{X: p.X, Y: p.Y}
	}
	m.mu.Lock()
	if !m.stopped {
		m.events = append(m.events, r)
	}
	m.mu.Unlock()
}

func (m *macMonitor) Stop() []Raw {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.stopped {
		m.stopped = true
		// Marks are stamped when Mark runs and events when the system saw them, so the two can arrive out of order.
		slices.SortStableFunc(m.events, func(a, b Raw) int { return cmp.Compare(a.Host, b.Host) })
		apple.OnMain(m.remove)
	}
	return slices.Clone(m.events)
}
