//go:build integration && (windows || linux)

package media

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/ffsink"
)

// These tests read and write through the real FFmpeg libraries: NSGO_MEDIA_FFMPEG names the directory holding them, as CI sets it.

const (
	srcFPS     = 30
	srcSeconds = 3
	srcW, srcH = 640, 360
)

// level is the gray level of the lower-right part of source frame i; the upper-left quarter is always red, so a zoom into it shows only red.
func level(i int) byte { return byte(40 + 2*i) }

// writeSource records a three-second source through ffsink, as the recorders of Windows and Linux do, and returns its path and the number of frames written, which is one more than 90 when stopping on the wall clock lands in the next tick.
func writeSource(t *testing.T, dir string) (string, int) {
	t.Helper()
	path := filepath.Join(dir, "src.mp4")
	s, err := ffsink.Open(ffsink.Config{Path: path, W: srcW, H: srcH, FPS: srcFPS})
	if err != nil {
		t.Fatal(err)
	}
	px := make([]byte, srcW*srcH*4)
	start := time.Now()
	for i := range srcFPS * srcSeconds {
		for y := range srcH {
			for x := range srcW {
				o := 4 * (y*srcW + x)
				if x < srcW/2 && y < srcH/2 {
					px[o], px[o+1], px[o+2], px[o+3] = 0, 0, 220, 255
				} else {
					v := level(i)
					px[o], px[o+1], px[o+2], px[o+3] = v, v, v, 255
				}
			}
		}
		if err := s.Push(px, srcW, srcH, srcW*4, ffsink.BGRA, time.Duration(i)*time.Second/srcFPS); err != nil {
			t.Fatal(err)
		}
		// Keep pace with the encoder so no frame is dropped: wall time stands in for the capture clock.
		if wait := start.Add(time.Duration(i+1) * time.Second / srcFPS).Sub(time.Now()); wait > 0 {
			time.Sleep(wait)
		}
	}
	st, err := s.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("source: %+v", st)
	return path, int(st.Frames)
}

func near(got, want byte) bool { return int(got) >= int(want)-12 && int(got) <= int(want)+12 }

func TestFFmpegMedia(t *testing.T) {
	dir := t.TempDir()
	src, frames := writeSource(t, dir)
	m := New()
	ctx := context.Background()

	info, err := m.Probe(src)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != srcW || info.Height != srcH || info.FPS < 29.9 || info.FPS > 30.1 {
		t.Errorf("Probe = %+v", info)
	}
	if d := info.Duration - time.Duration(frames)*time.Second/srcFPS; d < -time.Second/srcFPS || d > time.Second/srcFPS {
		t.Errorf("duration %v", info.Duration)
	}

	t.Run("Frames", func(t *testing.T) {
		var n int
		last := time.Duration(-1)
		err := m.Frames(ctx, src, Range{}, 320, func(f Frame) error {
			if f.W != 320 || f.H != 180 || f.Stride < 4*f.W || len(f.BGRA) < f.Stride*f.H {
				t.Fatalf("frame %d×%d stride %d, %d bytes", f.W, f.H, f.Stride, len(f.BGRA))
			}
			if f.PTS <= last {
				t.Fatalf("frame at %v after %v", f.PTS, last)
			}
			last = f.PTS
			n++
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		// A frame or so may straddle the encoder's priming; nearly all must come through.
		if n < frames-2 || n > frames {
			t.Errorf("%d frames, want %d", n, frames)
		}
	})

	t.Run("Trim", func(t *testing.T) {
		out := filepath.Join(dir, "trim.mp4")
		if err := m.Trim(ctx, src, out, Range{Start: time.Second, End: 2 * time.Second}); err != nil {
			t.Fatal(err)
		}
		got, err := m.Probe(out)
		if err != nil {
			t.Fatal(err)
		}
		if d := got.Duration - time.Second; d < -time.Second/srcFPS || d > time.Second/srcFPS {
			t.Errorf("trimmed duration %v", got.Duration)
		}
		first := true
		err = m.Frames(ctx, out, Range{}, 0, func(f Frame) error {
			if first {
				// The lower-right gray of source frame 30, in BGRA.
				px := f.BGRA[f.Stride*(3*f.H/4)+4*(3*f.W/4):]
				if !near(px[1], level(srcFPS)) {
					t.Errorf("first trimmed frame has gray %d, want about %d", px[1], level(srcFPS))
				}
				first = false
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Trim(ctx, src, out, Range{}); !errors.Is(err, fs.ErrExist) {
			t.Errorf("Trim onto an existing file: %v", err)
		}
	})

	t.Run("Render", func(t *testing.T) {
		out := filepath.Join(dir, "zoom.mp4")
		var progress []float64
		view := func(time.Duration) geom.Rect { return geom.Rect{W: 0.5, H: 0.5} }
		if err := m.Render(ctx, src, out, Range{End: time.Second}, view, 30, func(p float64) { progress = append(progress, p) }); err != nil {
			t.Fatal(err)
		}
		if len(progress) == 0 || progress[len(progress)-1] != 1 {
			t.Errorf("progress %v, want it to end at 1", progress)
		}
		for i := 1; i < len(progress); i++ {
			if progress[i] < progress[i-1] {
				t.Errorf("progress went back: %v", progress)
				break
			}
		}
		got, err := m.Probe(out)
		if err != nil {
			t.Fatal(err)
		}
		if got.Width != srcW || got.Height != srcH {
			t.Errorf("rendered size %d×%d", got.Width, got.Height)
		}
		err = m.Frames(ctx, out, Range{}, 0, func(f Frame) error {
			// The view shows only the red quarter, scaled to fill the frame.
			px := f.BGRA[f.Stride*(3*f.H/4)+4*(3*f.W/4):]
			if !near(px[2], 220) || px[1] > 24 {
				t.Fatalf("rendered pixel at %v is %v, want red", f.PTS, px[:4])
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Cancel", func(t *testing.T) {
		out := filepath.Join(dir, "cancelled.mp4")
		cctx, cancel := context.WithCancel(ctx)
		err := m.Render(cctx, src, out, Range{}, nil, 30, func(p float64) {
			if p > 0.2 {
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("cancelled Render: %v", err)
		}
		if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("cancelled Render left %s: %v", out, err)
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if name := e.Name(); name[0] == '.' {
				t.Errorf("a temporary file is left: %s", name)
			}
		}
	})
}
