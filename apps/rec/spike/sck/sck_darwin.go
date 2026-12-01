//go:build darwin

// Package sck is the M0 spike's ScreenCaptureKit binding: shareable content, and an SCStream with only an SCRecordingOutput attached.
package sck

import (
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/objcx"
)

var (
	initOnce     sync.Once
	streamClass  objc.Class
	outputClass  objc.Class
	sessions     sync.Map // delegate objc.ID -> *Session
	fileTypeMP4  objc.ID
	codecH264    objc.ID
	callbackLogs atomic.Int64
)

// Logf receives callback thread reports; it defaults to log.Printf.
var Logf = log.Printf

func setup() {
	objcx.Framework("Foundation")
	objcx.Framework("CoreMedia")
	av := objcx.Framework("AVFoundation")
	objcx.Framework("ScreenCaptureKit")
	fileTypeMP4 = objcx.Symbol(av, "AVFileTypeMPEG4")
	codecH264 = objcx.Symbol(av, "AVVideoCodecTypeH264")
	var protos []*objc.Protocol
	if p := objc.GetProtocol("SCStreamDelegate"); p != nil {
		protos = append(protos, p)
	}
	var err error
	streamClass, err = objc.RegisterClass("SpikeStreamDelegate", objc.GetClass("NSObject"), protos, nil, []objc.MethodDef{
		{Cmd: objcx.Sel("stream:didStopWithError:"), Fn: func(self objc.ID, _ objc.SEL, stream, nsErr objc.ID) {
			report("stream:didStopWithError:")
			if s := lookup(self); s != nil {
				s.fail(fmt.Errorf("stream stopped: %w", objcx.Error(nsErr)))
			}
		}},
	})
	if err != nil {
		panic(err)
	}
	protos = nil
	if p := objc.GetProtocol("SCRecordingOutputDelegate"); p != nil {
		protos = append(protos, p)
	}
	outputClass, err = objc.RegisterClass("SpikeRecordingDelegate", objc.GetClass("NSObject"), protos, nil, []objc.MethodDef{
		{Cmd: objcx.Sel("recordingOutputDidStartRecording:"), Fn: func(self objc.ID, _ objc.SEL, out objc.ID) {
			report("recordingOutputDidStartRecording:")
			if s := lookup(self); s != nil {
				s.started.Do(func() { close(s.startedCh) })
			}
		}},
		{Cmd: objcx.Sel("recordingOutput:didFailWithError:"), Fn: func(self objc.ID, _ objc.SEL, out, nsErr objc.ID) {
			report("recordingOutput:didFailWithError:")
			if s := lookup(self); s != nil {
				s.fail(fmt.Errorf("recording failed: %w", objcx.Error(nsErr)))
			}
		}},
		{Cmd: objcx.Sel("recordingOutputDidFinishRecording:"), Fn: func(self objc.ID, _ objc.SEL, out objc.ID) {
			report("recordingOutputDidFinishRecording:")
			if s := lookup(self); s != nil {
				s.finished.Do(func() { close(s.finishedCh) })
			}
		}},
	})
	if err != nil {
		panic(err)
	}
}

func report(what string) {
	callbackLogs.Add(1)
	Logf("callback %-40s %s", what, objcx.Thread())
}

func lookup(self objc.ID) *Session {
	v, ok := sessions.Load(self)
	if !ok {
		return nil
	}
	return v.(*Session)
}

// Display is an SCDisplay.
type Display struct {
	ID            uint32
	Width, Height int
	Frame         objcx.CGRect
	obj           objc.ID
}

// App is an SCRunningApplication.
type App struct {
	PID      int32
	BundleID string
	Name     string
	obj      objc.ID
}

// Window is an SCWindow.
type Window struct {
	ID       uint32
	Title    string
	Layer    int
	Frame    objcx.CGRect
	OnScreen bool
	OwnerPID int32
	AppName  string
	obj      objc.ID
}

// Content is the shareable content snapshot. It keeps its SCShareableContent retained.
type Content struct {
	Displays []Display
	Apps     []App
	Windows  []Window
	obj      objc.ID
}

// Self returns this process's SCRunningApplication, if listed.
func (c *Content) Self() (App, bool) {
	pid := int32(os.Getpid())
	for _, a := range c.Apps {
		if a.PID == pid {
			return a, true
		}
	}
	return App{}, false
}

// ShareableContent calls +[SCShareableContent getShareableContentWithCompletionHandler:] and waits for it.
func ShareableContent() (*Content, error) {
	initOnce.Do(setup)
	type result struct {
		obj objc.ID
		err error
	}
	ch := make(chan result, 1)
	objcx.Pool(func() {
		block := objcx.New(func(_ objc.Block, content, nsErr objc.ID) {
			report("getShareableContent completion")
			if content != 0 {
				content.Send(objcx.Sel("retain"))
			}
			ch <- result{content, objcx.Error(nsErr)}
		})
		objcx.Class("SCShareableContent").Send(objcx.Sel("getShareableContentWithCompletionHandler:"), block)
		block.Release()
	})
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		c := &Content{obj: r.obj}
		objcx.Pool(func() { c.read() })
		return c, nil
	case <-time.After(10 * time.Second):
		return nil, errors.New("getShareableContent timed out")
	}
}

func (c *Content) read() {
	for _, d := range objcx.Items(c.obj.Send(objcx.Sel("displays"))) {
		c.Displays = append(c.Displays, Display{
			ID:     objc.Send[uint32](d, objcx.Sel("displayID")),
			Width:  objc.Send[int](d, objcx.Sel("width")),
			Height: objc.Send[int](d, objcx.Sel("height")),
			Frame:  objc.Send[objcx.CGRect](d, objcx.Sel("frame")),
			obj:    d,
		})
	}
	for _, a := range objcx.Items(c.obj.Send(objcx.Sel("applications"))) {
		c.Apps = append(c.Apps, App{
			PID:      objc.Send[int32](a, objcx.Sel("processID")),
			BundleID: objcx.GoString(a.Send(objcx.Sel("bundleIdentifier"))),
			Name:     objcx.GoString(a.Send(objcx.Sel("applicationName"))),
			obj:      a,
		})
	}
	for _, w := range objcx.Items(c.obj.Send(objcx.Sel("windows"))) {
		app := w.Send(objcx.Sel("owningApplication"))
		var pid int32
		var name string
		if app != 0 {
			pid = objc.Send[int32](app, objcx.Sel("processID"))
			name = objcx.GoString(app.Send(objcx.Sel("applicationName")))
		}
		c.Windows = append(c.Windows, Window{
			ID:       objc.Send[uint32](w, objcx.Sel("windowID")),
			Title:    objcx.GoString(w.Send(objcx.Sel("title"))),
			Layer:    objc.Send[int](w, objcx.Sel("windowLayer")),
			Frame:    objc.Send[objcx.CGRect](w, objcx.Sel("frame")),
			OnScreen: objc.Send[bool](w, objcx.Sel("isOnScreen")),
			OwnerPID: pid,
			AppName:  name,
			obj:      w,
		})
	}
}

// Options configure a recording.
type Options struct {
	Display     Display
	Exclude     []App
	ExcludeWins []Window      // used instead of Exclude when set
	SourceRect  *objcx.CGRect // display-local points; nil records the whole display
	Width       int           // output pixels; zero uses the display's size times Scale
	Height      int
	Scale       float64
	FPS         int
	ShowCursor  bool
	ShowClicks  bool
	OutPath     string
	SkipFPS     bool // leave minimumFrameInterval at its default
	SkipClicks  bool
	PixelFormat uint32
}

// Session is a running recording.
type Session struct {
	stream, output     objc.ID
	streamDel, outDel  objc.ID
	started, finished  sync.Once
	startedCh          chan struct{}
	finishedCh         chan struct{}
	failOnce           sync.Once
	errCh              chan error
	Path               string
	ClicksApplied      bool
	CodecTypes         []string
	FileTypes          []string
	AppliedFrameMinSec float64
}

func (s *Session) fail(err error) {
	s.failOnce.Do(func() { s.errCh <- err; close(s.errCh) })
}

// Err delivers a stream or recording-output failure.
func (s *Session) Err() <-chan error { return s.errCh }

// Start builds the filter, configuration and recording output and starts capture.
func Start(c *Content, o Options) (*Session, error) {
	initOnce.Do(setup)
	s := &Session{startedCh: make(chan struct{}), finishedCh: make(chan struct{}), errCh: make(chan error, 1), Path: o.OutPath}
	var startErr error
	startCh := make(chan error, 1)
	objcx.Pool(func() {
		var exclude []objc.ID
		for _, a := range o.Exclude {
			exclude = append(exclude, a.obj)
		}
		var filter objc.ID
		if len(o.ExcludeWins) > 0 {
			var wins []objc.ID
			for _, w := range o.ExcludeWins {
				wins = append(wins, w.obj)
			}
			filter = objcx.Class("SCContentFilter").Send(objcx.Sel("alloc")).Send(objcx.Sel("initWithDisplay:excludingWindows:"), o.Display.obj, objcx.Array(wins...))
		} else {
			filter = objcx.Class("SCContentFilter").Send(objcx.Sel("alloc")).Send(objcx.Sel("initWithDisplay:excludingApplications:exceptingWindows:"),
				o.Display.obj, objcx.Array(exclude...), objcx.Array())
		}
		cfg := objcx.Class("SCStreamConfiguration").Send(objcx.Sel("alloc")).Send(objcx.Sel("init"))
		w, h := o.Width, o.Height
		if w == 0 {
			base := objcx.CGRect{W: float64(o.Display.Width), H: float64(o.Display.Height)}
			if o.SourceRect != nil {
				base = *o.SourceRect
			}
			w, h = int(base.W*o.Scale)&^1, int(base.H*o.Scale)&^1
		}
		cfg.Send(objcx.Sel("setWidth:"), uint(w))
		cfg.Send(objcx.Sel("setHeight:"), uint(h))
		if o.SourceRect != nil {
			cfg.Send(objcx.Sel("setSourceRect:"), *o.SourceRect)
		}
		if !o.SkipFPS && o.FPS > 0 {
			cfg.Send(objcx.Sel("setMinimumFrameInterval:"), objcx.Time(1, int32(o.FPS)))
			s.AppliedFrameMinSec = objc.Send[objcx.CMTime](cfg, objcx.Sel("minimumFrameInterval")).Seconds()
		}
		pf := o.PixelFormat
		if pf == 0 {
			pf = 0x42475241 // 'BGRA'
		}
		cfg.Send(objcx.Sel("setPixelFormat:"), pf)
		cfg.Send(objcx.Sel("setShowsCursor:"), o.ShowCursor)
		if !o.SkipClicks && cfg.Send(objcx.Sel("respondsToSelector:"), objcx.Sel("setShowMouseClicks:")) != 0 {
			cfg.Send(objcx.Sel("setShowMouseClicks:"), o.ShowClicks)
			s.ClicksApplied = objc.Send[bool](cfg, objcx.Sel("showMouseClicks"))
		}

		s.streamDel = objc.ID(streamClass).Send(objcx.Sel("alloc")).Send(objcx.Sel("init"))
		s.outDel = objc.ID(outputClass).Send(objcx.Sel("alloc")).Send(objcx.Sel("init"))
		sessions.Store(s.streamDel, s)
		sessions.Store(s.outDel, s)

		s.stream = objcx.Class("SCStream").Send(objcx.Sel("alloc")).Send(objcx.Sel("initWithFilter:configuration:delegate:"), filter, cfg, s.streamDel)
		filter.Send(objcx.Sel("release"))
		cfg.Send(objcx.Sel("release"))

		ocfg := objcx.Class("SCRecordingOutputConfiguration").Send(objcx.Sel("alloc")).Send(objcx.Sel("init"))
		ocfg.Send(objcx.Sel("setOutputURL:"), objcx.FileURL(o.OutPath))
		for _, t := range objcx.Items(ocfg.Send(objcx.Sel("availableVideoCodecTypes"))) {
			s.CodecTypes = append(s.CodecTypes, objcx.GoString(t))
		}
		for _, t := range objcx.Items(ocfg.Send(objcx.Sel("availableOutputFileTypes"))) {
			s.FileTypes = append(s.FileTypes, objcx.GoString(t))
		}
		ocfg.Send(objcx.Sel("setOutputFileType:"), fileTypeMP4)
		ocfg.Send(objcx.Sel("setVideoCodecType:"), codecH264)
		s.output = objcx.Class("SCRecordingOutput").Send(objcx.Sel("alloc")).Send(objcx.Sel("initWithConfiguration:delegate:"), ocfg, s.outDel)
		ocfg.Send(objcx.Sel("release"))

		var nsErr objc.ID
		if !objc.Send[bool](s.stream, objcx.Sel("addRecordingOutput:error:"), s.output, &nsErr) {
			startErr = fmt.Errorf("addRecordingOutput: %w", objcx.Error(nsErr))
			return
		}
		block := objcx.New(func(_ objc.Block, nsErr objc.ID) {
			report("startCapture completion")
			startCh <- objcx.Error(nsErr)
		})
		s.stream.Send(objcx.Sel("startCaptureWithCompletionHandler:"), block)
		block.Release()
	})
	if startErr != nil {
		return nil, startErr
	}
	select {
	case err := <-startCh:
		if err != nil {
			return nil, fmt.Errorf("startCapture: %w", err)
		}
	case <-time.After(10 * time.Second):
		return nil, errors.New("startCapture timed out")
	}
	select {
	case <-s.startedCh:
	case err := <-s.errCh:
		return nil, err
	case <-time.After(5 * time.Second):
		return nil, errors.New("recordingOutputDidStartRecording never arrived")
	}
	return s, nil
}

// Stats reads recordedDuration and recordedFileSize.
func (s *Session) Stats() (sec float64, bytes int) {
	objcx.Pool(func() {
		sec = objc.Send[objcx.CMTime](s.output, objcx.Sel("recordedDuration")).Seconds()
		bytes = objc.Send[int](s.output, objcx.Sel("recordedFileSize"))
	})
	return
}

// Stop stops capture and waits for recordingOutputDidFinishRecording:.
func (s *Session) Stop() error {
	stopCh := make(chan error, 1)
	objcx.Pool(func() {
		block := objcx.New(func(_ objc.Block, nsErr objc.ID) {
			report("stopCapture completion")
			stopCh <- objcx.Error(nsErr)
		})
		s.stream.Send(objcx.Sel("stopCaptureWithCompletionHandler:"), block)
		block.Release()
	})
	var err error
	select {
	case err = <-stopCh:
	case <-time.After(10 * time.Second):
		err = errors.New("stopCapture timed out")
	}
	select {
	case <-s.finishedCh:
	case e := <-s.errCh:
		err = errors.Join(err, e)
	case <-time.After(10 * time.Second):
		err = errors.Join(err, errors.New("recordingOutputDidFinishRecording never arrived"))
	}
	objcx.Pool(func() {
		s.stream.Send(objcx.Sel("release"))
		s.output.Send(objcx.Sel("release"))
	})
	sessions.Delete(s.streamDel)
	sessions.Delete(s.outDel)
	return err
}

// CallbackCount reports how many SCK callbacks this package has seen.
func CallbackCount() int64 { return callbackLogs.Load() }
