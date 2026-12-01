package recorder

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func nearRect(a, b geom.Rect) bool {
	return near(a.X, b.X) && near(a.Y, b.Y) && near(a.W, b.W) && near(a.H, b.H)
}

// A 150% primary with a 100% monitor on its left and a 200% one on its right, the left one above the primary's top: negative coordinates and mixed DPI at once.
var mixedMonitors = []winMonitor{
	{ID: `\\.\DISPLAY2`, Bounds: pxRect{-1920, -200, 0, 880}, Scale: 1},
	{ID: `\\.\DISPLAY1`, Bounds: pxRect{0, 0, 2880, 1620}, Scale: 1.5, Primary: true},
	{ID: `\\.\DISPLAY3`, Bounds: pxRect{2880, 0, 6720, 2160}, Scale: 2},
}

func TestLayoutMonitors(t *testing.T) {
	got := layoutMonitors(mixedMonitors)
	// The smallest scale is 1, so offsets in pixels are offsets in points; sizes are each monitor's own.
	want := []geom.Rect{
		{X: -1920, Y: -200, W: 1920, H: 1080},
		{X: 0, Y: 0, W: 1920, H: 1080},
		{X: 2880, Y: 0, W: 1920, H: 1080},
	}
	for i, m := range got {
		if f := m.frame(); !nearRect(f, want[i]) {
			t.Errorf("monitor %s frame = %+v, want %+v", m.ID, f, want[i])
		}
	}
	if layoutMonitors(nil) != nil {
		t.Error("layoutMonitors(nil) is not nil")
	}
}

func TestLayoutLeastScale(t *testing.T) {
	// With every monitor above 100%, offsets divide by the smallest scale, so monitors tile in points as they do in pixels.
	ms := layoutMonitors([]winMonitor{
		{ID: "a", Bounds: pxRect{0, 0, 2880, 1620}, Scale: 1.5, Primary: true},
		{ID: "b", Bounds: pxRect{2880, 0, 6720, 2160}, Scale: 2},
	})
	if f := ms[1].frame(); !nearRect(f, geom.Rect{X: 1920, Y: 0, W: 1920, H: 1080}) {
		t.Fatalf("second monitor frame = %+v", f)
	}
}

func TestPointPixelRoundTrip(t *testing.T) {
	for _, m := range layoutMonitors(mixedMonitors) {
		for _, px := range [][2]int32{{m.Bounds.Left, m.Bounds.Top}, {m.Bounds.Left + 301, m.Bounds.Top + 77}, {m.Bounds.Right - 1, m.Bounds.Bottom - 1}} {
			x, y := m.pixel(m.point(px[0], px[1]))
			if x != px[0] || y != px[1] {
				t.Errorf("%s: pixel(point(%d,%d)) = %d,%d", m.ID, px[0], px[1], x, y)
			}
		}
	}
}

func TestWindowFrame(t *testing.T) {
	ms := layoutMonitors(mixedMonitors)
	cases := []struct {
		name    string
		r       pxRect
		want    geom.Rect
		display string
	}{
		{"on the left monitor", pxRect{-1000, 100, -500, 400}, geom.Rect{X: -1000, Y: 100, W: 500, H: 300}, `\\.\DISPLAY2`},
		{"on the primary", pxRect{300, 150, 1500, 750}, geom.Rect{X: 200, Y: 100, W: 800, H: 400}, `\\.\DISPLAY1`},
		{"mostly on the 200% monitor", pxRect{2780, 0, 3880, 800}, geom.Rect{X: 2830, Y: 0, W: 550, H: 400}, `\\.\DISPLAY3`},
		{"off every monitor, nearest the primary's bottom", pxRect{100, 1700, 300, 1800}, geom.Rect{X: 100.0 / 1.5, Y: 1700.0 / 1.5, W: 200 / 1.5, H: 100 / 1.5}, `\\.\DISPLAY1`},
	}
	for _, c := range cases {
		got, id := windowFrame(ms, c.r)
		if !nearRect(got, c.want) || id != c.display {
			t.Errorf("%s: windowFrame = %+v on %q, want %+v on %q", c.name, got, id, c.want, c.display)
		}
	}
	if got, id := windowFrame(nil, pxRect{1, 2, 11, 22}); id != "" || !nearRect(got, geom.Rect{X: 1, Y: 2, W: 10, H: 20}) {
		t.Errorf("windowFrame without monitors = %+v, %q", got, id)
	}
}

func TestRegionBox(t *testing.T) {
	cases := []struct {
		name       string
		rect       geom.Rect
		scale      float64
		texW, texH int
		want       box
		fails      bool
	}{
		{"inside at 100%", geom.Rect{X: 10, Y: 20, W: 100, H: 50}, 1, 1920, 1080, box{10, 20, 100, 50}, false},
		{"rounded and evened at 150%", geom.Rect{X: 10.3, Y: 20.6, W: 100.2, H: 50}, 1.5, 1000, 1000, box{15, 31, 150, 76}, false},
		{"clipped at the right and bottom to even sizes", geom.Rect{X: 10.3, Y: 20.6, W: 100.2, H: 50}, 1.5, 160, 100, box{15, 31, 144, 68}, false},
		{"clipped at the left and top", geom.Rect{X: -5, Y: -5, W: 20, H: 20}, 2, 100, 100, box{0, 0, 30, 30}, false},
		{"reversed corners", geom.Rect{X: 110, Y: 70, W: -100, H: -50}, 1, 1920, 1080, box{10, 20, 100, 50}, false},
		{"outside", geom.Rect{X: 2000, Y: 0, W: 100, H: 100}, 1, 1920, 1080, box{}, true},
		{"no scale", geom.Rect{X: 0, Y: 0, W: 100, H: 100}, 0, 1920, 1080, box{}, true},
	}
	for _, c := range cases {
		got, err := regionBox(c.rect, c.scale, c.texW, c.texH)
		if (err != nil) != c.fails || got != c.want {
			t.Errorf("%s: regionBox = %+v, %v; want %+v, fails %v", c.name, got, err, c.want, c.fails)
		}
	}
}

func TestFullBox(t *testing.T) {
	if got := fullBox(1921, 1081); got != (box{W: 1920, H: 1080}) {
		t.Fatalf("fullBox(1921, 1081) = %+v", got)
	}
}
