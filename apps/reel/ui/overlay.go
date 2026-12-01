package ui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
)

// Overlay colors: they draw over whatever is on screen, so they are fixed tokens rather than palette roles.
var (
	// thirdsColor is the rule-of-thirds lines inside a chosen region; hoverFill what the pointer is over while nothing is chosen.
	thirdsColor = core.RGBA(0x0B5E73, 0.22)
	hoverFill   = core.RGBA(0x0B5E73, 0.08)
	// countdownLine outlines the target during the countdown, countdownTint darkens inside it; frameLine is the recording frame's dashed line.
	countdownLine = core.RGBA(0xE11D48, 0.8)
	countdownTint = core.RGBA(0x08090C, 0.25)
	frameLine     = core.RGBA(0xE11D48, 0.55)
	// pillFill is the hint pill's and the label card's fill, near-solid in place of the design's blurred material, which a transparent panel cannot draw behind a rounded view (https://github.com/nsgo-dev/nsgo/issues/2862).
	pillFill = core.RGBA(0xFFFFFF, 0.96)
	// captionShadow lifts the countdown's caption off any screen.
	captionShadow = core.RGBA(0x0A2832, 0.5)
)

// The overlay's copy.
const (
	hintRegionNew     = "Drag anywhere for a new selection"
	hintRegionEdit    = "Drag inside to move · drag corners to resize"
	hintRegionRatio   = "Ratio locks the shape"
	hintWindow        = "Move the pointer to highlight a window, click to record"
	hintDisplay       = "Click a screen to choose it, or press Space"
	windowCardSub     = "Click to record this window · %d×%d"
	captionRegion     = "Recording · Region"
	captionDisplay    = "Recording · Screen"
	captionWindow     = "Recording · Window “%s”"
	freeAspectLabel   = "Free"
	countdownTooltip  = "Countdown: %d seconds"
	countdownOff      = "Countdown: off"
	pointerShownTip   = "Pointer: shown"
	pointerHiddenTip  = "Pointer: hidden"
	cancelText        = "Cancel"
	cancelTooltip     = "Cancel  Esc"
	startNowText      = "Start now"
	recordText        = "Record"
	aspectGroupLabel  = "Aspect ratio"
	overlayPanelLabel = "Choose what to record"
)

const (
	// minSide is the smallest width or height, in points, a dragged region keeps; a shorter drag selects nothing.
	minSide = 4
	// dragThreshold is how far, in points, a drag outside the chosen region goes before it starts a new one.
	dragThreshold = 6
	// handleSize is a corner handle's side, handleOffset where it starts from its corner, handleReach how near a corner a drag starts resizing.
	handleSize, handleOffset, handleReach = 14, 8, 12
	// barH is the toolbar's height; barBelow its gap from the selection; barMinTop the highest it goes, under the hint pill; barMargin keeps it and the size tag off the display's edges.
	barH, barBelow, barMinTop, barMargin = 52, 18, 56, 8
	// barGuess is the toolbar's width until it has been laid out.
	barGuess = 620
	// barBox is the width of the box the toolbar is centred in, wider than the toolbar so that it never squeezes it.
	barBox = 1600
	// tagAbove is how far above the selection's top the size tag sits.
	tagAbove = 34
	// pillTop is the hint pill's distance from the display's top.
	pillTop = 10
	// ringSize is the countdown ring's side, ringRadius its circle's radius.
	ringSize, ringRadius = 180, 84
	// bracketSize and bracketWidth size the recording frame's corner brackets.
	bracketSize, bracketWidth = 22, 3
	// followEvery is how often the frame around a recorded window follows it.
	followEvery = 500 * time.Millisecond
)

// pick is something the overlay can record: a region, a display or a window, with its rectangle in global points and the display it records from.
type pick struct {
	kind    recorder.TargetKind
	rect    geom.Rect
	display string
	window  uint32
	// app names a window's application.
	app string
}

func (p pick) empty() bool { return p.rect.Empty() }

// dragMode is what a drag on a panel does.
type dragMode int

const (
	// dragNew draws a new region once it passes dragThreshold.
	dragNew dragMode = iota
	// dragMove moves the chosen region.
	dragMove
	// dragResize resizes the chosen region from the corner opposite the one dragged.
	dragResize
)

// Overlay is the selection overlay: one transparent panel over each display, dimming it but for what the user picks, until Controller.Select, then a countdown in the selection, and, while recording, a dashed frame with red corners around it in a panel that lets the pointer through. Its panels are kept out of screen captures.
//
// In the panels a drag draws a region, a drag inside a chosen region moves it and a drag on a corner resizes it; a click selects the window under the pointer (and records it when choosing a window), or the display, on the desktop. Space selects the display, or starts at once during the countdown; the arrow keys move a region (by 10 points with Shift); the chosen aspect ratio, or else Shift, holds a region's shape; Return records and Escape cancels. A hint pill at the top always offers Cancel, and a toolbar under the selection chooses the aspect ratio, toggles the countdown and the pointer, and records.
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
	// still is the region picker's window while it shows (regionpick.go).
	still *desktop.Window

	// choice is what Return records; hover what the pointer is over while nothing is chosen; chosen what was handed to Controller.Select, which the countdown and the frame show.
	choice, hover, chosen *core.Signal[pick]
	dragging              *core.Signal[bool]
	// pointerDisplay is the ID of the display the pointer was last over, "" before it moved.
	pointerDisplay *core.Signal[string]
	// barWidth is the toolbar's laid-out width.
	barWidth *core.Signal[float64]
	// borderAt is where the recording frame is, in global points, and borderShown whether it shows. Tests read them, as nsgotest keeps the frame panel's window commands in the panel's own model, out of their reach (https://github.com/nsgo-dev/nsgo/issues/2876).
	borderAt    *core.Signal[geom.Rect]
	borderShown *core.Signal[bool]

	// pointer is the pointer's last place over a panel, in global points.
	pointer    geom.Point
	hasPointer bool
	// dragStart is where the current drag began, in global points; dragFrom the region it began on; dragCorner the corner a resize drags and dragAnchor the one it keeps; dragLive whether the drag has passed dragThreshold; aspect the width-to-height ratio Shift holds a free region to, 0 while Shift is up.
	dragStart              geom.Point
	drag                   dragMode
	dragFrom               geom.Rect
	dragCorner, dragAnchor geom.Point
	dragLive               bool
	aspect                 float64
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
	o.pointerDisplay = core.NewSignal(s, "")
	o.barWidth = core.NewSignal(s, float64(barGuess))
	o.borderAt = core.NewSignal(s, geom.Rect{})
	o.borderShown = core.NewSignal(s, false)
	o.hasPointer, o.aspect, o.dragLive = false, 0, false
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
	if kind == recorder.TargetRegion && o.c.Caps().Still {
		// Where panels cannot be placed over the screen, a region is chosen on a frozen frame of it instead (regionpick.go), and nothing shows over the screen afterwards.
		o.pickOnStill()
		return
	}
	o.loadWindows()
	// The panels follow the Controller: the selection panels while selecting and counting down, the frame while recording.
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

// Close hides the overlay and its frame.
func (o *Overlay) Close() {
	if o.s == nil {
		return
	}
	s := o.s
	o.s, o.panels, o.border, o.windows, o.still = nil, nil, nil, nil, nil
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
		w := desktop.OpenPanel(o.s, desktop.PanelOptions{Width: d.Frame.Size.Width, Height: d.Frame.Size.Height, Transparent: true, ExcludeFromCapture: excludeFromCapture},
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

// showBorder closes the selection panels and draws the recording frame around what is recorded: a dashed line with red corner brackets, which follows a recorded window as it moves.
func (o *Overlay) showBorder() {
	for _, w := range o.panels {
		w.Close()
	}
	o.panels = nil
	if o.border != nil {
		return
	}
	p := o.chosen.GetUntracked()
	if p.empty() || !showsFrame(p.kind, o.c.Caps()) {
		return
	}
	frame := frameAround(p)
	var cx *core.Scope
	w := desktop.OpenPanel(o.s, desktop.PanelOptions{Width: core.Points(frame.W), Height: core.Points(frame.H), Transparent: true,
		NoActivate: true, PointerEvents: desktop.WindowPointerNone, ExcludeFromCapture: excludeFromCapture},
		func(pcx *core.Scope) core.Node {
			cx = pcx
			return recordingFrame(pcx)
		})
	if w == nil {
		return
	}
	o.border = w
	w.Show()
	if cx != nil {
		desktop.SetWindowFrame(cx, frameOf(frame))
	}
	o.borderAt.Set(frame)
	o.borderShown.Set(true)
	if p.kind == recorder.TargetWindow && cx != nil {
		o.followWindow(w, cx, p.window)
	}
}

// showsFrame reports whether the recording frame shows around a target of kind: always where Reel's windows stay out of recordings (Caps.ExcludesSelf), and elsewhere only around a region or a window, which it sits just outside of, as along a display's edges it would be recorded.
func showsFrame(kind recorder.TargetKind, caps recorder.Caps) bool {
	return caps.ExcludesSelf || kind != recorder.TargetDisplay
}

// frameAround is where the recording frame goes for p: just outside a region or a window, along a display's edges.
func frameAround(p pick) geom.Rect {
	if p.kind == recorder.TargetDisplay {
		return p.rect
	}
	return geom.Rect{X: p.rect.X - 1, Y: p.rect.Y - 1, W: p.rect.W + 2, H: p.rect.H + 2}
}

// recordingFrame is the recording frame's content: a dashed line with a red bracket in each corner, fading in unless the user asks for reduced motion. The fade runs on an AnimatedValue, as NSGo offers no custom keyframe stops for the design's entry animation (https://github.com/nsgo-dev/nsgo/issues/2873).
func recordingFrame(cx *core.Scope) core.Node {
	style := core.Style{FlexGrow: 1, BorderWidth: 1, BorderStyle: core.BorderDashed, BorderColor: frameLine}
	if !cx.Env().ReduceMotion() {
		fade := core.NewAnimatedValue(cx, 0)
		cx.StartAnimation(core.Timing(fade, 1, core.TimingConfig{Duration: 450 * time.Millisecond, Easing: core.BezierEasing(easeOut)}), nil)
		style.Animated = &core.AnimatedStyle{Opacity: fade}
	}
	bar := func(left, top, right, bottom *core.Points, w, h core.Points) core.Node {
		s := core.Style{Position: core.Absolute, Width: core.Pt(w), Height: core.Pt(h), Background: rec}
		if left != nil {
			s.Left = core.Pt(*left)
		}
		if top != nil {
			s.Top = core.Pt(*top)
		}
		if right != nil {
			s.Right = core.Pt(*right)
		}
		if bottom != nil {
			s.Bottom = core.Pt(*bottom)
		}
		return core.View{Style: s}
	}
	zero := core.Points(-1)
	var brackets []core.Node
	for _, corner := range []struct{ left, top bool }{{true, true}, {false, true}, {true, false}, {false, false}} {
		var l, t, r, b *core.Points
		if corner.left {
			l = &zero
		} else {
			r = &zero
		}
		if corner.top {
			t = &zero
		} else {
			b = &zero
		}
		brackets = append(brackets, bar(l, t, r, b, bracketSize, bracketWidth), bar(l, t, r, b, bracketWidth, bracketSize))
	}
	return core.View{TestID: "recording-border", Style: style, PointerEvents: core.PointerEventsNone, Children: brackets}
}

// followWindow keeps the frame w, whose scope is cx, around window id while it records: every followEvery it asks the recorder where the window is, moves the frame there and hides it while the window is gone.
func (o *Overlay) followWindow(w *desktop.Window, cx *core.Scope, id uint32) {
	rec := o.c.deps.Recorder
	s := o.s
	if rec == nil {
		return
	}
	var tick func()
	tick = func() {
		if o.border != w {
			return
		}
		var ctx context.Context
		s.Run(func() { ctx = s.Context() })
		go func() {
			windows, err := rec.Windows(ctx)
			s.Post(func() {
				if o.border != w {
					return
				}
				// A failed listing leaves the frame where it is until the next one.
				if err == nil {
					o.placeFrame(w, cx, windows, id)
				}
				s.Run(func() { s.AfterFunc(followEvery, tick) })
			})
		}()
	}
	s.Run(func() { s.AfterFunc(followEvery, tick) })
}

// placeFrame moves the frame w around window id among windows, or hides it when the window is not there.
func (o *Overlay) placeFrame(w *desktop.Window, cx *core.Scope, windows []recorder.WindowInfo, id uint32) {
	for _, win := range windows {
		if win.ID != id {
			continue
		}
		frame := frameAround(pick{kind: recorder.TargetWindow, rect: win.Frame})
		if !o.borderShown.GetUntracked() {
			w.Show()
			o.borderShown.Set(true)
		} else if frame == o.borderAt.GetUntracked() {
			return
		}
		desktop.SetWindowFrame(cx, frameOf(frame))
		o.borderAt.Set(frame)
		return
	}
	if o.borderShown.GetUntracked() {
		w.Hide()
		o.borderShown.Set(false)
	}
}

// closeBorder closes the frame, as a restart selects again.
func (o *Overlay) closeBorder() {
	if o.border != nil {
		o.border.Close()
		o.border = nil
		o.borderShown.Set(false)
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

// at positions a view absolutely with its top-left corner at x, y in its parent's points.
func at(x, y float64) core.Style {
	return core.Style{Position: core.Absolute, Left: core.Pt(core.Points(x)), Top: core.Pt(core.Points(y))}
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

// scaleOf returns the backing scale of display id, 1 when unknown.
func (o *Overlay) scaleOf(id string) float64 {
	if d, ok := o.display(id); ok && d.Scale > 0 {
		return float64(d.Scale)
	}
	return 1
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

// hintDisplay returns the ID of the display the hint pill shows on: the one under the pointer, else the choice's, else the main display.
func (o *Overlay) hintDisplay() string {
	if id := o.pointerDisplay.Get(); id != "" {
		return id
	}
	if p := o.choice.Get(); !p.empty() {
		return p.display
	}
	for _, d := range o.displays {
		if d.Main {
			return d.ID
		}
	}
	return o.displays[0].ID
}

// aspectRatio returns the width-to-height ratio of settings.Aspects' name, 0 for a free region.
func aspectRatio(name string) float64 {
	for _, a := range settings.Aspects {
		if a.Name == name && a.H > 0 {
			return float64(a.W) / float64(a.H)
		}
	}
	return 0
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
	// roundHover reports whether the spot is a window the pointer is over, which the outline rounds and dims around with a spread shadow, as the four square dims would leave its corners bright.
	roundHover := func(p pick, chosen bool) bool {
		return !chosen && p.kind == recorder.TargetWindow && o.c.State() != StateCountdown
	}
	dims := func(part int) func() core.Style {
		return func() core.Style {
			r, p, chosen := local()
			var box geom.Rect
			switch {
			case !r.Empty() && roundHover(p, chosen):
				return hidden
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
			if !desktop.Transparent(cx) {
				// An opaque panel, where the desktop does not composite, would hide the screen under the dimming; the outline alone marks the choice.
				return hidden
			}
			s := place(box)
			s.Background = dim
			return s
		}
	}
	// editing reports the chosen region on this display, in the panel's points, while the user is choosing and not dragging a new one.
	editing := func() (geom.Rect, bool) {
		p := o.choice.Get()
		if o.c.State() != StateSelecting || p.empty() || p.kind != recorder.TargetRegion || p.display != d.ID {
			return geom.Rect{}, false
		}
		return p.rect.Intersect(dr).ToLocal(dr), true
	}
	outline := func() core.Style {
		r, p, chosen := local()
		if r.Empty() {
			return hidden
		}
		s := place(r)
		switch {
		case o.c.State() == StateCountdown:
			s.BorderWidth, s.BorderStyle, s.BorderColor, s.Background = 1.5, core.BorderDashed, countdownLine, countdownTint
		case chosen:
			s.BorderWidth, s.BorderColor = 1.5, accent
			if p.kind == recorder.TargetRegion {
				s.Cursor = core.CursorMove
			}
		default:
			s.BorderWidth, s.BorderColor, s.Background = 3, accent, hoverFill
			if roundHover(p, chosen) && desktop.Transparent(cx) {
				// The design's box-shadow 0 0 0 9999px: spread far enough to cover the display from anywhere on it.
				s.CornerRadius, s.Shadows = 22, []core.BoxShadow{{Spread: core.Points(max(dr.W, dr.H)), Color: dim}}
			}
		}
		return s
	}
	// third is a rule-of-thirds line across the chosen region: vertical at a third (1) or two thirds (2) of its width, or horizontal.
	third := func(vertical bool, n float64) core.View {
		return core.View{PointerEvents: core.PointerEventsNone, StyleFunc: func() core.Style {
			r, ok := editing()
			if !ok {
				return hidden
			}
			if vertical {
				return place(geom.Rect{X: r.X + r.W*n/3, Y: r.Y, W: 1, H: r.H})
			}
			return place(geom.Rect{X: r.X, Y: r.Y + r.H*n/3, W: r.W, H: 1})
		}, Style: core.Style{Background: thirdsColor}}
	}
	// handle is the chosen region's corner handle at the right (or left) and bottom (or top).
	handle := func(right, bottom bool) core.View {
		cursor := core.CursorNwseResize
		if right != bottom {
			cursor = core.CursorNeswResize
		}
		return core.View{StyleFunc: func() core.Style {
			r, ok := editing()
			if !ok || o.dragging.Get() && o.drag == dragNew {
				return hidden
			}
			x, y := r.X-handleOffset, r.Y-handleOffset
			if right {
				x += r.W
			}
			if bottom {
				y += r.H
			}
			s := place(geom.Rect{X: x, Y: y, W: handleSize, H: handleSize})
			s.Background, s.BorderWidth, s.BorderColor, s.CornerRadius, s.Cursor = card, 2, accent, 3, cursor
			return s
		}}
	}
	// here reports whether the choice is on this display and the user is choosing.
	here := func() (pick, bool) {
		p := o.choice.Get()
		return p, o.c.State() == StateSelecting && !p.empty() && p.display == d.ID
	}
	sizeTag := func() core.Style {
		p, ok := here()
		if !ok {
			return hidden
		}
		r := p.rect.Intersect(dr).ToLocal(dr)
		x, y := r.X, r.Y-tagAbove
		if y < barMargin {
			x, y = r.X+barMargin, r.Y+barMargin
		}
		s := at(x, y)
		s.Height, s.Padding, s.CornerRadius, s.Background, s.JustifyContent = core.Pt(24), core.Symmetric(0, 8), radiusXS, accent, core.JustifyCenter
		return s
	}
	hint := func() core.Style {
		if o.c.State() != StateSelecting || o.hintDisplay() != d.ID {
			return hidden
		}
		return core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(pillTop), AlignItems: core.AlignCenter}
	}
	bar := func() core.Style {
		p, ok := here()
		if !ok || o.dragging.Get() {
			return hidden
		}
		bw := o.barWidth.Get()
		pos := barPlace(p.rect.Intersect(dr).ToLocal(dr), bw, dr.W, dr.H)
		s := at(pos.X+bw/2-barBox/2, pos.Y)
		s.Width, s.Direction, s.JustifyContent = core.Pt(barBox), core.Row, core.JustifyCenter
		return s
	}
	windowCard := func() core.Style {
		r, p, chosen := local()
		if chosen || r.Empty() || p.kind != recorder.TargetWindow || o.kind != recorder.TargetWindow || o.c.State() != StateSelecting {
			return hidden
		}
		s := place(r)
		s.AlignItems, s.JustifyContent = core.AlignCenter, core.JustifyCenter
		return s
	}
	countdown := func() core.Style {
		r, p, _ := local()
		if o.c.State() != StateCountdown || r.Empty() || p.display != d.ID {
			return hidden
		}
		s := place(r)
		s.AlignItems, s.JustifyContent, s.Gap = core.AlignCenter, core.JustifyCenter, 28
		return s
	}

	// The first read of the keys held asks the platform for them, so that Shift is known when a drag reads it.
	core.KeyHeld(cx, "shift")
	always := core.KeyOptions{When: core.KeyAlways}
	repeat := core.KeyOptions{When: core.KeyAlways, Repeat: true}
	cx.OnKeyWith("escape", always, o.c.Cancel)
	cx.OnKeyWith("enter", always, o.commit)
	cx.OnKeyWith("space", always, func() {
		// Space starts at once during the countdown; while choosing it picks the display.
		if o.c.state.GetUntracked() == StateCountdown {
			o.c.SkipCountdown()
			return
		}
		o.chooseDisplay(d)
	})
	for key, step := range map[string]geom.Point{"left": {X: -1}, "right": {X: 1}, "up": {Y: -1}, "down": {Y: 1}} {
		cx.OnKeyWith(key, repeat, func() { o.nudge(step.X, step.Y) })
		cx.OnKeyWith("shift+"+key, repeat, func() { o.nudge(10*step.X, 10*step.Y) })
	}

	return core.View{TestID: "overlay-" + d.ID, Label: overlayPanelLabel, NoFocus: true,
		Style:       core.Style{FlexGrow: 1, Cursor: core.CursorCrosshair, FontFamily: sans},
		OnMouseMove: func(e core.MouseEvent) { o.moved(d, e.Position) },
		OnPress:     func(e core.PressEvent) { o.clicked(d, e.Position) },
		OnPan:       func(e core.PanEvent) { o.panned(cx, d, e) },
		Children: []core.Node{
			core.View{StyleFunc: dims(0)}, core.View{StyleFunc: dims(1)}, core.View{StyleFunc: dims(2)}, core.View{StyleFunc: dims(3)},
			core.View{StyleFunc: outline},
			third(true, 1), third(true, 2), third(false, 1), third(false, 2),
			handle(false, false), handle(true, false), handle(false, true), handle(true, true),
			core.View{TestID: "overlay-size", StyleFunc: sizeTag, PointerEvents: core.PointerEventsNone, Children: []core.Node{
				core.Text{Style: core.Style{Color: card, FontFamily: mono, FontSize: 12, FontWeight: core.FontWeightSemibold}, ContentFunc: func() string {
					p, _ := here()
					px := p.rect.Intersect(dr).Pixels(o.scaleOf(d.ID))
					return fmt.Sprintf("%d × %d", px.W, px.H)
				}},
			}},
			core.View{StyleFunc: windowCard, PointerEvents: core.PointerEventsNone, Children: []core.Node{o.windowLabel(d)}},
			core.View{StyleFunc: countdown, PointerEvents: core.PointerEventsBoxNone, Children: o.countdownView(cx)},
			core.View{StyleFunc: bar, PointerEvents: core.PointerEventsBoxNone, Children: []core.Node{o.toolbar()}},
			core.View{StyleFunc: hint, PointerEvents: core.PointerEventsBoxNone, Children: []core.Node{o.hintPill()}},
		}}
}

// barPlace returns where the toolbar, bw points wide, goes for selection r on a display w by h points: centred under it, else above it, no higher than barMinTop, within the display's edges.
func barPlace(r geom.Rect, bw, w, h float64) geom.Point {
	x := r.X + r.W/2 - bw/2
	x = math.Max(math.Min(x, w-bw-barMargin), barMargin)
	y := r.MaxY() + barBelow
	if y+barH > h-barMargin {
		y = math.Min(math.Max(r.Y-barBelow-barH, barMinTop), h-barH-barMargin)
	}
	return geom.Point{X: x, Y: y}
}

// hintPill is the pill at the top of the display under the pointer while choosing: what the mouse does, then a button that cancels. Only its button takes the pointer.
func (o *Overlay) hintPill() core.Node {
	var parts []string
	switch o.kind {
	case recorder.TargetRegion:
		parts = []string{hintRegionNew, hintRegionEdit, hintRegionRatio}
	case recorder.TargetWindow:
		parts = []string{hintWindow}
	default:
		parts = []string{hintDisplay}
	}
	none := core.PointerEventsNone
	var children []core.Node
	for i, p := range parts {
		if i > 0 {
			children = append(children, core.Text{Content: "|", PointerEvents: none, Style: core.Style{Color: toggleOff}})
		}
		children = append(children, core.Text{Content: p, PointerEvents: none})
	}
	children = append(children, core.Func(func(cx *core.Scope) core.Node {
		return core.View{TestID: "overlay-cancel", Role: core.RoleButton, Label: cancelText, HitSlop: hitSlop(0, 28),
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pt(28), Padding: core.Symmetric(0, 12), CornerRadius: pill(28),
				Background: line, Color: ink, FontSize: 12, FontWeight: core.FontWeightMedium,
				Transition: controlTransition(cx), Hover: &core.Style{Shadows: []core.BoxShadow{hoverShade()}}, Active: pressScale(), FocusVisible: focusRing()},
			OnPress: func(core.PressEvent) { o.c.Cancel() },
			Children: []core.Node{
				core.Text{Content: cancelText},
				core.Text{Content: "Esc", Style: core.Style{Color: muted, FontFamily: mono, FontSize: 11}},
			}}
	}))
	return core.View{PointerEvents: core.PointerEventsBoxNone,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Height: core.Pt(36), Padding: core.Edges{Left: 16, Right: 4},
			CornerRadius: pill(36), Background: pillFill, BorderWidth: 1, BorderColor: border, Shadows: shadowToast(),
			Color: text2, FontFamily: sans, FontSize: 13},
		Children: children}
}

// windowLabel is the card in the middle of the window the pointer is over, on display d: its application and its size in pixels.
func (o *Overlay) windowLabel(d core.DisplayInfo) core.Node {
	return core.View{Style: core.Style{Padding: core.Symmetric(14, 20), CornerRadius: 26, Background: pillFill, BorderWidth: 1, BorderColor: border,
		AlignItems: core.AlignCenter, Gap: 4, Shadows: shadowToast()},
		Children: []core.Node{
			core.Text{Style: core.Style{Color: ink, FontSize: 16, FontWeight: core.FontWeightSemibold}, ContentFunc: func() string { return o.hover.Get().app }},
			core.Text{Style: core.Style{Color: text2, FontSize: 13}, ContentFunc: func() string {
				p := o.hover.Get()
				px := p.rect.Pixels(o.scaleOf(p.display))
				return fmt.Sprintf(windowCardSub, px.W, px.H)
			}},
		}}
}

// countdownView is the countdown in the chosen target: a ring that empties around the seconds left, what is about to be recorded, and buttons to start at once or cancel.
func (o *Overlay) countdownView(cx *core.Scope) []core.Node {
	reduce := cx.Env().ReduceMotion()
	// frac is the part of the ring still red, which slides down over each second.
	frac := core.NewSignal(cx, 0.0)
	var run *core.AnimationRun
	shown := false
	// pop scales and fades each new digit in, on AnimatedValues, as NSGo offers no custom keyframe stops for the design's pop (https://github.com/nsgo-dev/nsgo/issues/2873).
	scale, fade := core.NewAnimatedValue(cx, 1), core.NewAnimatedValue(cx, 1)
	cx.Effect(func() {
		left, total := o.c.CountdownLeft(), o.c.CountdownTotal()
		if total <= 0 || left <= 0 {
			shown = false
			return
		}
		to := float64(left-1) / float64(total)
		cx.Untrack(func() {
			if run != nil {
				run.Stop()
				run = nil
			}
			if !shown {
				frac.Set(to)
			} else {
				// The ring slides linearly through each second: a zero Easing is linear.
				run = cx.Tween(frac.GetUntracked(), to, core.TimingConfig{Duration: time.Second}, frac.Set, nil)
			}
			shown = true
			if !reduce {
				scale.Set(1.3)
				fade.Set(0)
				pop := core.TimingConfig{Duration: panelIn, Easing: core.BezierEasing(easeOut)}
				cx.StartAnimation(core.Timing(scale, 1, pop), nil)
				cx.StartAnimation(core.Timing(fade, 1, pop), nil)
			}
		})
	})
	ring := core.Canvas{Style: core.Style{Width: core.Pt(ringSize), Height: core.Pt(ringSize)},
		Draw: func(dr *core.Drawing, _ core.Size) {
			const c = ringSize / 2
			dr.BeginPath().Arc(c, c, ringRadius, 0, 2*math.Pi, false)
			dr.SetFillColor(core.RGBA(0xFFFFFF, 0.96)).Fill()
			dr.SetStrokeColor(track).SetLineWidth(4).Stroke()
			if f := frac.Get(); f > 0 {
				start := float32(-math.Pi / 2)
				dr.BeginPath().Arc(c, c, ringRadius, start, start+float32(2*math.Pi*f), false)
				dr.SetStrokeColor(recDot).SetLineWidth(4).SetLineCap(core.CapRound).Stroke()
			}
		}}
	digit := core.View{PointerEvents: core.PointerEventsNone,
		Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Animated: &core.AnimatedStyle{Scale: scale, Opacity: fade}},
		Children: []core.Node{core.Text{TestID: "overlay-countdown-left", Style: core.Style{Color: ink, FontFamily: mono, FontSize: 88, FontWeight: core.FontWeightSemibold},
			ContentFunc: func() string { return fmt.Sprint(o.c.CountdownLeft()) }}}}
	caption := core.Text{PointerEvents: core.PointerEventsNone,
		Style: core.Style{Color: card, FontSize: 15, FontWeight: core.FontWeightMedium, TextShadowColor: captionShadow, TextShadowOffset: core.Point{Y: 1}, TextShadowRadius: 8},
		ContentFunc: func() string {
			p := o.chosen.Get()
			switch p.kind {
			case recorder.TargetDisplay:
				return captionDisplay
			case recorder.TargetWindow:
				return fmt.Sprintf(captionWindow, p.app)
			}
			return captionRegion
		}}
	return []core.Node{
		core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{Width: core.Pt(ringSize), Height: core.Pt(ringSize)}, Children: []core.Node{ring, digit}},
		caption,
		core.View{Style: core.Style{Direction: core.Row, Gap: 12}, Children: []core.Node{
			Button(BtnSpec{TestID: "overlay-start-now", Text: startNowText, Kind: btnInk, Height: 44, Hint: "Space", OnPress: o.c.SkipCountdown}),
			Button(BtnSpec{TestID: "overlay-countdown-cancel", Text: cancelText, Kind: btnSecondary, Height: 44, Hint: "Esc", OnPress: o.c.Cancel}),
		}},
	}
}

// toolbar is the floating bar under the selection: cancel, the aspect ratio for a region, the countdown and pointer toggles, and record. It keeps presses and drags on it from reaching the panel.
func (o *Overlay) toolbar() core.Node {
	countdownOn := func() bool { return o.c.Settings().Countdown > 0 }
	cursorOn := func() bool { return o.c.Settings().ShowCursor }
	options := make([]Option[string], len(settings.Aspects))
	for i, a := range settings.Aspects {
		label, id := a.Name, strings.ReplaceAll(a.Name, ":", "x")
		if a.Name == "" {
			label, id = freeAspectLabel, "free"
		}
		options[i] = Option[string]{Value: a.Name, Label: label, TestID: "overlay-ratio-" + id}
	}
	items := []core.Node{
		IconBtn("overlay-cancel-bar", cancelText, cancelTooltip, lucide.X(), 40, toneNeutral, o.c.Cancel),
		Divider(true, 24),
	}
	if o.kind == recorder.TargetRegion {
		items = append(items,
			ToolbarSegmented("overlay-ratio", aspectGroupLabel, options, func() string { return o.c.Settings().Aspect }, o.setAspect),
			Divider(true, 24))
	}
	items = append(items,
		core.View{Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), FlexShrink: core.NoShrink}, Children: []core.Node{
			core.Dynamic(func(*core.Scope) core.Node {
				if n := o.c.Settings().Countdown; n > 0 {
					return IconBtn("overlay-countdown", "Countdown", fmt.Sprintf(countdownTooltip, n), lucide.Timer(), 40, toneOn, o.toggleCountdown)
				}
				return IconBtn("overlay-countdown", "Countdown", countdownOff, lucide.TimerOff(), 40, toneNeutral, o.toggleCountdown)
			}),
			core.View{PointerEvents: core.PointerEventsNone,
				StyleFunc: func() core.Style {
					if !countdownOn() {
						return hidden
					}
					return core.Style{Position: core.Absolute, Right: core.Pt(-4), Bottom: core.Pt(-2), Height: core.Pt(16), Padding: core.Symmetric(0, 4),
						CornerRadius: 8, Background: accent, JustifyContent: core.JustifyCenter}
				},
				Children: []core.Node{core.Text{Style: core.Style{Color: card, FontFamily: mono, FontSize: 10, FontWeight: core.FontWeightBold},
					ContentFunc: func() string { return fmt.Sprintf("%ds", o.c.Settings().Countdown) }}}},
		}},
		core.Dynamic(func(*core.Scope) core.Node {
			if cursorOn() {
				return IconBtn("overlay-cursor", "Show Pointer", pointerShownTip, lucide.MousePointer2(), 40, toneOn, o.toggleCursor)
			}
			return IconBtn("overlay-cursor", "Show Pointer", pointerHiddenTip, lucide.MousePointer2Off(), 40, toneNeutral, o.toggleCursor)
		}),
		Divider(true, 24),
		Button(BtnSpec{TestID: "overlay-record", Text: recordText, Kind: btnRec, Height: 40, Chip: "⏎", OnPress: o.commit}),
	)
	return core.View{TestID: "overlay-bar", Role: core.RoleToolbar, Label: "Recording options",
		OnLayout: func(b core.Bounds) {
			if w := float64(b.Size.Width); w > 0 && w != o.barWidth.GetUntracked() {
				o.barWidth.Set(w)
			}
		},
		// The bar takes what lands on it, so that a press or a drag between its buttons neither picks nor draws.
		OnPress: func(core.PressEvent) {},
		OnPan:   func(core.PanEvent) {},
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Height: core.Pt(barH), Padding: core.Symmetric(0, 6), FlexShrink: core.NoShrink,
			CornerRadius: pill(barH), Background: hudFill, BorderWidth: 1, BorderColor: border, Shadows: shadowToast(), Color: ink, FontFamily: sans},
		Children: items}
}

// toggleCountdown turns the countdown off, or on again at the seconds it had (settings.Settings.ToggleCountdown).
func (o *Overlay) toggleCountdown() {
	s := o.c.prefs.GetUntracked().ToggleCountdown()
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

// setAspect stores the aspect ratio named name and reshapes the choice to it, keeping its centre and area within its display.
func (o *Overlay) setAspect(name string) {
	o.c.SetAspect(name)
	ratio := aspectRatio(name)
	c := o.choice.GetUntracked()
	d, ok := o.display(c.display)
	if ratio == 0 || c.empty() || !ok {
		return
	}
	o.choice.Set(pick{kind: recorder.TargetRegion, rect: reshape(c.rect, ratio, geom.FromBounds(d.Frame)), display: c.display})
}

// reshape returns r with the width-to-height ratio, the same centre and area, shrunk and moved to fit bounds.
func reshape(r geom.Rect, ratio float64, bounds geom.Rect) geom.Rect {
	w := math.Sqrt(r.W * r.H * ratio)
	h := w / ratio
	if w > bounds.W {
		w, h = bounds.W, bounds.W/ratio
	}
	if h > bounds.H {
		w, h = bounds.H*ratio, bounds.H
	}
	c := r.Center()
	return geom.Rect{X: c.X - w/2, Y: c.Y - h/2, W: w, H: h}.Clamp(bounds)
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
			return pick{kind: recorder.TargetWindow, rect: w.Frame, display: id, window: w.ID, app: w.App}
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
	if o.pointerDisplay.GetUntracked() != d.ID {
		o.pointerDisplay.Set(d.ID)
	}
	if o.dragging.GetUntracked() {
		return
	}
	o.hover.Set(o.pickAt(p, d))
}

// clicked picks what is under a click on display d's panel, unless it lands in a chosen region; choosing a window, the click records it.
func (o *Overlay) clicked(d core.DisplayInfo, at core.Point) {
	if !o.selecting() {
		return
	}
	p := global(d, at)
	// A click inside a chosen region leaves it be; one inside a chosen display or window picks again, such as a window on the display.
	if c := o.choice.GetUntracked(); c.kind == recorder.TargetRegion && !c.empty() && c.rect.Contains(p) {
		return
	}
	pk := o.pickAt(p, d)
	if pk.empty() {
		return
	}
	o.choice.Set(pk)
	if o.kind == recorder.TargetWindow {
		o.commit()
	}
}

// panned drags on display d's panel: inside the chosen region it moves it, on its corners it resizes it, elsewhere it draws a new one; the chosen aspect ratio, or else Shift, holds its shape.
func (o *Overlay) panned(cx *core.Scope, d core.DisplayInfo, e core.PanEvent) {
	if !o.selecting() || o.kind != recorder.TargetRegion {
		return
	}
	dr := geom.FromBounds(d.Frame)
	switch e.Phase {
	case core.GestureBegan:
		o.dragStart = global(d, core.Point{X: e.Position.X - e.Translation.X, Y: e.Position.Y - e.Translation.Y})
		o.drag, o.dragLive = dragNew, false
		if c := o.choice.GetUntracked(); c.kind == recorder.TargetRegion && !c.empty() && c.display == d.ID {
			if corner, ok := nearCorner(c.rect, o.dragStart); ok {
				o.drag, o.dragLive, o.dragFrom, o.dragCorner = dragResize, true, c.rect, corner
				o.dragAnchor = geom.Point{X: 2*c.rect.Center().X - corner.X, Y: 2*c.rect.Center().Y - corner.Y}
			} else if c.rect.Contains(o.dragStart) {
				o.drag, o.dragLive, o.dragFrom = dragMove, true, c.rect
			}
		}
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
	cur := global(d, e.Position)
	if o.drag == dragMove {
		r := o.dragFrom.Offset(cur.X-o.dragStart.X, cur.Y-o.dragStart.Y).Clamp(dr)
		o.choice.Set(pick{kind: recorder.TargetRegion, rect: r, display: d.ID})
		return
	}
	anchor := o.dragStart
	if o.drag == dragResize {
		// The dragged corner moves with the pointer from where it was, wherever on the handle the drag began.
		anchor = o.dragAnchor
		cur = geom.Point{X: o.dragCorner.X + cur.X - o.dragStart.X, Y: o.dragCorner.Y + cur.Y - o.dragStart.Y}
	}
	dx, dy := cur.X-anchor.X, cur.Y-anchor.Y
	if !o.dragLive {
		if math.Hypot(dx, dy) < dragThreshold {
			return
		}
		o.dragLive = true
	}
	ratio := aspectRatio(o.c.prefs.GetUntracked().Aspect)
	switch {
	case ratio > 0:
	case core.KeyHeld(cx, "shift"):
		if o.aspect == 0 {
			o.aspect = 1
			if dx != 0 && dy != 0 {
				o.aspect = math.Abs(dx) / math.Abs(dy)
			}
		}
		ratio = o.aspect
	default:
		o.aspect = 0
	}
	var r geom.Rect
	if ratio > 0 {
		dx, dy = fitAspect(anchor, dx, dy, ratio, dr)
		r = geom.FromCorners(anchor, geom.Point{X: anchor.X + dx, Y: anchor.Y + dy})
	} else {
		r = geom.FromCorners(anchor, cur).Intersect(dr)
	}
	o.choice.Set(pick{kind: recorder.TargetRegion, rect: r, display: d.ID})
}

// nearCorner returns the corner of r within handleReach of p.
func nearCorner(r geom.Rect, p geom.Point) (geom.Point, bool) {
	for _, c := range []geom.Point{{X: r.X, Y: r.Y}, {X: r.MaxX(), Y: r.Y}, {X: r.X, Y: r.MaxY()}, {X: r.MaxX(), Y: r.MaxY()}} {
		if math.Abs(p.X-c.X) <= handleReach && math.Abs(p.Y-c.Y) <= handleReach {
			return c, true
		}
	}
	return geom.Point{}, false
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

// fitAspect returns the drag dx, dy from anchor held to aspect (holdAspect), shrunk so that it stays inside bounds.
func fitAspect(anchor geom.Point, dx, dy, aspect float64, bounds geom.Rect) (float64, float64) {
	dx, dy = holdAspect(dx, dy, aspect)
	roomX, roomY := bounds.MaxX()-anchor.X, bounds.MaxY()-anchor.Y
	if dx < 0 {
		roomX = anchor.X - bounds.X
	}
	if dy < 0 {
		roomY = anchor.Y - bounds.Y
	}
	k := 1.0
	if w := math.Abs(dx); w > roomX && w > 0 {
		k = math.Min(k, roomX/w)
	}
	if h := math.Abs(dy); h > roomY && h > 0 {
		k = math.Min(k, roomY/h)
	}
	return dx * math.Max(k, 0), dy * math.Max(k, 0)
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
		o.c.SkipCountdown()
	case StateSelecting:
		p := o.choice.GetUntracked()
		t, ok := o.target(p)
		if !ok {
			return
		}
		if t.Kind == recorder.TargetRegion {
			// The countdown and the frame show the region snapped to pixels, as it is recorded.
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
