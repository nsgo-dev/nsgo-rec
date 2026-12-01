package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"

	"golang.org/x/image/vector"
)

// trayLook is what a tray icon drawn as a PNG shows, where the tray takes a picture rather than a view (Linux's StatusNotifierItem, until NSGo draws tray views there).
type trayLook int

const (
	// trayIdle is the brand mark in one color.
	trayIdle trayLook = iota
	// trayBusy is the mark with its dot red, while a recording starts, runs or stops.
	trayBusy
)

// trayPNGSize is the side of the PNG icons, in pixels: twice the 16-point mark, sharp at a scale of 2 and scaled down by the tray elsewhere.
const trayPNGSize = 32

// trayLookOf is the look of the icon in state st.
func trayLookOf(st State) trayLook {
	if recordingState(st) {
		return trayBusy
	}
	return trayIdle
}

// trayPNGs caches the encoded icons by look and darkness.
var trayPNGs sync.Map // trayPNGKey -> []byte

type trayPNGKey struct {
	look trayLook
	dark bool
}

// trayPNG returns the icon of look as a PNG, its ring and idle dot light on a dark panel (dark) and black on a light one, its busy dot red.
func trayPNG(look trayLook, dark bool) []byte {
	key := trayPNGKey{look, dark}
	if b, ok := trayPNGs.Load(key); ok {
		return b.([]byte)
	}
	ring := color.NRGBA{A: 0xFF}
	if dark {
		ring = color.NRGBA{R: 0xF2, G: 0xF4, B: 0xF5, A: 0xFF}
	}
	dot := ring
	if look == trayBusy {
		dot = color.NRGBA{R: 0xE1, G: 0x1D, B: 0x48, A: 0xFF}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, markImage(trayPNGSize, ring, dot)); err != nil {
		// Encoding an in-memory RGBA image into a buffer does not fail.
		panic(err)
	}
	b := buf.Bytes()
	trayPNGs.Store(key, b)
	return b
}

// markImage draws the brand mark, as BrandMark does, on a transparent square of size pixels: a ring of stroke size/8 and a centered dot of diameter 3*size/8.
func markImage(size int, ring, dot color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float32(size)
	c, stroke := s/2, s/8
	z := vector.NewRasterizer(size, size)
	// The ring is the circle at its outer edge less the one at its inner edge, drawn the other way round, which the rasterizer's winding takes away.
	circle(z, c, c, (s-stroke)/2+stroke/2, false)
	circle(z, c, c, (s-stroke)/2-stroke/2, true)
	z.Draw(img, img.Bounds(), image.NewUniform(ring), image.Point{})
	z.Reset(size, size)
	z.DrawOp = draw.Over
	circle(z, c, c, 3*s/16, false)
	z.Draw(img, img.Bounds(), image.NewUniform(dot), image.Point{})
	return img
}

// circle adds a circle of radius r around cx, cy to z as four cubic Béziers, clockwise on the screen, or the other way when ccw.
func circle(z *vector.Rasterizer, cx, cy, r float32, ccw bool) {
	// k places the control points of a quarter circle's cubic Bézier.
	const k = 0.5522848
	type pt struct{ x, y float32 }
	quarters := [][3]pt{
		{{cx + r, cy + k*r}, {cx + k*r, cy + r}, {cx, cy + r}},
		{{cx - k*r, cy + r}, {cx - r, cy + k*r}, {cx - r, cy}},
		{{cx - r, cy - k*r}, {cx - k*r, cy - r}, {cx, cy - r}},
		{{cx + k*r, cy - r}, {cx + r, cy - k*r}, {cx + r, cy}},
	}
	z.MoveTo(cx+r, cy)
	if !ccw {
		for _, q := range quarters {
			z.CubeTo(q[0].x, q[0].y, q[1].x, q[1].y, q[2].x, q[2].y)
		}
		z.ClosePath()
		return
	}
	// The same quarters walked backwards: each ends where the previous began.
	starts := []pt{{cx + r, cy}, {cx, cy + r}, {cx - r, cy}, {cx, cy - r}}
	for i := 3; i >= 0; i-- {
		q := quarters[i]
		z.CubeTo(q[1].x, q[1].y, q[0].x, q[0].y, starts[i].x, starts[i].y)
	}
	z.ClosePath()
}
