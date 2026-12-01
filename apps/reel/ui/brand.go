package ui

import (
	_ "embed"
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// The brand's mark, a ring around a dot, as the design's SVG files: mark.svg is the 40-point logo mark in ink with the red dot, menubar-template.svg the 16-point menu bar icon in black, whose alpha alone a template image uses.
var (
	//go:embed brand/mark.svg
	markSVG []byte
	//go:embed brand/menubar-template.svg
	menuBarSVG []byte
)

// BrandMarkSVG returns the logo mark, in its own colors.
func BrandMarkSVG() *core.SVG { return core.MustParseSVG(markSVG) }

// MenuBarSVG returns the menu bar icon, black on transparent: a template to tint with the menu bar's text color.
func MenuBarSVG() *core.SVG { return core.MustParseSVG(menuBarSVG) }

// BrandMark draws the mark size points wide in the colors given: a ring of stroke size/8 and a centered dot of diameter 3*size/8, the proportions the brand keeps at every size.
func BrandMark(size float32, ring, dot core.Color) core.Node {
	return core.Canvas{
		Style: core.Style{Width: core.Pt(core.Points(size)), Height: core.Pt(core.Points(size)), FlexShrink: core.NoShrink},
		Draw: func(d *core.Drawing, sz core.Size) {
			s := float32(min(sz.Width, sz.Height))
			cx, cy := float32(sz.Width)/2, float32(sz.Height)/2
			stroke := s / 8
			d.BeginPath().Arc(cx, cy, (s-stroke)/2, 0, 2*math.Pi, false)
			d.SetStrokeColor(ring).SetLineWidth(stroke).Stroke()
			d.BeginPath().Arc(cx, cy, 3*s/16, 0, 2*math.Pi, false)
			d.SetFillColor(dot).Fill()
		},
	}
}
