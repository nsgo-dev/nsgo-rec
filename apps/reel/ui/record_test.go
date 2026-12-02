package ui

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/outputfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Two displays: the main one at 2x and one at 1x above and to the right of it, at negative y.
var testDisplays = []core.DisplayInfo{
	{ID: "1", Frame: bounds(0, 0, 1440, 900), VisibleFrame: bounds(0, 25, 1440, 875), Scale: 2, Main: true},
	{ID: "2", Frame: bounds(1440, -180, 1920, 1080), VisibleFrame: bounds(1440, -155, 1920, 1055), Scale: 1},
}

// macDesktop is a Mac with displays as its windows and panels report it: they can be placed, made transparent and kept out of captures.
func macDesktop(displays []core.DisplayInfo) core.Environment {
	return core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Displays: displays, CanPlaceWindows: true, CanMakeWindowsTransparent: true, CanExcludeFromCapture: true}
}

func bounds(x, y, w, h core.Points) core.Bounds {
	return core.Bounds{Origin: core.Point{X: x, Y: y}, Size: core.Size{Width: w, Height: h}}
}

// recUI runs the recording views (overlay, tray, hot key, permission) over a Controller with fakes, as app.go wires them.
type recUI struct {
	t   *testing.T
	app *nsgotest.App
	c   *Controller
	rec *recorderfake.Recorder
	ov  *Overlay
	hk  *HotKey
	tr  *desktop.Tray
}

// startRecUI starts the views with s as the stored settings and Screen Recording granted.
func startRecUI(t *testing.T, s settings.Settings, opts ...nsgotest.Option) *recUI {
	t.Helper()
	return startRecUIWith(t, s, nil, opts...)
}

// startRecUIWith is startRecUI with the recorder wrap returns around the fake, or the fake itself when wrap is nil.
func startRecUIWith(t *testing.T, s settings.Settings, wrap func(*recorderfake.Recorder) recorder.Recorder, opts ...nsgotest.Option) *recUI {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("drives panels on fake displays and the tray, which nsgotest models headless only")
	}
	u := &recUI{t: t, rec: &recorderfake.Recorder{}}
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	var rec recorder.Recorder = u.rec
	if wrap != nil {
		rec = wrap(u.rec)
	}
	deps := Deps{Recorder: rec, Media: mediafake.New(640, 480, 5*time.Second, 30), Output: outputfake.New(t.TempDir())}
	opts = append([]nsgotest.Option{
		nsgotest.Environment(macDesktop(testDisplays)),
		nsgotest.Storage(map[string]string{settings.Key: string(data)}),
	}, opts...)
	u.app = nsgotest.StartApp(t, func(app *core.Scope) {
		desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
		u.c = NewController(app, deps)
		u.ov = NewOverlay(app, u.c)
		u.c.Views = Views{OpenOverlay: u.ov.Open, CloseOverlay: u.ov.Close, OpenPermission: func() { OpenPermission(app, u.c) }}
		u.hk = RegisterHotKey(app, u.c)
		u.tr = NewTray(app, u.c)
	}, opts...)
	u.app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	return u
}

// noCountdown is the default settings without a countdown.
func noCountdown() settings.Settings {
	s := settings.Defaults()
	s.Countdown = 0
	return s
}

func (u *recUI) do(fn func()) {
	u.app.Post(fn)
	u.app.Settle()
}

func (u *recUI) state() State { return u.c.state.GetUntracked() }

func (u *recUI) waitState(want State) {
	u.t.Helper()
	u.app.WaitUntil(wait, func() bool { return u.state() == want })
}

// surfaces returns the open surfaces of kind.
func (u *recUI) surfaces(kind nsgotest.SurfaceKind) []*nsgotest.Surface {
	var out []*nsgotest.Surface
	for _, s := range u.app.Surfaces() {
		if s.Config().Kind == kind {
			out = append(out, s)
		}
	}
	return out
}

// panel returns display id's overlay panel.
func (u *recUI) panel(id string) *nsgotest.Surface {
	u.t.Helper()
	return u.app.Surface("id:overlay-" + id)
}

// selectKind opens the overlay for kind.
func (u *recUI) selectKind(kind recorder.TargetKind) {
	u.t.Helper()
	u.do(func() { u.c.StartSelect(kind) })
	if s := u.state(); s != StateSelecting {
		u.t.Fatalf("state = %v, want selecting", s)
	}
}

// recorded waits for the recording to run and returns its target.
func (u *recUI) recorded() recorder.Target {
	u.t.Helper()
	u.waitState(StateRecording)
	return u.rec.Last().Target
}

func TestOverlayOpensAPanelPerDisplay(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	panels := u.surfaces(nsgotest.SurfacePanel)
	if len(panels) != len(testDisplays) {
		t.Fatalf("%d panels, want one per display (%d)", len(panels), len(testDisplays))
	}
	for i, d := range testDisplays {
		cfg := panels[i].Config()
		if !cfg.Transparent || !cfg.ExcludeFromCapture || cfg.NoActivate || cfg.Width != d.Frame.Size.Width || cfg.Height != d.Frame.Size.Height {
			t.Errorf("panel %d: %+v", i, cfg)
		}
		if !u.panel(d.ID).Exists("id:overlay-" + d.ID) {
			t.Errorf("display %s has no overlay", d.ID)
		}
	}
}

func TestDragThenReturnRecordsTheRegion(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100.25, Y: 80}, core.Point{X: 300, Y: 200})
	if txt := strings.Join(p.Texts(), " "); !strings.Contains(txt, "600 × 400") {
		t.Fatalf("size label missing: %q", txt)
	}
	if !p.Exists("id:overlay-record") {
		t.Fatal("no record button beside the selection")
	}
	p.Key("enter")
	got := u.recorded()
	want := recorder.Target{Kind: recorder.TargetRegion, DisplayID: "1", Rect: geom.Rect{X: 100.5, Y: 80, W: 300, H: 200}, Scale: 2}
	if got != want {
		t.Fatalf("target = %+v, want %+v", got, want)
	}
	if s := u.c.Settings().LastRegion; s == nil || s.DisplayID != "1" || s.Rect != want.Rect {
		t.Fatalf("last region = %+v", s)
	}
	// Recording closes the selection panels and draws a click-through border just outside the region.
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 1 {
		t.Fatalf("%d panels while recording, want the border alone", n)
	}
	border := u.surfaces(nsgotest.SurfacePanel)[0]
	cfg := border.Config()
	if cfg.PointerEvents != desktop.WindowPointerNone || !cfg.NoActivate || !cfg.ExcludeFromCapture || !border.Exists("id:recording-border") {
		t.Fatalf("border panel: %+v", cfg)
	}
	if cfg.Width != 302 || cfg.Height != 202 {
		t.Fatalf("border size %vx%v, want the snapped region and a point on each side", cfg.Width, cfg.Height)
	}
}

func TestDragOnSecondDisplayIsLocal(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("2")
	p.DragAt("id:overlay-2", core.Point{X: 500, Y: 40}, core.Point{X: -200, Y: 150})
	p.Press("id:overlay-record")
	got := u.recorded()
	want := recorder.Target{Kind: recorder.TargetRegion, DisplayID: "2", Rect: geom.Rect{X: 300, Y: 40, W: 200, H: 150}, Scale: 1}
	if got != want {
		t.Fatalf("target = %+v, want %+v", got, want)
	}
}

func TestShiftKeepsTheAspectRatio(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.KeyDown("shift")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 200, Y: 50})
	p.KeyUp("shift")
	if c := u.ov.choice.GetUntracked().rect; c.W != c.H || c.W != 200 {
		t.Fatalf("shift drag = %+v, want a 200 point square", c)
	}
}

func TestShiftDuringADragKeepsItsShape(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	// A display chosen first must not lend the drag its ratio.
	p.Key("space")
	f := p.Touch("id:overlay-1", core.Point{X: 100, Y: 100})
	f.Move(core.Point{X: 300, Y: 200})
	p.KeyDown("shift")
	f.Move(core.Point{X: 400, Y: 200})
	f.Move(core.Point{X: 400, Y: 300})
	f.Lift()
	p.KeyUp("shift")
	if c := u.ov.choice.GetUntracked().rect; c != (geom.Rect{X: 100, Y: 100, W: 600, H: 200}) {
		t.Fatalf("drag = %+v, want the 3:1 shape it had as Shift went down", c)
	}
}

func TestArrowsNudgeTheRegion(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 100, Y: 100})
	p.Key("right")
	p.Key("shift+down")
	if c := u.ov.choice.GetUntracked().rect; c != (geom.Rect{X: 101, Y: 110, W: 100, H: 100}) {
		t.Fatalf("nudged = %+v", c)
	}
}

func TestEscapeCancels(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	u.panel("1").Key("escape")
	if s := u.state(); s != StateIdle {
		t.Fatalf("state = %v, want idle", s)
	}
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d panels after Escape", n)
	}
	if u.rec.Count() != 0 {
		t.Fatal("Escape recorded")
	}
}

func TestClickPicksTheWindowUnderThePointer(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.rec.WindowList = []recorder.WindowInfo{
		{ID: 7, App: "Notes", Frame: geom.Rect{X: 200, Y: 150, W: 400, H: 300}, DisplayID: "1"},
		{ID: 9, App: "Finder", Frame: geom.Rect{X: 100, Y: 100, W: 900, H: 600}, DisplayID: "1"},
	}
	u.selectKind(recorder.TargetWindow)
	u.app.WaitUntil(wait, func() bool { return len(u.ov.windows) == 2 })
	p := u.panel("1")
	p.HoverAt("id:overlay-1", core.Point{X: 300, Y: 250})
	if h := u.ov.hover.GetUntracked(); h.window != 7 {
		t.Fatalf("hover = %+v, want the front window", h)
	}
	if !p.Exists("text:Notes") {
		t.Fatalf("no label on the window: %q", p.Texts())
	}
	// Choosing a window, the click records it.
	p.PressAt("id:overlay-1", core.Point{X: 300, Y: 250})
	want := recorder.Target{Kind: recorder.TargetWindow, DisplayID: "1", WindowID: 7, Scale: 2}
	if got := u.recorded(); got != want {
		t.Fatalf("target = %+v, want %+v", got, want)
	}
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 1 || !u.surfaces(nsgotest.SurfacePanel)[0].Exists("id:recording-border") {
		t.Fatalf("%d panels while recording a window, want its frame alone", n)
	}
}

func TestClickInsideAChosenDisplayPicksAWindow(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.rec.WindowList = []recorder.WindowInfo{{ID: 7, App: "Notes", Frame: geom.Rect{X: 200, Y: 150, W: 400, H: 300}, DisplayID: "1"}}
	u.selectKind(recorder.TargetRegion)
	u.app.WaitUntil(wait, func() bool { return len(u.ov.windows) == 1 })
	p := u.panel("1")
	p.Key("space")
	if c := u.ov.choice.GetUntracked(); c.kind != recorder.TargetDisplay {
		t.Fatalf("choice = %+v, want the display", c)
	}
	p.PressAt("id:overlay-1", core.Point{X: 300, Y: 250})
	if c := u.ov.choice.GetUntracked(); c.kind != recorder.TargetWindow || c.window != 7 {
		t.Fatalf("choice = %+v, want window 7", c)
	}
}

func TestSpaceSelectsTheDisplay(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("2")
	p.Key("space")
	p.Key("enter")
	want := recorder.Target{Kind: recorder.TargetDisplay, DisplayID: "2", Scale: 1}
	if got := u.recorded(); got != want {
		t.Fatalf("target = %+v, want %+v", got, want)
	}
}

func TestLastRegionComesBack(t *testing.T) {
	s := noCountdown()
	s.LastRegion = &settings.SavedRegion{DisplayID: "2", Rect: geom.Rect{X: 10, Y: 20, W: 640, H: 360}}
	u := startRecUI(t, s)
	u.selectKind(recorder.TargetRegion)
	u.panel("2").Key("enter")
	want := recorder.Target{Kind: recorder.TargetRegion, DisplayID: "2", Rect: geom.Rect{X: 10, Y: 20, W: 640, H: 360}, Scale: 1}
	if got := u.recorded(); got != want {
		t.Fatalf("target = %+v, want %+v", got, want)
	}
}

func TestCountdownShowsInTheSelection(t *testing.T) {
	u := startRecUI(t, settings.Defaults())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 400, Y: 300})
	p.Key("enter")
	if s := u.state(); s != StateCountdown {
		t.Fatalf("state = %v, want countdown", s)
	}
	if !slices.Contains(p.Texts(), "3") {
		t.Fatalf("countdown shows %q", p.Texts())
	}
	if p.Exists("id:overlay-record") || p.Exists("id:overlay-cancel") {
		t.Fatal("the toolbar or the hint shows during the countdown")
	}
	if !p.Exists("id:overlay-start-now") || !p.Exists("text:Recording · Region") {
		t.Fatalf("countdown controls missing: %q", p.Texts())
	}
	u.app.Advance(time.Second)
	if !slices.Contains(p.Texts(), "2") {
		t.Fatalf("countdown shows %q after a second", p.Texts())
	}
	// Return skips the rest of the countdown.
	p.Key("enter")
	u.recorded()
}

func TestBarTogglesCountdownAndPointer(t *testing.T) {
	u := startRecUI(t, settings.Defaults())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 400, Y: 300})
	if !strings.Contains(strings.Join(p.Texts(), " "), "3s") {
		t.Fatalf("no countdown badge: %q", p.Texts())
	}
	p.Press("id:overlay-countdown")
	p.Press("id:overlay-cursor")
	s := u.c.Settings()
	if s.Countdown != 0 || s.ShowCursor {
		t.Fatalf("after toggling: countdown %d, cursor %v", s.Countdown, s.ShowCursor)
	}
	p.Press("id:overlay-record")
	if got := u.recorded(); got.Kind != recorder.TargetRegion {
		t.Fatalf("target = %+v", got)
	}
	if o := u.rec.Last().Options; o.ShowCursor {
		t.Fatal("the pointer is recorded after turning it off")
	}
}

func TestRestartSelectsTheSameTargetAgain(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.Key("space")
	p.Key("enter")
	first := u.recorded()
	u.do(u.c.Restart)
	u.app.WaitUntil(wait, func() bool { return u.rec.Count() == 2 && u.state() == StateRecording })
	if got := u.rec.Last().Target; got != first {
		t.Fatalf("restart recorded %+v, want %+v", got, first)
	}
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 1 {
		t.Fatalf("%d panels after a restart, want the border alone", n)
	}
	u.do(u.c.Cancel)
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d panels after cancelling", n)
	}
}

func TestWindowListErrorFailsWindowSelection(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.rec.Err = errors.New("listing failed")
	u.do(func() { u.c.StartSelect(recorder.TargetWindow) })
	u.waitState(StateIdle)
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d panels after the failure", n)
	}
	if e := u.c.Error(); e != en.ErrorRecord("listing failed") {
		t.Fatalf("error = %q", e)
	}
}

func TestBarPlace(t *testing.T) {
	const bw = 600
	for _, tc := range []struct {
		r    geom.Rect
		want geom.Point
	}{
		// Centred 18 points under the selection.
		{geom.Rect{X: 400, Y: 100, W: 400, H: 300}, geom.Point{X: 300, Y: 418}},
		// No room under it: 18 points above it.
		{geom.Rect{X: 400, Y: 500, W: 400, H: 390}, geom.Point{X: 300, Y: 500 - 18 - 52}},
		// No room either side: no higher than under the hint pill, over the selection.
		{geom.Rect{X: 0, Y: 0, W: 1440, H: 900}, geom.Point{X: 420, Y: 56}},
		// Kept inside the display's edges.
		{geom.Rect{X: 0, Y: 100, W: 50, H: 50}, geom.Point{X: barMargin, Y: 168}},
		{geom.Rect{X: 1400, Y: 100, W: 40, H: 50}, geom.Point{X: 1440 - bw - barMargin, Y: 168}},
	} {
		if got := barPlace(tc.r, bw, 1440, 900); got != tc.want {
			t.Errorf("barPlace(%+v) = %+v, want %+v", tc.r, got, tc.want)
		}
	}
}

func TestHoldAspect(t *testing.T) {
	for _, tc := range []struct{ dx, dy, aspect, wx, wy float64 }{
		{200, 50, 1, 200, 200},
		{-50, 200, 1, -200, 200},
		{160, -10, 16.0 / 9, 160, -90},
		{10, -90, 16.0 / 9, 160, -90},
	} {
		if x, y := holdAspect(tc.dx, tc.dy, tc.aspect); x != tc.wx || y != tc.wy {
			t.Errorf("holdAspect(%v, %v, %v) = %v, %v; want %v, %v", tc.dx, tc.dy, tc.aspect, x, y, tc.wx, tc.wy)
		}
	}
}

func TestOverlayClosesWithEachSelection(t *testing.T) {
	u := startRecUI(t, noCountdown())
	for range 2 {
		u.selectKind(recorder.TargetRegion)
		u.panel("1").Key("escape")
	}
	u.selectKind(recorder.TargetDisplay)
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != len(testDisplays) {
		t.Fatalf("%d panels on the third selection", n)
	}
	u.panel("1").Key("space")
	u.panel("1").Key("enter")
	u.recorded()
	u.do(u.c.Stop)
	u.waitState(StateEditing)
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d panels in the editor", n)
	}
}

// region returns the chosen region's rectangle.
func (u *recUI) region() geom.Rect { return u.ov.choice.GetUntracked().rect }

func TestHintPillVisibleWithNothingChosen(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	if !p.Exists("id:overlay-cancel") || !p.Exists("text:"+en.OverlayHintRegionNew()) {
		t.Fatalf("no hint or Cancel on the main display with nothing chosen: %q", p.Texts())
	}
	if u.panel("2").Exists("id:overlay-cancel") {
		t.Fatal("the hint shows on two displays")
	}
	p.Press("id:overlay-cancel")
	if s := u.state(); s != StateIdle {
		t.Fatalf("state = %v, want idle", s)
	}
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d panels after Cancel", n)
	}
	u.selectKind(recorder.TargetWindow)
	if p := u.panel("1"); !p.Exists("text:"+en.OverlayHintWindow()) || !p.Exists("id:overlay-cancel") {
		t.Fatalf("window hint missing: %q", p.Texts())
	}
}

func TestHintFollowsThePointer(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	u.panel("2").HoverAt("id:overlay-2", core.Point{X: 100, Y: 100})
	if u.panel("1").Exists("id:overlay-cancel") || !u.panel("2").Exists("id:overlay-cancel") {
		t.Fatal("the hint did not move to the display under the pointer")
	}
}

func TestToolbarCancel(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 300, Y: 200})
	p.Press("id:overlay-cancel-bar")
	if s := u.state(); s != StateIdle {
		t.Fatalf("state = %v, want idle", s)
	}
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 || u.rec.Count() != 0 {
		t.Fatalf("%d panels, %d recordings after the toolbar's Cancel", n, u.rec.Count())
	}
}

func TestDragInsideMovesRegion(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 300, Y: 200})
	p.DragAt("id:overlay-1", core.Point{X: 200, Y: 200}, core.Point{X: 50, Y: 30})
	if r := u.region(); r != (geom.Rect{X: 150, Y: 130, W: 300, H: 200}) {
		t.Fatalf("moved = %+v", r)
	}
	// It stops at the display's edge.
	p.DragAt("id:overlay-1", core.Point{X: 200, Y: 200}, core.Point{X: -500, Y: 0})
	if r := u.region(); r != (geom.Rect{X: 0, Y: 130, W: 300, H: 200}) {
		t.Fatalf("moved past the edge = %+v", r)
	}
}

func TestCornerHandleResizes(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 300, Y: 200})
	// The bottom-right handle keeps the top-left corner.
	p.DragAt("id:overlay-1", core.Point{X: 402, Y: 298}, core.Point{X: 100, Y: 50})
	if r := u.region(); r != (geom.Rect{X: 100, Y: 100, W: 400, H: 250}) {
		t.Fatalf("resized = %+v", r)
	}
	// The top-left one keeps the bottom-right corner.
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: -50, Y: 20})
	if r := u.region(); r != (geom.Rect{X: 50, Y: 120, W: 450, H: 230}) {
		t.Fatalf("resized from the top left = %+v", r)
	}
}

func TestAspectRatioLocksDrag(t *testing.T) {
	s := noCountdown()
	s.Aspect = "16:9"
	u := startRecUI(t, s)
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 320, Y: 50})
	if r := u.region(); r != (geom.Rect{X: 100, Y: 100, W: 320, H: 180}) {
		t.Fatalf("16:9 drag = %+v", r)
	}
	// A corner keeps the ratio too.
	p.DragAt("id:overlay-1", core.Point{X: 420, Y: 280}, core.Point{X: 0, Y: 90})
	if r := u.region(); r != (geom.Rect{X: 100, Y: 100, W: 480, H: 270}) {
		t.Fatalf("16:9 resize = %+v", r)
	}
	// Past the display's edge it shrinks, keeping the ratio.
	p.DragAt("id:overlay-1", core.Point{X: 1200, Y: 700}, core.Point{X: 600, Y: 10})
	if r := u.region(); r.W != 240 || r.H != 135 || r.MaxX() != 1440 {
		t.Fatalf("16:9 drag at the edge = %+v", r)
	}
}

func TestChoosingRatioKeepsCenter(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 400, Y: 400})
	p.Press("id:overlay-ratio-16x9")
	r := u.region()
	if c := r.Center(); math.Abs(c.X-300) > 1e-6 || math.Abs(c.Y-300) > 1e-6 {
		t.Fatalf("center moved to %+v", c)
	}
	if math.Abs(r.W*r.H-160000) > 1e-6 || math.Abs(r.W/r.H-16.0/9) > 1e-9 {
		t.Fatalf("16:9 = %+v, want the same area at 16:9", r)
	}
	stored, _ := u.app.Storage().GetItem(settings.Key)
	if s, err := settings.Decode([]byte(stored)); err != nil || s.Aspect != "16:9" {
		t.Fatalf("stored aspect %q, %v", s.Aspect, err)
	}
	// A ratio too large for the display is capped to it.
	p.DragAt("id:overlay-1", core.Point{X: 600, Y: 50}, core.Point{X: 200, Y: 800})
	p.Press("id:overlay-ratio-1x1")
	// The fixed ratio holds the new drag as 16:9 before 1:1 reshapes it.
	if r := u.region(); math.Abs(r.W-r.H) > 1e-9 || r.H > 900 || r.Y < 0 || r.MaxY() > 900 {
		t.Fatalf("1:1 = %+v", r)
	}
	p.Press("id:overlay-ratio-free")
	if a := u.c.Settings().Aspect; a != "" {
		t.Fatalf("aspect after Free = %q", a)
	}
}

func TestReshape(t *testing.T) {
	bounds := geom.Rect{W: 1440, H: 900}
	if r := reshape(geom.Rect{X: 0, Y: 0, W: 1440, H: 900}, 1, bounds); r != (geom.Rect{X: 270, Y: 0, W: 900, H: 900}) {
		t.Fatalf("1:1 of the display = %+v", r)
	}
	if r := reshape(geom.Rect{X: 0, Y: 0, W: 100, H: 100}, 4, bounds); r != (geom.Rect{X: 0, Y: 25, W: 200, H: 50}) {
		t.Fatalf("4:1 at the corner = %+v", r)
	}
}

func TestSizeTagShowsPixels(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 300, Y: 200})
	if !p.Exists("text:600 × 400") {
		t.Fatalf("size tag at 2x = %q", p.Texts())
	}
	q := u.panel("2")
	q.DragAt("id:overlay-2", core.Point{X: 100, Y: 100}, core.Point{X: 300, Y: 200})
	if !q.Exists("text:300 × 200") {
		t.Fatalf("size tag at 1x = %q", q.Texts())
	}
}

// countingDown drags a region and confirms it, with the default 3 second countdown.
func (u *recUI) countingDown() *nsgotest.Surface {
	u.t.Helper()
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 400, Y: 300})
	p.Key("enter")
	if s := u.state(); s != StateCountdown {
		u.t.Fatalf("state = %v, want countdown", s)
	}
	return p
}

func TestSpaceSkipsCountdown(t *testing.T) {
	u := startRecUI(t, settings.Defaults())
	p := u.countingDown()
	p.Key("space")
	if got := u.recorded(); got.Kind != recorder.TargetRegion {
		t.Fatalf("Space recorded %+v", got)
	}
}

func TestStartNowButton(t *testing.T) {
	u := startRecUI(t, settings.Defaults())
	u.countingDown().Press("id:overlay-start-now")
	if got := u.recorded(); got.Kind != recorder.TargetRegion {
		t.Fatalf("Start now recorded %+v", got)
	}
	u.do(u.c.Cancel)
	// The region recorded comes back chosen.
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.Key("enter")
	p.Press("id:overlay-countdown-cancel")
	if s := u.state(); s != StateIdle || u.rec.Count() != 1 {
		t.Fatalf("after the countdown's Cancel: state %v, %d recordings", s, u.rec.Count())
	}
}

// movingWindows is a recorder whose windows the test moves while it records.
type movingWindows struct {
	*recorderfake.Recorder
	mu   sync.Mutex
	list []recorder.WindowInfo
}

func (m *movingWindows) Windows(ctx context.Context) ([]recorder.WindowInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.list), ctx.Err()
}

func (m *movingWindows) set(list ...recorder.WindowInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list = list
}

func TestWindowTargetGetsFrameAndFollowsWindow(t *testing.T) {
	notes := recorder.WindowInfo{ID: 7, App: "Notes", Frame: geom.Rect{X: 200, Y: 150, W: 400, H: 300}, DisplayID: "1"}
	mw := &movingWindows{list: []recorder.WindowInfo{notes}}
	u := startRecUIWith(t, noCountdown(), func(r *recorderfake.Recorder) recorder.Recorder {
		mw.Recorder = r
		return mw
	})
	u.selectKind(recorder.TargetWindow)
	u.app.WaitUntil(wait, func() bool { return len(u.ov.windows) == 1 })
	u.panel("1").PressAt("id:overlay-1", core.Point{X: 300, Y: 250})
	u.recorded()
	panels := u.surfaces(nsgotest.SurfacePanel)
	if len(panels) != 1 || !panels[0].Exists("id:recording-border") {
		t.Fatalf("%d panels while recording a window, want its frame", len(panels))
	}
	if cfg := panels[0].Config(); cfg.PointerEvents != desktop.WindowPointerNone || !cfg.NoActivate || !cfg.ExcludeFromCapture {
		t.Fatalf("frame panel: %+v", cfg)
	}
	if at := u.ov.borderAt.GetUntracked(); at != (geom.Rect{X: 199, Y: 149, W: 402, H: 302}) {
		t.Fatalf("frame at %+v, want just outside the window", at)
	}
	moved := notes
	moved.Frame = geom.Rect{X: 500, Y: 300, W: 400, H: 300}
	mw.set(moved)
	u.app.WaitUntil(wait, func() bool { return u.ov.borderAt.GetUntracked() == geom.Rect{X: 499, Y: 299, W: 402, H: 302} })
	// A window that goes hides the frame, which comes back with it.
	mw.set()
	u.app.WaitUntil(wait, func() bool { return !u.ov.borderShown.GetUntracked() })
	mw.set(notes)
	u.app.WaitUntil(wait, func() bool {
		return u.ov.borderShown.GetUntracked() && u.ov.borderAt.GetUntracked() == geom.Rect{X: 199, Y: 149, W: 402, H: 302}
	})
}

func TestRecordingFrameHasCornerBrackets(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.selectKind(recorder.TargetRegion)
	p := u.panel("1")
	p.Key("space")
	p.Key("enter")
	u.recorded()
	panels := u.surfaces(nsgotest.SurfacePanel)
	if len(panels) != 1 {
		t.Fatalf("%d panels while recording a display", len(panels))
	}
	if cfg := panels[0].Config(); cfg.Width != 1440 || cfg.Height != 900 {
		t.Fatalf("display frame %vx%v", cfg.Width, cfg.Height)
	}
	if n := len(panels[0].Find("id:recording-border").Children); n != 8 {
		t.Fatalf("%d bracket bars, want two in each corner", n)
	}
}

// TestOverlayShots captures the overlay's states for comparison with the design: on a target over the real displays, headless over the fake ones, where it only checks the states come up.
func TestOverlayShots(t *testing.T) {
	captureShots(t)
	s := settings.Defaults()
	s.Aspect = "16:9"
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorderfake.Recorder{}
	opts := []nsgotest.Option{nsgotest.Storage(map[string]string{settings.Key: string(data)})}
	if nsgotest.Target() == "" {
		opts = append(opts, nsgotest.Environment(macDesktop(testDisplays)))
	}
	var c *Controller
	var ov *Overlay
	var main core.DisplayInfo
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
		c = NewController(app, Deps{Recorder: rec, Media: mediafake.New(640, 480, 5*time.Second, 30), Output: outputfake.New(t.TempDir())})
		ov = NewOverlay(app, c)
		c.Views = Views{OpenOverlay: ov.Open, CloseOverlay: ov.Close}
		for _, d := range desktop.Monitors(app) {
			if d.Main || main.ID == "" {
				main = d
			}
		}
	}, opts...)
	if main.ID == "" {
		t.Fatal("no display")
	}
	app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	w, h := float64(main.Frame.Size.Width), float64(main.Frame.Size.Height)
	origin := geom.Point{X: float64(main.Frame.Origin.X), Y: float64(main.Frame.Origin.Y)}
	rec.WindowList = []recorder.WindowInfo{{ID: 1, App: "Kanban", DisplayID: main.ID,
		Frame: geom.Rect{X: origin.X + w*0.1, Y: origin.Y + h*0.12, W: w * 0.8, H: h * 0.76}}}
	// The test selects directly, as the permission a target's real Screen Recording status would ask for is not what it captures.
	open := func(kind recorder.TargetKind) *nsgotest.Surface {
		app.Post(func() {
			c.kind.Set(kind)
			c.state.Set(StateSelecting)
			ov.Open(kind)
		})
		app.Settle()
		return app.Surface("id:overlay-" + main.ID)
	}
	id := "id:overlay-" + main.ID

	p := open(recorder.TargetRegion)
	p.DragAt(id, core.Point{X: core.Points(w * 0.22), Y: core.Points(h * 0.2)}, core.Point{X: core.Points(w * 0.5), Y: core.Points(h * 0.3)})
	p.WaitFor("id:overlay-record", wait)
	p.Screenshot("overlay/region-16x9")

	p.Key("enter")
	p.WaitFor("id:overlay-start-now", wait)
	p.Screenshot("overlay/countdown")

	// Start now records the region at once; the overlay then shows only the frame around it.
	p.Press("id:overlay-start-now")
	app.WaitUntil(wait, func() bool { return c.state.GetUntracked() == StateRecording })
	app.Advance(time.Second)
	var frame *nsgotest.Surface
	for _, sf := range app.Surfaces() {
		if sf.Config().Kind == nsgotest.SurfacePanel && sf.Exists("id:recording-border") {
			frame = sf
		}
	}
	if frame == nil {
		t.Fatal("no recording frame while recording")
	}
	frame.Screenshot("overlay/recording-frame")
	app.Post(c.Cancel)
	app.WaitUntil(wait, func() bool { return c.state.GetUntracked() == StateIdle })

	p = open(recorder.TargetWindow)
	app.WaitUntil(wait, func() bool { return len(ov.windows) == 1 })
	p.HoverAt(id, core.Point{X: core.Points(w / 2), Y: core.Points(h / 2)})
	p.WaitFor("text:Kanban", wait)
	p.Screenshot("overlay/window-pick")
	p.Key("escape")
}
