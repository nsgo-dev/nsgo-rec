package export

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/gif/enc"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
)

// imageMedia is a media.Media whose frames are given images shown from given times. It ignores maxW, so the exporter scales.
type imageMedia struct {
	d      time.Duration
	pts    []time.Duration
	frames []*image.RGBA
	// maxW records the maxW of each Frames call.
	maxW []int
}

func (m *imageMedia) Probe(string) (media.Info, error) {
	b := m.frames[0].Bounds()
	return media.Info{Duration: m.d, Width: b.Dx(), Height: b.Dy(), FPS: 30}, nil
}

func (m *imageMedia) Trim(context.Context, string, string, media.Range) error {
	return errors.ErrUnsupported
}

func (m *imageMedia) Render(context.Context, string, string, media.Range, media.View, int, func(float64)) error {
	return errors.ErrUnsupported
}

func (m *imageMedia) Frames(ctx context.Context, _ string, r media.Range, maxW int, fn func(media.Frame) error) error {
	m.maxW = append(m.maxW, maxW)
	r = r.Clamp(m.d)
	for i, img := range m.frames {
		next := r.End
		if i+1 < len(m.frames) {
			next = m.pts[i+1]
		}
		if m.pts[i] >= r.End || next <= r.Start {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		b := img.Bounds()
		bgra := make([]byte, len(img.Pix))
		for k := 0; k < len(bgra); k += 4 {
			bgra[k], bgra[k+1], bgra[k+2], bgra[k+3] = img.Pix[k+2], img.Pix[k+1], img.Pix[k], 0xff
		}
		if err := fn(media.Frame{PTS: max(m.pts[i]-r.Start, 0), W: b.Dx(), H: b.Dy(), Stride: img.Stride, BGRA: bgra}); err != nil {
			return err
		}
	}
	return nil
}

func filled(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 0xff
	}
	return img
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// master returns the path of a recording file, which mediafake needs to exist.
func master(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rec.mp4")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// run exports and decodes the GIF.
func run(t *testing.T, m media.Media, r media.Range, o Options) *gif.GIF {
	t.Helper()
	var buf bytes.Buffer
	if err := Export(context.Background(), m, master(t), r, o, &buf, nil); err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(&buf)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// composite returns what the GIF shows after each of its frames, all with disposal None.
func composite(t *testing.T, g *gif.GIF) []*image.RGBA {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	var out []*image.RGBA
	for i, pm := range g.Image {
		if g.Disposal[i] != gif.DisposalNone {
			t.Fatalf("frame %d: disposal %d, want None", i, g.Disposal[i])
		}
		b := pm.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, gg, bb, a := pm.At(x, y).RGBA()
				if a == 0 {
					if i == 0 {
						t.Fatalf("first frame has a transparent pixel at (%d,%d)", x, y)
					}
					continue
				}
				canvas.SetRGBA(x, y, color.RGBA{uint8(r >> 8), uint8(gg >> 8), uint8(bb >> 8), 0xff})
			}
		}
		out = append(out, image.NewRGBA(canvas.Bounds()))
		copy(out[len(out)-1].Pix, canvas.Pix)
	}
	return out
}

func sum(delays []int) int {
	n := 0
	for _, d := range delays {
		n += d
	}
	return n
}

// fourColors is a variable frame rate recording of four solid frames.
func fourColors() (*imageMedia, []color.RGBA) {
	colors := []color.RGBA{{200, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 200, 255}, {240, 240, 240, 255}}
	m := &imageMedia{d: 2 * time.Second, pts: []time.Duration{0, 300 * time.Millisecond, 700 * time.Millisecond, 1500 * time.Millisecond}}
	for _, c := range colors {
		m.frames = append(m.frames, filled(40, 30, c))
	}
	return m, colors
}

func TestResampleVFR(t *testing.T) {
	m, colors := fourColors()
	g := run(t, m, media.Range{}, Options{FPS: 10, Scale: 100})
	// At 10 fps the output frames start every 100 ms; each shows the frame showing at its start, and equal neighbours merge.
	want := []int{30, 40, 80, 50}
	if len(g.Delay) != len(want) {
		t.Fatalf("delays %v, want %v", g.Delay, want)
	}
	for i := range want {
		if g.Delay[i] != want[i] {
			t.Fatalf("delays %v, want %v", g.Delay, want)
		}
	}
	for i, c := range composite(t, g) {
		if got := c.RGBAAt(20, 15); got != colors[i] {
			t.Fatalf("frame %d shows %v, want %v", i, got, colors[i])
		}
	}
}

func TestRange(t *testing.T) {
	m, colors := fourColors()
	g := run(t, m, media.Range{Start: 500 * time.Millisecond, End: 1600 * time.Millisecond}, Options{FPS: 10, Scale: 100})
	// The range shows green until 700 ms, blue until 1500 ms and white to its end.
	want := []int{20, 80, 10}
	if len(g.Delay) != len(want) || g.Delay[0] != want[0] || g.Delay[1] != want[1] || g.Delay[2] != want[2] {
		t.Fatalf("delays %v, want %v", g.Delay, want)
	}
	for i, c := range composite(t, g) {
		if got := c.RGBAAt(0, 0); got != colors[i+1] {
			t.Fatalf("frame %d shows %v, want %v", i, got, colors[i+1])
		}
	}
}

// TestDelaysDoNotDrift checks that delays add up to the range at frame rates whose frames are not whole hundredths of a second.
func TestDelaysDoNotDrift(t *testing.T) {
	for _, fps := range []int{7, 15, 24, 30, 50} {
		for _, d := range []time.Duration{3 * time.Second, 2345 * time.Millisecond} {
			m := mediafake.New(32, 24, d, 60)
			g := run(t, m, media.Range{}, Options{FPS: fps, Scale: 100, Tolerance: -1})
			if got, want := sum(g.Delay), int(centis(d)); got != want {
				t.Fatalf("%d fps, %v: delays add up to %d, want %d", fps, d, got, want)
			}
			// Only the last frame may be cut short by the end of the range.
			for i, dl := range g.Delay[:len(g.Delay)-1] {
				if dl < 100/fps {
					t.Fatalf("%d fps, %v: frame %d has delay %d", fps, d, i, dl)
				}
			}
		}
	}
}

func TestStillRecordingIsOneFrame(t *testing.T) {
	m := mediafake.New(64, 48, 10*time.Second, 30)
	m.PTS = []time.Duration{0}
	g := run(t, m, media.Range{}, Options{FPS: 15, Scale: 100})
	if len(g.Image) != 1 || g.Delay[0] != 1000 {
		t.Fatalf("%d frames with delays %v, want one of 1000", len(g.Image), g.Delay)
	}
}

// TestLongDelaySplits checks that a still longer than a GIF delay can hold continues in a one-pixel transparent frame.
func TestLongDelaySplits(t *testing.T) {
	m := mediafake.New(16, 16, 700*time.Second, 30)
	m.PTS = []time.Duration{0}
	g := run(t, m, media.Range{}, Options{FPS: 10, Scale: 100})
	if len(g.Image) != 2 || g.Delay[0] != enc.MaxDelay || g.Delay[1] != 70000-enc.MaxDelay {
		t.Fatalf("delays %v, want %d and %d", g.Delay, enc.MaxDelay, 70000-enc.MaxDelay)
	}
	if b := g.Image[1].Bounds(); b != image.Rect(0, 0, 1, 1) {
		t.Fatalf("carry frame bounds %v", b)
	}
	if _, _, _, a := g.Image[1].At(0, 0).RGBA(); a != 0 {
		t.Fatal("carry frame is not transparent")
	}
}

func TestBoundingBoxAndTransparency(t *testing.T) {
	bg, fg, red := color.RGBA{230, 230, 235, 255}, color.RGBA{20, 20, 25, 255}, color.RGBA{220, 40, 40, 255}
	a := filled(120, 80, bg)
	fill(a, image.Rect(10, 10, 50, 30), fg)
	b := filled(120, 80, bg)
	fill(b, image.Rect(10, 10, 50, 30), fg)
	// Two changes far apart: their box holds unchanged pixels between them.
	fill(b, image.Rect(60, 40, 64, 44), red)
	fill(b, image.Rect(90, 60, 100, 70), fg)
	m := &imageMedia{d: time.Second, pts: []time.Duration{0, 500 * time.Millisecond}, frames: []*image.RGBA{a, b}}
	g := run(t, m, media.Range{}, Options{FPS: 10, Scale: 100})
	if len(g.Image) != 2 {
		t.Fatalf("%d frames, want 2", len(g.Image))
	}
	if b := g.Image[0].Bounds(); b != image.Rect(0, 0, 120, 80) {
		t.Fatalf("first frame bounds %v", b)
	}
	if box := g.Image[1].Bounds(); box != image.Rect(60, 40, 100, 70) {
		t.Fatalf("second frame bounds %v, want the changes' bounding box", box)
	}
	if _, _, _, al := g.Image[1].At(70, 50).RGBA(); al != 0 {
		t.Fatal("an unchanged pixel inside the box is not transparent")
	}
	shown := composite(t, g)
	for _, p := range []image.Point{{0, 0}, {20, 20}, {61, 41}, {95, 65}, {70, 50}} {
		if got, want := shown[1].RGBAAt(p.X, p.Y), b.RGBAAt(p.X, p.Y); got != want {
			t.Fatalf("pixel %v shows %v, want %v", p, got, want)
		}
	}
}

func TestTolerance(t *testing.T) {
	base := filled(60, 40, color.RGBA{100, 120, 140, 255})
	noisy := filled(60, 40, color.RGBA{104, 117, 145, 255})
	m := &imageMedia{d: time.Second, pts: []time.Duration{0, 500 * time.Millisecond}, frames: []*image.RGBA{base, noisy}}
	if g := run(t, m, media.Range{}, Options{FPS: 10, Scale: 100}); len(g.Image) != 1 || g.Delay[0] != 100 {
		t.Fatalf("noise within the tolerance: delays %v, want [100]", g.Delay)
	}
	// Past the tolerance, a pixel changes when it maps to another palette entry.
	changed := filled(60, 40, color.RGBA{100, 120, 140, 255})
	fill(changed, image.Rect(5, 5, 15, 15), color.RGBA{140, 120, 140, 255})
	m.frames[1] = changed
	g := run(t, m, media.Range{}, Options{FPS: 10, Scale: 100})
	if len(g.Image) != 2 || g.Image[1].Bounds() != image.Rect(5, 5, 15, 15) {
		t.Fatalf("change past the tolerance: %d frames, delays %v", len(g.Image), g.Delay)
	}
}

func TestPaletteHasTransparentEntry(t *testing.T) {
	m := mediafake.New(64, 48, 2*time.Second, 60)
	g := run(t, m, media.Range{}, Options{FPS: 15, Scale: 100})
	p := g.Image[0].Palette
	if len(p) > 256 {
		t.Fatalf("palette has %d colors", len(p))
	}
	transparent := 0
	for _, pm := range g.Image {
		for _, c := range pm.Palette {
			if _, _, _, a := c.RGBA(); a == 0 {
				transparent++
				break
			}
		}
	}
	if transparent != len(g.Image) {
		t.Fatalf("%d of %d frames have a transparent entry", transparent, len(g.Image))
	}
}

func TestScale(t *testing.T) {
	for _, tc := range []struct {
		scale, w, h int
	}{{100, 201, 101}, {50, 101, 51}, {25, 50, 25}} {
		// imageMedia leaves scaling to the exporter; mediafake scales to the width it is asked for.
		img := filled(201, 101, color.RGBA{10, 200, 90, 255})
		for _, m := range []media.Media{
			&imageMedia{d: time.Second, pts: []time.Duration{0}, frames: []*image.RGBA{img}},
			mediafake.New(201, 101, time.Second, 30),
		} {
			g := run(t, m, media.Range{}, Options{FPS: 10, Scale: tc.scale})
			if g.Config.Width != tc.w || g.Config.Height != tc.h {
				t.Fatalf("scale %d: %dx%d, want %dx%d", tc.scale, g.Config.Width, g.Config.Height, tc.w, tc.h)
			}
		}
		// Scaled pixels keep their color, red and blue included.
		m := &imageMedia{d: time.Second, pts: []time.Duration{0}, frames: []*image.RGBA{img}}
		g := run(t, m, media.Range{}, Options{FPS: 10, Scale: tc.scale})
		if got := composite(t, g)[0].RGBAAt(tc.w/2, tc.h/2); got != img.RGBAAt(0, 0) {
			t.Fatalf("scale %d: pixel %v, want %v", tc.scale, got, img.RGBAAt(0, 0))
		}
	}
}

func TestPaddedRows(t *testing.T) {
	m := mediafake.New(65, 33, time.Second, 30)
	m.Stride = 4*65 + 24
	g := run(t, m, media.Range{}, Options{FPS: 10, Scale: 100, Tolerance: -1})
	shown := composite(t, g)
	for i, c := range shown {
		// Every pixel of a mediafake frame has one color, so reading the row padding as pixels would leave the far corner different from the origin.
		if got, want := c.RGBAAt(64, 32), c.RGBAAt(0, 0); got != want {
			t.Fatalf("frame %d: corner %v differs from origin %v", i, got, want)
		}
	}
	if got := sum(g.Delay); got != 100 {
		t.Fatalf("delays add up to %d, want 100", got)
	}
}

func TestParallelMatchesSerial(t *testing.T) {
	m := newUIMedia()
	m.d = 3 * time.Second
	var serial, par bytes.Buffer
	if err := Export(context.Background(), m, "", media.Range{}, Options{FPS: 15, Scale: 25, Workers: 1}, &serial, nil); err != nil {
		t.Fatal(err)
	}
	if err := Export(context.Background(), m, "", media.Range{}, Options{FPS: 15, Scale: 25}, &par, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(serial.Bytes(), par.Bytes()) {
		t.Fatalf("parallel output (%d bytes) differs from serial (%d bytes)", par.Len(), serial.Len())
	}
	if _, err := gif.DecodeAll(&par); err != nil {
		t.Fatal(err)
	}
}

func TestOptionsErrors(t *testing.T) {
	m := mediafake.New(10, 10, time.Second, 30)
	for _, o := range []Options{{FPS: 0, Scale: 50}, {FPS: 51, Scale: 50}, {FPS: 10, Scale: 0}, {FPS: 10, Scale: 101}} {
		if err := Export(context.Background(), m, master(t), media.Range{}, o, &bytes.Buffer{}, nil); err == nil {
			t.Fatalf("%+v succeeded", o)
		}
	}
	if err := Export(context.Background(), m, master(t), media.Range{Start: 2 * time.Second}, Options{FPS: 10, Scale: 50}, &bytes.Buffer{}, nil); err == nil {
		t.Fatal("an empty range succeeded")
	}
}

func TestProgress(t *testing.T) {
	m := mediafake.New(64, 48, 3*time.Second, 60)
	var got []float64
	if err := Export(context.Background(), m, master(t), media.Range{}, Options{FPS: 15, Scale: 100}, &bytes.Buffer{}, func(p float64) { got = append(got, p) }); err != nil {
		t.Fatal(err)
	}
	if len(got) < 10 || got[len(got)-1] != 1 {
		t.Fatalf("progress %v, want many steps ending at 1", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i] <= got[i-1] || got[i] > 1 {
			t.Fatalf("progress %v is not strictly increasing within [0, 1]", got)
		}
	}
}

func TestCancel(t *testing.T) {
	m := mediafake.New(64, 48, 3*time.Second, 60)
	ctx, cancel := context.WithCancel(context.Background())
	err := Export(ctx, m, master(t), media.Range{}, Options{FPS: 15, Scale: 100}, &bytes.Buffer{}, func(p float64) {
		if p > 0.5 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v, want context.Canceled", err)
	}
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "rec.gif")
	m := mediafake.New(64, 48, time.Second, 30)
	var got []float64
	progress := func(p float64) {
		if p == 1 {
			if _, err := os.Stat(out); err != nil {
				t.Errorf("progress reached 1 before the GIF was in place: %v", err)
			}
		}
		got = append(got, p)
	}
	if err := WriteFile(context.Background(), m, master(t), media.Range{}, Options{FPS: 15, Scale: 50}, out, progress); err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[len(got)-1] != 1 {
		t.Fatalf("progress %v, want it to end at 1", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i] <= got[i-1] {
			t.Fatalf("progress %v is not strictly increasing", got)
		}
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no Unix permission bits: every writable file reports 0666.
	want := os.FileMode(0o644)
	if runtime.GOOS == "windows" {
		want = 0o666
	}
	if mode := st.Mode().Perm(); mode != want {
		t.Fatalf("GIF mode %v, want %v", mode, want)
	}
	if _, err := gif.DecodeAll(f); err != nil {
		t.Fatal(err)
	}

	failed := filepath.Join(dir, "failed.gif")
	m.Err = errors.New("unreadable")
	if err := WriteFile(context.Background(), m, master(t), media.Range{}, Options{FPS: 15, Scale: 50}, failed, nil); err == nil {
		t.Fatal("WriteFile succeeded with a failing Media")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "rec.gif" {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("directory holds %v, want only rec.gif", names)
	}
}

// quadrants is a still recording of 80×60 pixels whose quarters are red, green, blue and white, from the top-left in reading order.
func quadrants() (*imageMedia, []color.RGBA) {
	colors := []color.RGBA{{200, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 200, 255}, {240, 240, 240, 255}}
	img := image.NewRGBA(image.Rect(0, 0, 80, 60))
	fill(img, image.Rect(0, 0, 40, 30), colors[0])
	fill(img, image.Rect(40, 0, 80, 30), colors[1])
	fill(img, image.Rect(0, 30, 40, 60), colors[2])
	fill(img, image.Rect(40, 30, 80, 60), colors[3])
	return &imageMedia{d: 2 * time.Second, pts: []time.Duration{0}, frames: []*image.RGBA{img}}, colors
}

// A still recording still changes when the view zooms in, and the GIF keeps its size.
func TestViewZoomsStill(t *testing.T) {
	m, colors := quadrants()
	// The bottom-right quarter from 0.5 s of the file; the range starts at 0.2 s, so the zoom shows from 0.3 s of the GIF.
	view := func(t time.Duration) geom.Rect {
		if t < 500*time.Millisecond {
			return geom.Rect{W: 1, H: 1}
		}
		return geom.Rect{X: 0.5, Y: 0.5, W: 0.5, H: 0.5}
	}
	g := run(t, m, media.Range{Start: 200 * time.Millisecond}, Options{FPS: 10, Scale: 50, View: view})
	if g.Config.Width != 40 || g.Config.Height != 30 {
		t.Fatalf("GIF is %dx%d, want 40x30", g.Config.Width, g.Config.Height)
	}
	if want := []int{30, 150}; len(g.Delay) != 2 || g.Delay[0] != want[0] || g.Delay[1] != want[1] {
		t.Fatalf("delays %v, want %v", g.Delay, want)
	}
	frames := composite(t, g)
	if got := frames[0].RGBAAt(5, 5); got != colors[0] {
		t.Fatalf("first frame's top-left shows %v, want %v", got, colors[0])
	}
	for _, p := range []image.Point{{2, 2}, {20, 15}, {39, 29}} {
		if got := frames[1].RGBAAt(p.X, p.Y); got != colors[3] {
			t.Fatalf("zoomed frame at %v shows %v, want the bottom-right quarter's %v", p, got, colors[3])
		}
	}
}

// A view that never moves makes the same frames as no view: a still recording stays one frame.
func TestStillViewIsOneFrame(t *testing.T) {
	m, _ := quadrants()
	whole := func(time.Duration) geom.Rect { return geom.Rect{W: 1, H: 1} }
	for _, v := range []media.View{nil, whole} {
		if g := run(t, m, media.Range{}, Options{FPS: 10, Scale: 100, View: v}); len(g.Image) != 1 {
			t.Fatalf("view %v: %d frames, want 1", v != nil, len(g.Image))
		}
	}
}

// Frames are decoded wide enough for the closest zoom: a GIF a quarter as wide zoomed in twice needs half the width.
func TestViewDecodeWidth(t *testing.T) {
	half := func(time.Duration) geom.Rect { return geom.Rect{X: 0.25, Y: 0.25, W: 0.5, H: 0.5} }
	for _, c := range []struct {
		scale int
		view  media.View
		want  int
	}{
		{25, nil, 20},
		{25, half, 40},
		{50, half, 0},
		{100, nil, 0},
	} {
		m, _ := quadrants()
		run(t, m, media.Range{}, Options{FPS: 10, Scale: c.scale, View: c.view})
		if got := m.maxW[len(m.maxW)-1]; got != c.want {
			t.Errorf("scale %d%%, view %v: decoded at maxW %d, want %d", c.scale, c.view != nil, got, c.want)
		}
	}
}
