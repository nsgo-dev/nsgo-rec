package zoom

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// gradient returns a w×h image whose red grows to the right and green downwards, at an offset origin so that Crop must honor src.Bounds.
func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(7, 3, 7+w, 3+h))
	for y := range h {
		for x := range w {
			img.SetRGBA(7+x, 3+y, color.RGBA{uint8(x * 255 / (w - 1)), uint8(y * 255 / (h - 1)), 90, 255})
		}
	}
	return img
}

func near(a, b uint8, tol int) bool {
	d := int(a) - int(b)
	return d >= -tol && d <= tol
}

func TestCropIdentity(t *testing.T) {
	src := gradient(64, 40)
	dst := image.NewRGBA(image.Rect(0, 0, 64, 40))
	Crop(dst, src, geom.Rect{W: 1, H: 1})
	for y := range 40 {
		for x := range 64 {
			a, b := dst.RGBAAt(x, y), src.RGBAAt(7+x, 3+y)
			if !near(a.R, b.R, 1) || !near(a.G, b.G, 1) || !near(a.B, b.B, 1) || !near(a.A, b.A, 1) {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, a, b)
			}
		}
	}
}

func TestCropHalf(t *testing.T) {
	src := gradient(64, 40)
	dst := image.NewRGBA(image.Rect(0, 0, 64, 40))
	v := geom.Rect{X: 0.5, Y: 0.5, W: 0.5, H: 0.5}
	Crop(dst, src, v)
	// dst's corners come from the bottom-right quarter of src.
	for _, c := range []struct{ dx, dy, sx, sy int }{
		{0, 0, 32, 20},
		{63, 0, 63, 20},
		{0, 39, 32, 39},
		{63, 39, 63, 39},
		{32, 20, 48, 30},
	} {
		a, b := dst.RGBAAt(c.dx, c.dy), src.RGBAAt(7+c.sx, 3+c.sy)
		if !near(a.R, b.R, 5) || !near(a.G, b.G, 8) {
			t.Errorf("dst (%d,%d) = %v, want about src (%d,%d) = %v", c.dx, c.dy, a, c.sx, c.sy, b)
		}
	}
	// Nothing from the other quarters: red and green never fall below where the quarter starts.
	for y := range 40 {
		for x := range 64 {
			p := dst.RGBAAt(x, y)
			if p.R < 125 || p.G < 125 || p.A != 255 {
				t.Fatalf("dst (%d,%d) = %v comes from outside the viewport", x, y, p)
			}
		}
	}
}

// Drawing a frame in bands gives exactly the pixels of one Crop.
func TestCropBand(t *testing.T) {
	src := gradient(64, 40)
	v := geom.Rect{X: 0.3125, Y: 0.1, W: 0.4, H: 0.4}
	whole := image.NewRGBA(image.Rect(0, 0, 50, 30))
	Crop(whole, src, v)
	banded := image.NewRGBA(image.Rect(0, 0, 50, 30))
	for y := 0; y < 30; y += 7 {
		CropBand(banded, image.Rect(0, y, 50, y+7), src, v)
	}
	if string(whole.Pix) != string(banded.Pix) {
		t.Fatal("banded crop differs from a whole crop")
	}
}
