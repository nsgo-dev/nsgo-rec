package recorder

import (
	"errors"
	"math"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// This file holds the geometry the Windows recorder needs, in pure Go so its tests run on every platform: Win32 reports monitors and windows in physical pixels of the virtual desktop, NSGo places displays in points, and Windows Graphics Capture delivers each monitor's pixels with the origin at its top-left corner.

// pxRect is a rectangle in physical pixels, as a Win32 RECT: Right and Bottom are exclusive.
type pxRect struct{ Left, Top, Right, Bottom int32 }

func (r pxRect) w() int32 { return r.Right - r.Left }

func (r pxRect) h() int32 { return r.Bottom - r.Top }

func (r pxRect) empty() bool { return r.Right <= r.Left || r.Bottom <= r.Top }

func (r pxRect) intersect(o pxRect) pxRect {
	out := pxRect{max(r.Left, o.Left), max(r.Top, o.Top), min(r.Right, o.Right), min(r.Bottom, o.Bottom)}
	if out.empty() {
		return pxRect{}
	}
	return out
}

func (r pxRect) area() int64 {
	if r.empty() {
		return 0
	}
	return int64(r.w()) * int64(r.h())
}

// winMonitor is a monitor as EnumDisplayMonitors and GetDpiForMonitor report it.
type winMonitor struct {
	// ID is the GDI device name, as \\.\DISPLAY1: NSGo's core.DisplayInfo.ID.
	ID string
	// Bounds is the monitor in pixels of the virtual desktop.
	Bounds pxRect
	// Scale is its DPI over 96.
	Scale   float64
	Primary bool
}

// placedMonitor is a winMonitor with its place in NSGo's point space.
type placedMonitor struct {
	winMonitor
	// Origin is the global point of the monitor's top-left pixel.
	Origin geom.Point
}

// layoutMonitors places monitors in points as NSGo does (internal/platform/windows/env.go, layoutMonitors): a monitor's top-left is its pixel offset from the primary monitor's top-left divided by the smallest scale of all monitors, and within a monitor a point is that monitor's own scale's. The two must agree, or a window's frame would not line up with the display NSGo reports.
func layoutMonitors(ms []winMonitor) []placedMonitor {
	if len(ms) == 0 {
		return nil
	}
	primary := 0
	for i, m := range ms {
		if m.Primary {
			primary = i
			break
		}
	}
	base := ms[primary].Bounds
	least := math.Inf(1)
	for _, m := range ms {
		least = min(least, scaleOf(m))
	}
	out := make([]placedMonitor, len(ms))
	for i, m := range ms {
		out[i] = placedMonitor{winMonitor: m, Origin: geom.Point{
			X: float64(m.Bounds.Left-base.Left) / least,
			Y: float64(m.Bounds.Top-base.Top) / least,
		}}
	}
	return out
}

// scaleOf is m's scale, 1 when the system reported none.
func scaleOf(m winMonitor) float64 {
	if m.Scale <= 0 {
		return 1
	}
	return m.Scale
}

// frame is the monitor's frame in global points, NSGo's core.DisplayInfo.Frame.
func (p placedMonitor) frame() geom.Rect {
	s := scaleOf(p.winMonitor)
	return geom.Rect{X: p.Origin.X, Y: p.Origin.Y, W: float64(p.Bounds.w()) / s, H: float64(p.Bounds.h()) / s}
}

// point converts a pixel of the virtual desktop to global points through this monitor.
func (p placedMonitor) point(x, y int32) geom.Point {
	s := scaleOf(p.winMonitor)
	return geom.Point{X: p.Origin.X + float64(x-p.Bounds.Left)/s, Y: p.Origin.Y + float64(y-p.Bounds.Top)/s}
}

// pixel converts a global point to a pixel of the virtual desktop through this monitor, as point's inverse.
func (p placedMonitor) pixel(pt geom.Point) (int32, int32) {
	s := scaleOf(p.winMonitor)
	return p.Bounds.Left + int32(math.Round((pt.X-p.Origin.X)*s)), p.Bounds.Top + int32(math.Round((pt.Y-p.Origin.Y)*s))
}

// monitorFor returns the monitor holding the largest part of r, else the one nearest to r's center, as MonitorFromRect with MONITOR_DEFAULTTONEAREST does. ok is false when there are no monitors.
func monitorFor(ms []placedMonitor, r pxRect) (placedMonitor, bool) {
	if len(ms) == 0 {
		return placedMonitor{}, false
	}
	best, bestArea := -1, int64(0)
	for i, m := range ms {
		if a := m.Bounds.intersect(r).area(); a > bestArea {
			best, bestArea = i, a
		}
	}
	if best >= 0 {
		return ms[best], true
	}
	cx, cy := float64(r.Left+r.Right)/2, float64(r.Top+r.Bottom)/2
	bestDist := math.Inf(1)
	for i, m := range ms {
		dx := max(float64(m.Bounds.Left)-cx, 0, cx-float64(m.Bounds.Right))
		dy := max(float64(m.Bounds.Top)-cy, 0, cy-float64(m.Bounds.Bottom))
		if d := dx*dx + dy*dy; d < bestDist {
			best, bestDist = i, d
		}
	}
	return ms[best], true
}

// windowFrame converts a window's bounds in pixels to global points through the monitor holding most of it, and names that monitor, as WindowInfo.Frame and WindowInfo.DisplayID.
func windowFrame(ms []placedMonitor, r pxRect) (geom.Rect, string) {
	m, ok := monitorFor(ms, r)
	if !ok {
		return geom.Rect{X: float64(r.Left), Y: float64(r.Top), W: float64(r.w()), H: float64(r.h())}, ""
	}
	s := scaleOf(m.winMonitor)
	o := m.point(r.Left, r.Top)
	return geom.Rect{X: o.X, Y: o.Y, W: float64(r.w()) / s, H: float64(r.h()) / s}, m.ID
}

// box is a part of a captured texture, in its pixels: what one frame of the movie is copied from.
type box struct{ X, Y, W, H int }

// regionBox returns the pixels of a monitor's texture, texW by texH, that a Region target records: rect is in points local to the display, at scale. The origin is rounded to whole pixels and the size to even ones, as geom.Rect.Snap does, then the box is clipped to the texture, giving up a pixel where clipping left an odd size.
func regionBox(rect geom.Rect, scale float64, texW, texH int) (box, error) {
	if scale <= 0 {
		return box{}, errors.New("recorder: a region needs its display's scale")
	}
	rect = rect.Canon()
	px := rect.Pixels(scale)
	x0, y0 := int(math.Round(rect.X*scale)), int(math.Round(rect.Y*scale))
	x1, y1 := min(x0+px.W, texW), min(y0+px.H, texH)
	x0, y0 = max(x0, 0), max(y0, 0)
	b := box{X: x0, Y: y0, W: (x1 - x0) &^ 1, H: (y1 - y0) &^ 1}
	if b.W < 2 || b.H < 2 {
		return box{}, errors.New("recorder: the region is outside its display")
	}
	return b, nil
}

// fullBox returns the whole of a texture of w by h pixels, less a last odd row or column: what a Display or Window target records.
func fullBox(w, h int) box { return box{W: w &^ 1, H: h &^ 1} }
