package recorder

import (
	"context"
	"errors"
	"fmt"

	"os"
	"sync"
	"sync/atomic"
	"time"
)

// New returns the Linux Recorder. Where the ScreenCast portal answers on the session bus (every Wayland desktop, and GNOME and KDE under X11 too) it records through the portal and PipeWire, and the portal's picker chooses displays and windows; on an X11 session without the portal it reads the screen with MIT-SHM and lists windows through EWMH; elsewhere every method returns errors.ErrUnsupported. It asks the bus once, here, so Caps never blocks.
func New() Recorder {
	if p, err := newPortal(); err == nil {
		return &portalRecorder{p: p}
	}
	if x11Session() {
		if err := x11Usable(); err == nil {
			return x11Recorder{}
		}
	}
	return unsupported{}
}

// x11Session reports a session whose display server is X11: XDG_SESSION_TYPE says so, or there is an X display and no Wayland one. A Wayland session never captures through Xwayland, whose root window does not show native Wayland clients.
func x11Session() bool {
	switch os.Getenv("XDG_SESSION_TYPE") {
	case "x11":
		return true
	case "wayland":
		return false
	}
	return os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") != ""
}

func checkOptions(o Options) error {
	if o.SystemAudio || o.Microphone {
		return fmt.Errorf("recorder: audio is not supported: %w", errors.ErrUnsupported)
	}
	if o.FPS <= 0 {
		return fmt.Errorf("recorder: FPS %d", o.FPS)
	}
	if o.OutPath == "" {
		return errors.New("recorder: no output path")
	}
	return nil
}

// codecs lists what the registered Encoder can encode, for both Linux recorders; the first call probes the encoders and blocks while it does.
func codecs(ctx context.Context) ([]Codec, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	enc, err := registeredEncoder()
	if err != nil {
		return nil, err
	}
	return enc.Codecs(), nil
}

// capture is a running source of frames, which hands each one to its session's offer.
type capture interface {
	// Stop ends the capture and returns once it will call offer no more.
	Stop()
	// Done delivers the error that ended the capture by itself, wrapping ErrStoppedBySystem when the user or the system ended it, and is never sent to after Stop.
	Done() <-chan error
}

// buffers is how many frames may wait for the encoder; a capture that finds none free drops its frame, and the FrameWriter repeats the previous one to keep the constant frame rate.
const buffers = 3

// session is a Linux recording: a capture feeding frames to an encoder goroutine that opens the registered Encoder's FrameWriter on the first frame, at its size.
type session struct {
	path  string
	codec Codec
	fps   int
	start time.Time
	enc   Encoder

	cap      capture
	frames   chan frame
	free     chan []byte
	encoded  chan struct{}
	firstErr chan error
	writer   FrameWriter
	openErr  error
	// encErr is the FrameWriter's first Push error, after which frames are dropped; only the encoder goroutine writes it, and Stop reads it once that goroutine has ended.
	encErr error
	last   atomic.Int64

	done     chan error
	doneOnce sync.Once
	stopOnce sync.Once
	ended    chan struct{}
}

func newSession(o Options, enc Encoder) *session {
	s := &session{
		path: o.OutPath, codec: o.Codec, fps: o.FPS, start: time.Now(), enc: enc,
		frames: make(chan frame, buffers), free: make(chan []byte, buffers),
		encoded: make(chan struct{}), firstErr: make(chan error, 1), done: make(chan error, 1), ended: make(chan struct{}),
	}
	for range buffers {
		s.free <- nil
	}
	go s.encode()
	return s
}

// offer hands one w×h frame to the encoder, which fill writes packed at 4·w bytes a row into the slice it is given; with no buffer free the frame is dropped. Only the capture calls it, from one goroutine at a time.
func (s *session) offer(w, h int, format pixFormat, fill func(dst []byte)) {
	var buf []byte
	select {
	case buf = <-s.free:
	default:
		return
	}
	need := 4 * w * h
	if cap(buf) < need {
		buf = make([]byte, need)
	}
	buf = buf[:need]
	fill(buf)
	s.frames <- frame{px: buf, stride: 4 * w, w: w, h: h, format: format, t: time.Since(s.start)}
}

func (s *session) encode() {
	defer close(s.encoded)
	for f := range s.frames {
		if s.writer == nil && s.openErr == nil {
			s.writer, s.openErr = s.enc.Open(EncoderConfig{Path: s.path, Codec: s.codec, W: f.w &^ 1, H: f.h &^ 1, FPS: s.fps})
			s.firstErr <- s.openErr
		}
		if s.writer != nil && s.encErr == nil {
			if err := s.writer.Push(Frame{Pix: f.px, W: f.w, H: f.h, Stride: f.stride, Format: f.format.pixel(), T: f.t}); err != nil {
				// The session ends now, so the user does not record on for nothing after a GPU reset or with the disk full; Stop finishes the file with what was written.
				s.encErr = fmt.Errorf("recorder: encoding: %w", err)
				s.deliver(s.encErr)
			} else {
				s.last.Store(int64(f.t))
			}
		}
		s.free <- f.px
	}
	if s.writer == nil && s.openErr == nil {
		s.firstErr <- errors.New("recorder: the capture ended before its first frame")
	}
}

// begin starts c and waits until the encoder has its first frame, so that Start returns once frames are being written.
func (s *session) begin(ctx context.Context, c capture) error {
	s.cap = c
	select {
	case err := <-s.firstErr:
		if err != nil {
			s.Cancel()
			return err
		}
	case err := <-c.Done():
		s.Cancel()
		return err
	case <-ctx.Done():
		s.Cancel()
		return ctx.Err()
	}
	go func() {
		select {
		case err := <-c.Done():
			s.deliver(err)
		case <-s.ended:
		}
	}()
	return nil
}

// Stats reads the FrameWriter that begin waited for the encoder to open, so it is called only on a session Start returned.
func (s *session) Stats() Stats {
	st := Stats{Duration: time.Duration(s.last.Load())}
	if s.writer != nil {
		st.Bytes = s.writer.Bytes()
	}
	return st
}

// end stops the capture and the encoder once, and reports whether this call did it.
func (s *session) end() bool {
	first := false
	s.stopOnce.Do(func() {
		first = true
		if s.cap != nil {
			s.cap.Stop()
		}
		close(s.frames)
		<-s.encoded
		close(s.ended)
	})
	return first
}

func (s *session) Stop() (string, error) {
	if !s.end() {
		return "", errors.New("recorder: the recording has already ended")
	}
	s.deliver(nil)
	if s.writer == nil {
		return "", errors.New("recorder: nothing was recorded")
	}
	// After an encoding error the FrameWriter still finishes what it wrote, and the path goes back with the error for the caller to probe.
	if err := s.writer.Close(); err != nil {
		return s.path, errors.Join(s.encErr, err)
	}
	return s.path, s.encErr
}

// Mark does nothing: the Linux recorders write no pointer sidecar while Caps.Input is false.
func (s *session) Mark() {}

// Cancel ends the recording and deletes its file; after Stop it only deletes the file, as the caller does with one Stop finished but that does not play.
func (s *session) Cancel() error {
	var err error
	if s.end() {
		s.deliver(nil)
		if s.writer != nil {
			err = s.writer.Abort()
		}
	}
	if rerr := os.Remove(s.path); rerr != nil && !errors.Is(rerr, os.ErrNotExist) && err == nil {
		err = rerr
	}
	return err
}

// deliver sends err on Done and closes it, unless the capture already delivered why it ended.
func (s *session) deliver(err error) {
	s.doneOnce.Do(func() {
		s.done <- err
		close(s.done)
	})
}

func (s *session) Done() <-chan error { return s.done }
