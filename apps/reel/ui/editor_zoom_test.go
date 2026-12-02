package ui

import (
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/zoom"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// openTracked opens the editor on a new recording with track as its pointer sidecar.
func (h *editorHarness) openTracked(track input.Track) *nsgotest.Surface {
	h.t.Helper()
	track.Version = input.Version
	return h.openWith(func(p string) {
		if err := input.Save(input.Path(p), track); err != nil {
			h.t.Error(err)
		}
		h.c.OpenEditor(p)
	})
}

// clicksAt is a sidecar with a primary click at each time, at the frame's upper left quarter, and a pointer move just before each.
func clicksAt(ts ...time.Duration) input.Track {
	var t input.Track
	p := geom.Point{X: 0.25, Y: 0.25}
	for _, at := range ts {
		t.Events = append(t.Events,
			input.Event{T: at - 10*time.Millisecond, Kind: input.Move, P: p},
			input.Event{T: at, Kind: input.Down, Button: input.Primary, Count: 1, P: p},
			input.Event{T: at + 50*time.Millisecond, Kind: input.Up, Button: input.Primary, P: p})
	}
	return t
}

// zoomLabel is the accessibility label of the segment at i on the lane, which names its level and times.
func zoomLabel(s *nsgotest.Surface, i int) string {
	return s.Find("id:zoom-" + strconv.Itoa(i)).Props.Label
}

func TestEditorPlansZoomFromClicks(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.openTracked(clicksAt(2*time.Second, 7*time.Second))
	s.WaitFor("id:zoom-1", wait)
	if got := zoomLabel(s, 0); got != "Zoom 1.5×, 0:01.4 to 0:04.3" {
		t.Errorf("first segment = %q", got)
	}
	if !s.Find("id:auto-zoom").Props.Checked {
		t.Error("the auto-zoom switch is off with auto-zoom on in the settings")
	}
	// Off removes the planned segments, on plans them again.
	s.Press("id:auto-zoom")
	s.WaitForGone("id:zoom-0", wait)
	s.Press("id:auto-zoom")
	s.WaitFor("id:zoom-1", wait)
}

func TestEditorAutoZoomOffInSettings(t *testing.T) {
	st := defaults()
	st.AutoZoom = false
	h := newEditorHarness(t, st)
	s := h.openTracked(clicksAt(2 * time.Second))
	s.WaitFor("id:auto-zoom", wait)
	if s.Exists("id:zoom-0") || s.Find("id:auto-zoom").Props.Checked {
		t.Fatal("auto-zoom off in the settings still zooms on clicks")
	}
	s.Press("id:auto-zoom")
	s.WaitFor("id:zoom-0", wait)
}

func TestEditorWithoutSidecarHidesTheSwitch(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	if s.Exists("id:auto-zoom") {
		t.Error("the auto-zoom switch shows for a recording without a sidecar")
	}
	// Manual segments work without one: at the playhead, 3 s, at the settings' level.
	s.Press("id:add-zoom")
	s.WaitFor("id:zoom-0", wait)
	if got := zoomLabel(s, 0); got != "Zoom 1.5×, 0:00.0 to 0:03.0" {
		t.Errorf("added segment = %q", got)
	}
	if !s.Exists("id:zoom-0-start") || !s.Exists("id:zoom-scale") {
		t.Error("the added segment is not selected")
	}
}

func TestEditorZoomMarksMakeManualSegments(t *testing.T) {
	st := defaults()
	st.AutoZoom = false
	h := newEditorHarness(t, st)
	s := h.openTracked(input.Track{Events: []input.Event{{T: 5 * time.Second, Kind: input.Mark, P: geom.Point{X: 0.5, Y: 0.5}}}})
	s.WaitFor("id:zoom-0", wait)
	if s.Exists("id:auto-zoom") {
		t.Error("the auto-zoom switch shows for a sidecar without clicks")
	}
	if got := zoomLabel(s, 0); got != "Zoom 1.5×, 0:04.4 to 0:06.9" {
		t.Errorf("mark segment = %q", got)
	}
}

func TestEditorEscapeUnselectsAZoomBeforeDiscarding(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Key("z")
	s.WaitFor("id:zoom-0-start", wait)
	s.Key("escape")
	s.WaitForGone("id:zoom-0-start", wait)
	if h.c.Discarding() {
		t.Fatal("Escape with a zoom selected discarded the recording")
	}
	if !s.Exists("id:zoom-0") {
		t.Fatal("Escape removed the zoom")
	}
	s.Key("escape")
	if !h.c.Discarding() {
		t.Fatal("Escape with nothing selected did not discard")
	}
}

func TestEditorZoomKeysLeaveTheTitle(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Focus("id:title")
	s.Key("z")
	if s.Exists("id:zoom-0") {
		t.Fatal("typing z in the title added a zoom")
	}
	s.Press("id:add-zoom")
	s.WaitFor("id:zoom-0", wait)
	s.Focus("id:title")
	s.Key("backspace")
	s.Key("2")
	if !s.Exists("id:zoom-0") {
		t.Fatal("Delete in the title removed the selected zoom")
	}
	if got := zoomLabel(s, 0); got != "Zoom 1.5×, 0:00.0 to 0:03.0" {
		t.Errorf("a digit in the title changed the zoom: %q", got)
	}
}

func TestEditorZoomLevelDeleteAndUndo(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Press("id:add-zoom")
	s.WaitFor("id:zoom-scale", wait)
	s.Press("id:zoom-scale-200")
	if got := zoomLabel(s, 0); got != "Zoom 2×, 0:00.0 to 0:03.0" {
		t.Errorf("after 2× = %q", got)
	}
	s.Key("1")
	if got := zoomLabel(s, 0); got != "Zoom 1.25×, 0:00.0 to 0:03.0" {
		t.Errorf("after key 1 = %q", got)
	}

	s.Press("id:zoom-delete")
	s.WaitForGone("id:zoom-0", wait)
	s.WaitFor("text:Zoom removed", wait)
	// Command-Z brings the zoom back rather than undoing anything else.
	s.Key("mod+z")
	s.WaitFor("id:zoom-0", wait)
	if h.c.Discarding() {
		t.Fatal("Command-Z after removing a zoom discarded")
	}
	if got := zoomLabel(s, 0); got != "Zoom 1.25×, 0:00.0 to 0:03.0" {
		t.Errorf("restored = %q", got)
	}

	// The toast's Undo does too, and Delete removes the selected zoom.
	s.Key("delete")
	s.WaitForGone("id:zoom-0", wait)
	s.Press("id:toast-action")
	s.WaitFor("id:zoom-0", wait)

	// Once UndoWindow passes, Command-Z is the editor's again.
	s.Key("backspace")
	s.WaitForGone("id:zoom-0", wait)
	h.app.Advance(UndoWindow)
	s.Key("mod+z")
	if s.Exists("id:zoom-0") {
		t.Error("Command-Z brought a zoom back after UndoWindow")
	}
}

func TestEditorEditedAutoZoomSurvivesTheSwitch(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.openTracked(clicksAt(2*time.Second, 7*time.Second))
	s.WaitFor("id:zoom-1", wait)
	s.Press("id:zoom-0")
	s.Press("id:zoom-scale-200")
	s.Key("escape")
	// Off keeps the zoom the user edited; on again does not add a second one over it.
	s.Press("id:auto-zoom")
	s.WaitForGone("id:zoom-1", wait)
	if got := zoomLabel(s, 0); got != "Zoom 2×, 0:01.4 to 0:04.3" {
		t.Errorf("edited zoom after auto-zoom off = %q", got)
	}
	s.Press("id:auto-zoom")
	s.WaitFor("id:zoom-1", wait)
	if s.Exists("id:zoom-2") {
		t.Error("turning auto-zoom on again doubled the edited zoom")
	}
	if got := zoomLabel(s, 0); got != "Zoom 2×, 0:01.4 to 0:04.3" {
		t.Errorf("edited zoom after auto-zoom on = %q", got)
	}
}

func TestEditorZoomEdgesMove(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Press("id:add-zoom")
	s.WaitFor("id:zoom-0-end", wait)
	w := float64(s.Find("id:zoom-lane").Bounds().Size.Width)
	// A tenth of the lane is a second of the 10 s recording.
	s.Pan("id:zoom-0-end", core.Point{X: core.Points(w * 0.10)})
	if got := zoomLabel(s, 0); got != "Zoom 1.5×, 0:00.0 to 0:04.0" {
		t.Errorf("after dragging the end = %q", got)
	}
	// The start stops minZoom before the end.
	s.Pan("id:zoom-0-start", core.Point{X: core.Points(w * 0.8)})
	if got := zoomLabel(s, 0); got != "Zoom 1.5×, 0:03.5 to 0:04.0" {
		t.Errorf("after dragging the start past the end = %q", got)
	}
	s.Focus("id:zoom-0-start")
	s.Key("shift+left")
	if got := zoomLabel(s, 0); got != "Zoom 1.5×, 0:02.5 to 0:04.0" {
		t.Errorf("after Shift-Left = %q", got)
	}
}

func TestEditorZoomedExport(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Press("id:add-zoom")
	s.WaitFor("id:zoom-0", wait)
	// The whole recording zoomed is encoded anew: no size estimate, and no link to the recording to drag.
	if got := s.FindMounted("id:size").Text; got != "" {
		t.Errorf("a zoomed MP4 not yet made shows size %q", got)
	}
	s.Key("mod+s")
	h.waitState(StateIdle)
	renders := h.med.Renders()
	if len(renders) != 1 || len(h.med.Trims()) != 0 {
		t.Fatalf("renders %d, trims %d; want one render", len(renders), len(h.med.Trims()))
	}
	if r := renders[0]; !r.Range.Whole(10*time.Second) || r.View == nil || r.View(2*time.Second).W >= 1 {
		t.Errorf("render %+v does not zoom the whole recording", r)
	}
}

func TestEditorZoomOutsideTheTrimIsLeftOut(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Press("id:add-zoom")
	s.WaitFor("id:zoom-0", wait)
	w := float64(s.Find("id:timeline").Bounds().Size.Width)
	s.Pan("id:trim-start", core.Point{X: core.Points(w * 0.5)})
	s.WaitFor("text:00:05 – 00:10", wait)
	if got := s.Find("id:size").Text; got != "≈ 500 KB" {
		t.Errorf("size of a range without zoom = %q, want the estimate", got)
	}
	s.Key("mod+s")
	h.waitState(StateIdle)
	if len(h.med.Renders()) != 0 || len(h.med.Trims()) != 1 {
		t.Errorf("renders %d, trims %d; want the range cut", len(h.med.Renders()), len(h.med.Trims()))
	}
}

func TestEditorPreviewZooms(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.openTracked(clicksAt(4 * time.Second))
	s.WaitFor("id:zoom-0", wait)
	// The frame fits the 4:3 recording in the preview.
	f := s.Find("id:preview-frame").Bounds().Size
	if f.Width <= 0 || math.Abs(float64(f.Width/f.Height)-4.0/3) > 0.01 {
		t.Errorf("preview frame %v, want 4:3", f)
	}
	if tr := s.Find("id:preview-zoom").Style.Transform; tr.Scale != 0 && tr.Scale != 1 {
		t.Errorf("preview at the start is zoomed: %+v", tr)
	}
	// The middle of the track is 5 s, fully zoomed on the click at the upper left, which the camera keeps a half view from the edges.
	s.Press("id:timeline")
	// The core resolves the transform's percentages of the view's size into points.
	tr := s.Find("id:preview-zoom").Style.Transform
	dx, dy := tr.TranslateX+core.Points(tr.TranslateXPercent)*f.Width/100, tr.TranslateY+core.Points(tr.TranslateYPercent)*f.Height/100
	if math.Abs(float64(tr.Scale)-1.5) > 1e-3 || math.Abs(float64(dx-f.Width/4)) > 0.5 || math.Abs(float64(dy-f.Height/4)) > 0.5 {
		t.Errorf("preview at 5 s = %+v in a %v frame, want 1.5× moved a quarter right and down", tr, f)
	}
}

func TestActiveZooms(t *testing.T) {
	segs := []zoom.Segment{{Start: time.Second, End: 2 * time.Second}, {Start: 5 * time.Second, End: 6 * time.Second}}
	if got := activeZooms(segs, media.Range{}, 10*time.Second); len(got) != 2 {
		t.Errorf("whole range takes %v", got)
	}
	if got := activeZooms(segs, media.Range{Start: 2 * time.Second, End: 5 * time.Second}, 10*time.Second); got != nil {
		t.Errorf("a range between the segments takes %v", got)
	}
	if got := activeZooms(segs, media.Range{Start: 1500 * time.Millisecond, End: 5 * time.Second}, 10*time.Second); len(got) != 1 || got[0] != segs[0] {
		t.Errorf("a range over the first segment's end takes %v", got)
	}
	if got := activeZooms(segs, media.Range{}, 0); got != nil {
		t.Errorf("before the recording loads takes %v", got)
	}
}

func TestSameRenderSeesZooms(t *testing.T) {
	a := Export{Format: settings.FormatMP4, Zooms: []zoom.Segment{{Start: 0, End: time.Second, Scale: 2}}}
	b := a
	b.Zooms = []zoom.Segment{{Start: 0, End: time.Second, Scale: 1.5}}
	if sameRender(a, b) {
		t.Error("sameRender ignores a zoom's level")
	}
	if wholeMP4(a, 10*time.Second) {
		t.Error("a zoomed MP4 counts as the recording itself")
	}
	a.Zooms = nil
	if !wholeMP4(a, 10*time.Second) {
		t.Error("the whole MP4 without zoom is not the recording itself")
	}
}

func TestScaleText(t *testing.T) {
	for f, want := range map[float64]string{1.25: "1.25×", 1.5: "1.5×", 2: "2×"} {
		if got := scaleText(en, f); got != want {
			t.Errorf("scaleText(%v) = %q, want %q", f, got, want)
		}
	}
	if got := pointerAt(nil, time.Second); got != (geom.Point{X: 0.5, Y: 0.5}) {
		t.Errorf("pointer without moves = %v", got)
	}
	moves := []zoom.Move{{T: time.Second, P: geom.Point{X: 0.1}}, {T: 2 * time.Second, P: geom.Point{X: 0.2}}}
	for at, want := range map[time.Duration]float64{0: 0.1, time.Second: 0.1, 1500 * time.Millisecond: 0.1, 3 * time.Second: 0.2} {
		if got := pointerAt(moves, at).X; got != want {
			t.Errorf("pointer at %v = %v, want %v", at, got, want)
		}
	}
}
