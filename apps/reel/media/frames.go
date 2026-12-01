package media

import (
	"context"
	"image"
	"image/draw"
	"math"
	"time"

	xdraw "golang.org/x/image/draw"
)

// The helpers below serve the backends that decode and encode frame by frame through NSGo Media's FFmpeg libraries (media_ffmpeg.go, Windows and Linux); they build on every platform so their tests run everywhere.

// picture is the part of mediafile.VideoReader that walk uses: the picture showing at t and the time it starts at, both from the start of the file.
type picture interface {
	Frame(t time.Duration) (image.Image, time.Duration, error)
}

// walk calls fn with each picture of p that shows within c, in order, with its start measured from c.Start; the picture showing at c.Start comes first, with PTS 0. It asks for the next picture step after the start of the one before, step being the file's average frame interval, so a variable frame rate file whose pictures come closer than that loses the ones in between; the constant frame rate files ffsink writes lose none.
func walk(ctx context.Context, p picture, c Range, step time.Duration, fn func(img image.Image, pts time.Duration) error) error {
	if step <= 0 {
		step = time.Second / 30
	}
	t := c.Start
	var last time.Duration
	have := false
	for t < c.End {
		if err := ctx.Err(); err != nil {
			return err
		}
		img, at, err := p.Frame(t)
		if err != nil {
			return err
		}
		if have && at <= last {
			// The same picture still shows, past the last one or in a gap of a variable frame rate file.
			t += step
			continue
		}
		if have && at >= c.End {
			break
		}
		if err := fn(img, max(at-c.Start, 0)); err != nil {
			return err
		}
		have, last = true, at
		t = max(at+step, t+1)
	}
	return ctx.Err()
}

// stepOf is the interval between frames at fps frames a second, and a 30th of a second when the file gives no rate.
func stepOf(fps float64) time.Duration {
	if fps <= 0 || math.IsNaN(fps) || math.IsInf(fps, 0) {
		return time.Second / 30
	}
	return time.Duration(float64(time.Second) / fps)
}

// frameCount is how many frames at fps frames a second a span of d holds: the last may start before d and show past it.
func frameCount(d time.Duration, fps int) int {
	if d <= 0 || fps <= 0 {
		return 0
	}
	return int((int64(d)*int64(fps) + int64(time.Second) - 1) / int64(time.Second))
}

// frameTime is when frame i starts at fps frames a second.
func frameTime(i, fps int) time.Duration {
	return time.Duration(i) * time.Second / time.Duration(fps)
}

// trimRate is the frame rate a re-encoding Trim writes at: the source's average, rounded, and 30 when the file gives none.
func trimRate(fps float64) int {
	if fps <= 0 || math.IsNaN(fps) || math.IsInf(fps, 0) {
		return 30
	}
	return min(max(int(math.Round(fps)), 1), 240)
}

// scaledSize is the size of a w×h frame scaled down to maxW pixels wide, keeping the aspect ratio, when maxW is positive and less than w.
func scaledSize(w, h, maxW int) (int, int) {
	if maxW <= 0 || maxW >= w {
		return w, h
	}
	return maxW, max(1, int(math.Round(float64(h)*float64(maxW)/float64(w))))
}

// converter turns decoded pictures into the BGRA Frames deliver, reusing its buffer for scaled frames.
type converter struct {
	scaled *image.RGBA
}

// frame converts img, which the converter may change, to a BGRA Frame at most maxW pixels wide; the Frame is valid until the next call.
func (c *converter) frame(img image.Image, pts time.Duration, maxW int) Frame {
	b := img.Bounds()
	rgba, ok := img.(*image.RGBA)
	if !ok || b.Min != (image.Point{}) {
		// mediafile gives *image.NRGBA for a file with alpha, which a recording never has; draw composites it like any other image.
		rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Rect, img, b.Min, draw.Src)
	}
	if w, h := scaledSize(b.Dx(), b.Dy(), maxW); w != b.Dx() || h != b.Dy() {
		if c.scaled == nil || c.scaled.Rect.Dx() != w || c.scaled.Rect.Dy() != h {
			c.scaled = image.NewRGBA(image.Rect(0, 0, w, h))
		}
		xdraw.BiLinear.Scale(c.scaled, c.scaled.Rect, rgba, rgba.Rect, xdraw.Src, nil)
		rgba = c.scaled
	}
	w, h := rgba.Rect.Dx(), rgba.Rect.Dy()
	swapRB(rgba.Pix, rgba.Stride, w, h)
	return Frame{PTS: pts, W: w, H: h, Stride: rgba.Stride, BGRA: rgba.Pix[:rgba.Stride*h]}
}

// swapRB swaps the first and third byte of each of the w×h pixels in pix, turning RGBA into BGRA and back.
func swapRB(pix []byte, stride, w, h int) {
	for y := range h {
		row := pix[y*stride : y*stride+4*w]
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+2] = row[i+2], row[i]
		}
	}
}
