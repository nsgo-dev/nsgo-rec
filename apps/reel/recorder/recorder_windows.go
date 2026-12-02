//go:build windows

package recorder

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
)

const (
	// winMinBuild is Windows 10 2004, the first build with IsCursorCaptureEnabled and WDA_EXCLUDEFROMCAPTURE, both of which the recorder needs.
	winMinBuild = 19041
	// winStartTimeout bounds Start when its context has no earlier deadline.
	winStartTimeout = 15 * time.Second
	// winFirstFrame bounds the wait for the first frame once the capture started; WGC renders one at once even of still content.
	winFirstFrame = 5 * time.Second
	// winMaxFPS is the highest frame rate Options.FPS may ask for.
	winMaxFPS = 120
)

// New returns the Windows Recorder, which captures with Windows.Graphics.Capture and writes through the registered Encoder. On a build older than Windows 10 2004 it returns the unsupported Recorder.
func New() Recorder {
	if windows.RtlGetVersion().BuildNumber < winMinBuild {
		return unsupported{}
	}
	return winRecorder{}
}

type winRecorder struct{}

// Caps reports what WGC offers: a window list from EnumWindows, click rings drawn into frames, and this app's exclusion from every capture through WDA_EXCLUDEFROMCAPTURE, which NSGo sets on each window opened with ExcludeFromCapture, with the pointer sidecar from a low-level mouse hook. Recordings are constant frame rate, as the encoder is.
func (winRecorder) Caps() Caps {
	return Caps{ListWindows: true, ShowClicks: true, ExcludesSelf: true, Input: input.Supported()}
}

func (winRecorder) Windows(ctx context.Context) ([]WindowInfo, error) {
	return listWindows(ctx)
}

func (winRecorder) Codecs(ctx context.Context) ([]Codec, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	enc, err := registeredEncoder()
	if err != nil {
		return nil, err
	}
	return enc.Codecs(), nil
}

// winSpec is a validated target resolved to what WGC captures.
type winSpec struct {
	kind TargetKind
	// hmonitor is the display's monitor for a Region or Display target; bounds is where it lies in virtual desktop pixels.
	hmonitor uintptr
	bounds   pxRect
	// hwnd is a Window target's window.
	hwnd uintptr
	// rect is a Region target's, in points local to the display; scale is the display's, or the window's display's.
	rect  geom.Rect
	scale float64
}

func (winRecorder) Start(ctx context.Context, t Target, o Options) (Session, error) {
	enc, err := registeredEncoder()
	if err != nil {
		return nil, err
	}
	if err := validateWin(t, o, enc.Codecs()); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(o.OutPath); err == nil {
		return nil, fmt.Errorf("recorder: %s already exists", o.OutPath)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("recorder: %w", err)
	}
	spec := winSpec{kind: t.Kind, rect: t.Rect, scale: t.Scale}
	if t.Kind == TargetWindow {
		spec.hwnd = uintptr(t.WindowID)
		if !windows.IsWindow(windows.HWND(spec.hwnd)) {
			return nil, fmt.Errorf("recorder: window %#x is gone", t.WindowID)
		}
		if spec.scale <= 0 {
			spec.scale = 1
		}
	} else {
		m, err := monitorByID(t.DisplayID)
		if err != nil {
			return nil, err
		}
		spec.hmonitor, spec.bounds = m.handle, m.Bounds
		if spec.scale <= 0 {
			spec.scale = scaleOf(m.winMonitor)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, winStartTimeout)
	defer cancel()
	s := &winSession{
		path:     o.OutPath,
		input:    o.Input,
		requests: make(chan request, 1),
		finished: make(chan struct{}),
		done:     make(chan error, 1),
	}
	if o.Input {
		// The monitor starts before the capture so that it misses no click at the start; what it sees before the first frame is dropped.
		if mon, err := input.Start(); err != nil {
			log.Printf("recorder: recording without the pointer: %v", err)
		} else {
			s.mon = mon
		}
	}
	ready := make(chan error, 1)
	go s.run(ctx, spec, o, enc, ready)
	if err := <-ready; err != nil {
		<-s.finished
		return nil, err
	}
	return s, nil
}

// validateWin checks what Start can check without the system.
func validateWin(t Target, o Options, codecs []Codec) error {
	if o.SystemAudio || o.Microphone {
		return errors.New("recorder: recording audio is not supported")
	}
	if o.FPS <= 0 || o.FPS > winMaxFPS {
		return fmt.Errorf("recorder: frame rate %d is not between 1 and %d", o.FPS, winMaxFPS)
	}
	if !slices.Contains(codecs, o.Codec) {
		return fmt.Errorf("recorder: codec %q cannot be encoded here", o.Codec)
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
		fallthrough
	case TargetDisplay:
		if t.DisplayID == "" {
			return errors.New("recorder: no display to record")
		}
		return nil
	case TargetWindow:
		if t.WindowID == 0 {
			return errors.New("recorder: no window to record")
		}
		return nil
	}
	return fmt.Errorf("recorder: unknown target kind %d", t.Kind)
}

// request is what Stop or Cancel asks of the capture loop.
type request int

const (
	requestStop request = iota + 1
	requestCancel
)

// winSession is a Session on one WGC capture, run by a loop on its own OS thread.
type winSession struct {
	path string
	// input is Options.Input. mon watches the pointer when the session records input, nil otherwise; ending is set before the loop stops it, after which Mark does nothing.
	input    bool
	mon      input.Monitor
	ending   atomic.Bool
	requests chan request
	reqOnce  sync.Once
	// finished closes when the loop has ended and result is set.
	finished chan struct{}
	result   error
	done     chan error
	doneOnce sync.Once

	mu    sync.Mutex
	stats Stats
}

func (s *winSession) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats
}

func (s *winSession) Done() <-chan error { return s.done }

// Stop ends the recording and returns its path once the file is complete; after the system stopped it, or after a failure, it only returns that path, with what went wrong.
func (s *winSession) Stop() (string, error) {
	s.ask(requestStop)
	<-s.finished
	return s.path, s.result
}

// Cancel ends the recording and deletes its file.
func (s *winSession) Cancel() error {
	s.ask(requestCancel)
	<-s.finished
	err := removeOutput(s.path)
	if s.input {
		err = errors.Join(err, removeOutput(input.Path(s.path)))
	}
	return err
}

// Mark records a zoom mark at the pointer now, when the session records input.
func (s *winSession) Mark() {
	if s.mon != nil && !s.ending.Load() {
		s.mon.Mark()
	}
}

// ask sends the first of Stop and Cancel to the loop; later ones only wait for it.
func (s *winSession) ask(r request) {
	s.reqOnce.Do(func() { s.requests <- r })
}

// finish delivers err on Done once, then closes it.
func (s *winSession) finish(err error) {
	s.doneOnce.Do(func() {
		s.done <- err
		close(s.done)
	})
}

func removeOutput(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("recorder: %w", err)
	}
	return nil
}

// capture is the state of the loop, which only its goroutine touches.
type capture struct {
	s      *winSession
	spec   winSpec
	o      Options
	wgc    *wgcCapture
	rb     *readback
	writer FrameWriter
	// region is a Region target's box in the monitor's texture.
	region box
	// first is the first frame's time, lastT the latest pushed one's; pushed counts the frames the writer took.
	first, lastT time.Duration
	started      bool
	pushed       int
	// clicks are the rings drawn when Options.ShowClicks is set; scratch holds a frame they are drawn on, as staging memory is read-only.
	clicks  clickRings
	scratch []byte
	button  uintptr
	wasDown bool
	// winrt says roInitialize succeeded, so end leaves the apartment.
	winrt bool
	// frames maps the pointer's pixels of the virtual desktop onto the movie's frame for the sidecar, when the session records input; a window target's samples are added as the window moves.
	frames frameMap
}

// run is the capture loop: it starts the capture, reports on ready, then copies the newest frame each 1/FPS until a request or the system ends it. It never returns before finished is closed.
func (s *winSession) run(ctx context.Context, spec winSpec, o Options, enc Encoder, ready chan<- error) {
	// The thread stays locked until the goroutine ends, so it is discarded with the apartment it entered.
	runtime.LockOSThread()
	c := &capture{s: s, spec: spec, o: o, button: primaryButton()}
	err := c.begin(ctx, enc)
	if err != nil {
		c.endInput(false, 0)
		c.end()
		s.result = err
		close(s.finished)
		ready <- err
		return
	}
	ready <- nil
	result, done := c.settle(c.loop(), qpcNow())
	c.end()
	s.result = result
	close(s.finished)
	s.finish(done)
}

// settle ends the writer the way err, how the loop ended at t1, calls for: a Cancel aborts the file, a Stop or a stop by the system finishes it. A failure, of the capture or of the encoder, finishes it too once the writer took frames, so that what was recorded before a lost GPU or a full disk is not thrown away; Stop returns it with the failure and the UI keeps it when it plays. It returns what Stop reports and what Done delivers.
func (c *capture) settle(err error, t1 time.Duration) (result, done error) {
	switch {
	case errors.Is(err, errCancelled):
		c.endInput(false, t1)
		return c.writer.Abort(), nil
	case err == nil || errors.Is(err, ErrStoppedBySystem):
		closeErr := c.close()
		c.endInput(closeErr == nil || c.kept(), t1)
		if closeErr != nil {
			return closeErr, closeErr
		}
		return nil, err
	}
	if c.pushed == 0 {
		c.endInput(false, t1)
		c.writer.Abort()
		return err, err
	}
	// The frames still queued are not pushed: after a failure the device or the writer may refuse them, and Close finishes the file with what the writer took.
	closeErr := c.writer.Close()
	c.endInput(c.kept(), t1)
	if closeErr != nil {
		return errors.Join(err, closeErr), err
	}
	return err, err
}

// errCancelled is how the loop reports a Cancel.
var errCancelled = errors.New("recorder: cancelled")

// begin enters WinRT, starts the capture and opens the writer at the size of the first frame.
func (c *capture) begin(ctx context.Context, enc Encoder) error {
	if err := roInitialize(); err != nil {
		return err
	}
	c.winrt = true
	var err error
	if c.wgc, err = openCapture(c.spec.hmonitor, c.spec.hwnd, c.o.ShowCursor); err != nil {
		return err
	}
	c.rb = newReadback(c.wgc.device)
	if err := c.wgc.start(); err != nil {
		return err
	}
	deadline := time.Now().Add(winFirstFrame)
	var f *wgcFrame
	for f == nil {
		if f, err = c.wgc.latest(); err != nil {
			return err
		}
		if f != nil {
			break
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("recorder: starting the capture: %w", err)
		}
		if time.Now().After(deadline) {
			return errors.New("recorder: the capture produced no frame")
		}
		time.Sleep(5 * time.Millisecond)
	}
	defer f.close()
	tex, err := f.texture()
	if err != nil {
		return err
	}
	defer tex.release()
	texW, texH := textureSize(tex)
	var size box
	if c.spec.kind == TargetRegion {
		if c.region, err = regionBox(c.spec.rect, c.spec.scale, texW, texH); err != nil {
			return err
		}
		size = c.region
	} else {
		size = fullBox(min(int(f.w), texW), min(int(f.h), texH))
		if size.W < 2 || size.H < 2 {
			return errors.New("recorder: the captured frame is empty")
		}
	}
	if c.writer, err = enc.Open(EncoderConfig{Path: c.o.OutPath, Codec: c.o.Codec, W: size.W, H: size.H, FPS: c.o.FPS}); err != nil {
		return err
	}
	if err := c.frame(f, tex, texW, texH); err != nil {
		c.writer.Abort()
		c.writer = nil
		return err
	}
	if c.s.mon != nil {
		c.frames = c.frameMap(size)
	}
	return nil
}

// frameMap says where the movie's frame, out pixels in size, lies on the virtual desktop in the pixels the pointer monitor reports: the display or the region on it, or the window as it lies now.
func (c *capture) frameMap(out box) frameMap {
	switch c.spec.kind {
	case TargetWindow:
		m := frameMap{Output: geom.Size{W: float64(out.W), H: float64(out.H)}}
		if r, ok := windowBounds(c.spec.hwnd); ok {
			m.Windows = []windowSample{{Host: qpcNow(), Frame: pxGeom(r)}}
		}
		return m
	case TargetRegion:
		b := c.spec.bounds
		return frameMap{Source: geom.Rect{X: float64(b.Left) + float64(c.region.X), Y: float64(b.Top) + float64(c.region.Y), W: float64(c.region.W), H: float64(c.region.H)}}
	}
	b := c.spec.bounds
	return frameMap{Source: geom.Rect{X: float64(b.Left), Y: float64(b.Top), W: float64(out.W), H: float64(out.H)}}
}

// pxGeom converts a rectangle in pixels to a geom.Rect of the same numbers.
func pxGeom(r pxRect) geom.Rect {
	return geom.Rect{X: float64(r.Left), Y: float64(r.Top), W: float64(r.w()), H: float64(r.h())}
}

// sampleWindow records a window target's frame when it moved or changed size, so the pointer maps onto the window wherever it is.
func (c *capture) sampleWindow() {
	r, ok := windowBounds(c.spec.hwnd)
	if !ok {
		return
	}
	f := pxGeom(r)
	if n := len(c.frames.Windows); n > 0 && c.frames.Windows[n-1].Frame == f {
		return
	}
	c.frames.Windows = append(c.frames.Windows, windowSample{Host: qpcNow(), Frame: f})
}

// endInput stops the pointer monitor of a session that records input and, when save is set, writes the sidecar of the movie from its first frame to t1; a failure to write it is logged, as the recording itself is complete.
func (c *capture) endInput(save bool, t1 time.Duration) {
	s := c.s
	if s.mon == nil {
		return
	}
	s.ending.Store(true)
	raw := s.mon.Stop()
	if !save || !c.started {
		return
	}
	tr := track(raw, c.first, t1, c.o.FPS, c.frames, input.AlignFirstFrame)
	if err := input.Save(input.Path(s.path), tr); err != nil {
		log.Printf("recorder: saving the pointer track: %v", err)
	}
}

// loop runs until Stop (nil), Cancel (errCancelled), the target going away (ErrStoppedBySystem) or a failure.
func (c *capture) loop() error {
	tick := time.NewTicker(time.Second / time.Duration(c.o.FPS))
	defer tick.Stop()
	for {
		select {
		case r := <-c.s.requests:
			if r == requestCancel {
				return errCancelled
			}
			return nil
		case <-tick.C:
		}
		c.updateStats()
		if err := c.alive(); err != nil {
			return err
		}
		if c.s.mon != nil && c.spec.kind == TargetWindow {
			c.sampleWindow()
		}
		if c.o.ShowClicks {
			c.pollClicks()
		}
		f, err := c.wgc.latest()
		if err != nil {
			return err
		}
		if f == nil {
			// Still content. The frame copied last tick is pushed now, its copy long finished, so the movie shows it from its own time instead of when the next frame arrives, and so a frame repeated below with rings never comes before it. After that the encoder repeats the last frame, unless rings are fading over it.
			if i, ok := c.rb.newest(); ok {
				if err := c.push(i, c.rb.slots[i].t); err != nil {
					return err
				}
			}
			if len(c.clicks.rings) > 0 && c.rb.last >= 0 {
				if err := c.push(c.rb.last, qpcNow()); err != nil {
					return err
				}
			}
			continue
		}
		err = c.next(f)
		f.close()
		if err != nil {
			return err
		}
	}
}

// kept reports whether the writer left a file at the session's path.
func (c *capture) kept() bool {
	_, err := os.Stat(c.s.path)
	return err == nil
}

// alive reports ErrStoppedBySystem, wrapped, when the window closed or the display was detached.
func (c *capture) alive() error {
	if c.spec.kind == TargetWindow {
		if !windows.IsWindow(windows.HWND(c.spec.hwnd)) {
			return fmt.Errorf("the window closed: %w", ErrStoppedBySystem)
		}
		return nil
	}
	if _, ok := monitorInfo(c.spec.hmonitor); !ok {
		return fmt.Errorf("the display was detached: %w", ErrStoppedBySystem)
	}
	return nil
}

// next copies frame f, resizing the pool first when a window changed size.
func (c *capture) next(f *wgcFrame) error {
	if c.spec.kind == TargetWindow {
		if err := c.wgc.resize(f.w, f.h); err != nil {
			return err
		}
	}
	tex, err := f.texture()
	if err != nil {
		return err
	}
	defer tex.release()
	texW, texH := textureSize(tex)
	return c.frame(f, tex, texW, texH)
}

// frame queues the copy of f's part the target records and pushes the frame queued before it.
func (c *capture) frame(f *wgcFrame, tex *comObject, texW, texH int) error {
	b := c.region
	if c.spec.kind == TargetRegion {
		// A monitor whose resolution changed has a smaller texture; the box is clipped to it and the encoder scales it to fit.
		if b.X+b.W > texW || b.Y+b.H > texH {
			var err error
			if b, err = regionBox(c.spec.rect, c.spec.scale, texW, texH); err != nil {
				return err
			}
		}
	} else {
		b = fullBox(min(int(f.w), texW), min(int(f.h), texH))
		if b.W < 2 || b.H < 2 {
			return nil
		}
	}
	if err := c.rb.copy(tex, b, f.t); err != nil {
		return err
	}
	if !c.started {
		c.first, c.started = f.t, true
	}
	if i, ok := c.rb.pending(); ok {
		return c.push(i, c.rb.slots[i].t)
	}
	return nil
}

// push hands slot i to the writer as the frame at t, or at the latest time pushed when t is earlier: a frame composed just before a tick that repeated the last one can arrive after it, and a writer's times must not go back.
func (c *capture) push(i int, t time.Duration) error {
	t = max(t, c.lastT)
	var pushErr error
	err := c.rb.with(i, func(px []byte, w, h, stride int) {
		if c.o.ShowClicks {
			n := stride*(h-1) + w*4
			if cap(c.scratch) < n {
				c.scratch = make([]byte, n)
			}
			c.scratch = c.scratch[:n]
			copy(c.scratch, px)
			c.clicks.draw(c.scratch, w, h, stride, PixelBGRA, t, c.spec.scale)
			px = c.scratch
		}
		pushErr = c.writer.Push(Frame{Pix: px, W: w, H: h, Stride: stride, Format: PixelBGRA, T: t})
	})
	if err != nil {
		return err
	}
	if pushErr != nil {
		return fmt.Errorf("recorder: encoding: %w", pushErr)
	}
	c.pushed++
	c.rb.slots[i].full = false
	c.rb.last = i
	c.lastT = max(c.lastT, t)
	return nil
}

// updateStats publishes the time since the first frame, which runs on while the content is still and no frame arrives, and the bytes written.
func (c *capture) updateStats() {
	st := Stats{Bytes: c.writer.Bytes()}
	if c.started {
		st.Duration = max(qpcNow()-c.first, 0)
	}
	c.s.mu.Lock()
	c.s.stats = st
	c.s.mu.Unlock()
}

// pollClicks adds a ring where the primary button went down since the last tick, in pixels of the recorded frame.
func (c *capture) pollClicks() {
	x, y, down, recent := pointer(c.button)
	pressed := recent || (down && !c.wasDown)
	c.wasDown = down
	if !pressed {
		return
	}
	var ox, oy int32
	switch c.spec.kind {
	case TargetWindow:
		r, ok := windowBounds(c.spec.hwnd)
		if !ok {
			return
		}
		ox, oy = r.Left, r.Top
	default:
		ox, oy = c.spec.bounds.Left+int32(c.region.X), c.spec.bounds.Top+int32(c.region.Y)
	}
	c.clicks.add(float64(x-ox), float64(y-oy), qpcNow())
}

// close pushes the frames still queued, then the last again at the time of the stop so the movie lasts until it, and finishes the file; when a push fails, it finishes the file with the frames the writer took, or aborts it when it took none.
func (c *capture) close() error {
	var err error
	for range 2 {
		if i, ok := c.rb.pending(); ok && err == nil {
			err = c.push(i, c.rb.slots[i].t)
		}
		c.rb.next ^= 1
	}
	if now := qpcNow(); err == nil && c.rb.last >= 0 && now > c.lastT {
		err = c.push(c.rb.last, now)
	}
	if err != nil && c.pushed == 0 {
		return errors.Join(err, c.writer.Abort())
	}
	if err != nil {
		return errors.Join(err, c.writer.Close())
	}
	return c.writer.Close()
}

// end releases the capture and leaves WinRT.
func (c *capture) end() {
	if c.rb != nil {
		c.rb.release()
	}
	if c.wgc != nil {
		c.wgc.close()
	}
	if c.winrt {
		roUninitialize()
	}
}
