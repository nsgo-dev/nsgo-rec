//go:build darwin

package recorder

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/objcx"
)

const (
	// startTimeout bounds Start when its context has no earlier deadline; the Controller passes the app's context, which has none.
	startTimeout = 15 * time.Second
	// stopTimeout bounds each wait while ending a recording: stopCapture's completion, then recordingOutputDidFinishRecording.
	stopTimeout = 10 * time.Second
	// maxFPS is the highest frame rate Options.FPS may ask for.
	maxFPS = 120
)

// New returns the macOS Recorder, which records with ScreenCaptureKit's SCRecordingOutput. Display and region recordings exclude this app through its SCRunningApplication, which covers windows opened during the recording. An unbundled process is not among SCK's applications; for it they exclude the app's windows on screen when the recording starts, so a window opened later is recorded unless it is marked ExcludeFromCapture.
func New() Recorder { return macRecorder{} }

type macRecorder struct{}

// Caps reports what SCK offers on macOS 15 and later: a window list, click rings drawn by showMouseClicks, the app's exclusion from every capture, and variable frame rate output. There is no system picker and no Still.
func (macRecorder) Caps() Caps {
	return Caps{ListWindows: true, ShowClicks: true, ExcludesSelf: true, VFR: true}
}

func (macRecorder) Windows(ctx context.Context) ([]WindowInfo, error) {
	if err := load(); err != nil {
		return nil, err
	}
	c, err := fetchContent(ctx)
	if err != nil {
		return nil, err
	}
	defer c.release()
	return listWindows(c.windows, c.displays, int32(os.Getpid())), nil
}

func (macRecorder) Codecs(ctx context.Context) ([]Codec, error) {
	if err := load(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var available []string
	apple.WithAutoreleasePool(func() {
		cfg := objcx.New("SCRecordingOutputConfiguration")
		defer objcx.Release(cfg)
		for _, t := range objcx.Items(cfg.Send(objcx.Sel("availableVideoCodecTypes"))) {
			available = append(available, objcx.GoString(t))
		}
	})
	return codecsFrom(available), nil
}

func (macRecorder) Start(ctx context.Context, t Target, o Options) (Session, error) {
	if err := validate(t, o); err != nil {
		return nil, err
	}
	if err := load(); err != nil {
		return nil, err
	}
	// begin is before the check that the file is missing, so a file modified since then and after startCapture was sent is the one this session wrote.
	begin := time.Now()
	if _, err := os.Lstat(o.OutPath); err == nil {
		return nil, fmt.Errorf("recorder: %s already exists", o.OutPath)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("recorder: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	c, err := fetchContent(ctx)
	if err != nil {
		return nil, err
	}
	defer c.release()
	s := &session{
		path:     o.OutPath,
		started:  make(chan struct{}),
		finished: make(chan struct{}),
		fail:     make(chan struct{}),
		done:     make(chan error, 1),
	}
	if err := s.start(ctx, c, t, o); err != nil {
		s.end()
		if s.mayHaveWritten(begin) {
			if rmErr := removeFile(s.path); rmErr != nil {
				err = errors.Join(err, rmErr)
			}
		}
		return nil, err
	}
	return s, nil
}

// validate checks what Start can check without the system.
func validate(t Target, o Options) error {
	if o.SystemAudio || o.Microphone {
		return errors.New("recorder: recording audio is not supported")
	}
	if o.FPS <= 0 || o.FPS > maxFPS {
		return fmt.Errorf("recorder: frame rate %d is not between 1 and %d", o.FPS, maxFPS)
	}
	if fourCC(o.Codec) == "" {
		return fmt.Errorf("recorder: unknown codec %q", o.Codec)
	}
	if o.OutPath == "" {
		return errors.New("recorder: no output path")
	}
	switch t.Kind {
	case TargetRegion:
		if t.Rect.Empty() {
			return errors.New("recorder: the region is empty")
		}
		if t.Scale <= 0 {
			return errors.New("recorder: a region needs its display's scale")
		}
		_, err := parseDisplayID(t.DisplayID)
		return err
	case TargetDisplay:
		_, err := parseDisplayID(t.DisplayID)
		return err
	case TargetWindow:
		if t.WindowID == 0 {
			return errors.New("recorder: no window to record")
		}
		return nil
	}
	return fmt.Errorf("recorder: unknown target kind %d", t.Kind)
}

// session is a Session on an SCStream with one SCRecordingOutput.
type session struct {
	path string

	// mu guards the Objective-C objects, which release zeroes, and last.
	mu                  sync.Mutex
	stream, output      objc.ID
	streamDel, outDel   objc.ID
	last                Stats
	requested, startErr bool // startCapture was sent; its completion reported an error

	started, finished     chan struct{}
	startOnce, finishOnce sync.Once
	fail                  chan struct{}
	failOnce              sync.Once
	failErr               error       // written before fail closes
	streamStopped         atomic.Bool // stream:didStopWithError: arrived, so the stream must not be sent stopCapture
	ending                atomic.Bool
	endOnce               sync.Once
	endErr                error
	done                  chan error
	doneOnce              sync.Once
}

// start builds the stream and waits until the recording output writes. On error the caller ends the session and removes the file.
func (s *session) start(ctx context.Context, c *content, t Target, o Options) error {
	startCh := make(chan error, 1)
	var err error
	apple.WithAutoreleasePool(func() { err = s.build(c, t, o, startCh) })
	if err != nil {
		return err
	}
	select {
	case err = <-startCh:
	case <-s.fail:
		return s.failErr
	case <-ctx.Done():
		return fmt.Errorf("recorder: starting the capture: %w", ctx.Err())
	}
	if err != nil {
		s.mu.Lock()
		s.startErr = true
		s.mu.Unlock()
		return fmt.Errorf("recorder: starting the capture: %w", err)
	}
	select {
	case <-s.started:
		return nil
	case <-s.fail:
		return s.failErr
	case <-ctx.Done():
		return fmt.Errorf("recorder: starting the recording: %w", ctx.Err())
	}
}

// build creates the filter, configuration, stream and recording output, and sends startCapture, whose result arrives on startCh. It runs inside an autorelease pool.
func (s *session) build(c *content, t Target, o Options, startCh chan<- error) error {
	filter, err := newFilter(c, t)
	if err != nil {
		return err
	}
	defer objcx.Release(filter)
	cfg, err := newStreamConfig(c, filter, t, o)
	if err != nil {
		return err
	}
	defer objcx.Release(cfg)
	ocfg := objcx.New("SCRecordingOutputConfiguration")
	defer objcx.Release(ocfg)
	var available []string
	for _, a := range objcx.Items(ocfg.Send(objcx.Sel("availableVideoCodecTypes"))) {
		available = append(available, objcx.GoString(a))
	}
	if !containsCodec(codecsFrom(available), o.Codec) {
		return fmt.Errorf("recorder: this Mac cannot record %s", o.Codec)
	}
	ocfg.Send(objcx.Sel("setOutputURL:"), objcx.FileURL(o.OutPath))
	ocfg.Send(objcx.Sel("setOutputFileType:"), fileTypeMP4)
	ocfg.Send(objcx.Sel("setVideoCodecType:"), objcx.String(fourCC(o.Codec)))

	s.mu.Lock()
	defer s.mu.Unlock()
	s.streamDel = newDelegate(streamDelegateClass, s)
	s.outDel = newDelegate(outputDelegateClass, s)
	s.stream = objcx.Class("SCStream").Send(objcx.Sel("alloc")).Send(objcx.Sel("initWithFilter:configuration:delegate:"), filter, cfg, s.streamDel)
	s.output = objcx.Class("SCRecordingOutput").Send(objcx.Sel("alloc")).Send(objcx.Sel("initWithConfiguration:delegate:"), ocfg, s.outDel)
	if s.stream == 0 || s.output == 0 {
		return errors.New("recorder: the system refused the capture configuration")
	}
	var nsErr objc.ID
	if !objc.Send[bool](s.stream, objcx.Sel("addRecordingOutput:error:"), s.output, &nsErr) {
		return fmt.Errorf("recorder: adding the recording output: %w", scError(nsErr))
	}
	b := apple.NewBlock(func(_ objc.Block, nsErr objc.ID) { startCh <- scError(nsErr) })
	s.stream.Send(objcx.Sel("startCaptureWithCompletionHandler:"), b)
	b.Release()
	s.requested = true
	return nil
}

// newFilter returns a retained SCContentFilter for t: a display without this app's windows for Region and Display targets, or the one window wherever it moves for a Window target.
func newFilter(c *content, t Target) (objc.ID, error) {
	alloc := objcx.Class("SCContentFilter").Send(objcx.Sel("alloc"))
	if t.Kind == TargetWindow {
		w, err := c.window(t.WindowID)
		if err != nil {
			return 0, err
		}
		return alloc.Send(objcx.Sel("initWithDesktopIndependentWindow:"), w.obj), nil
	}
	d, err := c.display(t.DisplayID)
	if err != nil {
		return 0, err
	}
	pid := int32(os.Getpid())
	if self, ok := c.app(pid); ok {
		return alloc.Send(objcx.Sel("initWithDisplay:excludingApplications:exceptingWindows:"), d.obj, objcx.Array(self.obj), objcx.Array()), nil
	}
	var own []objc.ID
	for _, w := range c.windows {
		if w.pid == pid {
			own = append(own, w.obj)
		}
	}
	return alloc.Send(objcx.Sel("initWithDisplay:excludingWindows:"), d.obj, objcx.Array(own...)), nil
}

// regionSource returns the part of rect, a region in points local to a display of size display, that the capture records: clipped to the display and aligned to its pixel grid at scale. It fails when nothing of rect is on the display.
func regionSource(rect geom.Rect, display geom.Rect, scale float64) (geom.Rect, error) {
	local := geom.Rect{W: display.W, H: display.H}
	r := rect.Intersect(local)
	if r.Empty() {
		return geom.Rect{}, errors.New("recorder: the region is outside its display")
	}
	// Snap rounds the size to even pixels, which can reach one pixel past the edge; Clamp moves it back inside.
	return r.Snap(scale).Clamp(local), nil
}

// newStreamConfig returns a retained SCStreamConfiguration: the source rectangle and pixel size for t, and the frame rate, cursor and click options of o, in BGRA.
func newStreamConfig(c *content, filter objc.ID, t Target, o Options) (objc.ID, error) {
	scale := t.Scale
	if scale <= 0 {
		scale = float64(objc.Send[float32](filter, objcx.Sel("pointPixelScale")))
	}
	if scale <= 0 {
		return 0, errors.New("recorder: the display's scale is unknown")
	}
	var size geom.PixelSize
	var source *objcx.CGRect
	switch t.Kind {
	case TargetRegion:
		d, err := c.display(t.DisplayID)
		if err != nil {
			return 0, err
		}
		rect, err := regionSource(t.Rect, d.frame, scale)
		if err != nil {
			return 0, err
		}
		r := objcx.Rect(rect.X, rect.Y, rect.W, rect.H)
		source, size = &r, rect.Pixels(scale)
	case TargetDisplay:
		d, err := c.display(t.DisplayID)
		if err != nil {
			return 0, err
		}
		size = geom.Rect{W: d.frame.W, H: d.frame.H}.Pixels(scale)
	case TargetWindow:
		size = rectOf(objc.Send[objcx.CGRect](filter, objcx.Sel("contentRect"))).Pixels(scale)
	}
	cfg := objcx.New("SCStreamConfiguration")
	cfg.Send(objcx.Sel("setWidth:"), uint(size.W))
	cfg.Send(objcx.Sel("setHeight:"), uint(size.H))
	if source != nil {
		cfg.Send(objcx.Sel("setSourceRect:"), *source)
	}
	cfg.Send(objcx.Sel("setMinimumFrameInterval:"), objcx.Time(1, int32(o.FPS)))
	cfg.Send(objcx.Sel("setPixelFormat:"), pixelFormatBGRA)
	cfg.Send(objcx.Sel("setShowsCursor:"), o.ShowCursor)
	cfg.Send(objcx.Sel("setShowMouseClicks:"), o.ShowClicks)
	return cfg, nil
}

func containsCodec(list []Codec, c Codec) bool {
	for _, x := range list {
		if x == c {
			return true
		}
	}
	return false
}

// streamDidStop handles stream:didStopWithError: on an SCK queue. Once the recording has started, a stop by the user or the system ends the session keeping its file; any other stop, or one during the start, fails it.
func (s *session) streamDidStop(err error) {
	s.streamStopped.Store(true)
	if code := scCode(err); (code == scUserStopped || code == scSystemStopped) && s.isStarted() {
		// end waits for recordingOutputDidFinishRecording, and release must not run inside the delegate's own callback.
		go s.stoppedOutside(err)
		return
	}
	s.failed(fmt.Errorf("recorder: the capture stopped: %w", err))
}

// stoppedOutside ends a session stopped outside the app. Done reports ErrStoppedBySystem once the file is complete, or what went wrong finishing it; when Stop or Cancel is already ending the session, they report instead.
func (s *session) stoppedOutside(cause error) {
	if s.ending.Load() {
		return
	}
	if err := s.end(); err != nil {
		s.deliver(err)
		return
	}
	s.deliver(fmt.Errorf("%w: %w", ErrStoppedBySystem, cause))
}

// failed records the error that ended the recording, from a delegate callback on an SCK queue. Unless Stop, Cancel or a stop outside the app is already ending the session, Done reports err at once and the session ends in the background, keeping its incomplete file for Cancel to remove.
func (s *session) failed(err error) {
	s.failOnce.Do(func() {
		s.failErr = err
		close(s.fail)
	})
	if !s.ending.Load() {
		s.deliver(err)
		go s.end()
	}
}

func (s *session) hasFailed() bool {
	select {
	case <-s.fail:
		return true
	default:
		return false
	}
}

// deliver sends Done's one value and closes it; later calls do nothing.
func (s *session) deliver(err error) {
	s.doneOnce.Do(func() {
		s.done <- err
		close(s.done)
	})
}

// end stops the capture once, waits for the file to be finished, releases the stream, and returns what went wrong. Later calls wait for the first and return its result. It does not deliver Done; its callers do.
func (s *session) end() error {
	s.endOnce.Do(func() {
		s.ending.Store(true)
		s.mu.Lock()
		stream, running := s.stream, s.requested && !s.startErr
		s.mu.Unlock()
		var errs []error
		// A failed recording output leaves the stream capturing, so it is stopped unless the stream itself reported its stop.
		if running && !s.streamStopped.Load() {
			if err := stopCapture(stream); err != nil && scCode(err) != scAttemptToStop {
				errs = append(errs, err)
			}
		}
		if s.isStarted() {
			select {
			case <-s.finished:
			case <-s.fail:
			case <-time.After(stopTimeout):
				errs = append(errs, errors.New("recorder: the recording did not finish writing"))
			}
		}
		if s.hasFailed() {
			errs = append(errs, s.failErr)
		}
		s.release()
		s.endErr = errors.Join(errs...)
	})
	return s.endErr
}

// mayHaveWritten reports whether the file at s.path can be this session's after a failed start: the recording output started, or startCapture was sent and the file was modified at or after begin, when Start found it missing. A file someone else made before startCapture was sent stays.
func (s *session) mayHaveWritten(begin time.Time) bool {
	if s.isStarted() {
		return true
	}
	s.mu.Lock()
	requested := s.requested
	s.mu.Unlock()
	if !requested {
		return false
	}
	st, err := os.Lstat(s.path)
	return err == nil && !st.ModTime().Before(begin)
}

func (s *session) isStarted() bool {
	select {
	case <-s.started:
		return true
	default:
		return false
	}
}

// stopCapture sends stopCapture to stream and waits for its completion.
func stopCapture(stream objc.ID) error {
	ch := make(chan error, 1)
	apple.WithAutoreleasePool(func() {
		b := apple.NewBlock(func(_ objc.Block, nsErr objc.ID) { ch <- scError(nsErr) })
		stream.Send(objcx.Sel("stopCaptureWithCompletionHandler:"), b)
		b.Release()
	})
	select {
	case err := <-ch:
		if err != nil {
			return fmt.Errorf("recorder: stopping the capture: %w", err)
		}
		return nil
	case <-time.After(stopTimeout):
		return errors.New("recorder: stopping the capture timed out")
	}
}

// release releases the stream, the output and the delegates, keeping the last stats.
func (s *session) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.output != 0 {
		s.last = s.readStats()
	}
	apple.WithAutoreleasePool(func() {
		objcx.Release(s.stream)
		objcx.Release(s.output)
		releaseDelegate(s.streamDel)
		releaseDelegate(s.outDel)
	})
	s.stream, s.output, s.streamDel, s.outDel = 0, 0, 0, 0
}

// readStats reads the output's progress; s.mu is held and s.output is set.
func (s *session) readStats() Stats {
	var st Stats
	apple.WithAutoreleasePool(func() {
		if d, ok := objc.Send[objcx.CMTime](s.output, objcx.Sel("recordedDuration")).Duration(); ok {
			st.Duration = d
		}
		st.Bytes = int64(objc.Send[int](s.output, objcx.Sel("recordedFileSize")))
	})
	return st
}

func (s *session) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.output != 0 && s.isStarted() {
		s.last = s.readStats()
	}
	return s.last
}

func (s *session) Stop() (string, error) {
	err := s.end()
	s.deliver(nil)
	return s.path, err
}

func (s *session) Cancel() error {
	s.end()
	s.deliver(nil)
	return removeFile(s.path)
}

func (s *session) Done() <-chan error { return s.done }

// removeFile deletes path; a file that does not exist is not an error.
func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("recorder: %w", err)
	}
	return nil
}
