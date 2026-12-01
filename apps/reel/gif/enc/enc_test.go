package enc

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"math/rand/v2"
	"strings"
	"testing"
)

// testPalette returns n opaque colors, the last one transparent when transparent is set.
func testPalette(n int, transparent bool) color.Palette {
	p := make(color.Palette, n)
	for i := range p {
		p[i] = color.RGBA{uint8(i * 7), uint8(i * 13), uint8(255 - i), 0xff}
	}
	if transparent {
		p[n-1] = color.RGBA{}
	}
	return p
}

// testFrames returns a full first frame and then frames over random parts of the canvas, some of them sub-images whose stride is wider than they are.
func testFrames(rng *rand.Rand, w, h, n int, pal color.Palette) []Frame {
	frames := make([]Frame, n)
	for i := range frames {
		r := image.Rect(0, 0, w, h)
		if i > 0 {
			x0, y0 := rng.IntN(w), rng.IntN(h)
			r = image.Rect(x0, y0, x0+1+rng.IntN(w-x0), y0+1+rng.IntN(h-y0))
		}
		var pm *image.Paletted
		if i%3 == 2 {
			big := image.NewPaletted(image.Rect(0, 0, w, h), pal)
			pm = big.SubImage(r).(*image.Paletted)
		} else {
			pm = image.NewPaletted(r, pal)
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				// Runs of one index, as in screen content, with some noise.
				v := uint8((x/5 + y/3 + i) % len(pal))
				if rng.IntN(10) == 0 {
					v = uint8(rng.IntN(len(pal)))
				}
				pm.SetColorIndex(x, y, v)
			}
		}
		frames[i] = Frame{Image: pm, Delay: rng.IntN(300), Disposal: DisposalNone}
	}
	return frames
}

func encode(t testing.TB, o Options, frames []Frame) []byte {
	t.Helper()
	var buf bytes.Buffer
	e, err := Begin(&buf, o)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range frames {
		if err := e.WriteFrame(f); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRoundTrip(t *testing.T) {
	for _, n := range []int{1, 2, 3, 17, 255, 256} {
		pal := testPalette(n, n > 1)
		frames := testFrames(rand.New(rand.NewPCG(1, uint64(n))), 97, 61, 12, pal)
		data := encode(t, Options{Width: 97, Height: 61, Palette: pal, Workers: 4}, frames)
		g, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%d colors: %v", n, err)
		}
		if g.Config.Width != 97 || g.Config.Height != 61 || g.LoopCount != 0 {
			t.Fatalf("%d colors: config %dx%d loop %d", n, g.Config.Width, g.Config.Height, g.LoopCount)
		}
		if len(g.Image) != len(frames) {
			t.Fatalf("%d colors: %d frames, want %d", n, len(g.Image), len(frames))
		}
		for i, f := range frames {
			got := g.Image[i]
			if got.Bounds() != f.Image.Bounds() {
				t.Fatalf("%d colors, frame %d: bounds %v, want %v", n, i, got.Bounds(), f.Image.Bounds())
			}
			if g.Delay[i] != f.Delay || g.Disposal[i] != f.Disposal {
				t.Fatalf("%d colors, frame %d: delay %d disposal %d, want %d %d", n, i, g.Delay[i], g.Disposal[i], f.Delay, f.Disposal)
			}
			b := f.Image.Bounds()
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					if a, w := got.ColorIndexAt(x, y), f.Image.ColorIndexAt(x, y); a != w {
						t.Fatalf("%d colors, frame %d: pixel (%d,%d) = %d, want %d", n, i, x, y, a, w)
					}
				}
			}
			for j, c := range got.Palette[:n] {
				wr, wg, wb, wa := pal[j].RGBA()
				r, g, b, a := c.RGBA()
				if r != wr || g != wg || b != wb || (a == 0) != (wa == 0) {
					t.Fatalf("%d colors, frame %d: palette %d = %v, want %v", n, i, j, c, pal[j])
				}
			}
		}
	}
}

// TestMatchesStdlib checks that the fork writes what image/gif's EncodeAll writes for the same frames.
func TestMatchesStdlib(t *testing.T) {
	pal := testPalette(200, true)
	frames := testFrames(rand.New(rand.NewPCG(2, 2)), 160, 90, 20, pal)
	g := &gif.GIF{Config: image.Config{ColorModel: pal, Width: 160, Height: 90}}
	for _, f := range frames {
		g.Image = append(g.Image, f.Image)
		g.Delay = append(g.Delay, f.Delay)
		g.Disposal = append(g.Disposal, f.Disposal)
	}
	var want bytes.Buffer
	if err := gif.EncodeAll(&want, g); err != nil {
		t.Fatal(err)
	}
	for _, workers := range []int{1, 4} {
		got := encode(t, Options{Width: 160, Height: 90, Palette: pal, Workers: workers}, frames)
		if !bytes.Equal(got, want.Bytes()) {
			t.Fatalf("workers %d: output differs from image/gif (%d vs %d bytes)", workers, len(got), want.Len())
		}
	}
}

func TestParallelMatchesSerial(t *testing.T) {
	pal := testPalette(256, true)
	frames := testFrames(rand.New(rand.NewPCG(3, 3)), 320, 200, 40, pal)
	serial := encode(t, Options{Width: 320, Height: 200, Palette: pal, Workers: 1}, frames)
	for _, workers := range []int{0, 2, 3, 8, 64} {
		if got := encode(t, Options{Width: 320, Height: 200, Palette: pal, Workers: workers}, frames); !bytes.Equal(got, serial) {
			t.Fatalf("workers %d: output differs from the serial encoder", workers)
		}
	}
}

func TestLoopCount(t *testing.T) {
	pal := testPalette(4, false)
	frames := testFrames(rand.New(rand.NewPCG(4, 4)), 8, 8, 2, pal)
	for _, loop := range []int{0, 3, -1} {
		g, err := gif.DecodeAll(bytes.NewReader(encode(t, Options{Width: 8, Height: 8, Palette: pal, LoopCount: loop}, frames)))
		if err != nil {
			t.Fatal(err)
		}
		if g.LoopCount != loop {
			t.Fatalf("loop count %d, want %d", g.LoopCount, loop)
		}
	}
}

func TestBeginErrors(t *testing.T) {
	for _, o := range []Options{
		{Width: 0, Height: 1, Palette: testPalette(2, false)},
		{Width: 1 << 16, Height: 1, Palette: testPalette(2, false)},
		{Width: 1, Height: 1},
		{Width: 1, Height: 1, Palette: make(color.Palette, 257)},
		{Width: 1, Height: 1, Palette: color.Palette{nil}},
	} {
		if _, err := Begin(&bytes.Buffer{}, o); err == nil {
			t.Fatalf("Begin(%dx%d, %d colors) succeeded", o.Width, o.Height, len(o.Palette))
		}
	}
}

func TestWriteFrameErrors(t *testing.T) {
	pal := testPalette(4, false)
	for name, f := range map[string]Frame{
		"no image":      {},
		"out of canvas": {Image: image.NewPaletted(image.Rect(5, 5, 11, 9), pal)},
		"empty":         {Image: image.NewPaletted(image.Rect(2, 2, 2, 5), pal)},
		"delay":         {Image: image.NewPaletted(image.Rect(0, 0, 2, 2), pal), Delay: MaxDelay + 1},
		"disposal":      {Image: image.NewPaletted(image.Rect(0, 0, 2, 2), pal), Disposal: 4},
	} {
		e, err := Begin(&bytes.Buffer{}, Options{Width: 10, Height: 10, Palette: pal})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.WriteFrame(f); err == nil {
			t.Fatalf("%s: WriteFrame succeeded", name)
		}
	}
}

// TestIndexOutOfRange checks that an index the code size cannot hold fails the encoder instead of truncating the frame.
func TestIndexOutOfRange(t *testing.T) {
	pal := testPalette(4, false)
	for _, workers := range []int{1, 2} {
		e, err := Begin(&bytes.Buffer{}, Options{Width: 4, Height: 4, Palette: pal, Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		pm := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
		pm.Pix[5] = 9
		err = e.WriteFrame(Frame{Image: pm})
		if cerr := e.Close(); err == nil {
			err = cerr
		}
		if err == nil || !strings.HasPrefix(err.Error(), "gif: ") {
			t.Fatalf("workers %d: error %v, want an LZW error", workers, err)
		}
	}
}

type failWriter struct{ n int }

var errFull = errors.New("full")

func (w *failWriter) Write(p []byte) (int, error) {
	if w.n < len(p) {
		return 0, errFull
	}
	w.n -= len(p)
	return len(p), nil
}

func TestWriterError(t *testing.T) {
	pal := testPalette(16, true)
	frames := testFrames(rand.New(rand.NewPCG(5, 5)), 200, 200, 10, pal)
	e, err := Begin(&failWriter{n: 5000}, Options{Width: 200, Height: 200, Palette: pal, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range frames {
		if err = e.WriteFrame(f); err != nil {
			break
		}
	}
	if cerr := e.Close(); err == nil {
		err = cerr
	}
	if !errors.Is(err, errFull) {
		t.Fatalf("error %v, want %v", err, errFull)
	}
}
