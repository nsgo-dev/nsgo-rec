package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/fakes/outputfake"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/geom"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Two displays: the main one at 2x and one at 1x above and to the right of it, at negative y.
var testDisplays = []core.DisplayInfo{
	{ID: "1", Frame: bounds(0, 0, 1440, 900), VisibleFrame: bounds(0, 25, 1440, 875), Scale: 2, Main: true},
	{ID: "2", Frame: bounds(1440, -180, 1920, 1080), VisibleFrame: bounds(1440, -155, 1920, 1055), Scale: 1},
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
	if nsgotest.Target() != "" {
		t.Skip("drives panels on fake displays and the tray, which nsgotest models headless only")
	}
	u := &recUI{t: t, rec: &recorderfake.Recorder{}}
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	deps := Deps{Recorder: u.rec, Media: mediafake.New(640, 480, 5*time.Second, 30), Output: outputfake.New(t.TempDir())}
	opts = append([]nsgotest.Option{
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Displays: testDisplays}),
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
	if txt := strings.Join(p.Texts(), " "); !strings.Contains(txt, "300 × 200") {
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
	p.PressAt("id:overlay-1", core.Point{X: 300, Y: 250})
	p.Key("enter")
	want := recorder.Target{Kind: recorder.TargetWindow, DisplayID: "1", WindowID: 7, Scale: 2}
	if got := u.recorded(); got != want {
		t.Fatalf("target = %+v, want %+v", got, want)
	}
	// The capture follows the window, so no border is drawn where it was.
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d panels while recording a window, want none", n)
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
	if p.Exists("id:overlay-record") {
		t.Fatal("the bar shows during the countdown")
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
	if e := u.c.Error(); e != "listing failed" {
		t.Fatalf("error = %q", e)
	}
}

func TestBarPlace(t *testing.T) {
	for _, tc := range []struct {
		r    geom.Rect
		want geom.Point
	}{
		{geom.Rect{X: 100, Y: 100, W: 400, H: 300}, geom.Point{X: 500 - barWidth, Y: 408}},
		{geom.Rect{X: 100, Y: 500, W: 400, H: 390}, geom.Point{X: 500 - barWidth, Y: 500 - barHeight - barMargin}},
		{geom.Rect{X: 0, Y: 0, W: 1440, H: 900}, geom.Point{X: 1440 - barWidth - barMargin, Y: 900 - barHeight - barMargin}},
		{geom.Rect{X: 0, Y: 100, W: 50, H: 50}, geom.Point{X: barMargin, Y: 158}},
	} {
		if got := barPlace(tc.r, 1440, 900); got != tc.want {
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
