package zoom

import (
	"image"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// Crop scales the part of src that the normalized viewport v covers to fill dst, with bilinear filtering at sub-pixel precision: the viewport is not snapped to whole pixels, which would make a slow pan move in steps. The exports that draw frames themselves (GIF, and video on platforms without a system compositor) share it.
func Crop(dst draw.Image, src image.Image, v geom.Rect) {
	sb, db := src.Bounds(), dst.Bounds()
	if sb.Empty() || db.Empty() || v.Empty() {
		return
	}
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	sx := float64(db.Dx()) / (v.W * sw)
	sy := float64(db.Dy()) / (v.H * sh)
	// Source point p maps to dst.Min + (p - src.Min - v.Origin*srcSize) * scale.
	m := f64.Aff3{
		sx, 0, float64(db.Min.X) - sx*(float64(sb.Min.X)+v.X*sw),
		0, sy, float64(db.Min.Y) - sy*(float64(sb.Min.Y)+v.Y*sh),
	}
	draw.BiLinear.Transform(dst, m, src, sb, draw.Src, nil)
}
