package media

import (
	"context"
	"errors"
	"image"
	"image/color"
	"slices"
	"testing"
	"time"
)

// fakePictures is a file whose pictures start at the given times, each a 1×1 picture whose red is its index.
type fakePictures struct {
	starts []time.Duration
	calls  int
}

func (f *fakePictures) Frame(t time.Duration) (image.Image, time.Duration, error) {
	f.calls++
	i := 0
	for j, s := range f.starts {
		if s <= t {
			i = j
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Pix[0] = byte(i)
	return img, f.starts[i], nil
}

func ms(v ...int) []time.Duration {
	out := make([]time.Duration, len(v))
	for i, x := range v {
		out[i] = time.Duration(x) * time.Millisecond
	}
	return out
}

func TestWalk(t *testing.T) {
	for _, c := range []struct {
		name    string
		starts  []time.Duration
		r       Range
		step    time.Duration
		indices []byte
		pts     []time.Duration
	}{
		{"constant rate", ms(0, 100, 200, 300, 400), Range{0, 500 * time.Millisecond}, 100 * time.Millisecond,
			[]byte{0, 1, 2, 3, 4}, ms(0, 100, 200, 300, 400)},
		// The picture showing at the range's start comes first at 0; the one starting at its end is left out.
		{"inside", ms(0, 100, 200, 300, 400), Range{150 * time.Millisecond, 400 * time.Millisecond}, 100 * time.Millisecond,
			[]byte{1, 2, 3}, ms(0, 50, 150)},
		// A gap longer than the step: the picture is asked for again until the next one starts.
		{"gap", ms(0, 100, 600), Range{0, 700 * time.Millisecond}, 100 * time.Millisecond,
			[]byte{0, 1, 2}, ms(0, 100, 600)},
		{"empty range", ms(0, 100), Range{100 * time.Millisecond, 100 * time.Millisecond}, 100 * time.Millisecond, nil, nil},
	} {
		p := &fakePictures{starts: c.starts}
		var idx []byte
		var pts []time.Duration
		err := walk(context.Background(), p, c.r, c.step, func(img image.Image, at time.Duration) error {
			idx = append(idx, img.(*image.RGBA).Pix[0])
			pts = append(pts, at)
			return nil
		})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if !slices.Equal(idx, c.indices) || !slices.Equal(pts, c.pts) {
			t.Errorf("%s: pictures %v at %v, want %v at %v", c.name, idx, pts, c.indices, c.pts)
		}
		if p.calls > 20 {
			t.Errorf("%s: %d calls to Frame", c.name, p.calls)
		}
	}
}

func TestWalkStops(t *testing.T) {
	p := &fakePictures{starts: ms(0, 100, 200)}
	stop := errors.New("stop")
	n := 0
	err := walk(context.Background(), p, Range{0, 300 * time.Millisecond}, 100*time.Millisecond, func(image.Image, time.Duration) error {
		n++
		return stop
	})
	if !errors.Is(err, stop) || n != 1 {
		t.Errorf("err %v after %d frames, want stop after 1", err, n)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := walk(ctx, p, Range{0, 300 * time.Millisecond}, 100*time.Millisecond, func(image.Image, time.Duration) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled walk: %v", err)
	}
}

func TestFrameMath(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		fps  int
		want int
	}{
		{0, 30, 0},
		{time.Second, 30, 30},
		{time.Second + time.Nanosecond, 30, 31},
		{3 * time.Second, 60, 180},
		{10 * time.Millisecond, 30, 1},
		{time.Second, 0, 0},
	} {
		if got := frameCount(c.d, c.fps); got != c.want {
			t.Errorf("frameCount(%v, %d) = %d, want %d", c.d, c.fps, got, c.want)
		}
	}
	if got := frameTime(45, 30); got != 1500*time.Millisecond {
		t.Errorf("frameTime(45, 30) = %v", got)
	}
	for fps, want := range map[float64]int{0: 30, -1: 30, 29.97: 30, 59.94: 60, 0.2: 1, 1000: 240} {
		if got := trimRate(fps); got != want {
			t.Errorf("trimRate(%v) = %d, want %d", fps, got, want)
		}
	}
	if got := stepOf(0); got != time.Second/30 {
		t.Errorf("stepOf(0) = %v", got)
	}
	if got := stepOf(50); got != 20*time.Millisecond {
		t.Errorf("stepOf(50) = %v", got)
	}
}

func TestScaledSize(t *testing.T) {
	for _, c := range []struct{ w, h, maxW, ww, wh int }{
		{1920, 1080, 0, 1920, 1080},
		{1920, 1080, 1920, 1920, 1080},
		{1920, 1080, 4000, 1920, 1080},
		{1920, 1080, 640, 640, 360},
		{1000, 1, 10, 10, 1},
	} {
		if w, h := scaledSize(c.w, c.h, c.maxW); w != c.ww || h != c.wh {
			t.Errorf("scaledSize(%d, %d, %d) = %d×%d, want %d×%d", c.w, c.h, c.maxW, w, h, c.ww, c.wh)
		}
	}
}

func TestConverter(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 4 {
			src.SetRGBA(x, y, color.RGBA{10, 20, 30, 255})
		}
	}
	var c converter
	f := c.frame(src, time.Second, 0)
	if f.W != 4 || f.H != 2 || f.Stride != 16 || len(f.BGRA) != 32 || f.PTS != time.Second {
		t.Fatalf("frame %d×%d stride %d, %d bytes, at %v", f.W, f.H, f.Stride, len(f.BGRA), f.PTS)
	}
	if got := [4]byte(f.BGRA); got != [4]byte{30, 20, 10, 255} {
		t.Errorf("first pixel %v, want BGRA 30 20 10 255", got)
	}

	src2 := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for i := 0; i < len(src2.Pix); i += 4 {
		copy(src2.Pix[i:], []byte{10, 20, 30, 255})
	}
	f = c.frame(src2, 0, 2)
	if f.W != 2 || f.H != 1 || len(f.BGRA) != 8 {
		t.Fatalf("scaled frame %d×%d, %d bytes", f.W, f.H, len(f.BGRA))
	}
	if got := [4]byte(f.BGRA); got != [4]byte{30, 20, 10, 255} {
		t.Errorf("scaled first pixel %v", got)
	}

	// A picture with alpha, as mediafile gives for ProRes 4444, is composited first.
	n := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	n.Pix = []byte{200, 100, 0, 255}
	f = c.frame(n, 0, 0)
	if got := [4]byte(f.BGRA); got != [4]byte{0, 100, 200, 255} {
		t.Errorf("NRGBA pixel %v", got)
	}
}
