// Package export turns part of a recording into an animated GIF.
//
// Recordings are variable frame rate, so Export resamples the decoded frames to a fixed rate by their timestamps and gives each output frame a delay computed from cumulative time in hundredths of a second, which keeps the total exact. All frames share one palette, quantized with median cut from frames sampled evenly over the range, plus a transparent entry. Pixels are mapped to it through an RGB666 lookup table without dithering, so still areas map to the same indices every frame. Each frame is compared with what the GIF already shows: an unchanged frame lengthens the previous one, and a changed one is written as the bounding box of its changes with unchanged pixels transparent.
package export

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ericpauley/go-quantize/quantize"
	"golang.org/x/image/draw"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/gif/enc"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/media"
)

// Defaults for the zero Options fields.
const (
	// DefaultTolerance is how many levels (of 255) a color channel may change before a pixel counts as changed; it hides the noise of the video encoder.
	DefaultTolerance = 6
	// PaletteSamples is how many frames, evenly spaced over the range, the palette is made from.
	PaletteSamples = 32
	// sampleWidth is the width the palette frames are decoded at; colors matter there, not detail.
	sampleWidth = 320
	// MaxFPS is the highest frame rate Export accepts: browsers slow down frames shorter than two hundredths of a second.
	MaxFPS = 50
	// paletteShare is the part of the progress spent on the palette pass.
	paletteShare = 0.15
)

// Options control the GIF.
type Options struct {
	// FPS is the GIF's frame rate, from 1 to MaxFPS.
	FPS int
	// Scale is the GIF's size in percent of the recording's, from 1 to 100.
	Scale int
	// Tolerance is how many levels a color channel may change before a pixel counts as changed; 0 means DefaultTolerance and a negative value compares exactly.
	Tolerance int
	// Workers is how many frames are compressed at once; 0 means one per CPU.
	Workers int
}

// WriteFile writes the part r of the recording at path to out as a GIF, through a temporary file in out's directory that replaces out only when the GIF is complete. progress, when not nil, gets values from 0 to 1 on the calling goroutine.
func WriteFile(ctx context.Context, m media.Media, path string, r media.Range, o Options, out string, progress func(float64)) error {
	f, err := os.CreateTemp(filepath.Dir(out), "."+filepath.Base(out)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	err = Export(ctx, m, path, r, o, f, progress)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// Export writes the part r of the recording at path to w as a GIF. It reads the frames twice through m: once small for the palette and once for the frames. progress, when not nil, gets values from 0 to 1 on the calling goroutine. It stops with ctx's error when ctx is done, leaving w with a partial GIF.
func Export(ctx context.Context, m media.Media, path string, r media.Range, o Options, w io.Writer, progress func(float64)) error {
	if o.FPS < 1 || o.FPS > MaxFPS {
		return fmt.Errorf("gif: frame rate %d is out of range 1-%d", o.FPS, MaxFPS)
	}
	if o.Scale < 1 || o.Scale > 100 {
		return fmt.Errorf("gif: scale %d%% is out of range 1-100", o.Scale)
	}
	switch {
	case o.Tolerance == 0:
		o.Tolerance = DefaultTolerance
	case o.Tolerance < 0:
		o.Tolerance = 0
	}
	info, err := m.Probe(path)
	if err != nil {
		return err
	}
	if info.Width < 1 || info.Height < 1 {
		return fmt.Errorf("gif: recording has no video size")
	}
	r = r.Clamp(info.Duration)
	d := r.End - r.Start
	if d <= 0 {
		return errors.New("gif: the range is empty")
	}
	w2 := max((info.Width*o.Scale+50)/100, 1)
	h2 := max((info.Height*o.Scale+50)/100, 1)
	if w2 >= 1<<16 || h2 >= 1<<16 {
		return fmt.Errorf("gif: %dx%d is too large for a GIF", w2, h2)
	}

	rep := reporter{fn: progress, last: -1}
	pal, err := makePalette(ctx, m, path, r, min(w2, sampleWidth), func(p float64) { rep.report(p * paletteShare) })
	if err != nil {
		return err
	}
	e, err := enc.Begin(w, enc.Options{Width: w2, Height: h2, Palette: pal, Workers: o.Workers})
	if err != nil {
		return err
	}
	x := newEncoder(e, pal, w2, h2, o.FPS, d, o.Tolerance)
	maxW := 0
	if w2 < info.Width {
		maxW = w2
	}
	err = m.Frames(ctx, path, r, maxW, func(f media.Frame) error {
		if err := x.frame(f); err != nil {
			return err
		}
		rep.report(paletteShare + (1-paletteShare)*float64(x.n)/float64(x.total))
		return ctx.Err()
	})
	if err == nil {
		err = x.finish()
	}
	if cerr := e.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		rep.report(1)
	}
	return err
}

// reporter passes progress on in steps of at least 1%.
type reporter struct {
	fn   func(float64)
	last float64
}

func (r *reporter) report(p float64) {
	if r.fn == nil || (p < 1 && p-r.last < 0.01) {
		return
	}
	r.last = p
	r.fn(p)
}

// makePalette decodes the range at width sw, picks PaletteSamples frames evenly spaced over it, and quantizes them into at most 255 colors plus a transparent entry, which comes last.
func makePalette(ctx context.Context, m media.Media, path string, r media.Range, sw int, progress func(float64)) (color.Palette, error) {
	d := r.End - r.Start
	var (
		mosaic *image.RGBA
		held   *image.RGBA // the newest frame, which shows until the next arrives
		next   int         // the next sample to take
	)
	take := func(upTo time.Duration) {
		for ; next < PaletteSamples && sampleTime(next, d) < upTo; next++ {
			if mosaic == nil {
				b := held.Bounds()
				mosaic = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()*PaletteSamples))
			}
			copy(mosaic.Pix[next*len(held.Pix):], held.Pix)
		}
	}
	err := m.Frames(ctx, path, r, sw, func(f media.Frame) error {
		if held != nil {
			take(f.PTS)
		}
		if held == nil {
			held = image.NewRGBA(image.Rect(0, 0, f.W, f.H))
		} else if b := held.Bounds(); b.Dx() != f.W || b.Dy() != f.H {
			return fmt.Errorf("gif: frame size changed from %v to %dx%d", b.Size(), f.W, f.H)
		}
		toRGBA(held, f)
		progress(float64(f.PTS) / float64(d))
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	if held == nil {
		return nil, errors.New("gif: the range has no frames")
	}
	take(d + 1)
	q := quantize.MedianCutQuantizer{Aggregation: quantize.Mean, AddTransparent: true}
	return q.Quantize(make(color.Palette, 0, 256), mosaic), nil
}

// sampleTime is when palette sample i of PaletteSamples is taken in a range of length d: the middle of its share of the range.
func sampleTime(i int, d time.Duration) time.Duration {
	return time.Duration((2*int64(i) + 1) * int64(d) / (2 * PaletteSamples))
}

// toRGBA copies f into dst, which has f's size, as opaque RGBA.
func toRGBA(dst *image.RGBA, f media.Frame) {
	for y := range f.H {
		src := f.BGRA[y*f.Stride : y*f.Stride+4*f.W]
		row := dst.Pix[y*dst.Stride : y*dst.Stride+4*f.W]
		for i := 0; i < len(src); i += 4 {
			row[i+0] = src[i+2]
			row[i+1] = src[i+1]
			row[i+2] = src[i+0]
			row[i+3] = 0xff
		}
	}
}

// encoder resamples decoded frames to the GIF's frame rate and writes the differences.
type encoder struct {
	e           *enc.Encoder
	pal         color.Palette
	lut         *[1 << 18]uint8
	transparent uint8
	tol         int
	w, h        int
	fps         int
	d           time.Duration
	n, total    int // the next output frame, and how many the range has

	held   *image.RGBA // the newest decoded frame at its decoded size
	scaled *image.RGBA // held scaled to the canvas, when sizes differ
	heldOK bool
	dirty  bool // held arrived after the last output frame was made

	shown    []uint8 // palette index of every canvas pixel as the GIF shows it
	shownRGB []uint8 // RGB of the source pixel each shown index came from
	fresh    []uint8 // palette index of every pixel of the frame being compared

	pending      *image.Paletted // the last changed frame, held back while its delay grows
	pendingDelay int
}

func newEncoder(e *enc.Encoder, pal color.Palette, w, h, fps int, d time.Duration, tol int) *encoder {
	total := int((int64(d)*int64(fps) + int64(time.Second) - 1) / int64(time.Second))
	transparent := len(pal) - 1
	for i, c := range pal {
		if _, _, _, a := c.RGBA(); a == 0 {
			transparent = i
			break
		}
	}
	return &encoder{
		e:           e,
		pal:         pal,
		lut:         buildLUT(pal),
		transparent: uint8(transparent),
		tol:         tol,
		w:           w,
		h:           h,
		fps:         fps,
		d:           d,
		total:       total,
		shown:       make([]uint8, w*h),
		shownRGB:    make([]uint8, 3*w*h),
		fresh:       make([]uint8, w*h),
	}
}

// outTime is when output frame i starts.
func (x *encoder) outTime(i int) time.Duration {
	return time.Duration(int64(i) * int64(time.Second) / int64(x.fps))
}

// centis rounds t to hundredths of a second.
func centis(t time.Duration) int64 {
	return (int64(t) + int64(5*time.Millisecond)) / int64(10*time.Millisecond)
}

// frame takes the next decoded frame: every output frame that starts before it shows the frame held so far.
func (x *encoder) frame(f media.Frame) error {
	if x.heldOK {
		for x.n < x.total && x.outTime(x.n) < f.PTS {
			if err := x.emit(); err != nil {
				return err
			}
		}
	}
	if x.held == nil {
		x.held = image.NewRGBA(image.Rect(0, 0, f.W, f.H))
	} else if b := x.held.Bounds(); b.Dx() != f.W || b.Dy() != f.H {
		return fmt.Errorf("gif: frame size changed from %v to %dx%d", b.Size(), f.W, f.H)
	}
	toRGBA(x.held, f)
	x.heldOK, x.dirty = true, true
	return nil
}

// finish writes the output frames left after the last decoded frame, and the pending one.
func (x *encoder) finish() error {
	if !x.heldOK {
		return errors.New("gif: the range has no frames")
	}
	for x.n < x.total {
		if err := x.emit(); err != nil {
			return err
		}
	}
	return x.flush()
}

// emit makes output frame x.n from the held frame.
func (x *encoder) emit() error {
	i := x.n
	x.n++
	end := min(x.outTime(i+1), x.d)
	delay := int(centis(end) - centis(x.outTime(i)))
	if delay <= 0 && x.pending != nil {
		// The frame lasts less than half a hundredth of a second, so it never shows.
		return nil
	}
	if !x.dirty {
		return x.extend(delay)
	}
	x.dirty = false
	src := x.held
	if b := src.Bounds(); b.Dx() != x.w || b.Dy() != x.h {
		if x.scaled == nil {
			x.scaled = image.NewRGBA(image.Rect(0, 0, x.w, x.h))
		}
		draw.ApproxBiLinear.Scale(x.scaled, x.scaled.Bounds(), src, b, draw.Src, nil)
		src = x.scaled
	}

	if x.pending == nil {
		// The first frame covers the whole canvas.
		pm := image.NewPaletted(image.Rect(0, 0, x.w, x.h), x.pal)
		for y := range x.h {
			px := src.Pix[y*src.Stride:]
			for xx := range x.w {
				k := y*x.w + xx
				r, g, b := px[4*xx], px[4*xx+1], px[4*xx+2]
				idx := x.lut[lutKey(r, g, b)]
				pm.Pix[k] = idx
				x.shown[k] = idx
				x.shownRGB[3*k], x.shownRGB[3*k+1], x.shownRGB[3*k+2] = r, g, b
			}
		}
		x.pending, x.pendingDelay = pm, delay
		return nil
	}

	box := x.diff(src)
	if box.Empty() {
		return x.extend(delay)
	}
	pm := image.NewPaletted(box, x.pal)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		row := pm.Pix[(y-box.Min.Y)*pm.Stride:]
		for xx := box.Min.X; xx < box.Max.X; xx++ {
			k := y*x.w + xx
			idx := x.fresh[k]
			if idx == x.shown[k] {
				row[xx-box.Min.X] = x.transparent
				continue
			}
			row[xx-box.Min.X] = idx
			x.shown[k] = idx
		}
	}
	if err := x.flush(); err != nil {
		return err
	}
	x.pending, x.pendingDelay = pm, delay
	return nil
}

// diff maps src to palette indices in x.fresh and returns the bounding box of the pixels that changed: those whose color moved more than the tolerance from the shown one and whose index differs. In x.fresh, an unchanged pixel keeps its shown index; a changed pixel's color becomes the new reference.
func (x *encoder) diff(src *image.RGBA) image.Rectangle {
	box := image.Rectangle{Min: image.Pt(x.w, x.h)}
	for y := range x.h {
		px := src.Pix[y*src.Stride:]
		for xx := range x.w {
			k := y*x.w + xx
			r, g, b := px[4*xx], px[4*xx+1], px[4*xx+2]
			ref := x.shownRGB[3*k : 3*k+3]
			if absDiff(r, ref[0]) <= x.tol && absDiff(g, ref[1]) <= x.tol && absDiff(b, ref[2]) <= x.tol {
				x.fresh[k] = x.shown[k]
				continue
			}
			ref[0], ref[1], ref[2] = r, g, b
			idx := x.lut[lutKey(r, g, b)]
			x.fresh[k] = idx
			if idx == x.shown[k] {
				continue
			}
			box.Min.X = min(box.Min.X, xx)
			box.Min.Y = min(box.Min.Y, y)
			box.Max.X = max(box.Max.X, xx+1)
			box.Max.Y = max(box.Max.Y, y+1)
		}
	}
	if box.Max.X == 0 {
		return image.Rectangle{}
	}
	return box
}

// extend adds delay to the pending frame. A GIF delay holds at most enc.MaxDelay, so past that the pending frame is written and a transparent pixel carries the rest.
func (x *encoder) extend(delay int) error {
	for x.pendingDelay+delay > enc.MaxDelay {
		delay -= enc.MaxDelay - x.pendingDelay
		x.pendingDelay = enc.MaxDelay
		if err := x.flush(); err != nil {
			return err
		}
		pm := image.NewPaletted(image.Rect(0, 0, 1, 1), x.pal)
		pm.Pix[0] = x.transparent
		x.pending = pm
	}
	x.pendingDelay += delay
	return nil
}

// flush writes the pending frame with its delay.
func (x *encoder) flush() error {
	if x.pending == nil {
		return nil
	}
	err := x.e.WriteFrame(enc.Frame{Image: x.pending, Delay: x.pendingDelay, Disposal: enc.DisposalNone})
	x.pending, x.pendingDelay = nil, 0
	return err
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// lutKey is the index of a color in the RGB666 lookup table.
func lutKey(r, g, b uint8) int {
	return int(r>>2)<<12 | int(g>>2)<<6 | int(b>>2)
}

// buildLUT maps every RGB666 color, taken at the middle of its cell, to the nearest opaque palette entry.
func buildLUT(pal color.Palette) *[1 << 18]uint8 {
	type entry struct {
		r, g, b int32
		i       uint8
	}
	var opaque []entry
	for i, c := range pal {
		cr, cg, cb, ca := c.RGBA()
		if ca == 0 {
			continue
		}
		opaque = append(opaque, entry{int32(cr >> 8), int32(cg >> 8), int32(cb >> 8), uint8(i)})
	}
	lut := new([1 << 18]uint8)
	if len(opaque) == 0 {
		return lut
	}
	parallel(64, func(ri int) {
		r := int32(ri<<2 | 2)
		for gi := range int32(64) {
			g := gi<<2 | 2
			for bi := range int32(64) {
				b := bi<<2 | 2
				best, bestD := opaque[0].i, int32(1<<30)
				for _, e := range opaque {
					dr, dg, db := r-e.r, g-e.g, b-e.b
					if dd := dr*dr + dg*dg + db*db; dd < bestD {
						best, bestD = e.i, dd
					}
				}
				lut[ri<<12|int(gi)<<6|int(bi)] = best
			}
		}
	})
	return lut
}

// parallel calls fn(0) to fn(n-1) concurrently and waits for them.
func parallel(n int, fn func(i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { fn(i) })
	}
	wg.Wait()
}
