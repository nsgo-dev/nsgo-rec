// Package geom holds the screen geometry Reel works in: rectangles in points, the conversion between NSGo's global coordinates and a display's own, and the pixel sizes a capture writes.
//
// Global points are NSGo's desktop coordinates (core.DisplayInfo.Frame): the origin is the top-left corner of the main display, y grows downwards, and displays left of or above the main one have negative coordinates. Display-local points have their origin at the top-left corner of one display, as ScreenCaptureKit's sourceRect does (verified in M0).
package geom

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Point is a position in points.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Size is a width and a height in points.
type Size struct{ W, H float64 }

// Rect is a rectangle in points: its top-left corner and its size. A Rect with a negative width or height is not canonical; Canon fixes it.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// PixelSize is a width and a height in pixels.
type PixelSize struct{ W, H int }

// FromBounds converts NSGo bounds, such as core.DisplayInfo.Frame, to a Rect.
func FromBounds(b core.Bounds) Rect {
	return Rect{X: float64(b.Origin.X), Y: float64(b.Origin.Y), W: float64(b.Size.Width), H: float64(b.Size.Height)}
}

// Bounds converts r to NSGo bounds.
func (r Rect) Bounds() core.Bounds {
	return core.Bounds{Origin: core.Point{X: core.Points(r.X), Y: core.Points(r.Y)}, Size: core.Size{Width: core.Points(r.W), Height: core.Points(r.H)}}
}

// FromCorners returns the canonical rectangle spanned by two corners, as a drag from a to b draws.
func FromCorners(a, b Point) Rect {
	return Rect{X: a.X, Y: a.Y, W: b.X - a.X, H: b.Y - a.Y}.Canon()
}

// Canon returns r with a non-negative width and height, covering the same area.
func (r Rect) Canon() Rect {
	if r.W < 0 {
		r.X, r.W = r.X+r.W, -r.W
	}
	if r.H < 0 {
		r.Y, r.H = r.Y+r.H, -r.H
	}
	return r
}

// Origin returns r's top-left corner.
func (r Rect) Origin() Point { return Point{r.X, r.Y} }

// Size returns r's size.
func (r Rect) Size() Size { return Size{r.W, r.H} }

// MaxX returns r's right edge.
func (r Rect) MaxX() float64 { return r.X + r.W }

// MaxY returns r's bottom edge.
func (r Rect) MaxY() float64 { return r.Y + r.H }

// Center returns r's center.
func (r Rect) Center() Point { return Point{r.X + r.W/2, r.Y + r.H/2} }

// Empty reports whether r covers no area.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Area returns r's area, 0 for an empty r.
func (r Rect) Area() float64 {
	if r.Empty() {
		return 0
	}
	return r.W * r.H
}

// Contains reports whether p lies in r, including its top and left edges and excluding its bottom and right ones.
func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.X < r.MaxX() && p.Y >= r.Y && p.Y < r.MaxY()
}

// Offset returns r moved by dx and dy.
func (r Rect) Offset(dx, dy float64) Rect { return Rect{r.X + dx, r.Y + dy, r.W, r.H} }

// Intersect returns the part of r inside o, or the zero Rect when they do not overlap.
func (r Rect) Intersect(o Rect) Rect {
	x0, y0 := math.Max(r.X, o.X), math.Max(r.Y, o.Y)
	x1, y1 := math.Min(r.MaxX(), o.MaxX()), math.Min(r.MaxY(), o.MaxY())
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// Clamp returns r moved, and shrunk where it is larger, so that it lies inside bounds, as a selection dragged past a display's edge stops at it.
func (r Rect) Clamp(bounds Rect) Rect {
	r = r.Canon()
	r.W = math.Min(r.W, bounds.W)
	r.H = math.Min(r.H, bounds.H)
	r.X = math.Min(math.Max(r.X, bounds.X), bounds.MaxX()-r.W)
	r.Y = math.Min(math.Max(r.Y, bounds.Y), bounds.MaxY()-r.H)
	return r
}

// ToLocal converts r from global points to points local to the display whose global frame is display.
func (r Rect) ToLocal(display Rect) Rect { return r.Offset(-display.X, -display.Y) }

// ToGlobal converts r from points local to the display whose global frame is display to global points.
func (r Rect) ToGlobal(display Rect) Rect { return r.Offset(display.X, display.Y) }

// ToLocal converts p from global points to points local to the display whose global frame is display.
func (p Point) ToLocal(display Rect) Point { return Point{p.X - display.X, p.Y - display.Y} }

// ToGlobal converts p from points local to the display whose global frame is display to global points.
func (p Point) ToGlobal(display Rect) Point { return Point{p.X + display.X, p.Y + display.Y} }

// EvenPixels returns the even number of pixels nearest to points at scale, and at least 2, as an H.264 or HEVC frame dimension must be.
func EvenPixels(points, scale float64) int {
	n := int(math.Round(points*scale/2)) * 2
	return max(n, 2)
}

// Pixels returns the even pixel size a capture of r writes at scale, the display's backing scale factor.
func (r Rect) Pixels(scale float64) PixelSize {
	return PixelSize{EvenPixels(r.W, scale), EvenPixels(r.H, scale)}
}

// Snap returns r aligned to the pixel grid at scale: its origin on whole pixels and its size an even number of pixels, at least 2, so that the captured area matches the frame size exactly.
func (r Rect) Snap(scale float64) Rect {
	r = r.Canon()
	if scale <= 0 {
		scale = 1
	}
	px := r.Pixels(scale)
	return Rect{
		X: math.Round(r.X*scale) / scale,
		Y: math.Round(r.Y*scale) / scale,
		W: float64(px.W) / scale,
		H: float64(px.H) / scale,
	}
}

// DisplayAt returns the display whose frame contains p, in global points.
func DisplayAt(displays []core.DisplayInfo, p Point) (core.DisplayInfo, bool) {
	for _, d := range displays {
		if FromBounds(d.Frame).Contains(p) {
			return d, true
		}
	}
	return core.DisplayInfo{}, false
}

// DisplayFor returns the display that holds the largest part of r, in global points, as a capture of r records from that display only.
func DisplayFor(displays []core.DisplayInfo, r Rect) (core.DisplayInfo, bool) {
	var best core.DisplayInfo
	bestArea := 0.0
	for _, d := range displays {
		if a := r.Intersect(FromBounds(d.Frame)).Area(); a > bestArea {
			best, bestArea = d, a
		}
	}
	return best, bestArea > 0
}
