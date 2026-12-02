package recorder

import (
	"image"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// The frame plumbing below is shared by the recorders that capture frames themselves and hand them to an encoder (Linux today), and is pure Go so that it is tested on every platform.

// pixFormat is the byte order of a captured 32-bit pixel.
type pixFormat uint8

const (
	pixBGRx pixFormat = iota
	pixBGRA
	pixRGBx
	pixRGBA
)

// pixel is f as the PixelFormat a FrameWriter takes.
func (f pixFormat) pixel() PixelFormat {
	switch f {
	case pixBGRA:
		return PixelBGRA
	case pixRGBx:
		return PixelRGBX
	case pixRGBA:
		return PixelRGBA
	}
	return PixelBGRX
}

// frame is one captured image: w×h pixels of format, rows stride bytes apart, taken t after the recording's clock started.
type frame struct {
	px     []byte
	stride int
	w, h   int
	format pixFormat
	t      time.Duration
}

// cropPixels converts a Region target's rectangle, in points local to its display, to the pixels of a buffer bufW×bufH that shows that display. logicalW is the display's width in the compositor's logical pixels when the capture reports it, which takes precedence over scale because a compositor may scale its buffers differently from the toolkit; with neither the buffer is taken as the display at scale 1. The result is clipped to the buffer and its size made even, as encoders need, and is empty when nothing of r is in the buffer.
func cropPixels(r geom.Rect, scale, logicalW float64, bufW, bufH int) image.Rectangle {
	k := scale
	if logicalW > 0 {
		k = float64(bufW) / logicalW
	}
	if k <= 0 {
		k = 1
	}
	c := image.Rect(int(math.Round(r.X*k)), int(math.Round(r.Y*k)), int(math.Round(r.MaxX()*k)), int(math.Round(r.MaxY()*k))).Intersect(image.Rect(0, 0, bufW, bufH))
	c.Max.X -= c.Dx() % 2
	c.Max.Y -= c.Dy() % 2
	if c.Empty() {
		return image.Rectangle{}
	}
	return c
}

// copyRect copies the r part of a src frame with srcStride into dst, packed at 4·r.Dx() bytes a row, and returns the bytes written.
func copyRect(dst, src []byte, srcStride int, r image.Rectangle) int {
	row := 4 * r.Dx()
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		off := y*srcStride + 4*r.Min.X
		n += copy(dst[n:n+row], src[off:off+row])
	}
	return n
}

// toRGBA converts a frame to an image.RGBA with opaque alpha.
func toRGBA(f frame) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, f.w, f.h))
	for y := 0; y < f.h; y++ {
		src := f.px[y*f.stride : y*f.stride+4*f.w]
		dst := img.Pix[y*img.Stride : y*img.Stride+4*f.w]
		for x := 0; x < 4*f.w; x += 4 {
			switch f.format {
			case pixBGRx, pixBGRA:
				dst[x], dst[x+1], dst[x+2] = src[x+2], src[x+1], src[x]
			default:
				dst[x], dst[x+1], dst[x+2] = src[x], src[x+1], src[x+2]
			}
			dst[x+3] = 0xff
		}
	}
	return img
}
