package recorder

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// recEncoder is an Encoder that records what it was asked to open and what was pushed.
type recEncoder struct {
	codecs  []Codec
	openErr error
	cfg     EncoderConfig
	w       *recWriter
}

func (e *recEncoder) Codecs() []Codec { return e.codecs }

func (e *recEncoder) Open(cfg EncoderConfig) (FrameWriter, error) {
	e.cfg = cfg
	if e.openErr != nil {
		return nil, e.openErr
	}
	e.w = &recWriter{}
	return e.w, nil
}

// recWriter keeps a copy of every frame pushed to it.
type recWriter struct {
	frames          []Frame
	closed, aborted bool
}

func (w *recWriter) Push(f Frame) {
	f.Pix = bytes.Clone(f.Pix)
	w.frames = append(w.frames, f)
}

func (w *recWriter) Bytes() int64 { return int64(len(w.frames)) }
func (w *recWriter) Close() error { w.closed = true; return nil }
func (w *recWriter) Abort() error { w.aborted = true; return nil }

// idleCapture is a capture that never ends by itself; the test offers its frames.
type idleCapture struct{ done chan error }

func (c idleCapture) Stop()              {}
func (c idleCapture) Done() <-chan error { return c.done }

// A Linux recording hands its frames to the registered Encoder's FrameWriter, opened at the first frame's size rounded down to even, in the PixelFormat the capture delivered.
func TestLinuxSessionWritesThroughEncoder(t *testing.T) {
	enc := &recEncoder{}
	path := filepath.Join(t.TempDir(), "a.mp4")
	s := newSession(Options{OutPath: path, Codec: CodecHEVC, FPS: 24}, enc)
	fill := func(v byte) func([]byte) {
		return func(dst []byte) {
			for i := range dst {
				dst[i] = v
			}
		}
	}
	s.offer(5, 3, pixRGBx, fill(7))
	if err := s.begin(context.Background(), idleCapture{done: make(chan error)}); err != nil {
		t.Fatal(err)
	}
	s.offer(5, 3, pixRGBx, fill(9))
	got, err := s.Stop()
	if err != nil || got != path {
		t.Fatalf("Stop = %q, %v; want %q", got, err, path)
	}
	if want := (EncoderConfig{Path: path, Codec: CodecHEVC, W: 4, H: 2, FPS: 24}); enc.cfg != want {
		t.Errorf("Open(%+v), want %+v", enc.cfg, want)
	}
	w := enc.w
	if !w.closed || w.aborted {
		t.Errorf("writer closed %v, aborted %v; want closed only", w.closed, w.aborted)
	}
	if len(w.frames) == 0 {
		t.Fatal("no frame reached the writer")
	}
	for i, f := range w.frames {
		if f.W != 5 || f.H != 3 || f.Stride != 20 || f.Format != PixelRGBX || len(f.Pix) != 60 {
			t.Errorf("frame %d = %dx%d stride %d %v with %d bytes, want 5x3 stride 20 RGBX with 60", i, f.W, f.H, f.Stride, f.Format, len(f.Pix))
		}
	}
	if first := w.frames[0]; first.Pix[0] != 7 {
		t.Errorf("first frame starts with %d, want 7", first.Pix[0])
	}
	if !slices.IsSortedFunc(w.frames, func(a, b Frame) int { return int(a.T - b.T) }) {
		t.Error("frame times go backwards")
	}
	if err := <-s.Done(); err != nil {
		t.Errorf("Done = %v after Stop", err)
	}
}

// When the Encoder cannot open the file, Start fails with its error instead of recording nothing.
func TestLinuxSessionOpenError(t *testing.T) {
	boom := errors.New("no encoder opened")
	s := newSession(Options{OutPath: filepath.Join(t.TempDir(), "a.mp4"), Codec: CodecH264, FPS: 30}, &recEncoder{openErr: boom})
	s.offer(4, 4, pixBGRx, func([]byte) {})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.begin(ctx, idleCapture{done: make(chan error)}); !errors.Is(err, boom) {
		t.Fatalf("begin = %v, want %v", err, boom)
	}
}

// The X11 recorder lists the registered Encoder's codecs, and without one it cannot list codecs or start, and says why, before it touches the X server.
func TestLinuxRecorderUsesRegisteredEncoder(t *testing.T) {
	ctx := context.Background()
	useEncoder(t, &recEncoder{codecs: []Codec{CodecH264, CodecHEVC}})
	if got, err := (x11Recorder{}).Codecs(ctx); err != nil || !slices.Equal(got, []Codec{CodecH264, CodecHEVC}) {
		t.Errorf("Codecs = %v, %v; want the encoder's [h264 hevc]", got, err)
	}

	useEncoder(t, nil)
	if _, err := (x11Recorder{}).Codecs(ctx); !errors.Is(err, ErrNoEncoder) || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Codecs error = %v, want ErrNoEncoder and errors.ErrUnsupported", err)
	}
	o := Options{FPS: 30, Codec: CodecH264, OutPath: filepath.Join(t.TempDir(), "a.mp4")}
	if _, err := (x11Recorder{}).Start(ctx, Target{Kind: TargetDisplay, DisplayID: "screen"}, o); !errors.Is(err, ErrNoEncoder) {
		t.Errorf("Start error = %v, want ErrNoEncoder", err)
	}
}
