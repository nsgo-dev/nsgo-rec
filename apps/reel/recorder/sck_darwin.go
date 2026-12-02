//go:build darwin

package recorder

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/objcx"
)

// This file is the ScreenCaptureKit binding: loading the frameworks, the two delegate classes, and reading SCShareableContent into Go values. recorder_darwin.go builds streams and sessions on top of it.

// SCStreamError codes from ScreenCaptureKit's SCError.h.
const (
	// scUserDeclined is SCStreamErrorUserDeclined: the user has not allowed this app to record the screen.
	scUserDeclined = -3801
	// scAttemptToStop is SCStreamErrorAttemptToStopStreamState: stopCapture was sent to a stream that is not running.
	scAttemptToStop = -3808
	// scNoCaptureSource is SCStreamErrorNoCaptureSource: what the stream captured went away, as when its display is unplugged or its window closes.
	scNoCaptureSource = -3815
	// scUserStopped is SCStreamErrorUserStopped: the user stopped the stream from the system's screen recording indicator.
	scUserStopped = -3817
	// scSystemStopped is SCStreamErrorSystemStoppedStream: the system stopped the stream.
	scSystemStopped = -3821
)

// minWindowSide is the smallest width and height, in points, of a window Windows lists; smaller windows are status items, tooltips and other helpers nobody means to record.
const minWindowSide = 40

// pixelFormatBGRA is kCVPixelFormatType_32BGRA; showMouseClicks only draws into BGRA frames.
const pixelFormatBGRA uint32 = 'B'<<24 | 'G'<<16 | 'R'<<8 | 'A'

var (
	loadOnce sync.Once
	loadErr  error

	streamDelegateClass objc.Class
	outputDelegateClass objc.Class

	// scErrorDomain is the value of SCStreamErrorDomain.
	scErrorDomain string
	// fileTypeMP4 is AVFileTypeMPEG4.
	fileTypeMP4 objc.ID

	// delegates maps each live delegate object to its session, as one class serves every session.
	delegates sync.Map
)

// load loads the frameworks and registers the delegate classes once per process.
func load() error {
	loadOnce.Do(func() { loadErr = loadSCK() })
	return loadErr
}

func loadSCK() error {
	for _, name := range []string{"Foundation", "CoreMedia", "AVFoundation"} {
		if _, err := objcx.Framework(name); err != nil {
			return err
		}
	}
	sck, err := objcx.Framework("ScreenCaptureKit")
	if err != nil {
		return err
	}
	av, _ := objcx.Framework("AVFoundation")
	domain, err := objcx.Symbol(sck, "SCStreamErrorDomain")
	if err != nil {
		return err
	}
	if fileTypeMP4, err = objcx.Symbol(av, "AVFileTypeMPEG4"); err != nil {
		return err
	}
	apple.WithAutoreleasePool(func() { scErrorDomain = objcx.GoString(domain) })

	streamDelegateClass, err = objcx.RegisterClass("RecStreamDelegate", []string{"SCStreamDelegate"}, []objc.MethodDef{
		{Cmd: objcx.Sel("stream:didStopWithError:"), Fn: func(self objc.ID, _ objc.SEL, _, nsErr objc.ID) {
			if s := sessionOf(self); s != nil {
				s.streamDidStop(scError(nsErr))
			}
		}},
	})
	if err != nil {
		return err
	}
	outputDelegateClass, err = objcx.RegisterClass("RecOutputDelegate", []string{"SCRecordingOutputDelegate"}, []objc.MethodDef{
		{Cmd: objcx.Sel("recordingOutputDidStartRecording:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if s := sessionOf(self); s != nil {
				s.startOnce.Do(func() {
					s.startedAt()
					close(s.started)
				})
			}
		}},
		{Cmd: objcx.Sel("recordingOutput:didFailWithError:"), Fn: func(self objc.ID, _ objc.SEL, _, nsErr objc.ID) {
			if s := sessionOf(self); s != nil {
				s.failed(fmt.Errorf("recorder: writing the recording failed: %w", scError(nsErr)))
			}
		}},
		{Cmd: objcx.Sel("recordingOutputDidFinishRecording:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if s := sessionOf(self); s != nil {
				s.finishOnce.Do(func() { close(s.finished) })
			}
		}},
	})
	return err
}

func sessionOf(delegate objc.ID) *session {
	if v, ok := delegates.Load(delegate); ok {
		return v.(*session)
	}
	return nil
}

// newDelegate returns a retained instance of class serving s.
func newDelegate(class objc.Class, s *session) objc.ID {
	d := objc.ID(class).Send(objcx.Sel("alloc")).Send(objcx.Sel("init"))
	delegates.Store(d, s)
	return d
}

// releaseDelegate stops routing d's callbacks and releases it.
func releaseDelegate(d objc.ID) {
	if d != 0 {
		delegates.Delete(d)
		objcx.Release(d)
	}
}

// scError converts the NSError err, nil for nil; a refused Screen Recording permission comes back wrapping ErrPermission.
func scError(err objc.ID) error {
	e := objcx.Error(err)
	if e == nil {
		return nil
	}
	if scCode(e) == scUserDeclined {
		return fmt.Errorf("%w: %w", ErrPermission, e)
	}
	return e
}

// scCode returns the code of the SCStreamErrorDomain NSError err wraps, or 0 when it wraps none.
func scCode(err error) int {
	var ns *objcx.NSError
	if errors.As(err, &ns) && ns.Domain == scErrorDomain {
		return ns.Code
	}
	return 0
}

// ---- Shareable content ----

// scDisplay is an SCDisplay.
type scDisplay struct {
	id uint32
	// frame is the display's frame in global points, top-left origin, as NSGo's desktop coordinates are.
	frame geom.Rect
	obj   objc.ID
}

// scApp is an SCRunningApplication.
type scApp struct {
	pid int32
	obj objc.ID
}

// scWindow is an SCWindow.
type scWindow struct {
	id         uint32
	app, title string
	// pid is the owning application's process, 0 when SCK does not know the owner.
	pid      int32
	layer    int
	frame    geom.Rect
	onScreen bool
	obj      objc.ID
}

// content is an SCShareableContent snapshot read into Go. Its obj fields belong to the SCShareableContent it retains, so they are valid until release.
type content struct {
	obj      objc.ID
	displays []scDisplay
	apps     []scApp
	windows  []scWindow
}

// fetchContent reads the displays, applications and on-screen windows that can be captured, front to back, without desktop windows.
func fetchContent(ctx context.Context) (*content, error) {
	type result struct {
		obj objc.ID
		err error
	}
	ch := make(chan result, 1)
	// claimed is won once, by the completion handler or by ctx ending first; a handler that comes after ctx ended retains nothing, so nothing waits to release it however late it comes, or if it never does.
	var claimed atomic.Bool
	apple.WithAutoreleasePool(func() {
		b := apple.NewBlock(func(_ objc.Block, sc, nsErr objc.ID) {
			if !claimed.CompareAndSwap(false, true) {
				return
			}
			ch <- result{objcx.Retain(sc), scError(nsErr)}
		})
		objcx.Class("SCShareableContent").Send(objcx.Sel("getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:"), true, true, b)
		b.Release()
	})
	var r result
	select {
	case r = <-ch:
	case <-ctx.Done():
		if !claimed.CompareAndSwap(false, true) {
			// The handler won and is sending its result now.
			objcx.Release((<-ch).obj)
		}
		return nil, fmt.Errorf("recorder: reading the shareable content: %w", ctx.Err())
	}
	if r.err != nil {
		objcx.Release(r.obj)
		return nil, fmt.Errorf("recorder: reading the shareable content: %w", r.err)
	}
	if r.obj == 0 {
		return nil, errors.New("recorder: the system returned no shareable content")
	}
	c := &content{obj: r.obj}
	apple.WithAutoreleasePool(c.read)
	return c, nil
}

func (c *content) read() {
	for _, d := range objcx.Items(c.obj.Send(objcx.Sel("displays"))) {
		c.displays = append(c.displays, scDisplay{
			id:    objc.Send[uint32](d, objcx.Sel("displayID")),
			frame: rectOf(objc.Send[objcx.CGRect](d, objcx.Sel("frame"))),
			obj:   d,
		})
	}
	for _, a := range objcx.Items(c.obj.Send(objcx.Sel("applications"))) {
		c.apps = append(c.apps, scApp{pid: objc.Send[int32](a, objcx.Sel("processID")), obj: a})
	}
	for _, w := range objcx.Items(c.obj.Send(objcx.Sel("windows"))) {
		win := scWindow{
			id:       objc.Send[uint32](w, objcx.Sel("windowID")),
			title:    objcx.GoString(w.Send(objcx.Sel("title"))),
			layer:    objc.Send[int](w, objcx.Sel("windowLayer")),
			frame:    rectOf(objc.Send[objcx.CGRect](w, objcx.Sel("frame"))),
			onScreen: objc.Send[bool](w, objcx.Sel("isOnScreen")),
			obj:      w,
		}
		if app := w.Send(objcx.Sel("owningApplication")); app != 0 {
			win.pid = objc.Send[int32](app, objcx.Sel("processID"))
			win.app = objcx.GoString(app.Send(objcx.Sel("applicationName")))
		}
		c.windows = append(c.windows, win)
	}
}

// release releases the snapshot; a nil c is ignored.
func (c *content) release() {
	if c != nil {
		objcx.Release(c.obj)
	}
}

func (c *content) display(id string) (scDisplay, error) {
	n, err := parseDisplayID(id)
	if err != nil {
		return scDisplay{}, err
	}
	for _, d := range c.displays {
		if d.id == n {
			return d, nil
		}
	}
	return scDisplay{}, fmt.Errorf("recorder: display %s is not connected", id)
}

func (c *content) window(id uint32) (scWindow, error) {
	for _, w := range c.windows {
		if w.id == id {
			return w, nil
		}
	}
	return scWindow{}, fmt.Errorf("recorder: window %d is no longer on screen", id)
}

// app returns this process's SCRunningApplication. An app started outside its bundle is not listed, and then newFilter excludes its windows one by one.
func (c *content) app(pid int32) (scApp, bool) {
	for _, a := range c.apps {
		if a.pid == pid {
			return a, true
		}
	}
	return scApp{}, false
}

func parseDisplayID(id string) (uint32, error) {
	n, err := strconv.ParseUint(id, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("recorder: display ID %q is not a CGDirectDisplayID", id)
	}
	return uint32(n), nil
}

func rectOf(r objcx.CGRect) geom.Rect {
	return geom.Rect{X: r.Origin.X, Y: r.Origin.Y, W: r.Size.W, H: r.Size.H}
}

// listWindows picks the windows a Window target can record, keeping SCK's front-to-back order: ordinary windows (layer 0) that are on screen, at least minWindowSide points on each side, at least partly on a display, owned by a known application other than the process self.
func listWindows(windows []scWindow, displays []scDisplay, self int32) []WindowInfo {
	var out []WindowInfo
	for _, w := range windows {
		if w.pid == 0 || w.pid == self || w.layer != 0 || !w.onScreen || w.frame.W < minWindowSide || w.frame.H < minWindowSide {
			continue
		}
		var best scDisplay
		var area float64
		for _, d := range displays {
			if a := w.frame.Intersect(d.frame).Area(); a > area {
				best, area = d, a
			}
		}
		if area == 0 {
			continue
		}
		out = append(out, WindowInfo{
			ID:        w.id,
			App:       w.app,
			Title:     w.title,
			Frame:     w.frame,
			DisplayID: strconv.FormatUint(uint64(best.id), 10),
		})
	}
	return out
}

// codecsFrom maps SCRecordingOutputConfiguration.availableVideoCodecTypes to the Codecs Reel offers, CodecH264 first.
func codecsFrom(available []string) []Codec {
	var out []Codec
	for _, c := range []Codec{CodecH264, CodecHEVC} {
		for _, a := range available {
			if a == fourCC(c) {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

// fourCC is the AVVideoCodecType value of c, as AVVideoCodecTypeH264 and AVVideoCodecTypeHEVC hold it.
func fourCC(c Codec) string {
	switch c {
	case CodecH264:
		return "avc1"
	case CodecHEVC:
		return "hvc1"
	}
	return ""
}
