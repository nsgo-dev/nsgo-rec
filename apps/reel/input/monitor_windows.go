//go:build windows

package input

import (
	"cmp"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
	procGetDoubleClickTime  = user32.NewProc("GetDoubleClickTime")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procGetCursorPos        = user32.NewProc("GetCursorPos")

	procGetModuleHandleW          = kernel32.NewProc("GetModuleHandleW")
	procQueryPerformanceCounter   = kernel32.NewProc("QueryPerformanceCounter")
	procQueryPerformanceFrequency = kernel32.NewProc("QueryPerformanceFrequency")
)

// Window messages a low-level mouse hook receives, from WinUser.h.
const (
	wmQuit        = 0x0012
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmMButtonDown = 0x0207
	wmMButtonUp   = 0x0208
	wmXButtonDown = 0x020B
	wmXButtonUp   = 0x020C
	whMouseLL     = 14
	smCXDoubleClk = 36
	smCYDoubleClk = 37
	smSwapButton  = 23
)

// msllHookStruct is an MSLLHOOKSTRUCT.
type msllHookStruct struct {
	x, y                   int32
	mouseData, flags, time uint32
	extra                  uintptr
}

// Supported reports whether Start can watch the pointer here: a low-level mouse hook works on every Windows Reel runs on.
func Supported() bool { return true }

// Start begins watching the pointer with a low-level mouse hook (WH_MOUSE_LL) on a thread of its own that pumps its messages until Stop. Positions are physical pixels of the virtual desktop in a per-monitor DPI aware process, as NSGo makes the app; times are on the QueryPerformanceCounter clock, which Windows Graphics Capture stamps frames with. Events in this app's own windows are seen too.
func Start() (Monitor, error) {
	m := &winMonitor{done: make(chan struct{})}
	m.clicks.interval = 500 * time.Millisecond
	if ms, _, _ := procGetDoubleClickTime.Call(); ms > 0 {
		m.clicks.interval = time.Duration(ms) * time.Millisecond
	}
	// The double-click rectangle is centered on the first click.
	if cx, _, _ := procGetSystemMetrics.Call(smCXDoubleClk); cx > 0 {
		m.clicks.slopX = float64(cx) / 2
	}
	if cy, _, _ := procGetSystemMetrics.Call(smCYDoubleClk); cy > 0 {
		m.clicks.slopY = float64(cy) / 2
	}
	if swapped, _, _ := procGetSystemMetrics.Call(smSwapButton); swapped != 0 {
		m.swapped = true
	}
	started := make(chan error, 1)
	go m.run(started)
	if err := <-started; err != nil {
		return nil, err
	}
	return m, nil
}

// winMonitor is a Monitor on a low-level mouse hook. The hook's thread is the only writer of held and clicks; mu guards the rest.
type winMonitor struct {
	tid     uint32
	done    chan struct{}
	swapped bool
	held    uint8 // bit b set while button b (Primary, Secondary, Other) is down
	clicks  clickCounter

	mu       sync.Mutex
	events   []Raw
	stopped  bool
	stopOnce sync.Once
}

// hooks are the monitors the one hook callback feeds: Go allows a process only about 2000 callbacks, so it is made once and dispatches by thread.
var hooks struct {
	mu sync.Mutex
	m  map[uint32]*winMonitor
}

var hookProc = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(code, wParam, lParam uintptr) uintptr {
		if int32(code) >= 0 {
			hooks.mu.Lock()
			m := hooks.m[windows.GetCurrentThreadId()]
			hooks.mu.Unlock()
			if m != nil {
				// lParam points to the hook struct; converting through its address keeps vet from flagging a uintptr turned into a pointer.
				m.add(wParam, *(**msllHookStruct)(unsafe.Pointer(&lParam)))
			}
		}
		r, _, _ := procCallNextHookEx.Call(0, code, wParam, lParam)
		return r
	})
})

// run installs the hook and pumps this thread's messages, which is how a low-level hook is called, until Stop posts WM_QUIT.
func (m *winMonitor) run(started chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(m.done)
	m.tid = windows.GetCurrentThreadId()
	hooks.mu.Lock()
	if hooks.m == nil {
		hooks.m = map[uint32]*winMonitor{}
	}
	hooks.m[m.tid] = m
	hooks.mu.Unlock()
	defer func() {
		hooks.mu.Lock()
		delete(hooks.m, m.tid)
		hooks.mu.Unlock()
	}()
	module, _, _ := procGetModuleHandleW.Call(0)
	hook, _, callErr := procSetWindowsHookExW.Call(whMouseLL, hookProc(), module, 0)
	if hook == 0 {
		started <- fmt.Errorf("input: installing the mouse hook: %w", callErr)
		return
	}
	defer procUnhookWindowsHookEx.Call(hook)
	started <- nil
	var msg [48]byte // a MSG, which the loop only needs room for
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
	}
}

// add records the hook's event on the hook's thread.
func (m *winMonitor) add(msg uintptr, h *msllHookStruct) {
	r := Raw{Host: qpcNow(), P: geom.Point{X: float64(h.x), Y: float64(h.y)}}
	switch msg {
	case wmMouseMove:
		r.Kind = Move
		// A move with a button held is a drag of the lowest such button, as on macOS.
		for b := Primary; b <= Other; b++ {
			if m.held&(1<<b) != 0 {
				r.Kind, r.Button = Drag, b
				break
			}
		}
	case wmLButtonDown, wmRButtonDown, wmMButtonDown, wmXButtonDown:
		r.Kind, r.Button = Down, m.button(msg)
		m.held |= 1 << r.Button
		r.Count = m.clicks.press(r.Host, r.Button, r.P)
	case wmLButtonUp, wmRButtonUp, wmMButtonUp, wmXButtonUp:
		r.Kind, r.Button = Up, m.button(msg)
		m.held &^= 1 << r.Button
	default:
		return
	}
	m.mu.Lock()
	if !m.stopped {
		// The hook reports every move the mouse makes, 1000 a second for a gaming mouse; coalescing them as they arrive keeps a long recording's events bounded.
		m.events = appendMove(m.events, r)
	}
	m.mu.Unlock()
}

// button maps a message to Primary, Secondary or Other. The hook reports physical buttons, so with swapped buttons the right one is Primary.
func (m *winMonitor) button(msg uintptr) uint8 {
	switch msg {
	case wmLButtonDown, wmLButtonUp:
		if m.swapped {
			return Secondary
		}
		return Primary
	case wmRButtonDown, wmRButtonUp:
		if m.swapped {
			return Primary
		}
		return Secondary
	}
	return Other
}

func (m *winMonitor) Now() time.Duration { return qpcNow() }

// Mark records a zoom mark at the pointer's position now.
func (m *winMonitor) Mark() {
	r := Raw{Host: qpcNow(), Kind: Mark, P: geom.Point{X: math.NaN(), Y: math.NaN()}}
	var p [2]int32
	if ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p))); ok != 0 {
		r.P = geom.Point{X: float64(p[0]), Y: float64(p[1])}
	}
	m.mu.Lock()
	if !m.stopped {
		m.events = append(m.events, r)
	}
	m.mu.Unlock()
}

func (m *winMonitor) Stop() []Raw {
	m.stopOnce.Do(func() {
		m.mu.Lock()
		m.stopped = true
		m.mu.Unlock()
		procPostThreadMessageW.Call(uintptr(m.tid), wmQuit, 0, 0)
		<-m.done
		m.mu.Lock()
		// Marks are stamped when Mark runs and events when the hook ran, so the two can arrive out of order.
		slices.SortStableFunc(m.events, func(a, b Raw) int { return cmp.Compare(a.Host, b.Host) })
		m.mu.Unlock()
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.events)
}

var qpcFreq = sync.OnceValue(func() int64 {
	var f int64
	procQueryPerformanceFrequency.Call(uintptr(unsafe.Pointer(&f)))
	return max(f, 1)
})

// qpcNow returns QueryPerformanceCounter as a duration.
func qpcNow() time.Duration {
	var c int64
	procQueryPerformanceCounter.Call(uintptr(unsafe.Pointer(&c)))
	f := qpcFreq()
	return time.Duration(c/f)*time.Second + time.Duration(c%f*int64(time.Second)/f)
}
