package ui

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/geom"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
)

// Overlay colors: they draw over whatever is on screen, so they do not follow the theme.
var (
	dimColor   = core.RGBA(0x000000, 0.4)
	hoverColor = core.RGB(0x0a84ff)
	hudColor   = core.RGBA(0x1c1c1e, 0.92)
	white      = core.RGB(0xffffff)
)

const (
	// minSide is the smallest width or height, in points, a dragged region keeps; a shorter drag selects nothing.
	minSide = 4
	// barButton, barPad and barGap size the floating bar beside the selection.
	barButton, barPad, barGap = 32, 6, 6
	barWidth                  = 3*barButton + 2*barGap + 2*barPad
	barHeight                 = barButton + 2*barPad
	// barMargin keeps the bar off the selection and the display's edges.
	barMargin = 8
)

// pick is something the overlay can record: a region, a display or a window, with its rectangle in global points and the display it records from.
type pick struct {
	kind    recorder.TargetKind
	rect    geom.Rect
	display string
	window  uint32
}

func (p pick) empty() bool { return p.rect.Empty() }

// Overlay is the selection overlay: one transparent panel over each display, dimming it but for what the user picks, until Controller.Select, then a countdown in the selection's center and, while recording, a dashed border around it in a panel that lets the pointer through. Its panels are kept out of screen captures.
//
// In the panels a drag selects a region, a click selects the window under the pointer (or the display, on the desktop), Space selects the display, the arrow keys move a region (by 10 points with Shift), Shift keeps a dragged region's aspect ratio, Return records and Escape cancels. A bar of icon buttons beside the selection records and toggles the countdown and the pointer.
type Overlay struct {
	app *core.Scope
	c   *Controller

	// s owns what one Open shows, until Close.
	s        *core.Scope
	kind     recorder.TargetKind
	displays []core.DisplayInfo
	windows  []recorder.WindowInfo
	panels   []*desktop.Window
	border   *desktop.Window

	// choice is what Return records; hover what the pointer is over while nothing is chosen; chosen what was handed to Controller.Select, which the countdown and the border show.
	choice, hover, chosen *core.Signal[pick]
	dragging              *core.Signal[bool]

	// pointer is the pointer's last place over a panel, in global points.
	pointer    geom.Point
	hasPointer bool
	// dragStart is where the current drag began, in global points; aspect the width-to-height ratio Shift holds it to, 0 while Shift is up.
	dragStart geom.Point
	aspect    float64
}

// NewOverlay returns the overlay of c, opening its panels under app. Views.OpenOverlay and Views.CloseOverlay are its Open and Close.
func NewOverlay(app *core.Scope, c *Controller) *Overlay {
	return &Overlay{app: app, c: c}
}

// Open shows the overlay asking for a target of kind: the last region recorded comes back selected for a region, if its display is still there.
func (o *Overlay) Open(kind recorder.TargetKind) {
	o.Close()
	displays := core.Untracked(o.app, func() []core.DisplayInfo { return desktop.Monitors(o.app) })
	if len(displays) == 0 {
		o.c.Cancel()
		o.c.ShowError(errors.New("There is no display to record."))
		return
	}
	// The session belongs to the app, whoever runs Open, so that Close alone ends it and what it runs.
	var s *core.Scope
	o.app.Run(func() { s = o.app.Child() })
	o.s, o.kind, o.displays = s, kind, displays
	o.choice = core.NewSignal(s, pick{})
	o.hover = core.NewSignal(s, pick{})
	o.chosen = core.NewSignal(s, pick{})
	o.dragging = core.NewSignal(s, false)
	o.hasPointer, o.aspect = false, 0
	if kind == recorder.TargetRegion {
		if last := o.c.prefs.GetUntracked().LastRegion; last != nil {
			if d, ok := o.display(last.DisplayID); ok {
				dr := geom.FromBounds(d.Frame)
				if r := last.Rect.ToGlobal(dr).Intersect(dr); !r.Empty() {
					o.choice.Set(pick{kind: recorder.TargetRegion, rect: r, display: d.ID})
				}
			}
		}
	}
	o.loadWindows()
	// The panels follow the Controller: the selection panels while selecting and counting down, the border while recording.
	s.Run(func() {
		s.Effect(func() {
			switch o.c.State() {
			case StateSelecting, StateCountdown:
				s.Untrack(o.showPanels)
			case StateStarting, StateRecording, StateStopping:
				s.Untrack(o.showBorder)
			}
		})
	})
}

// Close hides the overlay and its border.
func (o *Overlay) Close() {
	if o.s == nil {
		return
	}
	s := o.s
	o.s, o.panels, o.border, o.windows = nil, nil, nil, nil
	s.Dispose()
}

// loadWindows lists the windows a click can pick. Failing to list them fails the selection of a window, which has nothing else to pick.
func (o *Overlay) loadWindows() {
	rec := o.c.deps.Recorder
	if rec == nil || o.kind == recorder.TargetDisplay {
		return
	}
	s := o.s
	// Scope.Context is the context of the owner running, so it is read under the session for Close to cancel the listing.
	var ctx context.Context
	s.Run(func() { ctx = s.Context() })
	go func() {
		windows, err := rec.Windows(ctx)
		s.Post(func() {
			if err == nil {
				o.windows = windows
				return
			}
			if o.kind == recorder.TargetWindow && o.c.state.GetUntracked() == StateSelecting {
				o.c.fail(err)
			}
		})
	}()
}

// showPanels opens one panel over each display, unless they show.
func (o *Overlay) showPanels() {
	if o.panels != nil {
		return
	}
	o.closeBorder()
	for _, d := range o.displays {
		var cx *core.Scope
		w := desktop.OpenPanel(o.s, desktop.PanelOptions{Width: d.Frame.Size.Width, Height: d.Frame.Size.Height, Transparent: true, ExcludeFromCapture: true},
			func(pcx *core.Scope) core.Node {
				cx = pcx
				return o.panel(pcx, d)
			})
		if w == nil {
			continue
		}
		o.panels = append(o.panels, w)
		// A panel shown with no anchor goes to its default spot, so its frame is set after Show, in the same turn, which AppKit applies before drawing it (M0).
		w.Show()
		if cx != nil {
			desktop.SetWindowFrame(cx, frameOf(geom.FromBounds(d.Frame)))
		}
	}
}

// showBorder closes the selection panels and draws a dashed border around the recording.
func (o *Overlay) showBorder() {
	for _, w := range o.panels {
		w.Close()
	}
	o.panels = nil
	if o.border != nil {
		return
	}
	p := o.chosen.GetUntracked()
	// A window needs no border: the window itself shows what is recorded, and the capture follows it where a border drawn once would not.
	if p.empty() || p.kind == recorder.TargetWindow {
		return
	}
	// A region's border goes just outside it; a display's along its edges.
	frame := p.rect
	if p.kind == recorder.TargetRegion {
		frame = geom.Rect{X: frame.X - 1, Y: frame.Y - 1, W: frame.W + 2, H: frame.H + 2}
	}
	var cx *core.Scope
	w := desktop.OpenPanel(o.s, desktop.PanelOptions{Width: core.Points(frame.W), Height: core.Points(frame.H), Transparent: true,
		NoActivate: true, PointerEvents: desktop.WindowPointerNone, ExcludeFromCapture: true},
		func(pcx *core.Scope) core.Node {
			cx = pcx
			return core.View{TestID: "recording-border", Style: core.Style{FlexGrow: 1, BorderWidth: 1, BorderStyle: core.BorderDashed, BorderColor: recordingRed}}
		})
	if w == nil {
		return
	}
	o.border = w
	w.Show()
	if cx != nil {
		desktop.SetWindowFrame(cx, frameOf(frame))
	}
}

// closeBorder closes the border, as a restart selects again.
func (o *Overlay) closeBorder() {
	if o.border != nil {
		o.border.Close()
		o.border = nil
	}
}

// frameOf is r as a window frame.
func frameOf(r geom.Rect) desktop.WindowFrame {
	return desktop.WindowFrame{X: core.Points(r.X), Y: core.Points(r.Y), Width: core.Points(r.W), Height: core.Points(r.H), Move: true}
}

// place positions a view absolutely at r, in its parent's points.
func place(r geom.Rect) core.Style {
	return core.Style{Position: core.Absolute, Left: core.Pt(core.Points(r.X)), Top: core.Pt(core.Points(r.Y)),
		Width: core.Pt(core.Points(r.W)), Height: core.Pt(core.Points(r.H))}
}

var hidden = core.Style{Display: core.DisplayNone}

// display returns the display whose ID is id.
func (o *Overlay) display(id string) (core.DisplayInfo, bool) {
	for _, d := range o.displays {
		if d.ID == id {
			return d, true
		}
	}
	return core.DisplayInfo{}, false
}

// spot returns what the overlay leaves clear, and whether it was chosen rather than hovered.
func (o *Overlay) spot() (pick, bool) {
	switch o.c.State() {
	case StateSelecting:
		if p := o.choice.Get(); !p.empty() {
			return p, true
		}
		return o.hover.Get(), false
	case StateCountdown:
		return o.chosen.Get(), true
	}
	return pick{}, false
}

// panel is the content of display d's panel.
func (o *Overlay) panel(cx *core.Scope, d core.DisplayInfo) core.Node {
	dr := geom.FromBounds(d.Frame)
	// local is the spot's part on this display, in the panel's points.
	local := func() (geom.Rect, pick, bool) {
		p, chosen := o.spot()
		r := p.rect.Intersect(dr)
		if r.Empty() {
			return geom.Rect{}, p, chosen
		}
		return r.ToLocal(dr), p, chosen
	}
	dim := func(part int) func() core.Style {
		return func() core.Style {
			r, _, _ := local()
			var box geom.Rect
			switch {
			case r.Empty() && part == 0:
				box = geom.Rect{W: dr.W, H: dr.H}
			case r.Empty():
				return hidden
			case part == 0:
				box = geom.Rect{W: dr.W, H: r.Y}
			case part == 1:
				box = geom.Rect{Y: r.MaxY(), W: dr.W, H: dr.H - r.MaxY()}
			case part == 2:
				box = geom.Rect{Y: r.Y, W: r.X, H: r.H}
			default:
				box = geom.Rect{X: r.MaxX(), Y: r.Y, W: dr.W - r.MaxX(), H: r.H}
			}
			s := place(box)
			s.Background = dimColor
			return s
		}
	}
	outline := func() core.Style {
		r, _, chosen := local()
		if r.Empty() {
			return hidden
		}
		s := place(r)
		if chosen {
			s.BorderWidth, s.BorderColor = 1, white
		} else {
			s.BorderWidth, s.BorderColor, s.Background = 2, hoverColor, core.RGBA(0x0a84ff, 0.12)
		}
		return s
	}
	// here reports whether the choice is on this display and the user is choosing.
	here := func() (pick, bool) {
		p := o.choice.Get()
		return p, o.c.State() == StateSelecting && !p.empty() && p.display == d.ID
	}
	sizeLabel := func() core.Style {
		p, ok := here()
		if !ok {
			return hidden
		}
		r := p.rect.ToLocal(dr)
		y := r.Y - 26
		if y < barMargin {
			y = r.Y + barMargin
		}
		return core.Style{Position: core.Absolute, Left: core.Pt(core.Points(r.X)), Top: core.Pt(core.Points(y)),
			Background: hudColor, CornerRadius: 5, Padding: core.Edges{Top: 2, Bottom: 2, Left: 6, Right: 6}}
	}
	countdown := func() core.Style {
		r, p, _ := local()
		if o.c.State() != StateCountdown || r.Empty() || p.display != d.ID {
			return hidden
		}
		s := place(r)
		s.AlignItems, s.JustifyContent = core.AlignCenter, core.JustifyCenter
		return s
	}
	bar := func() core.Style {
		p, ok := here()
		if !ok || o.dragging.Get() {
			return hidden
		}
		at := barPlace(p.rect.ToLocal(dr), dr.W, dr.H)
		return core.Style{Position: core.Absolute, Left: core.Pt(core.Points(at.X)), Top: core.Pt(core.Points(at.Y)),
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: barGap, Padding: core.Edges{Top: barPad, Bottom: barPad, Left: barPad, Right: barPad},
			Background: hudColor, CornerRadius: 12}
	}

	// The first read of the keys held asks the platform for them, so that Shift is known when a drag reads it.
	core.KeyHeld(cx, "shift")
	always := core.KeyOptions{When: core.KeyAlways}
	repeat := core.KeyOptions{When: core.KeyAlways, Repeat: true}
	cx.OnKeyWith("escape", always, o.c.Cancel)
	cx.OnKeyWith("enter", always, o.commit)
	cx.OnKeyWith("space", always, func() { o.chooseDisplay(d) })
	for key, step := range map[string]geom.Point{"left": {X: -1}, "right": {X: 1}, "up": {Y: -1}, "down": {Y: 1}} {
		cx.OnKeyWith(key, repeat, func() { o.nudge(step.X, step.Y) })
		cx.OnKeyWith("shift+"+key, repeat, func() { o.nudge(10*step.X, 10*step.Y) })
	}

	return core.View{TestID: "overlay-" + d.ID, Label: "Choose what to record", NoFocus: true,
		Style:       core.Style{FlexGrow: 1, Cursor: core.CursorCrosshair},
		OnMouseMove: func(e core.MouseEvent) { o.moved(d, e.Position) },
		OnPress:     func(e core.PressEvent) { o.clicked(d, e.Position) },
		OnPan:       func(e core.PanEvent) { o.panned(cx, d, e) },
		Children: []core.Node{
			core.View{StyleFunc: dim(0)}, core.View{StyleFunc: dim(1)}, core.View{StyleFunc: dim(2)}, core.View{StyleFunc: dim(3)},
			core.View{StyleFunc: outline, PointerEvents: core.PointerEventsNone},
			core.View{TestID: "overlay-size", StyleFunc: sizeLabel, PointerEvents: core.PointerEventsNone, Children: []core.Node{
				core.Text{Class: "text-xs font-medium", Style: core.Style{Color: white}, ContentFunc: func() string {
					p, _ := here()
					return fmt.Sprintf("%d × %d", int(math.Round(p.rect.W)), int(math.Round(p.rect.H)))
				}},
			}},
			core.View{StyleFunc: countdown, PointerEvents: core.PointerEventsNone, Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(112), Height: core.Pt(112), CornerRadius: 56, Background: hudColor, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
					Children: []core.Node{core.Text{TestID: "overlay-countdown-left", Style: core.Style{Color: white, FontSize: 64, FontWeight: core.FontWeightSemibold},
						ContentFunc: func() string { return fmt.Sprint(o.c.CountdownLeft()) }}}},
			}},
			core.View{TestID: "overlay-bar", StyleFunc: bar, Children: o.barButtons()},
		}}
}

// barPlace returns where the bar goes for selection r on a display w by h points: under its right end, else above it, else inside its bottom.
func barPlace(r geom.Rect, w, h float64) geom.Point {
	x := math.Min(math.Max(r.MaxX()-barWidth, barMargin), w-barWidth-barMargin)
	y := r.MaxY() + barMargin
	if y+barHeight > h-barMargin {
		y = r.Y - barHeight - barMargin
	}
	if y < barMargin {
		y = r.MaxY() - barHeight - barMargin
	}
	return geom.Point{X: x, Y: y}
}

// barButtons are the floating bar's: record, the countdown and the pointer.
func (o *Overlay) barButtons() []core.Node {
	prefs := func() bool { return o.c.Settings().Countdown > 0 }
	cursor := func() bool { return o.c.Settings().ShowCursor }
	whiteTint := func() core.Color { return white }
	return []core.Node{
		nsui.IconButton{TestID: "overlay-record", Label: "Record", Tooltip: func() string { return "Record (Return)" },
			Icon: lucide.Video, Variant: nsui.IconButtonFilled, Size: barButton, Tint: whiteTint, Fill: func() core.Color { return recordingRed },
			OnPress: o.commit},
		core.View{Style: core.Style{Width: core.Pt(barButton), Height: core.Pt(barButton)}, Children: []core.Node{
			nsui.IconButton{TestID: "overlay-countdown", Label: "Countdown", Size: barButton, Tint: whiteTint, Selected: prefs,
				Tooltip: func() string {
					if n := o.c.Settings().Countdown; n > 0 {
						return fmt.Sprintf("Countdown: %d seconds", n)
					}
					return "Countdown: off"
				},
				Icon: func() *core.SVG {
					if prefs() {
						return lucide.Timer()
					}
					return lucide.TimerOff()
				},
				OnPress: o.toggleCountdown},
			core.Text{PointerEvents: core.PointerEventsNone,
				StyleFunc: func() core.Style {
					if !prefs() {
						return hidden
					}
					return core.Style{Position: core.Absolute, Right: core.Pt(0), Bottom: core.Pt(1), Color: white, FontSize: 9, FontWeight: core.FontWeightBold}
				},
				ContentFunc: func() string { return fmt.Sprintf("%ds", o.c.Settings().Countdown) }},
		}},
		nsui.IconButton{TestID: "overlay-cursor", Label: "Show Pointer", Size: barButton, Tint: whiteTint, Selected: cursor,
			Tooltip: func() string {
				if cursor() {
					return "Pointer: shown"
				}
				return "Pointer: hidden"
			},
			Icon: func() *core.SVG {
				if cursor() {
					return lucide.MousePointer2()
				}
				return lucide.MousePointer2Off()
			},
			OnPress: o.toggleCursor},
	}
}

// toggleCountdown turns the countdown off, or on at 3 seconds.
func (o *Overlay) toggleCountdown() {
	s := o.c.prefs.GetUntracked()
	if s.Countdown > 0 {
		s.Countdown = 0
	} else {
		s.Countdown = 3
	}
	if err := o.c.SetSettings(s); err != nil {
		o.c.ShowError(err)
	}
}

// toggleCursor shows or hides the pointer in recordings.
func (o *Overlay) toggleCursor() {
	s := o.c.prefs.GetUntracked()
	s.ShowCursor = !s.ShowCursor
	if err := o.c.SetSettings(s); err != nil {
		o.c.ShowError(err)
	}
}

// selecting reports whether the overlay takes the pointer and keys for a choice.
func (o *Overlay) selecting() bool { return o.s != nil && o.c.state.GetUntracked() == StateSelecting }

// global converts a point in display d's panel to global points.
func global(d core.DisplayInfo, at core.Point) geom.Point {
	return geom.Point{X: float64(at.X), Y: float64(at.Y)}.ToGlobal(geom.FromBounds(d.Frame))
}

// pickAt returns what a click at p, in global points over display d, picks for the overlay's kind.
func (o *Overlay) pickAt(p geom.Point, d core.DisplayInfo) pick {
	if o.kind == recorder.TargetDisplay {
		return o.displayPick(d)
	}
	for _, w := range o.windows {
		if w.Frame.Contains(p) {
			id := w.DisplayID
			if _, ok := o.display(id); !ok {
				if wd, ok := geom.DisplayFor(o.displays, w.Frame); ok {
					id = wd.ID
				}
			}
			return pick{kind: recorder.TargetWindow, rect: w.Frame, display: id, window: w.ID}
		}
	}
	if o.kind == recorder.TargetRegion {
		return o.displayPick(d)
	}
	return pick{}
}

// displayPick picks display d.
func (o *Overlay) displayPick(d core.DisplayInfo) pick {
	return pick{kind: recorder.TargetDisplay, rect: geom.FromBounds(d.Frame), display: d.ID}
}

// moved follows the pointer over display d's panel, highlighting what a click there picks.
func (o *Overlay) moved(d core.DisplayInfo, at core.Point) {
	if !o.selecting() {
		return
	}
	p := global(d, at)
	o.pointer, o.hasPointer = p, true
	if o.dragging.GetUntracked() {
		return
	}
	o.hover.Set(o.pickAt(p, d))
}

// clicked picks what is under a click on display d's panel, unless it lands in a chosen region.
func (o *Overlay) clicked(d core.DisplayInfo, at core.Point) {
	if !o.selecting() {
		return
	}
	p := global(d, at)
	// A click inside a chosen region leaves it be; one inside a chosen display or window picks again, such as a window on the display.
	if c := o.choice.GetUntracked(); c.kind == recorder.TargetRegion && !c.empty() && c.rect.Contains(p) {
		return
	}
	if pk := o.pickAt(p, d); !pk.empty() {
		o.choice.Set(pk)
	}
}

// panned drags a region on display d's panel, its aspect ratio held while Shift is down.
func (o *Overlay) panned(cx *core.Scope, d core.DisplayInfo, e core.PanEvent) {
	if !o.selecting() || o.kind != recorder.TargetRegion {
		return
	}
	dr := geom.FromBounds(d.Frame)
	switch e.Phase {
	case core.GestureBegan:
		o.dragStart = global(d, core.Point{X: e.Position.X - e.Translation.X, Y: e.Position.Y - e.Translation.Y})
		// Shift held as the drag starts draws a square; pressed during it, it keeps the shape drawn so far.
		o.aspect = 0
		if core.KeyHeld(cx, "shift") {
			o.aspect = 1
		}
		o.dragging.Set(true)
		o.hover.Set(pick{})
	case core.GestureChanged:
	default:
		o.dragging.Set(false)
		if c := o.choice.GetUntracked(); c.kind == recorder.TargetRegion && (c.rect.W < minSide || c.rect.H < minSide) {
			o.choice.Set(pick{})
		}
		return
	}
	at := global(d, e.Position)
	dx, dy := at.X-o.dragStart.X, at.Y-o.dragStart.Y
	if core.KeyHeld(cx, "shift") {
		if o.aspect == 0 {
			o.aspect = 1
			if dx != 0 && dy != 0 {
				o.aspect = math.Abs(dx) / math.Abs(dy)
			}
		}
		dx, dy = holdAspect(dx, dy, o.aspect)
	} else {
		o.aspect = 0
	}
	r := geom.FromCorners(o.dragStart, geom.Point{X: o.dragStart.X + dx, Y: o.dragStart.Y + dy}).Intersect(dr)
	o.choice.Set(pick{kind: recorder.TargetRegion, rect: r, display: d.ID})
}

// holdAspect returns the drag dx, dy grown along one side so that its width over its height is aspect, keeping its direction.
func holdAspect(dx, dy, aspect float64) (float64, float64) {
	w, h := math.Abs(dx), math.Abs(dy)
	if w >= h*aspect {
		h = w / aspect
	} else {
		w = h * aspect
	}
	return math.Copysign(w, dx), math.Copysign(h, dy)
}

// chooseDisplay picks the display under the pointer, or d, whose panel has the keyboard.
func (o *Overlay) chooseDisplay(d core.DisplayInfo) {
	if !o.selecting() || o.kind == recorder.TargetWindow {
		return
	}
	if o.hasPointer {
		if at, ok := geom.DisplayAt(o.displays, o.pointer); ok {
			d = at
		}
	}
	o.choice.Set(o.displayPick(d))
}

// nudge moves a chosen region by dx and dy points, within its display.
func (o *Overlay) nudge(dx, dy float64) {
	if !o.selecting() {
		return
	}
	c := o.choice.GetUntracked()
	d, ok := o.display(c.display)
	if c.kind != recorder.TargetRegion || c.empty() || !ok {
		return
	}
	c.rect = c.rect.Offset(dx, dy).Clamp(geom.FromBounds(d.Frame))
	o.choice.Set(c)
}

// commit records the choice; during the countdown it starts recording at once.
func (o *Overlay) commit() {
	if o.s == nil {
		return
	}
	switch o.c.state.GetUntracked() {
	case StateCountdown:
		o.c.StartRecording()
	case StateSelecting:
		p := o.choice.GetUntracked()
		t, ok := o.target(p)
		if !ok {
			return
		}
		if t.Kind == recorder.TargetRegion {
			// The countdown and the border show the region snapped to pixels, as it is recorded.
			d, _ := o.display(t.DisplayID)
			p.rect = t.Rect.ToGlobal(geom.FromBounds(d.Frame))
		}
		o.chosen.Set(p)
		o.c.Select(t)
	}
}

// target returns the recorder's target for p.
func (o *Overlay) target(p pick) (recorder.Target, bool) {
	d, ok := o.display(p.display)
	if p.empty() || !ok {
		return recorder.Target{}, false
	}
	scale := float64(d.Scale)
	if scale <= 0 {
		scale = 1
	}
	switch p.kind {
	case recorder.TargetRegion:
		dr := geom.FromBounds(d.Frame)
		r := p.rect.Intersect(dr)
		if r.W < minSide || r.H < minSide {
			return recorder.Target{}, false
		}
		local := r.ToLocal(dr).Snap(scale).Clamp(geom.Rect{W: dr.W, H: dr.H})
		return recorder.Target{Kind: recorder.TargetRegion, DisplayID: d.ID, Rect: local, Scale: scale}, true
	case recorder.TargetDisplay:
		return recorder.Target{Kind: recorder.TargetDisplay, DisplayID: d.ID, Scale: scale}, true
	case recorder.TargetWindow:
		return recorder.Target{Kind: recorder.TargetWindow, DisplayID: d.ID, WindowID: p.window, Scale: scale}, true
	}
	return recorder.Target{}, false
}
