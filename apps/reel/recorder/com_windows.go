//go:build windows

package recorder

// COM and WinRT through syscall, without cgo. An interface pointer points to its vtable, and a method is the vtable's entry called with the pointer first. The approach follows NSGo's internal/platform/windows/com.go (Apache-2.0), which cannot be imported as it is internal.
//
// Only amd64 and arm64 are targets: on both a struct of eight bytes or less passed by value, such as SizeInt32, goes in one integer register, so it is passed here as one word.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	combase  = windows.NewLazySystemDLL("combase.dll")
	d3d11dll = windows.NewLazySystemDLL("d3d11.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRoInitialize           = combase.NewProc("RoInitialize")
	procCoIncrementMTAUsage    = combase.NewProc("CoIncrementMTAUsage")
	procRoUninitialize         = combase.NewProc("RoUninitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateString    = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combase.NewProc("WindowsDeleteString")

	procD3D11CreateDevice                    = d3d11dll.NewProc("D3D11CreateDevice")
	procCreateDirect3D11DeviceFromDXGIDevice = d3d11dll.NewProc("CreateDirect3D11DeviceFromDXGIDevice")

	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
	procGetAncestor         = user32.NewProc("GetAncestor")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procGetDpiForMonitor    = shcore.NewProc("GetDpiForMonitor")

	procQueryPerformanceCounter   = kernel32.NewProc("QueryPerformanceCounter")
	procQueryPerformanceFrequency = kernel32.NewProc("QueryPerformanceFrequency")
)

// IUnknown's methods, first in every vtable.
const (
	comQueryInterface = 0
	comRelease        = 2
)

// guid is a COM interface or class ID.
type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

// parseGUID parses "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"; it is only given constants.
func parseGUID(s string) guid {
	hex := strings.ReplaceAll(s, "-", "")
	word := func(from, to int) uint64 {
		n, err := strconv.ParseUint(hex[from:to], 16, 64)
		if err != nil {
			panic("recorder: bad GUID " + s)
		}
		return n
	}
	g := guid{a: uint32(word(0, 8)), b: uint16(word(8, 12)), c: uint16(word(12, 16))}
	for i := range g.d {
		g.d[i] = byte(word(16+2*i, 18+2*i))
	}
	return g
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

// hresultError describes a failed HRESULT.
func hresultError(what string, hr uintptr) error {
	return fmt.Errorf("recorder: %s: HRESULT 0x%08x", what, uint32(hr))
}

// comObject is what a COM interface pointer points to: its vtable first. The array's length only bounds the indexes; ID3D11DeviceContext's CopyResource, 47, is the highest used.
type comObject struct{ vtbl *[64]uintptr }

// call calls method on o with integer and pointer arguments. They may be Go pointers converted to uintptr, which the directive keeps alive and in place during the call.
//
//go:uintptrescapes
func (o *comObject) call(method int, args ...uintptr) uintptr {
	var buf [12]uintptr
	all := append(buf[:0], uintptr(unsafe.Pointer(o)))
	r, _, _ := syscall.SyscallN(o.vtbl[method], append(all, args...)...)
	return r
}

func (o *comObject) release() {
	if o != nil {
		o.call(comRelease)
	}
}

// query returns o's interface iid, nil if it has none.
func (o *comObject) query(iid *guid) *comObject {
	var out *comObject
	if failed(o.call(comQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))) {
		return nil
	}
	return out
}

// ptr returns o as an argument.
func (o *comObject) ptr() uintptr { return uintptr(unsafe.Pointer(o)) }

// sizeArg passes a SizeInt32 by value: one register on amd64 and arm64.
func sizeArg(w, h int32) uintptr { return uintptr(uint64(uint32(w)) | uint64(uint32(h))<<32) }

// hstring makes a WinRT HSTRING of s, which deleteHString frees.
func hstring(s string) (uintptr, error) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h uintptr
	if hr, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h))); failed(hr) {
		return 0, hresultError("creating a WinRT string", hr)
	}
	return h, nil
}

func deleteHString(h uintptr) {
	if h != 0 {
		procWindowsDeleteString.Call(h)
	}
}

// activationFactory returns the WinRT runtime class name's activation factory as interface iid.
func activationFactory(name string, iid *guid) (*comObject, error) {
	h, err := hstring(name)
	if err != nil {
		return nil, err
	}
	defer deleteHString(h)
	var f *comObject
	if hr, _, _ := procRoGetActivationFactory.Call(h, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&f))); failed(hr) {
		return nil, hresultError("getting the factory of "+name, hr)
	}
	return f, nil
}

// keepMTA holds the multithreaded apartment for the life of the process. Without it, the last capture thread's RoUninitialize tears the apartment down while the free-threaded frame pool's worker threads may still be finishing, and the process can end without a trace.
var keepMTA = sync.OnceValue(func() error {
	var cookie uintptr
	if hr, _, _ := procCoIncrementMTAUsage.Call(uintptr(unsafe.Pointer(&cookie))); failed(hr) {
		return hresultError("holding the multithreaded apartment", hr)
	}
	return nil
})

// roInitialize enters the WinRT multithreaded apartment on the calling thread, which must stay locked to its goroutine until roUninitialize.
func roInitialize() error {
	const multiThreaded = 1
	if err := procRoInitialize.Find(); err != nil {
		return fmt.Errorf("recorder: WinRT is unavailable: %w: %w", err, errors.ErrUnsupported)
	}
	if err := keepMTA(); err != nil {
		return err
	}
	if hr, _, _ := procRoInitialize.Call(multiThreaded); failed(hr) {
		return hresultError("initializing WinRT", hr)
	}
	return nil
}

func roUninitialize() { procRoUninitialize.Call() }

// qpcNow returns QueryPerformanceCounter as a duration: the clock of a capture frame's SystemRelativeTime.
func qpcNow() time.Duration {
	var c int64
	procQueryPerformanceCounter.Call(uintptr(unsafe.Pointer(&c)))
	return qpcDuration(c)
}

// qpcFreq is QueryPerformanceFrequency, which is fixed at boot.
var qpcFreq = func() int64 {
	var f int64
	procQueryPerformanceFrequency.Call(uintptr(unsafe.Pointer(&f)))
	return max(f, 1)
}()

// qpcDuration converts performance counter ticks to a duration without overflowing.
func qpcDuration(c int64) time.Duration {
	return time.Duration(c/qpcFreq)*time.Second + time.Duration(c%qpcFreq*int64(time.Second)/qpcFreq)
}
