package recorder

import (
	"testing"
	"time"
)

// frame returns a w by h frame of four bytes a pixel, every color byte 100 and every fourth byte 7, with a padded stride.
func testFrame(w, h int) ([]byte, int) {
	stride := w*4 + 16
	px := make([]byte, stride*h)
	for y := range h {
		for x := range w {
			i := y*stride + x*4
			px[i], px[i+1], px[i+2], px[i+3] = 100, 100, 100, 7
		}
	}
	return px, stride
}

func pixelAt(px []byte, stride, x, y int) [4]byte {
	i := y*stride + x*4
	return [4]byte{px[i], px[i+1], px[i+2], px[i+3]}
}

func within(a [4]byte, b [4]int) bool {
	for i := range a {
		if d := int(a[i]) - b[i]; d < -1 || d > 1 {
			return false
		}
	}
	return true
}

func TestClickRingDraw(t *testing.T) {
	gray := [4]int{100, 100, 100, 7}
	// A fresh ring at full opacity over gray 100: 100*(1-0.55) + c*0.55 per channel.
	covered := func(c float64) int { return int(100*(1-ringAlpha) + c*ringAlpha + 0.5) }
	bgr := [4]int{covered(ringColor[2]), covered(ringColor[1]), covered(ringColor[0]), 7}
	rgb := [4]int{covered(ringColor[0]), covered(ringColor[1]), covered(ringColor[2]), 7}
	cases := []struct {
		name   string
		format PixelFormat
		scale  float64
		at     time.Duration
		// pixel -> expected value
		want map[[2]int][4]int
	}{
		{"BGRA at its start", PixelBGRA, 1, 0, map[[2]int][4]int{{32, 32}: bgr, {32 + 5, 32}: bgr, {32 + 15, 32}: gray, {0, 0}: gray}},
		{"RGBX at its start", PixelRGBX, 1, 0, map[[2]int][4]int{{32, 32}: rgb, {0, 0}: gray}},
		{"twice as large at 200%", PixelBGRX, 2, 0, map[[2]int][4]int{{32 + 15, 32}: bgr, {32 + 25, 32}: gray}},
		{"gone after its life", PixelBGRA, 1, ringLife, map[[2]int][4]int{{32, 32}: gray}},
	}
	for _, c := range cases {
		px, stride := testFrame(64, 64)
		var rings clickRings
		rings.add(32, 32, 0)
		rings.draw(px, 64, 64, stride, c.format, c.at, c.scale)
		for p, want := range c.want {
			if got := pixelAt(px, stride, p[0], p[1]); !within(got, want) {
				t.Errorf("%s: pixel %v = %v, want %v", c.name, p, got, want)
			}
		}
	}
}

func TestClickRingFades(t *testing.T) {
	var last int
	for i, at := range []time.Duration{0, ringLife / 4, ringLife / 2, ringLife * 3 / 4} {
		px, stride := testFrame(64, 64)
		var rings clickRings
		rings.add(32, 32, 0)
		rings.draw(px, 64, 64, stride, PixelRGBA, at, 1)
		// The red channel moves from gray 100 toward 255, less as the ring fades.
		red := int(pixelAt(px, stride, 32, 32)[0])
		if i > 0 && red >= last {
			t.Errorf("at %v red = %d, not below %d", at, red, last)
		}
		last = red
	}
}

func TestClickRingsForgetAndWait(t *testing.T) {
	px, stride := testFrame(64, 64)
	var rings clickRings
	rings.add(10, 10, 0)
	rings.add(50, 50, time.Second)
	rings.draw(px, 64, 64, stride, PixelBGRA, ringLife, 1)
	// The first has faded and is forgotten; the second is in the future, kept and not drawn.
	if len(rings.rings) != 1 || rings.rings[0].T != time.Second {
		t.Fatalf("rings after draw = %+v", rings.rings)
	}
	if got := pixelAt(px, stride, 50, 50); !within(got, [4]int{100, 100, 100, 7}) {
		t.Fatalf("a future ring was drawn: %v", got)
	}
}

func TestClickRingClipsToFrame(t *testing.T) {
	px, stride := testFrame(16, 16)
	var rings clickRings
	// A ring past the corner must not write outside the frame or panic.
	rings.add(-5, 20, 0)
	rings.add(15, 15, 0)
	rings.draw(px, 16, 16, stride, PixelBGRA, 0, 2)
	for y := range 16 {
		for x := 16 * 4; x < stride; x++ {
			if px[y*stride+x] != 0 {
				t.Fatalf("row %d padding byte %d written", y, x)
			}
		}
	}
}
