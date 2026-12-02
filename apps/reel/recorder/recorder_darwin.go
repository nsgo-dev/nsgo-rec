//go:build darwin

package recorder

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/objcx"
)

const (
	// startTimeout bounds Start when its context has no earlier deadline; the Controller passes the app's context, which has none.
	startTimeout = 15 * time.Second
	// stopTimeout bounds each wait while ending a recording: stopCapture's completion, then recordingOutputDidFinishRecording.
	stopTimeout = 10 * time.Second
	// maxFPS is the highest frame rate Options.FPS may ask for.
	maxFPS = 120
	// windowSampleInterval is how often a window target's frame is read while recording with Options.Input, to map the pointer onto a window that moves.
	windowSampleInterval = 100 * time.Millisecond
)

// New returns the macOS Recorder, which records with ScreenCaptureKit's SCRecordingOutput. Display and region recordings exclude this app through its SCRunningApplication, which covers windows opened during the recording. An unbundled process is not among SCK's applications; for it they exclude the app's windows on screen when the recording starts, so a window opened later is recorded unless it is marked ExcludeFromCapture.
func New() Recorder { return macRecorder{} }

type macRecorder struct{}

// Caps reports what SCK offers on macOS 15 and later: a window list, click rings drawn by showMouseClicks, the app's exclusion from every capture, and variable frame rate output, with the pointer sidecar from an NSEvent global monitor. There is no system picker and no Still.
func (macRecorder) Caps() Caps {
	return Caps{ListWindows: true, ShowClicks: true, ExcludesSelf: true, VFR: true, Input: input.Supported()}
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
		input:    o.Input,
		fps:      o.FPS,
		started:  make(chan struct{}),
		finished: make(chan struct{}),
		fail:     make(chan struct{}),
		done:     make(chan error, 1),
	}
	if o.Input {
		// The monitor starts before the capture so that it misses no click at the start; what it sees before t=0 is dropped.
		if mon, err := input.Start(); err != nil {
			log.Printf("recorder: recording without the pointer: %v", err)
		} else {
			s.mon = mon
		}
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
	// input is Options.Input; fps is Options.FPS.
	input bool
	fps   int

	// mu guards the Objective-C objects, which release zeroes, last, the frame map with its window samples, and sampling.
	mu                  sync.Mutex
	stream, output      objc.ID
	streamDel, outDel   objc.ID
	last                Stats
	requested, startErr bool // startCapture was sent; its completion reported an error
	frames              frameMap
	sampling            chan struct{} // closed by end to stop sampling a window target's frame; nil when nothing samples it

	// mon watches the pointer when the session records input, nil otherwise. t0 is the monitor's time when the recording output started writing, the movie's t=0; t1 and raw are its time and its events when the session ended, which end sets.
	mon input.Monitor
	t0  atomic.Int64
	t1  time.Duration
	raw []input.Raw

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
	cfg, frames, err := newStreamConfig(c, filter, t, o)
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
	if s.mon != nil && t.Kind == TargetWindow {
		w, err := c.window(t.WindowID)
		if err != nil {
			return err
		}
		frames.Windows = []windowSample{{Host: s.mon.Now(), Frame: w.frame}}
		s.sampling = make(chan struct{})
		go s.sampleWindow(t.WindowID, w.frame, s.sampling)
	}
	s.frames = frames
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

// newStreamConfig returns a retained SCStreamConfiguration: the source rectangle and pixel size for t, and the frame rate, cursor and click options of o, in BGRA. It also returns where the frame lies on the desktop, without window samples, to map the pointer onto it.
func newStreamConfig(c *content, filter objc.ID, t Target, o Options) (objc.ID, frameMap, error) {
	scale := t.Scale
	if scale <= 0 {
		scale = float64(objc.Send[float32](filter, objcx.Sel("pointPixelScale")))
	}
	if scale <= 0 {
		return 0, frameMap{}, errors.New("recorder: the display's scale is unknown")
	}
	var size geom.PixelSize
	var source *objcx.CGRect
	var frames frameMap
	switch t.Kind {
	case TargetRegion:
		d, err := c.display(t.DisplayID)
		if err != nil {
			return 0, frameMap{}, err
		}
		rect, err := regionSource(t.Rect, d.frame, scale)
		if err != nil {
			return 0, frameMap{}, err
		}
		r := objcx.Rect(rect.X, rect.Y, rect.W, rect.H)
		source, size = &r, rect.Pixels(scale)
		frames.Source = rect.ToGlobal(d.frame)
	case TargetDisplay:
		d, err := c.display(t.DisplayID)
		if err != nil {
			return 0, frameMap{}, err
		}
		size = geom.Rect{W: d.frame.W, H: d.frame.H}.Pixels(scale)
		frames.Source = d.frame
	case TargetWindow:
		content := rectOf(objc.Send[objcx.CGRect](filter, objcx.Sel("contentRect")))
		size = content.Pixels(scale)
		frames.Output = content.Size()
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
	return cfg, frames, nil
}

func containsCodec(list []Codec, c Codec) bool {
	for _, x := range list {
		if x == c {
			return true
		}
	}
	return false
}

// streamDidStop handles stream:didStopWithError: on an SCK queue. Once the recording has started, a stop by the user or the system, or the display or window going away, ends the session keeping its file, as Windows does when its target goes; any other stop, or one during the start, fails it.
func (s *session) streamDidStop(err error) {
	s.streamStopped.Store(true)
	if stoppedBySystem(scCode(err)) && s.isStarted() {
		// end waits for recordingOutputDidFinishRecording, and release must not run inside the delegate's own callback.
		go s.stoppedOutside(err)
		return
	}
	s.failed(fmt.Errorf("recorder: the capture stopped: %w", err))
}

// stoppedBySystem reports whether a stream stop with the SCStreamError code ended the recording outside the app rather than failing it: the user or the system stopped it, or what it captured went away.
func stoppedBySystem(code int) bool {
	return code == scUserStopped || code == scSystemStopped || code == scNoCaptureSource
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
		if s.sampling != nil {
			close(s.sampling)
			s.sampling = nil
		}
		s.mu.Unlock()
		if s.mon != nil {
			s.t1 = s.mon.Now()
			s.raw = s.mon.Stop()
		}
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
	// After a failure too: the caller may keep what was written, and Cancel removes the sidecar with the movie when it does not.
	s.saveTrack()
	return s.path, err
}

func (s *session) Cancel() error {
	s.end()
	s.deliver(nil)
	err := removeFile(s.path)
	if s.input {
		err = errors.Join(err, removeFile(input.Path(s.path)))
	}
	return err
}

// Mark records a zoom mark at the pointer now, when the session records input.
func (s *session) Mark() {
	if s.mon != nil && !s.ending.Load() {
		s.mon.Mark()
	}
}

// startedAt records the monitor's time as the movie's t=0; the recording output's did-start callback calls it, before Start returns.
func (s *session) startedAt() {
	if s.mon != nil {
		s.t0.Store(int64(s.mon.Now()))
	}
}

// saveTrack writes the pointer sidecar of a session that recorded input, once end has run; a failure is logged, as the recording itself is complete.
func (s *session) saveTrack() {
	if s.mon == nil || !s.isStarted() {
		return
	}
	s.mu.Lock()
	frames := s.frames
	s.mu.Unlock()
	tr := track(s.raw, time.Duration(s.t0.Load()), s.t1, s.fps, frames, input.AlignStartCallback)
	if err := input.Save(input.Path(s.path), tr); err != nil {
		log.Printf("recorder: saving the pointer track: %v", err)
	}
}

// sampleWindow reads the frame of the window id every windowSampleInterval until done closes, recording each change, so that the pointer maps onto the window wherever it moves; last is the frame the session started with.
func (s *session) sampleWindow(id uint32, last geom.Rect, done <-chan struct{}) {
	if err := objcx.LoadCoreGraphics(); err != nil {
		log.Printf("recorder: following the window for the pointer track: %v", err)
		return
	}
	tick := time.NewTicker(windowSampleInterval)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-tick.C:
		}
		r, ok := objcx.WindowBounds(id)
		if !ok {
			continue
		}
		f := rectOf(r)
		if f == last {
			continue
		}
		last = f
		host := s.mon.Now()
		s.mu.Lock()
		s.frames.Windows = append(s.frames.Windows, windowSample{Host: host, Frame: f})
		s.mu.Unlock()
	}
}

func (s *session) Done() <-chan error { return s.done }

// removeFile deletes path; a file that does not exist is not an error.
func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("recorder: %w", err)
	}
	return nil
}
