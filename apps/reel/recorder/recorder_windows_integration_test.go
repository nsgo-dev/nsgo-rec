//go:build windows && integration

package recorder

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
)

// These tests capture the real screen through Windows Graphics Capture, so they need an interactive desktop session. The frames go to a counting encoder instead of FFmpeg, which keeps them about capture alone; the FFmpeg encoder has its own tests.

// TestMain makes the process per-monitor DPI aware, as NSGo makes the app, so Win32 reports the physical pixels WGC captures.
func TestMain(m *testing.M) {
	const perMonitorAwareV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, -4
	user32.NewProc("SetProcessDpiAwarenessContext").Call(perMonitorAwareV2)
	os.Exit(m.Run())
}

// countingEncoder is an Encoder whose writers check and count frames without encoding them.
type countingEncoder struct {
	mu      sync.Mutex
	writers []*countingWriter
}

func (e *countingEncoder) Codecs() []Codec { return []Codec{CodecH264} }

func (e *countingEncoder) Open(cfg EncoderConfig) (FrameWriter, error) {
	w := &countingWriter{cfg: cfg}
	e.mu.Lock()
	e.writers = append(e.writers, w)
	e.mu.Unlock()
	return w, nil
}

func (e *countingEncoder) last(t *testing.T) *countingWriter {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.writers) == 0 {
		t.Fatal("no writer was opened")
	}
	return e.writers[len(e.writers)-1]
}

type countingWriter struct {
	cfg             EncoderConfig
	frames          int
	first, last     time.Duration
	backwards       int
	sizes           map[[2]int]int
	nonBlack        bool
	closed, aborted bool
}

func (w *countingWriter) Push(f Frame) error {
	if w.sizes == nil {
		w.sizes = map[[2]int]int{}
		w.first = f.T
	} else if f.T < w.last {
		w.backwards++
	}
	w.last = f.T
	w.frames++
	w.sizes[[2]int{f.W, f.H}]++
	if f.Stride < f.W*4 || len(f.Pix) < f.Stride*(f.H-1)+f.W*4 {
		panic("frame smaller than its stride says")
	}
	for i := 0; i < len(f.Pix) && !w.nonBlack; i += 4 * 97 {
		w.nonBlack = f.Pix[i]|f.Pix[i+1]|f.Pix[i+2] != 0
	}
	return nil
}

func (w *countingWriter) Bytes() int64 { return int64(w.frames) }
func (w *countingWriter) Close() error { w.closed = true; return nil }
func (w *countingWriter) Abort() error { w.aborted = true; return nil }

func record(t *testing.T, enc *countingEncoder, target Target, o Options, d time.Duration) *countingWriter {
	t.Helper()
	useEncoder(t, enc)
	o.OutPath = filepath.Join(t.TempDir(), "rec.mp4")
	if o.FPS == 0 {
		o.FPS = 30
	}
	o.Codec = CodecH264
	s, err := New().Start(context.Background(), target, o)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	time.Sleep(d / 2)
	s.Mark()
	time.Sleep(d - d/2)
	if st := s.Stats(); st.Duration <= 0 {
		t.Errorf("Stats while recording = %+v", st)
	}
	path, err := s.Stop()
	if err != nil || path != o.OutPath {
		t.Fatalf("Stop = %q, %v", path, err)
	}
	if err := <-s.Done(); err != nil {
		t.Fatalf("Done = %v", err)
	}
	w := enc.last(t)
	if !w.closed || w.aborted {
		t.Fatalf("writer closed %v, aborted %v", w.closed, w.aborted)
	}
	if w.frames == 0 || w.backwards != 0 {
		t.Fatalf("frames %d, going backwards %d", w.frames, w.backwards)
	}
	// The last frame is pushed again at the stop, so the frames span the recording.
	if span := w.last - w.first; span < d*3/4 {
		t.Errorf("frames span %v of a %v recording", span, d)
	}
	sidecar := input.Path(o.OutPath)
	if !o.Input {
		if _, err := os.Stat(sidecar); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a recording without Options.Input has a sidecar: %v", err)
		}
		return w
	}
	tr, err := input.Load(sidecar)
	if err != nil {
		t.Fatalf("loading the sidecar: %v", err)
	}
	if tr.Align != input.AlignFirstFrame || tr.HostDuration < d*3/4 {
		t.Errorf("sidecar aligned %q over %v of a %v recording", tr.Align, tr.HostDuration, d)
	}
	var marks int
	for _, e := range tr.Events {
		if e.Kind == input.Mark {
			marks++
			if e.T <= 0 || e.T >= tr.HostDuration {
				t.Errorf("mark at %v of %v", e.T, tr.HostDuration)
			}
		}
	}
	if marks != 1 {
		t.Errorf("sidecar has %d marks, want 1: %+v", marks, tr.Events)
	}
	return w
}

func primaryMonitor(t *testing.T) foundMonitor {
	t.Helper()
	for _, m := range monitors() {
		if m.Primary {
			return m
		}
	}
	t.Skip("no monitor is attached")
	return foundMonitor{}
}

func TestRecordDisplay(t *testing.T) {
	m := primaryMonitor(t)
	w := record(t, &countingEncoder{}, Target{Kind: TargetDisplay, DisplayID: m.ID}, Options{ShowCursor: true, Input: true}, 2*time.Second)
	want := fullBox(int(m.Bounds.w()), int(m.Bounds.h()))
	if w.cfg.W != want.W || w.cfg.H != want.H {
		t.Errorf("movie size %dx%d, want %dx%d", w.cfg.W, w.cfg.H, want.W, want.H)
	}
	if !w.nonBlack {
		t.Error("every frame was black")
	}
}

func TestRecordRegionWithClicks(t *testing.T) {
	m := primaryMonitor(t)
	scale := scaleOf(m.winMonitor)
	rect := geom.Rect{X: 20, Y: 30, W: 301, H: 157}
	w := record(t, &countingEncoder{}, Target{Kind: TargetRegion, DisplayID: m.ID, Rect: rect, Scale: scale}, Options{ShowClicks: true, FPS: 60}, time.Second)
	px := rect.Pixels(scale)
	if w.cfg.W != px.W || w.cfg.H != px.H || len(w.sizes) != 1 {
		t.Errorf("movie size %dx%d with frame sizes %v, want %dx%d", w.cfg.W, w.cfg.H, w.sizes, px.W, px.H)
	}
}

func TestRecordWindow(t *testing.T) {
	ws, err := New().Windows(context.Background())
	if err != nil {
		t.Fatalf("Windows: %v", err)
	}
	if len(ws) == 0 {
		t.Skip("no window to record")
	}
	for _, info := range ws {
		if info.Frame.Empty() || info.DisplayID == "" {
			t.Errorf("window %+v has no frame or display", info)
		}
	}
	t.Logf("recording window %#x %q of %q at %+v on %s", ws[0].ID, ws[0].Title, ws[0].App, ws[0].Frame, ws[0].DisplayID)
	record(t, &countingEncoder{}, Target{Kind: TargetWindow, WindowID: ws[0].ID, DisplayID: ws[0].DisplayID}, Options{Input: true}, time.Second)
}

func TestCancelAbortsWriter(t *testing.T) {
	m := primaryMonitor(t)
	enc := &countingEncoder{}
	useEncoder(t, enc)
	s, err := New().Start(context.Background(), Target{Kind: TargetDisplay, DisplayID: m.ID}, Options{FPS: 30, Codec: CodecH264, OutPath: filepath.Join(t.TempDir(), "rec.mp4")})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if err := s.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if err := <-s.Done(); err != nil {
		t.Fatalf("Done = %v", err)
	}
	if w := enc.last(t); !w.aborted || w.closed {
		t.Fatalf("writer closed %v, aborted %v", w.closed, w.aborted)
	}
}

// failingEncoder opens one fakeWriter whose Push fails from its first frame, as an encoder after a GPU reset does.
type failingEncoder struct {
	err error
	w   *fakeWriter
}

func (e *failingEncoder) Codecs() []Codec { return []Codec{CodecH264} }

func (e *failingEncoder) Open(cfg EncoderConfig) (FrameWriter, error) {
	e.w = &fakeWriter{path: cfg.Path, failAt: 1, err: e.err}
	return e.w, nil
}

// An encoder error ends the recording at once, rather than letting the user record on for nothing; TestSettleFailureKeepsWrittenFrames covers keeping what the writer took before it.
func TestEncoderErrorEndsRecording(t *testing.T) {
	m := primaryMonitor(t)
	boom := errors.New("device lost")
	enc := &failingEncoder{err: boom}
	useEncoder(t, enc)
	s, err := New().Start(context.Background(), Target{Kind: TargetDisplay, DisplayID: m.ID}, Options{FPS: 30, Codec: CodecH264, OutPath: filepath.Join(t.TempDir(), "rec.mp4")})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case err := <-s.Done():
		if !errors.Is(err, boom) {
			t.Fatalf("Done = %v, want the encoder's error", err)
		}
	case <-time.After(2 * time.Second):
		s.Cancel()
		t.Fatal("the recording ran on after its encoder failed")
	}
	if path, err := s.Stop(); path == "" || !errors.Is(err, boom) {
		t.Fatalf("Stop = %q, %v; want the path and the encoder's error", path, err)
	}
	if !enc.w.aborted || enc.w.closed {
		t.Fatalf("writer closed %v, aborted %v; a writer that took no frame is aborted", enc.w.closed, enc.w.aborted)
	}
}
