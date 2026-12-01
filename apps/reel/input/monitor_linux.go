package input

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/x11"
)

// The Linux monitor reads XInput 2 raw events from the root window of an X11 session, which every client may observe, and asks the server where the pointer is at each one. Under Wayland no client may observe the global pointer, so there Start returns errors.ErrUnsupported.

var (
	supportOnce sync.Once
	supported   bool
	clock       = time.Now()
)

// Supported reports an X11 session whose server has XInput 2.0 or later.
func Supported() bool {
	supportOnce.Do(func() {
		if !x11Session() {
			return
		}
		d, err := x11.Open()
		if err != nil {
			return
		}
		defer d.Close()
		_, err = xi2(d)
		supported = err == nil
	})
	return supported
}

func x11Session() bool {
	switch os.Getenv("XDG_SESSION_TYPE") {
	case "x11":
		return true
	case "wayland":
		return false
	}
	return os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") != ""
}

// xi2 returns the XInput extension's major opcode once the server has agreed to version 2.0.
func xi2(d *x11.Display) (int32, error) {
	if d.L.XISelectEvents == nil {
		return 0, errors.New("input: libXi.so.6 is not installed")
	}
	var opcode, event, xerr int32
	if d.L.QueryExtension(d.D, "XInputExtension", &opcode, &event, &xerr) == 0 {
		return 0, errors.New("input: the X server has no XInput extension")
	}
	major, minor := int32(2), int32(0)
	if d.L.XIQueryVersion(d.D, &major, &minor) != 0 || major < 2 {
		return 0, errors.New("input: the X server has no XInput 2")
	}
	return opcode, nil
}

// Start begins watching the pointer.
func Start() (Monitor, error) {
	if !Supported() {
		return nil, fmt.Errorf("input: the pointer cannot be observed in this session: %w", errors.ErrUnsupported)
	}
	m := &xMonitor{stop: make(chan struct{}), stopped: make(chan struct{})}
	ready := make(chan error, 1)
	go m.run(ready)
	if err := <-ready; err != nil {
		<-m.stopped
		return nil, err
	}
	return m, nil
}

type xMonitor struct {
	stop    chan struct{}
	stopped chan struct{}
	once    sync.Once
	events  []Raw
}

func (m *xMonitor) Now() time.Duration { return time.Since(clock) }

func (m *xMonitor) Stop() []Raw {
	m.once.Do(func() { close(m.stop) })
	<-m.stopped
	return m.events
}

func (m *xMonitor) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(m.stopped)
	d, err := x11.Open()
	if err != nil {
		ready <- err
		return
	}
	defer d.Close()
	opcode, err := xi2(d)
	if err != nil {
		ready <- err
		return
	}
	var bits [4]byte
	for _, e := range []int{x11.XIRawButtonPress, x11.XIRawButtonRelease, x11.XIRawMotion} {
		bits[e>>3] |= 1 << (e & 7)
	}
	mask := x11.EventMask{DeviceID: x11.XIAllMasterDevices, MaskLen: int32(len(bits)), Mask: uintptr(unsafe.Pointer(&bits[0]))}
	d.L.XISelectEvents(d.D, d.Root, &mask, 1)
	if code := d.Err(); code != 0 {
		ready <- fmt.Errorf("input: XISelectEvents failed with X error %d", code)
		return
	}
	runtime.KeepAlive(&bits)
	ready <- nil

	var t tracker
	fds := []unix.PollFd{{Fd: d.L.ConnectionNumber(d.D), Events: unix.POLLIN}}
	var ev [x11.EventSize]byte
	for {
		select {
		case <-m.stop:
			m.events = t.events
			return
		default:
		}
		for d.L.Pending(d.D) > 0 {
			d.L.NextEvent(d.D, &ev)
			cookie := (*x11.GenericEventCookie)(unsafe.Pointer(&ev))
			if cookie.Type != x11.GenericEvent || cookie.Extension != opcode || d.L.GetEventData(d.D, cookie) == 0 {
				continue
			}
			raw := (*x11.RawEvent)(x11.At(cookie.Data))
			kind, detail := raw.EvType, raw.Detail
			d.L.FreeEventData(d.D, cookie)
			var root, child uint64
			var rx, ry, wx, wy int32
			var buttons uint32
			d.L.QueryPointer(d.D, d.Root, &root, &child, &rx, &ry, &wx, &wy, &buttons)
			t.add(m.Now(), kind, detail, geom.Point{X: float64(rx), Y: float64(ry)})
		}
		unix.Poll(fds, 20)
	}
}
