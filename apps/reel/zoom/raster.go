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
	draw.BiLinear.Transform(dst, cropMatrix(db, sb, v), src, sb, draw.Src, nil)
}

// CropBand draws the pixels of Crop(dst, src, v) that lie in band and leaves the rest of dst alone, so that the bands of one frame can be drawn concurrently; together they make exactly the pixels Crop makes, as each pixel depends only on its own position.
func CropBand(dst *image.RGBA, band image.Rectangle, src image.Image, v geom.Rect) {
	sb, db := src.Bounds(), dst.Bounds()
	part := band.Intersect(db)
	if sb.Empty() || part.Empty() || v.Empty() {
		return
	}
	draw.BiLinear.Transform(dst.SubImage(part).(*image.RGBA), cropMatrix(db, sb, v), src, sb, draw.Src, nil)
}

// cropMatrix maps a source point p to db.Min + (p - sb.Min - v.Origin*srcSize) * scale, which takes the viewport v of a source with bounds sb onto db.
func cropMatrix(db, sb image.Rectangle, v geom.Rect) f64.Aff3 {
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	sx := float64(db.Dx()) / (v.W * sw)
	sy := float64(db.Dy()) / (v.H * sh)
	return f64.Aff3{
		sx, 0, float64(db.Min.X) - sx*(float64(sb.Min.X)+v.X*sw),
		0, sy, float64(db.Min.Y) - sy*(float64(sb.Min.Y)+v.Y*sh),
	}
}
