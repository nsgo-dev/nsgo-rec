package ui

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/zoom"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// The editor's zoom: the segments of the recording's zoom on a lane under the trim track, the switch that adds and removes the ones planned from clicks, the controls of the segment selected, and the preview zoomed as the export will be. Segments are in the recording file's time, independent of the trim; an export takes those that show within its range.

// The zoom's words.
const (
	editorAutoZoom    = "Auto-zoom on clicks"
	editorAddZoom     = "Add zoom at playhead"
	editorDeleteZoom  = "Remove zoom"
	editorZoomRemoved = "Zoom removed"
	editorUndo        = "Undo"
	editorZoomLane    = "Zoom track"
	editorZoomScale   = "Zoom level"
	editorZoomStart   = "Zoom start"
	editorZoomEnd     = "Zoom end"
)

// The zoom lane's sizes in points: its height, a selected segment's edge handle's width, and the narrowest segment that shows its zoom level.
const (
	zoomLaneHeight core.Points = 24
	zoomEdgeWidth  core.Points = 8
	zoomLabelMin               = 32
)

const (
	// minZoom is the shortest segment the edge handles leave.
	minZoom = 500 * time.Millisecond
	// addZoomSpan is the length of a segment added at the playhead.
	addZoomSpan = 3 * time.Second
	// zoomPrepareDelay replaces prepareDelay while the export zooms: making its file ahead re-encodes the range, which an edit in progress should not start each time.
	zoomPrepareDelay = 1500 * time.Millisecond
)

// zoomChoices are the zoom levels a segment offers, settings.ZoomScales as factors.
var zoomChoices = func() []float64 {
	out := make([]float64, len(settings.ZoomScales))
	for i, v := range settings.ZoomScales {
		out[i] = float64(v) / 100
	}
	return out
}()

// scaleText is a zoom factor as the editor shows it: "1.25×", "1.5×", "2×".
func scaleText(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) + "×" }

// planSettings are the settings segments are planned with: zoom.Default at the zoom level the settings name.
func planSettings(s settings.Settings) zoom.Settings {
	z := zoom.Default()
	if s.ZoomScale > 100 {
		z.Scale = float64(s.ZoomScale) / 100
	}
	return z
}

// activeZooms returns the segments of segs that show within r of a recording of duration total, the ones an export of r takes; nil when none does.
func activeZooms(segs []zoom.Segment, r media.Range, total time.Duration) []zoom.Segment {
	if total <= 0 {
		return nil
	}
	r = r.Clamp(total)
	var out []zoom.Segment
	for _, s := range segs {
		if s.Start < r.End && r.Start < s.End {
			out = append(out, s)
		}
	}
	return out
}

// zoomState is the editor's zoom.
type zoomState struct {
	// zooms are the segments, sorted by Start and never overlapping; sel is the index of the one selected, -1 for none.
	zooms *core.Signal[[]zoom.Segment]
	sel   *core.Signal[int]
	// auto is the auto-zoom switch; clicky reports that the recording's sidecar has clicks to plan from, without which the switch does not show.
	auto   *core.Signal[bool]
	clicky *core.Signal[bool]
	// plan is what segments are planned and added with.
	plan zoom.Settings
	// clicks, moves and marks are the sidecar's, set once as the recording loads.
	clicks []zoom.Click
	moves  []zoom.Move
	marks  []zoom.Mark
	// cam is the preview's camera over zooms.
	cam *core.Memo[*zoom.Camera]
	// laneWidth is the lane's width in points, which decides whether a segment has room for its level.
	laneWidth *core.Signal[float64]
	// box is the preview's size, which the video's frame is fitted in.
	box *core.Signal[core.Size]
	// removed is the segment the last delete removed, which Undo restores until UndoWindow passes; nil when none. removedGen numbers the deletes, so that an older one's timer leaves a newer one.
	removed    *zoom.Segment
	removedGen int
}

// newZoomState returns the zoom of an editor opened with prefs.
func newZoomState(cx *core.Scope, prefs settings.Settings) zoomState {
	z := zoomState{
		zooms:     core.NewSignalFunc(cx, []zoom.Segment(nil), slices.Equal[[]zoom.Segment]),
		sel:       core.NewSignal(cx, -1),
		auto:      core.NewSignal(cx, prefs.AutoZoom),
		clicky:    core.NewSignal(cx, false),
		plan:      planSettings(prefs),
		laneWidth: core.NewSignal(cx, 0.0),
		box:       core.NewSignal(cx, core.Size{}),
	}
	return z
}

// startZoom makes the preview's camera, which follows the sidecar's pointer moves with zoom.Default's settings, as the export's does, so that the preview shows what the export makes.
func (e *editState) startZoom(cx *core.Scope) {
	e.z.cam = core.NewMemo(cx, func() *zoom.Camera { return zoom.NewCamera(e.z.zooms.Get(), e.z.moves, zoom.Default()) })
}

// loadZoom takes the recording's sidecar, when it has one (ok), and plans its segments for a recording of duration d: its zoom marks always, its clicks while auto-zoom is on. It runs on the graph goroutine before the recording's properties are set, so that the first export the editor prepares already zooms.
func (e *editState) loadZoom(t input.Track, ok bool, d time.Duration) {
	z := &e.z
	if ok {
		z.clicks, z.moves, z.marks = zoom.FromTrack(t)
	}
	z.clicky.Set(len(z.clicks) > 0)
	var clicks []zoom.Click
	if z.auto.GetUntracked() {
		clicks = z.clicks
	}
	z.zooms.Set(zoom.Plan(clicks, z.marks, d, z.plan))
	z.sel.Set(-1)
}

// exportZooms are the segments an export of r takes, read without subscribing when untracked.
func (e *editState) exportZooms(r media.Range, untracked bool) []zoom.Segment {
	if untracked {
		return activeZooms(e.z.zooms.GetUntracked(), r, e.info.GetUntracked().Duration)
	}
	return activeZooms(e.z.zooms.Get(), r, e.info.Get().Duration)
}

// setAutoZoom turns auto-zoom on, adding the segments planned from the clicks where they overlap none the user made or edited, or off, removing the planned segments that are left as planned.
func (e *editState) setAutoZoom(on bool) {
	z := &e.z
	z.auto.Set(on)
	var planned []zoom.Segment
	if on {
		planned = zoom.Plan(z.clicks, nil, e.info.GetUntracked().Duration, z.plan)
	}
	z.zooms.Set(zoom.Merge(z.zooms.GetUntracked(), planned))
	z.sel.Set(-1)
}

// editable reports whether the keys may change the zoom: not while an export runs or the recording is discarded.
func (e *editState) editable() bool {
	return e.c.state.GetUntracked() == StateEditing && !e.c.Discarding()
}

// selected returns the segment selected and its index, ok false when none is; it subscribes the computation reading it.
func (e *editState) selected() (zoom.Segment, int, bool) {
	i, segs := e.z.sel.Get(), e.z.zooms.Get()
	if i < 0 || i >= len(segs) {
		return zoom.Segment{}, -1, false
	}
	return segs[i], i, true
}

// editZoom applies change to the segment at i, which the user then owns: it is no longer Auto, so that replanning keeps it.
func (e *editState) editZoom(i int, change func(s *zoom.Segment)) {
	segs := slices.Clone(e.z.zooms.GetUntracked())
	if i < 0 || i >= len(segs) {
		return
	}
	change(&segs[i])
	segs[i].Auto = false
	e.z.zooms.Set(segs)
}

// setZoomScale sets the selected segment's zoom level.
func (e *editState) setZoomScale(f float64) {
	e.editZoom(e.z.sel.GetUntracked(), func(s *zoom.Segment) { s.Scale = f })
}

// selectZoom selects the segment at i and shows its start in the preview, within the trim; selecting the one selected unselects it.
func (e *editState) selectZoom(i int) {
	if e.z.sel.GetUntracked() == i {
		e.z.sel.Set(-1)
		return
	}
	segs := e.z.zooms.GetUntracked()
	if i < 0 || i >= len(segs) {
		return
	}
	e.z.sel.Set(i)
	e.showAt(segs[i].Start)
}

// showAt moves the preview to t, kept within the trimmed range.
func (e *editState) showAt(t time.Duration) {
	total := e.info.GetUntracked().Duration
	if total <= 0 {
		return
	}
	r := e.rng.GetUntracked().Clamp(total)
	t = min(max(t, r.Start), r.End)
	e.pos.Set(t)
	e.ref.Seek(t)
}

// zoomAtPlayhead selects the segment under the playhead or, where there is none, adds one there: addZoomSpan long, or up to the next segment or the recording's end, at the zoom level of the settings, anchored on the pointer at that moment, or on the frame's center when the sidecar has no pointer. It adds nothing where less than minZoom is free.
func (e *editState) zoomAtPlayhead() {
	total := e.info.GetUntracked().Duration
	if total <= 0 || !e.editable() {
		return
	}
	t := min(max(snap(e.pos.GetUntracked(), e.fps), 0), total)
	segs := e.z.zooms.GetUntracked()
	if i := slices.IndexFunc(segs, func(s zoom.Segment) bool { return s.Start <= t && t < s.End }); i >= 0 {
		e.z.sel.Set(i)
		return
	}
	i := sort.Search(len(segs), func(i int) bool { return segs[i].Start > t })
	end := min(t+addZoomSpan, total)
	if i < len(segs) {
		end = min(end, segs[i].Start)
	}
	if end-t < minZoom {
		return
	}
	seg := zoom.Segment{Start: t, End: end, Scale: e.z.plan.Scale, Anchor: pointerAt(e.z.moves, t), Follow: len(e.z.moves) > 0}
	e.z.zooms.Set(slices.Insert(slices.Clone(segs), i, seg))
	e.z.sel.Set(i)
}

// pointerAt is where the pointer was at t, the last of moves (in time order) at or before it, else the first; the frame's center when there are none.
func pointerAt(moves []zoom.Move, t time.Duration) geom.Point {
	if len(moves) == 0 {
		return geom.Point{X: 0.5, Y: 0.5}
	}
	i := sort.Search(len(moves), func(i int) bool { return moves[i].T > t })
	return moves[max(i-1, 0)].P
}

// deleteZoom removes the selected segment and offers to bring it back in the editor's toast; Undo, or Command-Z, does until UndoWindow passes.
func (e *editState) deleteZoom() {
	i := e.z.sel.GetUntracked()
	segs := e.z.zooms.GetUntracked()
	if i < 0 || i >= len(segs) || !e.editable() {
		return
	}
	seg := segs[i]
	e.z.zooms.Set(slices.Delete(slices.Clone(segs), i, i+1))
	e.z.sel.Set(-1)
	e.z.removed = &seg
	e.z.removedGen++
	gen := e.z.removedGen
	e.cx.Run(func() {
		e.cx.AfterFunc(UndoWindow, func() {
			if e.z.removedGen == gen {
				e.z.removed = nil
			}
		})
	})
	e.showToast(editorZoomRemoved, editorUndo, func() { e.undoDeleteZoom() }, UndoWindow)
}

// undoDeleteZoom brings back the segment deleted last, unless one made since overlaps it, and reports whether there was one to bring back.
func (e *editState) undoDeleteZoom() bool {
	seg := e.z.removed
	if seg == nil {
		return false
	}
	e.z.removed = nil
	if e.toast.GetUntracked() == editorZoomRemoved {
		e.toastGen++
		e.toast.Set("")
	}
	segs := e.z.zooms.GetUntracked()
	if slices.ContainsFunc(segs, func(s zoom.Segment) bool { return s.Start < seg.End && seg.Start < s.End }) {
		return true
	}
	i := sort.Search(len(segs), func(i int) bool { return segs[i].Start > seg.Start })
	e.z.zooms.Set(slices.Insert(slices.Clone(segs), i, *seg))
	e.z.sel.Set(i)
	return true
}

// moveZoomEdge moves the start or the end of the segment at i to t, snapped to a frame, keeping it minZoom long where its neighbours leave room, off its neighbours and within the recording, and shows that time in the preview.
func (e *editState) moveZoomEdge(i int, start bool, t time.Duration) {
	total := e.info.GetUntracked().Duration
	segs := e.z.zooms.GetUntracked()
	if total <= 0 || i < 0 || i >= len(segs) {
		return
	}
	t = snap(t, e.fps)
	lo, hi := time.Duration(0), total
	if i > 0 {
		lo = segs[i-1].End
	}
	if i+1 < len(segs) {
		hi = segs[i+1].Start
	}
	at := t
	e.editZoom(i, func(s *zoom.Segment) {
		if start {
			s.Start = max(lo, min(t, s.End-minZoom))
			at = s.Start
		} else {
			s.End = min(hi, max(t, s.Start+minZoom))
			at = s.End
		}
	})
	e.pos.Set(at)
	e.ref.Seek(at)
}

// ---- Preview ----

// previewFrame fits the video's frame in the preview, so that zooming scales the picture and not the bars around it, and clips the zoomed picture to it; the whole preview until the recording's size is known.
func (e *editState) previewFrame() core.Style {
	box, info := e.z.box.Get(), e.info.Get()
	if box.Width <= 0 || box.Height <= 0 || info.Width <= 0 || info.Height <= 0 {
		return fill()
	}
	f := min(float64(box.Width)/float64(info.Width), float64(box.Height)/float64(info.Height))
	w, h := core.Points(float64(info.Width)*f), core.Points(float64(info.Height)*f)
	return core.Style{Position: core.Absolute, Left: core.Pt((box.Width - w) / 2), Top: core.Pt((box.Height - h) / 2), Width: core.Pt(w), Height: core.Pt(h), Overflow: core.Hidden}
}

// previewZoom is the video's transform at the playhead: the camera's viewport scaled to the whole frame, as the export crops it. NSGo scales a view around its center and then translates it by an amount the scale leaves alone (Transform.Matrix), so the translation is the viewport center's offset from the frame's center, scaled.
func (e *editState) previewZoom() core.Style {
	s := fill()
	v := e.z.cam.Get().At(e.pos.Get())
	if v.W <= 0 || v.W >= 1 {
		return s
	}
	scale := 1 / v.W
	cx, cy := v.X+v.W/2, v.Y+v.H/2
	s.Transform = core.Transform{Scale: float32(scale), TranslateXPercent: float32(-(cx - 0.5) * scale * 100), TranslateYPercent: float32(-(cy - 0.5) * scale * 100)}
	return s
}

// ---- Lane ----

// zoomLane is the lane under the trim track that shows each segment where it lies in the recording, as a pill showing its level when it has room. A press selects a segment; the one selected gets a handle at each edge. The parts the trim leaves out are whitened, as on the track.
func (e *editState) zoomLane(cx *core.Scope, frac func(time.Duration) float32) core.Node {
	count := core.NewMemo(cx, func() int { return len(e.z.zooms.Get()) })
	band := func(s core.Style) core.Style {
		s.Position, s.Top, s.Bottom = core.Absolute, core.Pt(0), core.Pt(0)
		return s
	}
	return core.View{
		TestID: "zoom-lane", Role: core.RoleGroup, Label: editorZoomLane,
		Style:    core.Style{Height: core.Pt(zoomLaneHeight), FlexShrink: core.NoShrink},
		OnLayout: func(b core.Bounds) { e.z.laneWidth.Set(float64(b.Size.Width)) },
		Children: []core.Node{
			core.View{PointerEvents: core.PointerEventsNone, Style: func() core.Style {
				s := fill()
				s.CornerRadius, s.Background = radiusXS, track
				return s
			}()},
			// Rebuilt only as segments come and go, so that a drag of an edge keeps its view.
			core.Dynamic(func(*core.Scope) core.Node {
				n := count.Get()
				items := make([]core.Node, 0, 2*n)
				for i := range n {
					on := func() bool { return e.z.sel.Get() == i }
					items = append(items, e.zoomPill(i, frac),
						core.Show{When: on, Then: func(*core.Scope) core.Node { return e.zoomEdge(i, true, frac) }},
						core.Show{When: on, Then: func(*core.Scope) core.Node { return e.zoomEdge(i, false, frac) }})
				}
				return core.View{PointerEvents: core.PointerEventsBoxNone, Style: fill(), Children: items}
			}),
			core.View{PointerEvents: core.PointerEventsNone, StyleFunc: func() core.Style {
				return band(core.Style{Left: core.Pt(0), Width: core.Pct(frac(e.rng.Get().Start)), Background: trimMask, CornerRadius: radiusXS})
			}},
			core.View{PointerEvents: core.PointerEventsNone, StyleFunc: func() core.Style {
				return band(core.Style{Right: core.Pt(0), Width: core.Pct(100 - frac(e.rng.Get().End)), Background: trimMask, CornerRadius: radiusXS})
			}},
		},
	}
}

// zoomSeg returns the segment at i, ok false once it is gone; it subscribes the computation reading it.
func (e *editState) zoomSeg(i int) (zoom.Segment, bool) {
	segs := e.z.zooms.Get()
	if i < len(segs) {
		return segs[i], true
	}
	return zoom.Segment{}, false
}

// zoomPill is the segment at i on the lane: accent on its tint, solid accent while selected, with its level when it is at least zoomLabelMin points wide.
func (e *editState) zoomPill(i int, frac func(time.Duration) float32) core.Node {
	selected := func() bool { return e.z.sel.Get() == i }
	return core.Func(func(cx *core.Scope) core.Node {
		move := controlTransition(cx)
		return core.View{
			TestID: fmt.Sprintf("zoom-%d", i), Role: core.RoleButton, Selected: selected,
			LabelFunc: func() string {
				s, _ := e.zoomSeg(i)
				return fmt.Sprintf("Zoom %s, %s to %s", scaleText(s.Scale), clock(s.Start), clock(s.End))
			},
			StyleFunc: func() core.Style {
				seg, _ := e.zoomSeg(i)
				st := core.Style{Position: core.Absolute, Top: core.Pt(2), Bottom: core.Pt(2), Left: core.Pct(frac(seg.Start)), Width: core.Pct(frac(seg.End) - frac(seg.Start)),
					CornerRadius: radiusXS - 2, Background: accentTint, Color: accent, BorderWidth: 1, BorderColor: accentTint, Overflow: core.Hidden,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FontFamily: mono, FontSize: 11, FontWeight: core.FontWeightSemibold,
					Transition: move, Hover: &core.Style{BorderColor: accent}, FocusVisible: focusRing()}
				if selected() {
					st.Background, st.Color, st.BorderColor = accent, card, accent
				}
				return st
			},
			OnPress: func(core.PressEvent) { e.selectZoom(i) },
			Children: []core.Node{core.Text{TestID: fmt.Sprintf("zoom-%d-level", i), PointerEvents: core.PointerEventsNone, ContentFunc: func() string {
				seg, _ := e.zoomSeg(i)
				if float64(frac(seg.End)-frac(seg.Start))/100*e.z.laneWidth.Get() < zoomLabelMin {
					return ""
				}
				return scaleText(seg.Scale)
			}}},
		}
	})
}

// zoomEdge is a handle on the selected segment's start or end: dragged, or moved a frame at a time with the arrow keys (a second with Shift), it snaps to the recording's frames and shows its time in the preview, as the trim handles do.
func (e *editState) zoomEdge(i int, start bool, frac func(time.Duration) float32) core.Node {
	id, label := fmt.Sprintf("zoom-%d-end", i), editorZoomEnd
	if start {
		id, label = fmt.Sprintf("zoom-%d-start", i), editorZoomStart
	}
	at := func() time.Duration {
		segs := e.z.zooms.GetUntracked()
		if i >= len(segs) {
			return 0
		}
		if start {
			return segs[i].Start
		}
		return segs[i].End
	}
	tracked := func() time.Duration {
		seg, _ := e.zoomSeg(i)
		if start {
			return seg.Start
		}
		return seg.End
	}
	return core.View{
		TestID: id, Label: label, Role: core.RoleAdjustable,
		Focusable: func() bool { return true },
		HitSlop:   core.Edges{Left: 6, Right: 6, Top: 4, Bottom: 4},
		StyleFunc: func() core.Style {
			return core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(zoomEdgeWidth), Left: core.Pct(frac(tracked())), Margin: core.Edges{Left: -zoomEdgeWidth / 2},
				CornerRadius: zoomEdgeWidth / 2, Background: ink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Cursor: core.CursorColResize, FocusVisible: focusRing()}
		},
		AccessibilityValue:   func() core.AccessibilityValue { return core.AccessibilityValue{Text: clock(tracked())} },
		AccessibilityActions: []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}},
		OnAccessibilityAction: func(name string) {
			switch name {
			case core.ActionIncrement:
				e.moveZoomEdge(i, start, at()+e.frame())
			case core.ActionDecrement:
				e.moveZoomEdge(i, start, at()-e.frame())
			}
		},
		OnKeyDown: func(k core.KeyEvent) bool {
			step := e.frame()
			if k.Modifiers.Shift {
				step = time.Second
			}
			switch k.Key {
			case "left":
				e.moveZoomEdge(i, start, at()-step)
			case "right":
				e.moveZoomEdge(i, start, at()+step)
			default:
				return false
			}
			return true
		},
		OnPan: func(ev core.PanEvent) {
			total := e.info.GetUntracked().Duration
			w := e.z.laneWidth.GetUntracked()
			if total <= 0 || w <= 0 {
				return
			}
			if !e.grabbing {
				e.grab, e.grabbing, e.resume = at(), true, !e.paused.GetUntracked()
				e.paused.Set(true)
			}
			e.moveZoomEdge(i, start, e.grab+time.Duration(float64(ev.Translation.X)/w*float64(total)))
			if ev.Phase == core.GestureEnded || ev.Phase == core.GestureCancelled {
				e.grabbing = false
				e.showAt(at())
				if e.resume {
					e.paused.Set(false)
				}
			}
		},
		Children: []core.Node{core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{Width: core.Pt(2), Height: core.Pt(10), CornerRadius: 1, Background: card}}},
	}
}

// ---- Controls ----

// zoomBar is the row under the lane: the auto-zoom switch where the recording has clicks to plan from, the selected segment's level and its removal, and adding a segment at the playhead.
func (e *editState) zoomBar() core.Node {
	options := make([]Option[float64], len(zoomChoices))
	for i, f := range zoomChoices {
		options[i] = Option[float64]{Value: f, Label: scaleText(f), TestID: fmt.Sprintf("zoom-scale-%d", settings.ZoomScales[i])}
	}
	level := func() float64 {
		s, _, _ := e.selected()
		return s.Scale
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Height: core.Pt(minHit), FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Show{When: e.z.clicky.Get, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
				Switch("auto-zoom", editorAutoZoom, e.z.auto.Get, e.setAutoZoom),
				core.Text{Content: editorAutoZoom, PointerEvents: core.PointerEventsNone, Style: core.Style{Color: text2, FontSize: 13, FontWeight: core.FontWeightMedium}},
			}}
		}},
		core.View{Style: core.Style{FlexGrow: 1}},
		core.Show{When: func() bool { _, _, ok := e.selected(); return ok }, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
				Segmented("zoom-scale", editorZoomScale, options, level, e.setZoomScale),
				IconBtn("zoom-delete", editorDeleteZoom, editorDeleteZoom, lucide.Trash(), 36, toneNeutral, e.deleteZoom),
			}}
		}},
		IconBtn("add-zoom", editorAddZoom, editorAddZoom+" · Z", lucide.ZoomIn(), 36, toneNeutral, e.zoomAtPlayhead),
	}}
}
