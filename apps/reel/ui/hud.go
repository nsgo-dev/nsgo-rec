package ui

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// The recording HUD: a floating control bar while a recording starts, runs and stops, which collapses to a capsule, and the toast panel that shows the Controller's notices outside the editor. Both are panels that never take the keyboard and stay out of the recording.

// The HUD's words.
const (
	hudToolbarLabel  = "Recording controls"
	hudStopLabel     = "Stop and save"
	hudRestartLabel  = "Restart"
	hudDiscardLabel  = "Discard"
	hudCollapseLabel = "Collapse"
	hudExpandLabel   = "Show recording controls"
	hudMoveLabel     = "Move recording controls"
	hudStarting      = "Starting recording"
	hudStopping      = "Stopping recording"
	hudRecording     = "Recording"
	hudZoomMarked    = "Zoom marked"
)

// Where the HUD sits, in points: the bar and the capsule hudBottom above the bottom of the display's visible frame or hudTop below its top, the capsule capsuleRight in from its right edge; a toast toastBottom above the bottom of the main display's visible frame, or toastTop below its top while the bar holds the bottom.
const (
	hudBottom    core.Points = 24
	hudTop       core.Points = 20
	capsuleRight core.Points = 20
	toastBottom  core.Points = 28
	toastTop     core.Points = 24
)

// barIn is how long the bar takes to rise into place.
const barIn = 500 * time.Millisecond

// hudDock is the edge of the display the bar sits at.
type hudDock int

const (
	dockBottom hudDock = iota
	dockTop
)

// HUD is the floating recording bar: the elapsed time, a stop button and the recording's controls, shown while a recording runs, where Reel's windows stay out of recordings (Caps.ExcludesSelf), whether or not the menu bar shows Reel's icon, as NSGo cannot tell whether the icon is visible (a notch or a crowded menu bar can hide it), so the HUD cannot show only when it is hidden (https://github.com/nsgo-dev/nsgo/issues/2863). It also shows the Controller's notices as a toast while the editor is not open.
type HUD struct {
	app *core.Scope
	c   *Controller

	// dock is the edge the bar sits at, kept for the app's run.
	dock *core.Signal[hudDock]
	// bar is what shows while a recording runs, nil otherwise; toast the notice's panel, nil while none shows.
	bar   *hudBar
	toast *hudPanel
}

// hudPanel is a transparent panel the HUD opened and the scope it lives in, which close disposes of.
type hudPanel struct {
	s *core.Scope
	w *desktop.Window
	// cx is the panel's content scope, which places its window.
	cx *core.Scope
	// size is the content's laid out size, zero until the first layout; opened is set once OpenPanel returned w, as the first layout can come before; placed is set once the panel shows where it belongs, which the content waits for to come in.
	size   *core.Signal[core.Size]
	opened *core.Signal[bool]
	placed *core.Signal[bool]
	// frame is where the panel was put last, which tests read: nsgotest keeps a panel's window commands in the panel's own model, out of their reach (https://github.com/nsgo-dev/nsgo/issues/2876).
	frame desktop.WindowFrame
}

// hudBar is the bar's panel and what it shows.
type hudBar struct {
	hudPanel
	display   core.DisplayInfo
	collapsed *core.Signal[bool]
	// elapsed is the recording's time, kept while it stops, when the Controller's stats are gone.
	elapsed *core.Signal[time.Duration]
	// top is the panel's top as last placed, in global points.
	top core.Points
	// drag is the grip's drag in progress, nil when none.
	drag *hudDrag
}

// hudDrag is a drag of the bar by its grip.
type hudDrag struct {
	// startTop is the panel's top as the drag began.
	startTop core.Points
	// grab is the pointer's height below the panel's top, in global points; live says it is known, so that the panel follows the pointer.
	grab core.Points
	live bool
}

// NewHUD returns the recording HUD of c, whose panels open in app, the app's scope, as the Controller's state asks.
func NewHUD(app *core.Scope, c *Controller) *HUD {
	h := &HUD{app: app, c: c}
	app.Run(func() {
		h.dock = core.NewSignal(app, dockBottom)
		// Where Reel's own panels would be recorded (Caps.ExcludesSelf false), the bar stays away and the menu bar icon and the shortcut stop the recording.
		app.Effect(func() {
			if recordingState(c.State()) && c.Caps().ExcludesSelf {
				app.Untrack(h.openBar)
			} else {
				app.Untrack(h.closeBar)
			}
		})
		// The editor shows its own notices, so the toast panel shows outside it.
		app.Effect(func() {
			_, ok := c.Notice()
			st := c.State()
			if ok && st != StateEditing && st != StateExporting && (c.Caps().ExcludesSelf || !recordingState(st)) {
				app.Untrack(h.openToast)
			} else {
				app.Untrack(h.closeToast)
			}
		})
	})
	return h
}

// recordingState reports whether st is one the bar shows in.
func recordingState(st State) bool {
	return st == StateStarting || st == StateRecording || st == StateStopping
}

// openPanel opens p: a transparent, non-activating panel kept out of captures and sized to content, under a scope of its own in the app's, which place puts where it says each time the content's size or what place reads changes.
func (h *HUD) openPanel(p *hudPanel, testID string, content func(cx *core.Scope) core.Node, place func(size core.Size) desktop.WindowFrame) {
	h.app.Run(func() { p.s = h.app.Child() })
	p.size = core.NewSignal(p.s, core.Size{})
	p.opened = core.NewSignal(p.s, false)
	p.placed = core.NewSignal(p.s, false)
	// Width and Height bound what the content can make the panel: far wider and taller than the bar or a toast gets.
	p.w = desktop.OpenPanel(p.s, desktop.PanelOptions{Width: 1600, Height: 240, FitContent: true, Transparent: true, NoActivate: true, ExcludeFromCapture: excludeFromCapture},
		func(cx *core.Scope) core.Node {
			p.cx = cx
			cx.Effect(func() {
				size := p.size.Get()
				if !p.opened.Get() || size.Width <= 0 || size.Height <= 0 {
					return
				}
				f := place(size)
				// A panel shown with no anchor goes to its default spot, so its frame is set after Show, in the same turn, as the overlay does.
				if !p.placed.GetUntracked() {
					p.w.Show()
				}
				p.setFrame(f)
				p.placed.Set(true)
			})
			return core.View{TestID: testID, OnLayout: func(b core.Bounds) { p.size.Set(b.Size) }, Style: core.Style{AlignItems: core.AlignStart},
				Children: []core.Node{content(cx)}}
		})
	if p.w != nil {
		p.opened.Set(true)
	}
}

// setFrame puts the panel at f.
func (p *hudPanel) setFrame(f desktop.WindowFrame) {
	p.frame = f
	desktop.SetWindowFrame(p.cx, f)
}

// close closes the panel.
func (p *hudPanel) close() {
	if p.s != nil {
		p.s.Dispose()
	}
}

// ---- The bar ----

// openBar shows the bar on the display being recorded, unless it shows.
func (h *HUD) openBar() {
	if h.bar != nil {
		return
	}
	b := &hudBar{display: h.recordedDisplay()}
	h.bar = b
	h.openPanel(&b.hudPanel, "hud-panel", func(cx *core.Scope) core.Node { return h.barView(cx, b) }, func(size core.Size) desktop.WindowFrame {
		f := hudFrame(b.display.VisibleFrame, size, h.dock.Get(), b.collapsed.Get())
		b.top = f.Y
		return f
	})
}

// closeBar closes the bar, as the recording ends.
func (h *HUD) closeBar() {
	if h.bar == nil {
		return
	}
	b := h.bar
	h.bar = nil
	b.close()
}

// recordedDisplay returns the display the Controller's target is on, a window's too, or the main one when the target names none still there.
func (h *HUD) recordedDisplay() core.DisplayInfo {
	displays := core.Untracked(h.app, func() []core.DisplayInfo { return desktop.Monitors(h.app) })
	id := h.c.target.GetUntracked().DisplayID
	for _, d := range displays {
		if d.ID == id {
			return d
		}
	}
	return mainDisplay(displays)
}

// mainDisplay returns the main display of displays, the first when none is marked main, and the zero display when there are none.
func mainDisplay(displays []core.DisplayInfo) core.DisplayInfo {
	for _, d := range displays {
		if d.Main {
			return d
		}
	}
	if len(displays) > 0 {
		return displays[0]
	}
	return core.DisplayInfo{}
}

// hudFrame places a panel of size, whose content is a floating surface with shadowInset of room on every side, in area, a display's visible frame: the bar centred, the capsule (collapsed) capsuleRight in from the right, hudBottom above the bottom or, docked at the top, hudTop below the top.
func hudFrame(area core.Bounds, size core.Size, dock hudDock, collapsed bool) desktop.WindowFrame {
	x := area.Origin.X + (area.Size.Width-size.Width)/2
	if collapsed {
		x = area.Origin.X + area.Size.Width - capsuleRight + shadowInset - size.Width
	}
	y := area.Origin.Y + area.Size.Height - hudBottom + shadowInset - size.Height
	if dock == dockTop {
		y = area.Origin.Y + hudTop - shadowInset
	}
	return desktop.WindowFrame{X: x, Y: y, Width: size.Width, Height: size.Height, Move: true}
}

// barView is the bar's content: the controls or, collapsed, the capsule, rising into place as it opens.
func (h *HUD) barView(cx *core.Scope, b *hudBar) core.Node {
	b.collapsed = core.NewSignal(cx, false)
	b.elapsed = core.NewSignal(cx, time.Duration(0))
	c := h.c
	cx.Effect(func() {
		switch c.State() {
		case StateStarting:
			b.elapsed.Set(0)
		case StateRecording:
			b.elapsed.Set(c.Stats().Duration)
		}
	})
	move := transition(cx, barIn)
	return core.View{
		StyleFunc: func() core.Style {
			s := core.Style{Transition: move}
			if !b.placed.Get() {
				s.Opacity = core.Alpha(0)
				s.Transform.TranslateY = 14
			}
			return s
		},
		Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			if b.collapsed.Get() {
				return h.capsule(b)
			}
			return h.controls(b, h.dock.Get())
		})},
	}
}

// controls is the expanded bar, its tooltips on the side away from dock's edge.
func (h *HUD) controls(b *hudBar, dock hudDock) core.Node {
	c := h.c
	tips := core.PlaceTop
	if dock == dockTop {
		tips = core.PlaceBottom
	}
	var shortcut string
	if key := c.Settings().HotKey; key != "" {
		shortcut = ShortcutText(h.app, key)
	}
	stop := core.View{TestID: "hud-stop", Role: core.RoleButton, Label: hudStopLabel,
		Style: roundButton(44, 44, rec, card), OnPress: func(core.PressEvent) { c.Stop() },
		Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), CornerRadius: 3, Background: card}}}}
	collapse := core.View{TestID: "hud-collapse", Role: core.RoleButton, Label: hudCollapseLabel,
		Style: roundButton(40, 44, core.Transparent, faint), OnPress: func(core.PressEvent) { b.collapsed.Set(true) },
		Children: []core.Node{core.Icon{SVG: lucide.Minimize2(), Style: core.Style{Width: core.Pt(18), Height: core.Pt(18)}}}}
	row := core.View{TestID: "hud", Role: core.RoleToolbar, Label: hudToolbarLabel,
		StyleFunc: func() core.Style {
			s := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Height: core.Pt(56), Padding: core.Edges{Left: 4, Right: 8}}
			// While the file finishes the controls do nothing, and look it.
			if c.State() == StateStopping {
				s.Opacity = core.Alpha(0.5)
				s.PointerEvents = core.PointerEventsNone
			}
			return s
		},
		Children: []core.Node{
			h.grip(b),
			h.status(b, 10, 16, true),
			Divider(true, 26),
			hudTip(hudStopLabel, shortcut, tips, stop),
			hudTip(hudRestartLabel, "", tips, IconBtn("hud-restart", hudRestartLabel, "", lucide.RotateCcw(), 44, toneNeutral, c.Restart)),
			hudTip(hudDiscardLabel, "", tips, IconBtn("hud-discard", hudDiscardLabel, "", lucide.Trash(), 44, toneNeutral, c.DiscardRecording)),
			Divider(true, 26),
			hudTip(hudCollapseLabel, "", tips, collapse),
		}}
	return FloatingSurface(radiusXL, row)
}

// capsule is the collapsed bar: the dot and the time, which a press expands.
func (h *HUD) capsule(b *hudBar) core.Node {
	button := core.View{TestID: "hud-capsule", Role: core.RoleButton, Label: hudExpandLabel,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(40), Padding: core.Symmetric(0, 14), CornerRadius: radiusL,
			Hover: &core.Style{Shadows: []core.BoxShadow{hoverShade()}}, Active: pressScale(), FocusVisible: focusRing()},
		OnPress:  func(core.PressEvent) { b.collapsed.Set(false) },
		Children: []core.Node{h.status(b, 10, 14, false)}}
	return FloatingSurface(radiusL, button)
}

// status is the recording dot, dot points wide, the time in monospace of size points and, for a moment after a zoom mark was recorded, a zoom glyph in the accent that tells the mark was taken. The bar's (inBar) is padded as the design pads it and tells screen readers the minutes as they pass; the capsule's is its button's content.
func (h *HUD) status(b *hudBar, dot, size core.Points, inBar bool) core.Node {
	c := h.c
	timer := core.Text{TestID: "hud-timer",
		ContentFunc: func() string { return Clock(b.elapsed.Get()) },
		Style:       core.Style{FontFamily: mono, FontSize: size, FontWeight: core.FontWeightSemibold, Color: ink}}
	s := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}
	if inBar {
		timer.Style.MinWidth = core.Pt(58)
		s.Padding = core.Edges{Left: 6, Right: 12}
		// The label stands in for the time, so the polite announcements come once a minute, not every second.
		timer.LabelFunc = func() string { return hudSpoken(c.State(), b.elapsed.Get()) }
		timer.LiveRegion = core.LiveRegionPolite
	} else {
		timer.TestID = "hud-capsule-timer"
	}
	return core.View{Style: s, Children: []core.Node{
		core.Dynamic(func(*core.Scope) core.Node {
			if c.State() == StateRecording {
				return RecDot(dot, nil)
			}
			// Starting and stopping, the dot stands still.
			return core.View{Style: core.Style{Width: core.Pt(dot), Height: core.Pt(dot), CornerRadius: pill(dot), Background: recDot, FlexShrink: core.NoShrink}}
		}),
		timer,
		core.Show{When: c.ZoomMarked, Then: func(cx *core.Scope) core.Node { return zoomMarkFlash(cx, size) }},
	}}
}

// zoomMarkFlash is the glyph the bar and the capsule show for a moment after a zoom mark was recorded, size points high, popping in unless motion is reduced; screen readers hear that the mark was taken.
func zoomMarkFlash(cx *core.Scope, size core.Points) core.Node {
	shown := core.NewSignal(cx, false)
	cx.AfterFunc(0, func() { shown.Set(true) })
	pop := transition(cx, micro)
	return core.View{TestID: "hud-zoom-mark", Role: core.RoleStatus, Label: hudZoomMarked, LiveRegion: core.LiveRegionPolite,
		StyleFunc: func() core.Style {
			s := core.Style{Width: core.Pt(size + 10), Height: core.Pt(size + 10), CornerRadius: pill(size + 10), Background: accentSoft, Color: accent,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink, Transition: pop}
			if !shown.Get() {
				s.Opacity = core.Alpha(0)
				s.Transform.Scale = 0.6
			}
			return s
		},
		Children: []core.Node{core.Icon{SVG: lucide.ZoomIn(), Style: core.Style{Width: core.Pt(size), Height: core.Pt(size)}}}}
}

// hudSpoken is what a screen reader says of the bar's time in state st after d: the state, and while recording the whole minutes recorded.
func hudSpoken(st State, d time.Duration) string {
	switch st {
	case StateStarting:
		return hudStarting
	case StateStopping:
		return hudStopping
	}
	switch m := int(d / time.Minute); m {
	case 0:
		return hudRecording
	case 1:
		return hudRecording + ", 1 minute"
	default:
		return fmt.Sprintf("%s, %d minutes", hudRecording, m)
	}
}

// grip is the bar's handle: dragging it up or down moves the bar, which docks at the nearer edge when let go.
func (h *HUD) grip(b *hudBar) core.Node {
	cols := make([]core.Node, 2)
	for i := range cols {
		dots := make([]core.Node, 3)
		for j := range dots {
			dots[j] = core.View{Style: core.Style{Width: core.Pt(3), Height: core.Pt(3), CornerRadius: 1.5, Background: toggleOff}}
		}
		cols[i] = core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: dots}
	}
	return core.View{TestID: "hud-grip", Label: hudMoveLabel,
		Style: core.Style{Width: core.Pt(20), Height: core.Pt(40), Direction: core.Row, Gap: 4, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			FlexShrink: core.NoShrink, Cursor: core.CursorGrab},
		OnPan:    func(e core.PanEvent) { h.panned(b, e) },
		Children: cols}
}

// panned moves the bar with the grip's drag and docks it as the drag ends: at the top when its centre is in the upper half of the display's visible frame, else at the bottom.
//
// NSGo measures a pan's translation in the window, which moves as the bar follows the drag, so the bar follows the pointer's global position from desktop.CursorPoint instead, as a pan reports no screen position (https://github.com/nsgo-dev/nsgo/issues/2877). Where that is unavailable, as headless, the bar stays put until the drag ends, and the translation, measured in a window that did not move, places it.
func (h *HUD) panned(b *hudBar, e core.PanEvent) {
	if h.bar != b || b.cx == nil {
		return
	}
	switch e.Phase {
	case core.GestureBegan:
		d := &hudDrag{startTop: b.top}
		b.drag = d
		desktop.CursorPoint(b.cx, func(p core.Point, ok bool) {
			if ok && b.drag == d {
				d.grab, d.live = p.Y-b.top, true
			}
		})
	case core.GestureChanged:
		d := b.drag
		if d == nil || !d.live {
			return
		}
		desktop.CursorPoint(b.cx, func(p core.Point, ok bool) {
			if ok && b.drag == d && h.bar == b {
				h.moveBar(b, p.Y-d.grab)
			}
		})
	case core.GestureEnded, core.GestureCancelled:
		d := b.drag
		if d == nil {
			return
		}
		if !d.live {
			b.drag = nil
			h.dockBar(b, d.startTop+e.Translation.Y)
			return
		}
		desktop.CursorPoint(b.cx, func(p core.Point, ok bool) {
			if b.drag != d || h.bar != b {
				return
			}
			b.drag = nil
			top := b.top
			if ok {
				top = p.Y - d.grab
			}
			h.dockBar(b, top)
		})
	}
}

// moveBar puts the bar's panel at top, kept on its display.
func (h *HUD) moveBar(b *hudBar, top core.Points) {
	size := b.size.GetUntracked()
	area := b.display.VisibleFrame
	top = max(min(top, area.Origin.Y+area.Size.Height+shadowInset-size.Height), area.Origin.Y-shadowInset)
	f := hudFrame(area, size, h.dock.GetUntracked(), b.collapsed.GetUntracked())
	f.Y = top
	b.top = top
	b.setFrame(f)
}

// dockBar docks the bar, let go with its panel's top at top, at the nearer edge, and puts it there.
func (h *HUD) dockBar(b *hudBar, top core.Points) {
	size := b.size.GetUntracked()
	area := b.display.VisibleFrame
	dock := dockBottom
	if top+size.Height/2 < area.Origin.Y+area.Size.Height/2 {
		dock = dockTop
	}
	h.dock.Set(dock)
	// Docking where it was reruns no placement, so the bar is put back here.
	f := hudFrame(area, size, dock, b.collapsed.GetUntracked())
	f.Animated = true
	b.top = f.Y
	b.setFrame(f)
}

// roundButton is the look of a w×h button filled with bg, its icon fg, rounded into a pill, as IconBtn's.
func roundButton(w, h core.Points, bg, fg core.Color) core.Style {
	return core.Style{Width: core.Pt(w), Height: core.Pt(h), CornerRadius: pill(min(w, h)), Background: bg, Color: fg,
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
		Hover: &core.Style{Shadows: []core.BoxShadow{hoverShade()}}, Active: pressScale(), FocusVisible: focusRing()}
}

// hudTip gives trigger a tooltip of text and, unless "", a shortcut, on place's side: the bar's tooltips go away from the edge it is docked at.
func hudTip(text, shortcut string, place core.Placement, trigger core.Node) core.Node {
	body := []core.Node{core.Text{Content: text}}
	if shortcut != "" {
		body = append(body, core.Text{Content: shortcut, Style: core.Style{FontFamily: mono, Color: toggleOff}})
	}
	return base.Tooltip{Placement: place, Trigger: trigger, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Gap: 6, Padding: core.Symmetric(4, 8), CornerRadius: radiusXS, Background: ink,
			Color: card, FontFamily: sans, FontSize: 12, FontWeight: core.FontWeightMedium}, Children: body},
	}}
}

// ---- The toast ----

// openToast shows the Controller's notice in a panel of its own, unless it shows: at the bottom of the main display, or at its top while the bar holds the bottom.
func (h *HUD) openToast() {
	if h.toast != nil {
		return
	}
	p := &hudPanel{}
	h.toast = p
	displays := core.Untracked(h.app, func() []core.DisplayInfo { return desktop.Monitors(h.app) })
	area := mainDisplay(displays).VisibleFrame
	h.openPanel(p, "toast-panel", func(cx *core.Scope) core.Node { return h.toastView(cx, p) }, func(size core.Size) desktop.WindowFrame {
		top := recordingState(h.c.State()) && h.dock.Get() == dockBottom
		return toastFrame(area, size, top)
	})
}

// closeToast closes the toast panel.
func (h *HUD) closeToast() {
	if h.toast == nil {
		return
	}
	p := h.toast
	h.toast = nil
	p.close()
}

// toastFrame places a toast's panel of size, the toast with shadowInset of room on every side, in area, centred toastBottom above its bottom or, at the top, toastTop below its top.
func toastFrame(area core.Bounds, size core.Size, top bool) desktop.WindowFrame {
	x := area.Origin.X + (area.Size.Width-size.Width)/2
	y := area.Origin.Y + area.Size.Height - toastBottom + shadowInset - size.Height
	if top {
		y = area.Origin.Y + toastTop - shadowInset
	}
	return desktop.WindowFrame{X: x, Y: y, Width: size.Width, Height: size.Height, Move: true}
}

// toastView is the notice as a Toast, sliding up as it comes; its action runs the notice's and then takes the notice down, unless the action put up another.
func (h *HUD) toastView(cx *core.Scope, p *hudPanel) core.Node {
	c := h.c
	move := transition(cx, toastIn)
	return core.View{
		StyleFunc: func() core.Style {
			s := core.Style{Padding: core.All(shadowInset), Transition: move}
			if !p.placed.Get() {
				s.Opacity = core.Alpha(0)
				s.Transform.TranslateY = 12
			}
			return s
		},
		Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			n, _ := c.Notice()
			return Toast(n.Text, n.Action, func() {
				call(n.OnAction)
				if c.noticeIs(n.ID) {
					c.DismissNotice()
				}
			})
		})},
	}
}
