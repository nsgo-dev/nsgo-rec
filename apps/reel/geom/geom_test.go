package geom

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// The M0 setup: a 1512×982 main display and a 1920×1080 display placed above it, offset to the left.
var (
	mainDisplay = core.DisplayInfo{ID: "1", Frame: Rect{0, 0, 1512, 982}.Bounds(), Scale: 2, Main: true}
	upper       = core.DisplayInfo{ID: "2", Frame: Rect{-221, -1080, 1920, 1080}.Bounds(), Scale: 2}
	displays    = []core.DisplayInfo{mainDisplay, upper}
)

func TestFromCornersCanon(t *testing.T) {
	got := FromCorners(Point{300, 200}, Point{100, 50})
	if want := (Rect{100, 50, 200, 150}); got != want {
		t.Fatalf("FromCorners = %v, want %v", got, want)
	}
	if got := (Rect{10, 10, -5, -6}).Canon(); got != (Rect{5, 4, 5, 6}) {
		t.Fatalf("Canon = %v", got)
	}
}

func TestBoundsRoundTrip(t *testing.T) {
	r := Rect{-221, -1080, 1920, 1080}
	if got := FromBounds(r.Bounds()); got != r {
		t.Fatalf("round trip = %v, want %v", got, r)
	}
}

func TestLocalGlobalNegativeOrigin(t *testing.T) {
	frame := FromBounds(upper.Frame)
	global := Rect{-100, -1000, 400, 300}
	local := global.ToLocal(frame)
	if want := (Rect{121, 80, 400, 300}); local != want {
		t.Fatalf("ToLocal = %v, want %v", local, want)
	}
	if back := local.ToGlobal(frame); back != global {
		t.Fatalf("ToGlobal = %v, want %v", back, global)
	}
	p := Point{-221, -1080}
	if got := p.ToLocal(frame); got != (Point{0, 0}) {
		t.Fatalf("Point.ToLocal = %v", got)
	}
	if got := (Point{0, 0}).ToGlobal(frame); got != p {
		t.Fatalf("Point.ToGlobal = %v", got)
	}
}

func TestContainsEdges(t *testing.T) {
	r := Rect{0, 0, 10, 10}
	for _, c := range []struct {
		p    Point
		want bool
	}{{Point{0, 0}, true}, {Point{9.9, 9.9}, true}, {Point{10, 5}, false}, {Point{5, 10}, false}, {Point{-0.1, 5}, false}} {
		if got := r.Contains(c.p); got != c.want {
			t.Errorf("Contains(%v) = %v, want %v", c.p, got, c.want)
		}
	}
}

func TestIntersect(t *testing.T) {
	a := Rect{0, 0, 100, 100}
	if got := a.Intersect(Rect{50, -20, 100, 40}); got != (Rect{50, 0, 50, 20}) {
		t.Fatalf("Intersect = %v", got)
	}
	if got := a.Intersect(Rect{100, 0, 10, 10}); got != (Rect{}) {
		t.Fatalf("touching rects intersect as %v, want zero", got)
	}
}

func TestClamp(t *testing.T) {
	bounds := Rect{-221, -1080, 1920, 1080}
	for _, c := range []struct{ in, want Rect }{
		{Rect{-300, -1100, 200, 100}, Rect{-221, -1080, 200, 100}},
		{Rect{1650, -50, 100, 100}, Rect{1599, -100, 100, 100}},
		{Rect{0, -500, 3000, 2000}, Rect{-221, -1080, 1920, 1080}},
		{Rect{100, -400, -50, -60}, Rect{50, -460, 50, 60}},
	} {
		if got := c.in.Clamp(bounds); got != c.want {
			t.Errorf("Clamp(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestEvenPixels(t *testing.T) {
	for _, c := range []struct {
		points, scale float64
		want          int
	}{
		{480, 2, 960}, {325, 1, 326}, {324.9, 1, 324}, {325.5, 1, 326}, {100.25, 2, 200}, {100.75, 2, 202}, {0, 2, 2}, {0.4, 1, 2}, {1512, 2, 3024}, {333, 1.5, 500},
	} {
		got := EvenPixels(c.points, c.scale)
		if got != c.want || got%2 != 0 {
			t.Errorf("EvenPixels(%v, %v) = %d, want %d", c.points, c.scale, got, c.want)
		}
	}
	if got := (Rect{0, 0, 650, 361}).Pixels(1); got != (PixelSize{650, 362}) {
		t.Fatalf("Pixels = %v", got)
	}
}

func TestSnap(t *testing.T) {
	r := Rect{10.3, 20.8, 100.3, 50.2}.Snap(2)
	if want := (Rect{10.5, 21, 100, 50}); r != want {
		t.Fatalf("Snap = %v, want %v", r, want)
	}
	px := r.Pixels(2)
	if float64(px.W) != r.W*2 || float64(px.H) != r.H*2 {
		t.Fatalf("snapped %v does not match its pixels %v", r, px)
	}
	if got := (Rect{-0.6, -1079.7, 9, 9}).Snap(1); got != (Rect{-1, -1080, 10, 10}) {
		t.Fatalf("negative Snap = %v", got)
	}
	if got := (Rect{1, 1, 3, 3}).Snap(0); got != (Rect{1, 1, 4, 4}) {
		t.Fatalf("Snap at scale 0 = %v", got)
	}
}

func TestDisplayAt(t *testing.T) {
	if d, ok := DisplayAt(displays, Point{-200, -1}); !ok || d.ID != "2" {
		t.Fatalf("DisplayAt above main = %v %v", d.ID, ok)
	}
	if d, ok := DisplayAt(displays, Point{0, 0}); !ok || d.ID != "1" {
		t.Fatalf("DisplayAt origin = %v %v", d.ID, ok)
	}
	if _, ok := DisplayAt(displays, Point{-300, 100}); ok {
		t.Fatal("DisplayAt found a display left of the main one")
	}
}

func TestDisplayFor(t *testing.T) {
	if d, ok := DisplayFor(displays, Rect{100, -100, 200, 300}); !ok || d.ID != "1" {
		t.Fatalf("DisplayFor mostly main = %v %v", d.ID, ok)
	}
	if d, ok := DisplayFor(displays, Rect{100, -300, 200, 350}); !ok || d.ID != "2" {
		t.Fatalf("DisplayFor mostly upper = %v %v", d.ID, ok)
	}
	if _, ok := DisplayFor(displays, Rect{-1000, 0, 10, 10}); ok {
		t.Fatal("DisplayFor found a display for an off-screen rect")
	}
}
