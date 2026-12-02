//go:build windows

package recorder

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// Without a registered encoder the Windows recorder still lists windows but cannot list codecs or start, and says why.
func TestWindowsWithoutEncoder(t *testing.T) {
	useEncoder(t, nil)
	r := New()
	ctx := context.Background()
	if _, err := r.Windows(ctx); err != nil {
		t.Errorf("Windows: %v", err)
	}
	if _, err := r.Codecs(ctx); !errors.Is(err, ErrNoEncoder) || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Codecs error = %v, want ErrNoEncoder and errors.ErrUnsupported", err)
	}
	o := Options{FPS: 30, Codec: CodecH264, OutPath: filepath.Join(t.TempDir(), "a.mp4")}
	if _, err := r.Start(ctx, Target{Kind: TargetDisplay, DisplayID: `\\.\DISPLAY1`}, o); !errors.Is(err, ErrNoEncoder) {
		t.Errorf("Start error = %v, want ErrNoEncoder", err)
	}
}

func TestValidateWin(t *testing.T) {
	h264 := []Codec{CodecH264}
	ok := Options{FPS: 30, Codec: CodecH264, OutPath: "a.mp4"}
	display := Target{Kind: TargetDisplay, DisplayID: `\\.\DISPLAY1`}
	cases := []struct {
		name string
		t    Target
		o    Options
		ok   bool
	}{
		{"display", display, ok, true},
		{"window", Target{Kind: TargetWindow, WindowID: 42}, ok, true},
		{"region", Target{Kind: TargetRegion, DisplayID: "d", Rect: geom.Rect{W: 10, H: 10}, Scale: 1.5}, ok, true},
		{"region without scale", Target{Kind: TargetRegion, DisplayID: "d", Rect: geom.Rect{W: 10, H: 10}}, ok, false},
		{"empty region", Target{Kind: TargetRegion, DisplayID: "d", Scale: 1}, ok, false},
		{"display without ID", Target{Kind: TargetDisplay}, ok, false},
		{"window without ID", Target{Kind: TargetWindow}, ok, false},
		{"HEVC not offered", display, Options{FPS: 30, Codec: CodecHEVC, OutPath: "a.mp4"}, false},
		{"frame rate 0", display, Options{Codec: CodecH264, OutPath: "a.mp4"}, false},
		{"frame rate 240", display, Options{FPS: 240, Codec: CodecH264, OutPath: "a.mp4"}, false},
		{"audio", display, Options{FPS: 30, Codec: CodecH264, OutPath: "a.mp4", Microphone: true}, false},
		{"no path", display, Options{FPS: 30, Codec: CodecH264}, false},
	}
	for _, c := range cases {
		if err := validateWin(c.t, c.o, h264); (err == nil) != c.ok {
			t.Errorf("%s: validateWin = %v, want ok %v", c.name, err, c.ok)
		}
	}
}

// fakeWriter is a FrameWriter whose Push fails from frame failAt on, 1-based, or never when failAt is 0; Close writes a file at path, as an encoder finishing what it took would.
type fakeWriter struct {
	mu              sync.Mutex
	path            string
	failAt          int
	err             error
	frames          int
	closed, aborted bool
}

func (w *fakeWriter) Push(f Frame) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.failAt > 0 && w.frames+1 >= w.failAt {
		return w.err
	}
	w.frames++
	return nil
}

func (w *fakeWriter) Bytes() int64 { return 0 }

func (w *fakeWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	return os.WriteFile(w.path, []byte("mp4"), 0o644)
}

func (w *fakeWriter) Abort() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.aborted = true
	return nil
}

// A failure after the writer took frames, as an encoder error after a GPU reset, finishes the file with them instead of deleting it; Stop returns it with the failure.
func TestSettleFailureKeepsWrittenFrames(t *testing.T) {
	boom := errors.New("device lost")
	path := filepath.Join(t.TempDir(), "rec.mp4")
	w := &fakeWriter{path: path}
	c := &capture{s: &winSession{path: path}, writer: w, pushed: 3}
	result, done := c.settle(boom, time.Second)
	if !errors.Is(result, boom) || !errors.Is(done, boom) {
		t.Fatalf("settle = %v, %v; want the failure for both", result, done)
	}
	if !w.closed || w.aborted {
		t.Fatalf("writer closed %v, aborted %v; want it finished", w.closed, w.aborted)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the frames written were not kept: %v", err)
	}
}

// A failure before the writer took any frame leaves nothing worth keeping.
func TestSettleFailureWithoutFramesAborts(t *testing.T) {
	boom := errors.New("device lost")
	w := &fakeWriter{path: filepath.Join(t.TempDir(), "rec.mp4")}
	c := &capture{s: &winSession{path: w.path}, writer: w}
	if result, done := c.settle(boom, time.Second); !errors.Is(result, boom) || !errors.Is(done, boom) {
		t.Fatalf("settle = %v, %v; want the failure for both", result, done)
	}
	if w.closed || !w.aborted {
		t.Fatalf("writer closed %v, aborted %v; want it aborted", w.closed, w.aborted)
	}
}

// Stop returns the path after a failure too, so the UI can probe what the writer finished.
func TestStopAfterFailureReturnsPath(t *testing.T) {
	boom := errors.New("device lost")
	s := &winSession{path: "rec.mp4", requests: make(chan request, 1), finished: make(chan struct{}), done: make(chan error, 1)}
	s.result = boom
	close(s.finished)
	if path, err := s.Stop(); path != s.path || !errors.Is(err, boom) {
		t.Fatalf("Stop = %q, %v; want the path and the failure", path, err)
	}
}
