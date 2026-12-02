package ui

import (
	"context"
	"errors"
	"image"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
)

// errNoStill is what a recorder claiming Caps.Still without implementing recorder.StillGrabber fails the selection with: a fault of the build, so its words are a developer's.
var errNoStill = errors.New("Reel cannot take a picture of the screen to choose a region on.")

// The region picker is how a region is chosen where Reel cannot put its overlay's panels over the screen, as under Wayland: Recorder.Still takes one frame of a display, which may go through the system's picker as Start does, a window filling that display shows it frozen, and a drag on it chooses the region, which Return or Record hands to Controller.Select. The recording itself then shows nothing over the screen.

// pickOnStill takes a frame of the display the last region was on, else the main display, and shows it in the region picker over the display the frame shows: the system's picker may have let the user pick another, which Still names, and only when it cannot tell is the hint assumed. A refused permission or a dismissed system picker ends the selection as a failed Start does.
func (o *Overlay) pickOnStill() {
	sg, ok := o.c.deps.Recorder.(recorder.StillGrabber)
	if !ok {
		o.c.fail(errNoStill)
		return
	}
	d := mainDisplay(o.displays)
	if last := o.c.prefs.GetUntracked().LastRegion; last != nil {
		if ld, ok := o.display(last.DisplayID); ok {
			d = ld
		}
	}
	s, displays := o.s, recorderDisplays(o.displays)
	var ctx context.Context
	s.Run(func() { ctx = s.Context() })
	go func() {
		img, picked, err := sg.Still(ctx, d.ID, displays)
		s.Post(func() {
			if o.s != s || o.c.state.GetUntracked() != StateSelecting {
				return
			}
			if err != nil {
				o.c.fail(err)
				return
			}
			o.showStill(o.stillDisplay(d, picked), img)
		})
	}()
}

// stillDisplay is the display a still shows: picked, the one Still named, when the overlay knows it, else hint, the one it was asked for.
func (o *Overlay) stillDisplay(hint core.DisplayInfo, picked string) core.DisplayInfo {
	if d, ok := o.display(picked); picked != "" && ok {
		return d
	}
	return hint
}

// showStill opens the region picker over display d, showing img, a frame of it. Closing the window cancels the selection.
func (o *Overlay) showStill(d core.DisplayInfo, img *image.RGBA) {
	sel := core.NewSignal(o.s, geom.Rect{})
	var w *desktop.Window
	o.s.Run(func() {
		w = desktop.OpenWindow(o.s, desktop.WindowOptions{Title: locales.RegionPickerTitle(o.s), Width: d.Frame.Size.Width, Height: d.Frame.Size.Height, ExcludeFromCapture: excludeFromCapture},
			func(cx *core.Scope) core.Node {
				desktop.SetFullScreen(cx, true, d.ID)
				return o.stillView(cx, d, img, sel)
			})
		if w == nil {
			return
		}
		w.OnClosing(o.s, func(*core.WindowClosing) {
			if o.still == w {
				o.still = nil
				o.c.Cancel()
			}
		})
	})
	o.still = w
}

// commitStill records sel, a region of display d in its local points, closing the picker first; a region too small does nothing.
func (o *Overlay) commitStill(d core.DisplayInfo, sel geom.Rect) {
	if o.c.state.GetUntracked() != StateSelecting {
		return
	}
	t, ok := o.target(pick{kind: recorder.TargetRegion, rect: sel.ToGlobal(geom.FromBounds(d.Frame)), display: d.ID})
	if !ok {
		return
	}
	if w := o.still; w != nil {
		o.still = nil
		w.Close()
	}
	o.c.Select(t)
}

// stillDrag returns the region a drag from start to cur makes on a display of size bounds (local points, origin at its top-left), held to the width-to-height ratio when it is not 0 and kept inside the display.
func stillDrag(start, cur geom.Point, ratio float64, bounds geom.Rect) geom.Rect {
	if ratio > 0 {
		dx, dy := fitAspect(start, cur.X-start.X, cur.Y-start.Y, ratio, bounds)
		return geom.FromCorners(start, geom.Point{X: start.X + dx, Y: start.Y + dy})
	}
	return geom.FromCorners(start, cur).Intersect(bounds)
}

// stillView is the picker's content: the frozen frame, dimmed but for the region dragged on it, with the region's size above it and a pill of what to do with Cancel and Record at the top.
func (o *Overlay) stillView(cx *core.Scope, d core.DisplayInfo, img *image.RGBA, sel *core.Signal[geom.Rect]) core.Node {
	tr := locales.For(cx)
	bounds := geom.Rect{W: float64(d.Frame.Size.Width), H: float64(d.Frame.Size.Height)}
	var start geom.Point
	always := core.KeyOptions{When: core.KeyAlways}
	cx.OnKeyWith("escape", always, o.c.Cancel)
	cx.OnKeyWith("enter", always, func() { o.commitStill(d, sel.GetUntracked()) })
	chosen := func() (geom.Rect, bool) {
		r := sel.Get()
		return r, r.W >= minSide && r.H >= minSide
	}
	dims := func(part int) func() core.Style {
		return func() core.Style {
			r, ok := chosen()
			if !ok {
				if part != 0 {
					return hidden
				}
				r = geom.Rect{}
			}
			box := geom.Rect{W: bounds.W, H: r.Y}
			switch {
			case !ok:
				box = bounds
			case part == 1:
				box = geom.Rect{Y: r.MaxY(), W: bounds.W, H: bounds.H - r.MaxY()}
			case part == 2:
				box = geom.Rect{Y: r.Y, W: r.X, H: r.H}
			case part == 3:
				box = geom.Rect{X: r.MaxX(), Y: r.Y, W: bounds.W - r.MaxX(), H: r.H}
			}
			s := place(box)
			s.Background = dim
			return s
		}
	}
	outline := func() core.Style {
		r, ok := chosen()
		if !ok {
			return hidden
		}
		s := place(r)
		s.BorderWidth, s.BorderColor = 1.5, accent
		return s
	}
	sizeTag := func() core.Style {
		r, ok := chosen()
		if !ok {
			return hidden
		}
		x, y := r.X, r.Y-tagAbove
		if y < barMargin {
			x, y = r.X+barMargin, r.Y+barMargin
		}
		s := at(x, y)
		s.Height, s.Padding, s.CornerRadius, s.Background, s.JustifyContent = core.Pt(24), core.Symmetric(0, 8), radiusXS, accent, core.JustifyCenter
		return s
	}
	record := Button(BtnSpec{TestID: "still-record", Text: tr.Record(), Kind: btnRec, Height: 36, Chip: "⏎",
		Disabled: func() bool { _, ok := chosen(); return !ok }, OnPress: func() { o.commitStill(d, sel.GetUntracked()) }})
	cancel := Button(BtnSpec{TestID: "still-cancel", Text: tr.Cancel(), Kind: btnSecondary, Height: 36, Hint: tr.KeyEsc(), OnPress: o.c.Cancel})
	hintBar := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(48), Padding: core.Edges{Left: 18, Right: 6},
		CornerRadius: pill(48), Background: pillFill, BorderWidth: 1, BorderColor: border, Shadows: shadowToast(), Color: text2, FontFamily: sans, FontSize: 13},
		Children: []core.Node{core.Text{Content: tr.RegionPickerHint()}, cancel, record}}
	return core.View{TestID: "still", Label: tr.RegionPickerLabel(), Style: core.Style{FlexGrow: 1, Cursor: core.CursorCrosshair, Background: core.RGB(0x000000), FontFamily: sans},
		OnPan: func(e core.PanEvent) {
			cur := geom.Point{X: float64(e.Position.X), Y: float64(e.Position.Y)}
			switch e.Phase {
			case core.GestureBegan:
				start = geom.Point{X: cur.X - float64(e.Translation.X), Y: cur.Y - float64(e.Translation.Y)}
			case core.GestureChanged:
			default:
				return
			}
			sel.Set(stillDrag(start, cur, aspectRatio(o.c.prefs.GetUntracked().Aspect), bounds))
		},
		Children: []core.Node{
			core.Image{Source: core.ImageSource{Pixels: img}, ResizeMode: core.Stretch, Label: tr.RegionPickerLabel(), Style: fill()},
			core.View{StyleFunc: dims(0)}, core.View{StyleFunc: dims(1)}, core.View{StyleFunc: dims(2)}, core.View{StyleFunc: dims(3)},
			core.View{StyleFunc: outline, PointerEvents: core.PointerEventsNone},
			core.View{TestID: "still-size", StyleFunc: sizeTag, PointerEvents: core.PointerEventsNone, Children: []core.Node{
				core.Text{Style: core.Style{Color: card, FontFamily: mono, FontSize: 12, FontWeight: core.FontWeightSemibold}, ContentFunc: func() string {
					r, _ := chosen()
					px := r.Pixels(o.scaleOf(d.ID))
					return tr.OverlaySize(px.W, px.H)
				}},
			}},
			core.View{PointerEvents: core.PointerEventsBoxNone,
				Style:    core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(pillTop), AlignItems: core.AlignCenter},
				Children: []core.Node{hintBar}},
		}}
}
