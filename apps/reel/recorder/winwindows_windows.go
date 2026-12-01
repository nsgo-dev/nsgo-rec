//go:build windows

package recorder

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Monitors and windows as Win32 reports them, in physical pixels of the virtual desktop. NSGo makes its process per-monitor DPI aware, so these are the pixels WGC captures; an unaware process would see them scaled.

// monitorInfoEx is a MONITORINFOEXW.
type monitorInfoEx struct {
	size          uint32
	monitor, work pxRect
	flags         uint32
	device        [32]uint16
}

// foundMonitor is a monitor's handle with what GetMonitorInfoW and GetDpiForMonitor say of it.
type foundMonitor struct {
	handle uintptr
	winMonitor
}

// monitorsFound collects what EnumDisplayMonitors reports through one callback, made once: Go allows a process only about 2000 callbacks.
var monitorsFound struct {
	mu  sync.Mutex
	all []uintptr
}

var monitorFound = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(hmonitor, _, _, _ uintptr) uintptr {
		monitorsFound.all = append(monitorsFound.all, hmonitor)
		return 1
	})
})

// monitors returns the monitors attached now.
func monitors() []foundMonitor {
	monitorsFound.mu.Lock()
	monitorsFound.all = nil
	procEnumDisplayMonitors.Call(0, 0, monitorFound(), 0)
	handles := monitorsFound.all
	monitorsFound.all = nil
	monitorsFound.mu.Unlock()
	out := make([]foundMonitor, 0, len(handles))
	for _, h := range handles {
		if m, ok := monitorInfo(h); ok {
			out = append(out, m)
		}
	}
	return out
}

// monitorInfo describes the monitor h; ok is false when it is gone.
func monitorInfo(h uintptr) (foundMonitor, bool) {
	info := monitorInfoEx{size: uint32(unsafe.Sizeof(monitorInfoEx{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(h, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return foundMonitor{}, false
	}
	m := foundMonitor{handle: h, winMonitor: winMonitor{
		ID:      syscall.UTF16ToString(info.device[:]),
		Bounds:  info.monitor,
		Scale:   1,
		Primary: info.flags&1 != 0,
	}}
	if m.ID == "" {
		// NSGo names a monitor without a device name by its handle in hex.
		m.ID = fmt.Sprintf("%x", h)
	}
	const effectiveDPI = 0
	var dpi, dpiY uint32
	if procGetDpiForMonitor.Find() == nil {
		if hr, _, _ := procGetDpiForMonitor.Call(h, effectiveDPI, uintptr(unsafe.Pointer(&dpi)), uintptr(unsafe.Pointer(&dpiY))); !failed(hr) && dpi > 0 {
			m.Scale = float64(dpi) / 96
		}
	}
	return m, true
}

// monitorByID returns the attached monitor whose core.DisplayInfo.ID is id.
func monitorByID(id string) (foundMonitor, error) {
	for _, m := range monitors() {
		if m.ID == id {
			return m, nil
		}
	}
	return foundMonitor{}, fmt.Errorf("recorder: display %q is not attached", id)
}

// placed lays the monitors out in points.
func placed(ms []foundMonitor) []placedMonitor {
	plain := make([]winMonitor, len(ms))
	for i, m := range ms {
		plain[i] = m.winMonitor
	}
	return layoutMonitors(plain)
}

var windowsFound struct {
	mu  sync.Mutex
	all []uintptr
}

var windowFound = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		windowsFound.all = append(windowsFound.all, hwnd)
		return 1
	})
})

// topLevelWindows returns every top-level window, front to back.
func topLevelWindows() []uintptr {
	windowsFound.mu.Lock()
	defer windowsFound.mu.Unlock()
	windowsFound.all = nil
	windows.EnumWindows(windowFound(), nil)
	out := windowsFound.all
	windowsFound.all = nil
	return out
}

const (
	dwmwaExtendedFrameBounds = 9
	dwmwaCloaked             = 14
	gwlExStyle               = ^uintptr(19) // GWL_EXSTYLE, -20
	wsExToolWindow           = 0x80
	gaRoot                   = 2
)

// shellClasses are the window classes of the desktop and the taskbar, which are not windows a user records.
var shellClasses = map[string]bool{
	"Progman":                         true,
	"WorkerW":                         true,
	"Shell_TrayWnd":                   true,
	"Shell_SecondaryTrayWnd":          true,
	"Windows.UI.Core.CoreWindow":      true,
	"ApplicationFrameInputSinkWindow": true,
}

// windowBounds is a window's frame as DWM draws it, without the invisible resize borders GetWindowRect includes.
func windowBounds(hwnd uintptr) (pxRect, bool) {
	var r pxRect
	if err := windows.DwmGetWindowAttribute(windows.HWND(hwnd), dwmwaExtendedFrameBounds, unsafe.Pointer(&r), uint32(unsafe.Sizeof(r))); err != nil {
		return pxRect{}, false
	}
	return r, !r.empty()
}

// recordable reports whether hwnd is a visible, uncloaked top-level window of another process, not a tool window or the shell's.
func recordable(hwnd uintptr, self uint32) bool {
	h := windows.HWND(hwnd)
	if !windows.IsWindowVisible(h) {
		return false
	}
	if root, _, _ := procGetAncestor.Call(hwnd, gaRoot); root != 0 && root != hwnd {
		return false
	}
	var cloaked uint32
	if windows.DwmGetWindowAttribute(h, dwmwaCloaked, unsafe.Pointer(&cloaked), 4) == nil && cloaked != 0 {
		return false
	}
	if ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle); ex&wsExToolWindow != 0 {
		return false
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(h, &pid); err != nil || pid == self {
		return false
	}
	var class [256]uint16
	if n, err := windows.GetClassName(h, &class[0], int32(len(class))); err == nil && shellClasses[syscall.UTF16ToString(class[:n])] {
		return false
	}
	return true
}

// windowTitle returns hwnd's title, empty when it has none.
func windowTitle(hwnd uintptr) string {
	var buf [512]uint16
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

// processName returns the base name of the executable of process pid, without ".exe", empty when it cannot be read.
func processName(pid uint32) string {
	const queryLimited = 0x1000
	p, err := windows.OpenProcess(queryLimited, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	var buf [windows.MAX_PATH]uint16
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) != nil {
		return ""
	}
	name := filepath.Base(syscall.UTF16ToString(buf[:n]))
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// listWindows lists the recordable windows front to back with their frames in global points.
func listWindows(ctx context.Context) ([]WindowInfo, error) {
	ms := placed(monitors())
	self := windows.GetCurrentProcessId()
	names := map[uint32]string{}
	var out []WindowInfo
	for _, hwnd := range topLevelWindows() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !recordable(hwnd, self) {
			continue
		}
		bounds, ok := windowBounds(hwnd)
		if !ok {
			continue
		}
		// A window handle's significant bits fit in 32 even in a 64-bit process, which is what WindowID holds.
		if uint64(hwnd) > uint64(^uint32(0)) {
			continue
		}
		var pid uint32
		windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
		app, seen := names[pid]
		if !seen {
			app = processName(pid)
			names[pid] = app
		}
		frame, display := windowFrame(ms, bounds)
		out = append(out, WindowInfo{ID: uint32(hwnd), App: app, Title: windowTitle(hwnd), Frame: frame, DisplayID: display})
	}
	return out, nil
}

// primaryButton is the virtual key of the primary mouse button, the right one when the user swapped them.
func primaryButton() uintptr {
	const vkLButton, vkRButton, smSwapButton = 0x01, 0x02, 23
	if swapped, _, _ := procGetSystemMetrics.Call(smSwapButton); swapped != 0 {
		return vkRButton
	}
	return vkLButton
}

// pointer returns the pointer's position in pixels of the virtual desktop, whether button is down, and whether it went down since the previous call.
func pointer(button uintptr) (x, y int32, down, recent bool) {
	var p [2]int32
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	state, _, _ := procGetAsyncKeyState.Call(button)
	return p[0], p[1], state&0x8000 != 0, state&1 != 0
}
