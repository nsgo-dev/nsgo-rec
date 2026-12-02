package recorder

import (
	"bytes"
	"image"
	"testing"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

func TestCropPixels(t *testing.T) {
	for _, tc := range []struct {
		name            string
		r               geom.Rect
		scale, logicalW float64
		bufW, bufH      int
		want            image.Rectangle
	}{
		{"scale only", geom.Rect{X: 10, Y: 20, W: 100, H: 50}, 2, 0, 3840, 2160, image.Rect(20, 40, 220, 140)},
		{"the stream's logical width wins over the toolkit's scale", geom.Rect{X: 10, Y: 20, W: 100, H: 50}, 1, 1280, 2560, 1440, image.Rect(20, 40, 220, 140)},
		{"fractional scale rounds and evens", geom.Rect{X: 1, Y: 1, W: 101, H: 51}, 1.25, 0, 2400, 1350, image.Rect(1, 1, 127, 65)},
		{"clipped to the buffer", geom.Rect{X: 1800, Y: 1000, W: 400, H: 400}, 1, 0, 1920, 1080, image.Rect(1800, 1000, 1920, 1080)},
		{"outside", geom.Rect{X: 3000, Y: 0, W: 10, H: 10}, 1, 0, 1920, 1080, image.Rectangle{}},
		{"no scale is 1", geom.Rect{X: 2, Y: 2, W: 4, H: 4}, 0, 0, 100, 100, image.Rect(2, 2, 6, 6)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := cropPixels(tc.r, tc.scale, tc.logicalW, tc.bufW, tc.bufH)
			if got != tc.want {
				t.Fatalf("cropPixels = %v, want %v", got, tc.want)
			}
			if got.Dx()%2 != 0 || got.Dy()%2 != 0 {
				t.Fatalf("cropPixels = %v has an odd side", got)
			}
		})
	}
}

func TestCopyRect(t *testing.T) {
	const stride = 4*5 + 4
	src := make([]byte, stride*4)
	for y := 0; y < 4; y++ {
		for x := 0; x < 5; x++ {
			copy(src[y*stride+4*x:], []byte{byte(x), byte(y), 0, 0xff})
		}
	}
	r := image.Rect(1, 2, 3, 4)
	dst := make([]byte, 4*r.Dx()*r.Dy())
	if n := copyRect(dst, src, stride, r); n != len(dst) {
		t.Fatalf("copyRect wrote %d bytes, want %d", n, len(dst))
	}
	want := []byte{1, 2, 0, 0xff, 2, 2, 0, 0xff, 1, 3, 0, 0xff, 2, 3, 0, 0xff}
	if !bytes.Equal(dst, want) {
		t.Fatalf("copyRect = %v, want %v", dst, want)
	}
}

func TestPixFormatPixel(t *testing.T) {
	for f, want := range map[pixFormat]PixelFormat{pixBGRx: PixelBGRX, pixBGRA: PixelBGRA, pixRGBx: PixelRGBX, pixRGBA: PixelRGBA} {
		if got := f.pixel(); got != want {
			t.Errorf("pixFormat(%d).pixel() = %v, want %v", f, got, want)
		}
	}
}
