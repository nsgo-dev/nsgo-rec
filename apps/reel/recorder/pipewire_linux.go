package recorder

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/spa"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/x11"
)

// libpipewire-0.3, the client library of PipeWire 0.3 and 1.x, called through purego.
type pwLib struct {
	init                func(argc, argv uintptr)
	mainLoopNew         func(props uintptr) uintptr
	mainLoopGetLoop     func(loop uintptr) uintptr
	mainLoopRun         func(loop uintptr) int32
	mainLoopQuit        func(loop uintptr) int32
	mainLoopDestroy     func(loop uintptr)
	contextNew          func(loop, props uintptr, userDataSize uintptr) uintptr
	contextConnectFd    func(ctx uintptr, fd int32, props uintptr, userDataSize uintptr) uintptr
	contextDestroy      func(ctx uintptr)
	coreDisconnect      func(core uintptr) int32
	propertiesNewString func(s string) uintptr
	streamNew           func(core uintptr, name string, props uintptr) uintptr
	streamAddListener   func(stream uintptr, hook *spa.Hook, events *spa.StreamEvents, data uintptr)
	streamConnect       func(stream uintptr, direction uint32, target uint32, flags uint32, params *uintptr, n uint32) int32
	streamUpdateParams  func(stream uintptr, params *uintptr, n uint32) int32
	streamDequeueBuffer func(stream uintptr) uintptr
	streamQueueBuffer   func(stream uintptr, buf uintptr) int32
	streamDisconnect    func(stream uintptr) int32
	streamDestroy       func(stream uintptr)
	events              spa.StreamEvents
}

const (
	pwDirectionInput    = 0
	pwStreamAutoconnect = 1 << 0
	pwStreamMapBuffers  = 1 << 2
	pwStateError        = -1
	pwStateUnconnected  = 0
	pwStateStreaming    = 3
)

var (
	pwOnce sync.Once
	pw     *pwLib
	pwErr  error

	// pwStreams maps the user data a stream's callbacks receive to the stream, so that no Go pointer is passed as callback data. libpipewire does keep the addresses of pwStream.hook and pwLib.events, which stay valid because both live on the heap (the stream is held by this map until its loop has ended, the library forever) and Go's collector never moves heap objects.
	pwStreams sync.Map
	pwNextID  atomic.Uintptr
)

func loadPipeWire() (*pwLib, error) {
	pwOnce.Do(func() {
		h, err := purego.Dlopen("libpipewire-0.3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			pwErr = fmt.Errorf("recorder: PipeWire is not installed: %w", err)
			return
		}
		l := &pwLib{}
		fns := map[string]any{
			"pw_init": &l.init, "pw_main_loop_new": &l.mainLoopNew, "pw_main_loop_get_loop": &l.mainLoopGetLoop,
			"pw_main_loop_run": &l.mainLoopRun, "pw_main_loop_quit": &l.mainLoopQuit, "pw_main_loop_destroy": &l.mainLoopDestroy,
			"pw_context_new": &l.contextNew, "pw_context_connect_fd": &l.contextConnectFd, "pw_context_destroy": &l.contextDestroy,
			"pw_core_disconnect": &l.coreDisconnect, "pw_properties_new_string": &l.propertiesNewString,
			"pw_stream_new": &l.streamNew, "pw_stream_add_listener": &l.streamAddListener, "pw_stream_connect": &l.streamConnect,
			"pw_stream_update_params": &l.streamUpdateParams, "pw_stream_dequeue_buffer": &l.streamDequeueBuffer,
			"pw_stream_queue_buffer": &l.streamQueueBuffer, "pw_stream_disconnect": &l.streamDisconnect, "pw_stream_destroy": &l.streamDestroy,
		}
		for name := range fns {
			if _, err := purego.Dlsym(h, name); err != nil {
				pwErr = fmt.Errorf("recorder: libpipewire-0.3 has no %s", name)
				return
			}
		}
		for name, fn := range fns {
			purego.RegisterLibFunc(fn, h, name)
		}
		l.init(0, 0)
		l.events = spa.StreamEvents{
			Version:      spa.StreamEventsVersion,
			StateChanged: purego.NewCallback(pwStateChanged),
			ParamChanged: purego.NewCallback(pwParamChanged),
			Process:      purego.NewCallback(pwProcess),
		}
		pw = l
	})
	return pw, pwErr
}

// pwStream is one stream reading a portal's PipeWire node. Its loop runs on a locked goroutine of its own, and every callback arrives on that goroutine's thread.
type pwStream struct {
	l       *pwLib
	id      uintptr
	loop    uintptr
	stream  uintptr
	hook    spa.Hook
	buffers []byte

	// region is the target's rectangle in points for a Region target, cropped from each frame; logicalW is the stream's width in logical pixels when the portal reported it.
	region    bool
	target    Target
	logicalW  float64
	format    spa.VideoFormat
	pix       pixFormat
	crop      image.Rectangle
	streaming bool
	// quitting is set before Reel ends the stream itself, so that the state change to unconnected that pw_stream_disconnect reports is not taken for the system ending the cast.
	quitting atomic.Bool
	offer    func(w, h int, f pixFormat, fill func(dst []byte))
	failed   chan error
	stopped  chan struct{}
	quitOnce sync.Once
}

func (s *pwStream) fail(err error) {
	select {
	case s.failed <- err:
	default:
	}
}

func lookupStream(data uintptr) *pwStream {
	v, _ := pwStreams.Load(data)
	s, _ := v.(*pwStream)
	return s
}

func pwStateChanged(data, old, state, errp uintptr) {
	s := lookupStream(data)
	if s == nil {
		return
	}
	switch int32(state) {
	case pwStateError:
		msg := "unknown error"
		if errp != 0 {
			msg = goString(errp)
		}
		s.fail(fmt.Errorf("recorder: PipeWire stream: %s", msg))
	case pwStateStreaming:
		s.streaming = true
	case pwStateUnconnected:
		if s.streaming && !s.quitting.Load() {
			s.fail(fmt.Errorf("recorder: the screen cast ended: %w", ErrStoppedBySystem))
		}
	}
}

func pwParamChanged(data, id, pod uintptr) {
	s := lookupStream(data)
	if s == nil || pod == 0 || uint32(id) != spa.ParamFormat {
		return
	}
	size := spa.PodSize(unsafe.Slice((*byte)(x11.At(pod)), 8))
	f, err := spa.ParseVideoFormat(unsafe.Slice((*byte)(x11.At(pod)), size))
	if err == nil && f.Modifier {
		err = errors.New("recorder: the compositor offered only DMA-BUF frames")
	}
	if err != nil {
		s.fail(err)
		return
	}
	switch f.Format {
	case spa.VideoBGRx:
		s.pix = pixBGRx
	case spa.VideoBGRA:
		s.pix = pixBGRA
	case spa.VideoRGBx:
		s.pix = pixRGBx
	case spa.VideoRGBA:
		s.pix = pixRGBA
	default:
		s.fail(fmt.Errorf("recorder: PipeWire video format %d: %w", f.Format, errors.ErrUnsupported))
		return
	}
	s.format = f
	w, h := int(f.Size.Width), int(f.Size.Height)
	s.crop = image.Rect(0, 0, w, h)
	if s.region {
		s.crop = cropPixels(s.target.Rect, s.target.Scale, s.logicalW, w, h)
		if s.crop.Empty() {
			s.fail(fmt.Errorf("recorder: region %v is outside the cast display", s.target.Rect))
			return
		}
	}
	p := uintptr(unsafe.Pointer(&s.buffers[0]))
	s.l.streamUpdateParams(s.stream, &p, 1)
	runtime.KeepAlive(s.buffers)
}

func pwProcess(data uintptr) {
	s := lookupStream(data)
	if s == nil {
		return
	}
	b := s.l.streamDequeueBuffer(s.stream)
	if b == 0 {
		return
	}
	defer s.l.streamQueueBuffer(s.stream, b)
	if s.crop.Empty() {
		return
	}
	pb := (*spa.PWBuffer)(x11.At(b))
	sb := (*spa.Buffer)(x11.At(pb.Buffer))
	if sb.NDatas < 1 {
		return
	}
	d := (*spa.Data)(x11.At(sb.Datas))
	if d.Data == 0 || d.Chunk == 0 {
		return
	}
	c := (*spa.Chunk)(x11.At(d.Chunk))
	if c.Size == 0 || c.Flags&spa.ChunkCorrupted != 0 {
		return
	}
	stride := int(c.Stride)
	if stride <= 0 {
		stride = 4 * int(s.format.Size.Width)
	}
	n := min(int(c.Size), int(d.MaxSize)-int(c.Offset))
	if n < stride*(s.crop.Max.Y-1)+4*s.crop.Max.X {
		return
	}
	src := unsafe.Slice((*byte)(x11.At(d.Data+uintptr(c.Offset))), n)
	crop := s.crop
	s.offer(crop.Dx(), crop.Dy(), s.pix, func(dst []byte) { copyRect(dst, src, stride, crop) })
}

func goString(p uintptr) string {
	var b []byte
	for i := uintptr(0); ; i++ {
		c := *(*byte)(x11.At(p + i))
		if c == 0 {
			return string(b)
		}
		b = append(b, c)
	}
}

// portalCapture is a cast session read through PipeWire.
type portalCapture struct {
	cs   *castSession
	s    *pwStream
	done chan error
	stop chan struct{}
	once sync.Once
}

// startPortalCapture connects a PipeWire stream to the session's node over the portal's PipeWire connection, and returns once the stream is connecting; frames go to offer from the stream's thread, cropped to t.Rect for a Region target. Ending the session from outside Reel, as from the desktop's screen sharing indicator, ends the capture with ErrStoppedBySystem.
func startPortalCapture(cs *castSession, t Target, fps int, offer func(w, h int, f pixFormat, fill func(dst []byte))) (capture, error) {
	s, err := startPipeWire(cs.fd, cs.stream.Node, int(cs.stream.Width), t, fps, offer)
	if err != nil {
		return nil, err
	}
	c := &portalCapture{cs: cs, s: s, done: make(chan error, 1), stop: make(chan struct{})}
	go func() {
		var err error
		select {
		case err = <-s.failed:
		case <-cs.closed:
			err = fmt.Errorf("recorder: the screen cast was closed: %w", ErrStoppedBySystem)
		case <-c.stop:
			return
		}
		// An error that arrives after Stop began comes from Reel tearing the stream down, and Done must not report it.
		select {
		case <-c.stop:
			return
		default:
		}
		c.done <- err
	}()
	return c, nil
}

// startPipeWire connects a stream to node over the PipeWire connection fd, which it takes over, and returns once the stream is connecting. logicalW is the node's width in logical pixels when known, for cropping a Region target.
func startPipeWire(fd int, node uint32, logicalW int, t Target, fps int, offer func(w, h int, f pixFormat, fill func(dst []byte))) (*pwStream, error) {
	l, err := loadPipeWire()
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	s := &pwStream{
		l: l, id: pwNextID.Add(1), region: t.Kind == TargetRegion, target: t, logicalW: float64(logicalW),
		buffers: spa.Buffers(), offer: offer, failed: make(chan error, 1), stopped: make(chan struct{}),
	}
	pwStreams.Store(s.id, s)
	ready := make(chan error, 1)
	go s.run(fd, node, uint32(fps), ready)
	if err := <-ready; err != nil {
		<-s.stopped
		pwStreams.Delete(s.id)
		return nil, err
	}
	return s, nil
}

// stop quits the stream's loop and returns once its callbacks have ended.
func (s *pwStream) stop() {
	s.quitOnce.Do(func() {
		s.quitting.Store(true)
		s.l.mainLoopQuit(s.loop)
		<-s.stopped
		pwStreams.Delete(s.id)
	})
}

func (s *pwStream) run(fd int, node, fps uint32, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(s.stopped)
	l := s.l
	// Until pw_context_connect_fd has taken the descriptor over, it is still Reel's to close.
	s.loop = l.mainLoopNew(0)
	if s.loop == 0 {
		unix.Close(fd)
		ready <- errors.New("recorder: pw_main_loop_new failed")
		return
	}
	defer l.mainLoopDestroy(s.loop)
	ctx := l.contextNew(l.mainLoopGetLoop(s.loop), 0, 0)
	if ctx == 0 {
		unix.Close(fd)
		ready <- errors.New("recorder: pw_context_new failed")
		return
	}
	defer l.contextDestroy(ctx)
	core := l.contextConnectFd(ctx, int32(fd), 0, 0)
	if core == 0 {
		ready <- errors.New("recorder: cannot connect to the portal's PipeWire remote")
		return
	}
	defer l.coreDisconnect(core)
	s.stream = l.streamNew(core, "Reel", l.propertiesNewString("media.type=Video media.category=Capture media.role=Screen"))
	if s.stream == 0 {
		ready <- errors.New("recorder: pw_stream_new failed")
		return
	}
	defer l.streamDestroy(s.stream)
	l.streamAddListener(s.stream, &s.hook, &l.events, s.id)
	enum := spa.EnumFormat(spa.Rectangle{Width: 1920, Height: 1080}, fps)
	p := uintptr(unsafe.Pointer(&enum[0]))
	if r := l.streamConnect(s.stream, pwDirectionInput, node, pwStreamAutoconnect|pwStreamMapBuffers, &p, 1); r < 0 {
		ready <- fmt.Errorf("recorder: pw_stream_connect failed: %d", r)
		return
	}
	runtime.KeepAlive(enum)
	defer l.streamDisconnect(s.stream)
	ready <- nil
	l.mainLoopRun(s.loop)
}

func (c *portalCapture) Stop() {
	c.once.Do(func() {
		close(c.stop)
		c.s.stop()
		c.cs.close()
	})
}

func (c *portalCapture) Done() <-chan error { return c.done }
