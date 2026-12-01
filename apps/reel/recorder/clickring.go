package recorder

import (
	"math"
	"time"
)

// This file draws click rings into raw frames, for the recorders that compose frames themselves (Windows, X11), so that Options.ShowClicks looks alike everywhere. macOS has SCStreamConfiguration.showMouseClicks instead.

const (
	// ringLife is how long a ring shows after a press.
	ringLife = 450 * time.Millisecond
	// ringFrom and ringTo are its radius in points when it appears and when it vanishes.
	ringFrom, ringTo = 10.0, 24.0
	// ringAlpha is its opacity when it appears; it fades to nothing over ringLife.
	ringAlpha = 0.55
)

// ringColor is the disc's color, red, green and blue: an amber that shows on light and dark content.
var ringColor = [3]float64{255, 190, 0}

// clickRing is a press at X, Y, pixels of the frame, at T on the capture's clock.
type clickRing struct {
	X, Y float64
	T    time.Duration
}

// clickRings are the presses still showing. Its zero value is ready to use; one goroutine uses it.
type clickRings struct{ rings []clickRing }

// add records a press at x, y in frame pixels at t.
func (c *clickRings) add(x, y float64, t time.Duration) {
	c.rings = append(c.rings, clickRing{X: x, Y: y, T: t})
}

// draw blends the rings showing at t into a frame of w by h pixels, stride bytes a row, in format f, at scale pixels per point, and forgets those that have faded. A ring pressed after t is kept for later frames and not drawn.
func (c *clickRings) draw(px []byte, w, h, stride int, f PixelFormat, t time.Duration, scale float64) {
	if scale <= 0 {
		scale = 1
	}
	kept := c.rings[:0]
	for _, r := range c.rings {
		age := t - r.T
		if age >= ringLife {
			continue
		}
		kept = append(kept, r)
		if age < 0 {
			continue
		}
		p := float64(age) / float64(ringLife)
		// Ease out: the ring grows fast, then settles.
		grow := 1 - (1-p)*(1-p)
		radius := (ringFrom + (ringTo-ringFrom)*grow) * scale
		drawDisc(px, w, h, stride, f, r.X, r.Y, radius, ringAlpha*(1-p))
	}
	clear(c.rings[len(kept):])
	c.rings = kept
}

// drawDisc blends a disc of ringColor at opacity alpha, centered on cx, cy and antialiased over its edge's last pixel, into the frame. The fourth byte of each pixel is left as it was.
func drawDisc(px []byte, w, h, stride int, f PixelFormat, cx, cy, radius, alpha float64) {
	if alpha <= 0 || radius <= 0 {
		return
	}
	r, g, b := 0, 1, 2
	if f == PixelBGRA || f == PixelBGRX {
		r, b = 2, 0
	}
	x0, x1 := max(int(math.Floor(cx-radius-1)), 0), min(int(math.Ceil(cx+radius+1)), w)
	y0, y1 := max(int(math.Floor(cy-radius-1)), 0), min(int(math.Ceil(cy+radius+1)), h)
	for y := y0; y < y1; y++ {
		row := px[y*stride:]
		dy := float64(y) + 0.5 - cy
		for x := x0; x < x1; x++ {
			dx := float64(x) + 0.5 - cx
			// Coverage is 1 inside, 0 outside and falls linearly across the pixel the edge crosses.
			cover := min(max(radius+0.5-math.Hypot(dx, dy), 0), 1)
			if cover == 0 {
				continue
			}
			a := alpha * cover
			i := x * 4
			row[i+r] = blend(row[i+r], ringColor[0], a)
			row[i+g] = blend(row[i+g], ringColor[1], a)
			row[i+b] = blend(row[i+b], ringColor[2], a)
		}
	}
}

// blend returns dst covered by src at opacity a.
func blend(dst byte, src, a float64) byte {
	return byte(math.Round(float64(dst)*(1-a) + src*a))
}
