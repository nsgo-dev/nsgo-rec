//go:build darwin && integration

package media

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/objcx"
)

// These tests synthesize MP4 files with AVAssetWriter whose frames encode their index as 16 black or white blocks across the top, then read them back. Run them on a Mac with: go test -tags integration ./media

const indexBits = 16

var writerFuncs struct {
	create func(alloc, w, h uintptr, format uint32, attrs uintptr, out *uintptr) int32
}

// synth writes an H.264 MP4 of w×h frames shown at pts (in order), ending at end, with a keyframe at most every keyInterval frames; each frame shows its index (paintIndex).
func synth(t *testing.T, w, h int, pts []time.Duration, end time.Duration, keyInterval int) string {
	t.Helper()
	return synthWith(t, w, h, pts, end, keyInterval, paintIndex)
}

// synthWith is synth with frames that paint draws.
func synthWith(t *testing.T, w, h int, pts []time.Duration, end time.Duration, keyInterval int, paint func(buf []byte, w, h, stride, index int)) string {
	t.Helper()
	if err := load(); err != nil {
		t.Fatal(err)
	}
	if writerFuncs.create == nil {
		lib, err := objcx.Framework("CoreVideo")
		if err != nil {
			t.Fatal(err)
		}
		purego.RegisterLibFunc(&writerFuncs.create, lib, "CVPixelBufferCreate")
	}
	av, err := objcx.Framework("AVFoundation")
	if err != nil {
		t.Fatal(err)
	}
	key := func(name string) objc.ID {
		v, err := objcx.Symbol(av, name)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	path := filepath.Join(t.TempDir(), "synth.mp4")
	done := make(chan struct{})
	var writer objc.ID
	apple.WithAutoreleasePool(func() {
		var nsErr objc.ID
		writer = objcx.Class("AVAssetWriter").Send(sel("alloc")).Send(sel("initWithURL:fileType:error:"), objcx.FileURL(path), sym.fileMP4, &nsErr)
		if writer == 0 {
			t.Fatal(objcx.Error(nsErr))
		}
		settings := dict(key("AVVideoCodecKey"), key("AVVideoCodecTypeH264"),
			key("AVVideoWidthKey"), objcx.Number(int64(w)), key("AVVideoHeightKey"), objcx.Number(int64(h)),
			key("AVVideoCompressionPropertiesKey"), dict(key("AVVideoMaxKeyFrameIntervalKey"), objcx.Number(int64(keyInterval))))
		input := objcx.Class("AVAssetWriterInput").Send(sel("assetWriterInputWithMediaType:outputSettings:"), sym.mediaVideo, settings)
		input.Send(sel("setExpectsMediaDataInRealTime:"), false)
		adaptor := objcx.Class("AVAssetWriterInputPixelBufferAdaptor").Send(sel("assetWriterInputPixelBufferAdaptorWithAssetWriterInput:sourcePixelBufferAttributes:"),
			input, dict(sym.pixelFormatKey, objcx.Number(pixelFormatBGRA)))
		writer.Send(sel("addInput:"), input)
		if !objc.Send[bool](writer, sel("startWriting")) {
			t.Fatal(objcx.Error(writer.Send(sel("error"))))
		}
		writer.Send(sel("startSessionAtSourceTime:"), objcx.TimeOf(0))
		for i, p := range pts {
			for !objc.Send[bool](input, sel("isReadyForMoreMediaData")) {
				time.Sleep(2 * time.Millisecond)
			}
			var pb uintptr
			if rc := writerFuncs.create(0, uintptr(w), uintptr(h), pixelFormatBGRA, 0, &pb); rc != 0 {
				t.Fatalf("CVPixelBufferCreate: %d", rc)
			}
			cv.lock(pb, 0)
			stride := int(cv.bytesPerRow(pb))
			paint(unsafe.Slice((*byte)(cv.base(pb)), stride*h), w, h, stride, i)
			cv.unlock(pb, 0)
			ok := objc.Send[bool](adaptor, sel("appendPixelBuffer:withPresentationTime:"), pb, objcx.TimeOf(p))
			cf.release(pb)
			if !ok {
				t.Fatalf("append frame %d: %v", i, objcx.Error(writer.Send(sel("error"))))
			}
		}
		input.Send(sel("markAsFinished"))
		writer.Send(sel("endSessionAtSourceTime:"), objcx.TimeOf(end))
		block := apple.NewBlock(func(objc.Block) { close(done) })
		writer.Send(sel("finishWritingWithCompletionHandler:"), block)
		block.Release()
	})
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("finishWriting timed out")
	}
	apple.WithAutoreleasePool(func() {
		if status := objc.Send[int](writer, sel("status")); status != 2 { // AVAssetWriterStatusCompleted
			t.Fatalf("writer status %d: %v", status, objcx.Error(writer.Send(sel("error"))))
		}
		objcx.Release(writer)
	})
	return path
}

// cfr returns n presentation times at fps.
func cfr(n, fps int) []time.Duration {
	out := make([]time.Duration, n)
	for i := range out {
		out[i] = time.Duration(i) * time.Second / time.Duration(fps)
	}
	return out
}

// paintIndex fills a mid-gray frame and draws index's bits as black or white blocks across the top quarter.
func paintIndex(buf []byte, w, h, stride, index int) {
	bw := w / indexBits
	for y := range h {
		row := buf[y*stride:]
		for x := range w {
			v := byte(128)
			if y < h/4 {
				if bit := x / bw; bit < indexBits && index&(1<<(indexBits-1-bit)) != 0 {
					v = 255
				} else {
					v = 0
				}
			}
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = v, v, v, 255
		}
	}
}

// readIndex decodes the index paintIndex drew.
func readIndex(f Frame) int {
	bw := f.W / indexBits
	y := f.H / 8
	n := 0
	for bit := range indexBits {
		n <<= 1
		if f.BGRA[y*f.Stride+(bit*bw+bw/2)*4+1] > 128 {
			n |= 1
		}
	}
	return n
}

type got struct {
	index int
	pts   time.Duration
	w, h  int
}

// collect reads the frames of path within r and checks each frame's layout.
func collect(t *testing.T, m Media, path string, r Range, maxW int) []got {
	t.Helper()
	var out []got
	err := m.Frames(context.Background(), path, r, maxW, func(f Frame) error {
		if f.Stride < 4*f.W || len(f.BGRA) != f.Stride*f.H {
			return fmt.Errorf("frame %dx%d has stride %d and %d bytes", f.W, f.H, f.Stride, len(f.BGRA))
		}
		// The rightmost pixel of the last row must read as the gray body, proving rows are addressed by Stride.
		if px := f.BGRA[(f.H-1)*f.Stride+(f.W-1)*4:]; px[1] < 100 || px[1] > 156 || px[3] != 255 {
			return fmt.Errorf("last pixel is %v, want mid-gray", px[:4])
		}
		out = append(out, got{readIndex(f), f.PTS, f.W, f.H})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// checkRun checks that frames are first..last in order with strictly increasing PTS, the first at PTS 0.
func checkRun(t *testing.T, frames []got, first, last int) {
	t.Helper()
	if len(frames) != last-first+1 {
		t.Fatalf("got %d frames, want %d (%d..%d)", len(frames), last-first+1, first, last)
	}
	for i, f := range frames {
		if f.index != first+i {
			t.Fatalf("frame %d has index %d, want %d", i, f.index, first+i)
		}
		if i == 0 && f.pts != 0 {
			t.Fatalf("first frame PTS %v, want 0", f.pts)
		}
		if i > 0 && f.pts <= frames[i-1].pts {
			t.Fatalf("PTS not increasing at %d: %v after %v", i, f.pts, frames[i-1].pts)
		}
	}
}

// A 650 px wide video decodes with rows padded past 4*650 bytes (M0 measured bytesPerRow 2624).
func TestCFR(t *testing.T) {
	m := New()
	path := synth(t, 650, 360, cfr(120, 30), 4*time.Second, 30)

	info, err := m.Probe(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 650 || info.Height != 360 || info.Duration != 4*time.Second || info.FPS < 29.9 || info.FPS > 30.1 {
		t.Fatalf("Probe = %+v", info)
	}

	t.Run("whole", func(t *testing.T) {
		frames := collect(t, m, path, Range{}, 0)
		checkRun(t, frames, 0, 119)
		for i, f := range frames {
			if want := time.Duration(i) * time.Second / 30; (f.pts - want).Abs() > 2*time.Millisecond {
				t.Fatalf("frame %d PTS %v, want %v", i, f.pts, want)
			}
		}
	})
	t.Run("range on frame boundaries", func(t *testing.T) {
		frames := collect(t, m, path, Range{1500 * time.Millisecond, 3200 * time.Millisecond}, 0)
		checkRun(t, frames, 45, 95)
	})
	t.Run("range inside a frame", func(t *testing.T) {
		// Frame 45 shows from 1.5 s to 1.533 s, so it is the one showing at 1.51 s.
		frames := collect(t, m, path, Range{1510 * time.Millisecond, 2 * time.Second}, 0)
		checkRun(t, frames, 45, 59)
		if want := 1533333333*time.Nanosecond - 1510*time.Millisecond; (frames[1].pts - want).Abs() > 2*time.Millisecond {
			t.Fatalf("second frame PTS %v, want %v", frames[1].pts, want)
		}
	})
	t.Run("scaled", func(t *testing.T) {
		frames := collect(t, m, path, Range{0, time.Second}, 320)
		checkRun(t, frames, 0, 29)
		if f := frames[0]; f.w != 320 || f.h != 177 {
			t.Fatalf("scaled frame is %dx%d, want 320x177", f.w, f.h)
		}
	})
	t.Run("not scaled up", func(t *testing.T) {
		if f := collect(t, m, path, Range{0, 100 * time.Millisecond}, 1000); f[0].w != 650 {
			t.Fatalf("frame width %d, want 650", f[0].w)
		}
	})
	t.Run("callback error stops", func(t *testing.T) {
		stop := errors.New("stop")
		n := 0
		err := m.Frames(context.Background(), path, Range{}, 0, func(Frame) error {
			if n++; n == 3 {
				return stop
			}
			return nil
		})
		if !errors.Is(err, stop) || n != 3 {
			t.Fatalf("Frames = %v after %d frames, want stop after 3", err, n)
		}
	})
	t.Run("cancel stops", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		n := 0
		err := m.Frames(ctx, path, Range{}, 0, func(Frame) error {
			if n++; n == 5 {
				cancel()
			}
			return nil
		})
		if !errors.Is(err, context.Canceled) || n != 5 {
			t.Fatalf("Frames = %v after %d frames, want context.Canceled after 5", err, n)
		}
	})

	t.Run("trim", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "cut.mp4")
		if err := m.Trim(context.Background(), path, out, Range{1500 * time.Millisecond, 3200 * time.Millisecond}); err != nil {
			t.Fatal(err)
		}
		cut, err := m.Probe(out)
		if err != nil {
			t.Fatal(err)
		}
		if cut.Duration != 1700*time.Millisecond || cut.Width != 650 || cut.Height != 360 {
			t.Fatalf("trimmed Probe = %+v", cut)
		}
		checkRun(t, collect(t, m, out, Range{}, 0), 45, 95)
		if entries, _ := os.ReadDir(filepath.Dir(out)); len(entries) != 1 {
			t.Fatalf("trim left %d files beside its output, want only the output", len(entries))
		}
		if err := m.Trim(context.Background(), path, out, Range{0, time.Second}); !errors.Is(err, fs.ErrExist) {
			t.Fatalf("Trim onto an existing file = %v, want fs.ErrExist", err)
		}
	})
	t.Run("trim to end", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "tail.mp4")
		if err := m.Trim(context.Background(), path, out, Range{Start: 3 * time.Second}); err != nil {
			t.Fatal(err)
		}
		checkRun(t, collect(t, m, out, Range{}, 0), 90, 119)
	})
	t.Run("trim cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		dir := t.TempDir()
		if err := m.Trim(ctx, path, filepath.Join(dir, "cut.mp4"), Range{0, time.Second}); !errors.Is(err, context.Canceled) {
			t.Fatalf("Trim = %v, want context.Canceled", err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("cancelled trim left %d files", len(entries))
		}
		// Cancelled right after Trim's up-front check, so the cancel lands while the export is in flight and goes through cancelExport.
		ctx, cancel = context.WithCancel(context.Background())
		defer cancel()
		if err := m.Trim(&cancelOnFirstCheck{Context: ctx, cancel: cancel}, path, filepath.Join(dir, "cut.mp4"), Range{0, 3 * time.Second}); !errors.Is(err, context.Canceled) {
			t.Fatalf("Trim cancelled in flight = %v, want context.Canceled", err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("trim cancelled in flight left %d files", len(entries))
		}
	})
	t.Run("frames empty range", func(t *testing.T) {
		n := 0
		if err := m.Frames(context.Background(), path, Range{5 * time.Second, 0}, 0, func(Frame) error { n++; return nil }); err != nil || n != 0 {
			t.Fatalf("Frames past the end = %v after %d frames, want nil after 0", err, n)
		}
	})
	t.Run("trim empty range", func(t *testing.T) {
		dir := t.TempDir()
		if err := m.Trim(context.Background(), path, filepath.Join(dir, "cut.mp4"), Range{5 * time.Second, 0}); err == nil {
			t.Fatal("Trim past the end succeeded")
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("failed trim left %d files", len(entries))
		}
	})
}

// Screen recordings are variable frame rate: a frame stays on screen until the next changes it.
func TestVFR(t *testing.T) {
	m := New()
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	path := synth(t, 320, 180, []time.Duration{0, ms(100), ms(500), ms(550), ms(1200), ms(2000)}, ms(2500), 60)

	info, err := m.Probe(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Duration != ms(2500) {
		t.Fatalf("Probe duration %v, want 2.5s", info.Duration)
	}

	for _, c := range []struct {
		r     Range
		index []int
		pts   []time.Duration
	}{
		{Range{}, []int{0, 1, 2, 3, 4, 5}, []time.Duration{0, ms(100), ms(500), ms(550), ms(1200), ms(2000)}},
		// Frame 1 has shown since 0.1 s, so it is the frame at 0.3 s.
		{Range{ms(300), ms(1000)}, []int{1, 2, 3}, []time.Duration{0, ms(200), ms(250)}},
		{Range{ms(500), ms(600)}, []int{2, 3}, []time.Duration{0, ms(50)}},
		// Only frame 5 shows after 2 s.
		{Range{ms(2200), 0}, []int{5}, []time.Duration{0}},
	} {
		frames := collect(t, m, path, c.r, 0)
		if len(frames) != len(c.index) {
			t.Fatalf("%v: got %d frames %+v, want indices %v", c.r, len(frames), frames, c.index)
		}
		for i, f := range frames {
			if f.index != c.index[i] || (f.pts-c.pts[i]).Abs() > 2*time.Millisecond {
				t.Fatalf("%v: frame %d is index %d at %v, want %d at %v", c.r, i, f.index, f.pts, c.index[i], c.pts[i])
			}
		}
	}
}

// quadrantGrays are the gray levels paintQuadrants gives the quarters of a frame, from the top-left in reading order.
var quadrantGrays = [4]byte{0, 255, 64, 192}

// paintQuadrants fills each quarter of a frame with its gray from quadrantGrays.
func paintQuadrants(buf []byte, w, h, stride, _ int) {
	for y := range h {
		row := buf[y*stride:]
		for x := range w {
			q := 0
			if x >= w/2 {
				q++
			}
			if y >= h/2 {
				q += 2
			}
			v := quadrantGrays[q]
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = v, v, v, 255
		}
	}
}

// grayAt returns the green level of f at (x, y).
func grayAt(f Frame, x, y int) byte { return f.BGRA[y*f.Stride+x*4+1] }

// Render trims and zooms in one pass to a constant frame rate MP4: frames shown from 1 s of the source on are its bottom-right quarter, scaled up.
func TestRender(t *testing.T) {
	m := New()
	path := synthWith(t, 640, 360, cfr(120, 30), 4*time.Second, 30, paintQuadrants)
	r := Range{500 * time.Millisecond, 3 * time.Second}
	view := func(t time.Duration) geom.Rect {
		if t < time.Second {
			return geom.Rect{W: 1, H: 1}
		}
		return geom.Rect{X: 0.5, Y: 0.5, W: 0.5, H: 0.5}
	}
	out := filepath.Join(t.TempDir(), "zoom.mp4")
	var progress []float64
	if err := m.Render(context.Background(), path, out, r, view, 30, func(p float64) { progress = append(progress, p) }); err != nil {
		t.Fatal(err)
	}
	if len(progress) == 0 || progress[len(progress)-1] != 1 {
		t.Fatalf("progress %v, want it to end at 1", progress)
	}
	for i := 1; i < len(progress); i++ {
		if progress[i] <= progress[i-1] {
			t.Fatalf("progress %v does not increase", progress)
		}
	}
	info, err := m.Probe(out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 640 || info.Height != 360 || (info.Duration-2500*time.Millisecond).Abs() > 40*time.Millisecond || info.FPS < 29.5 || info.FPS > 30.5 {
		t.Fatalf("rendered Probe = %+v, want 640x360, 2.5 s at 30 fps", info)
	}
	near := func(a, b byte) bool { return int(a)-int(b) <= 24 && int(b)-int(a) <= 24 }
	n := 0
	err = m.Frames(context.Background(), out, Range{}, 0, func(f Frame) error {
		n++
		tl, br := grayAt(f, f.W/4, f.H/4), grayAt(f, 3*f.W/4, 3*f.H/4)
		switch {
		case f.PTS < 400*time.Millisecond:
			if !near(tl, quadrantGrays[0]) || !near(br, quadrantGrays[3]) {
				return fmt.Errorf("frame at %v before the zoom shows %d and %d, want the whole frame", f.PTS, tl, br)
			}
		case f.PTS > 600*time.Millisecond:
			if !near(tl, quadrantGrays[3]) || !near(br, quadrantGrays[3]) {
				return fmt.Errorf("frame at %v in the zoom shows %d and %d, want the bottom-right quarter", f.PTS, tl, br)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 74 || n > 76 {
		t.Fatalf("rendered %d frames, want 75", n)
	}
	if entries, _ := os.ReadDir(filepath.Dir(out)); len(entries) != 1 {
		t.Fatalf("render left %d files beside its output, want only the output", len(entries))
	}
	if err := m.Render(context.Background(), path, out, r, view, 30, nil); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("Render onto an existing file = %v, want fs.ErrExist", err)
	}

	t.Run("cancelled", func(t *testing.T) {
		dir := t.TempDir()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if err := m.Render(&cancelOnFirstCheck{Context: ctx, cancel: cancel}, path, filepath.Join(dir, "zoom.mp4"), Range{}, view, 30, nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("Render cancelled in flight = %v, want context.Canceled", err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("cancelled render left %d files", len(entries))
		}
	})
}

func TestMissingFile(t *testing.T) {
	m := New()
	missing := filepath.Join(t.TempDir(), "none.mp4")
	if _, err := m.Probe(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Probe = %v, want fs.ErrNotExist", err)
	}
	if err := m.Frames(context.Background(), missing, Range{}, 0, func(Frame) error { return nil }); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Frames = %v, want fs.ErrNotExist", err)
	}
	if err := m.Trim(context.Background(), missing, filepath.Join(filepath.Dir(missing), "cut.mp4"), Range{}); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Trim = %v, want fs.ErrNotExist", err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(missing)); len(entries) != 0 {
		t.Fatalf("failed trim left %d files", len(entries))
	}
}

// cancelOnFirstCheck is a context that is cancelled just after its first Err call returns, which lets a test cancel an operation after its up-front check but before it waits on Done.
type cancelOnFirstCheck struct {
	context.Context
	cancel context.CancelFunc
	once   sync.Once
}

func (c *cancelOnFirstCheck) Err() error {
	err := c.Context.Err()
	c.once.Do(c.cancel)
	return err
}
