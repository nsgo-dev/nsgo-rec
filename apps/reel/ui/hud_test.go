package ui

import (
	"path/filepath"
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
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// hudDisplay is the one display the HUD's tests record: 1440×900 with a 25-point menu bar and a 75-point Dock.
var hudDisplay = core.DisplayInfo{ID: "1", Frame: core.Bounds{Size: core.Size{Width: 1440, Height: 900}},
	VisibleFrame: core.Bounds{Origin: core.Point{Y: 25}, Size: core.Size{Width: 1440, Height: 800}}, Scale: 2, Main: true}

// hudUI runs the HUD over a Controller with fakes, logging the views the Controller opens.
type hudUI struct {
	t   *testing.T
	app *nsgotest.App
	c   *Controller
	rec *recorderfake.Recorder
	hud *HUD

	mu    sync.Mutex
	views []string
}

// startHUD starts the HUD with no countdown, as a user who finished onboarding, unless on a -target run, which shows (shot) asks for.
func startHUD(t *testing.T, shot bool) *hudUI {
	t.Helper()
	if !shot && nsgotest.Target() != "" {
		t.Skip("drives panels on a fake display, which nsgotest models headless only")
	}
	u := &hudUI{t: t, rec: &recorderfake.Recorder{}}
	s := settings.Defaults()
	s.Countdown = 0
	s.OnboardingDone = true
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	deps := Deps{Recorder: u.rec, Media: mediafake.New(640, 480, 5*time.Second, 30), Output: outputfake.New(t.TempDir())}
	opts := []nsgotest.Option{nsgotest.Storage(map[string]string{settings.Key: string(data)})}
	if !shot {
		opts = append(opts, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Displays: []core.DisplayInfo{hudDisplay}}))
	}
	u.app = nsgotest.StartApp(t, func(app *core.Scope) {
		u.c = NewController(app, deps)
		u.c.Views = Views{
			OpenEditor:  func(path string) { u.log("editor " + filepath.Base(path)) },
			CloseEditor: func() { u.log("close editor") },
			ShowError:   func(msg string) { u.log("error " + msg) },
		}
		u.hud = NewHUD(app, u.c)
	}, opts...)
	u.app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	return u
}

func (u *hudUI) log(s string) {
	u.mu.Lock()
	u.views = append(u.views, s)
	u.mu.Unlock()
}

func (u *hudUI) takeViews() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	v := u.views
	u.views = nil
	return v
}

func (u *hudUI) do(fn func()) {
	u.app.Post(fn)
	u.app.Settle()
}

func (u *hudUI) state() State { return u.c.state.GetUntracked() }

func (u *hudUI) waitState(want State) {
	u.t.Helper()
	u.app.WaitUntil(wait, func() bool { return u.state() == want })
}

// record records a region of the display and waits for the recording to run.
func (u *hudUI) record() *recorderfake.Session {
	u.t.Helper()
	u.do(func() { u.c.StartSelect(recorder.TargetRegion) })
	u.do(func() {
		u.c.Select(recorder.Target{Kind: recorder.TargetRegion, DisplayID: hudDisplay.ID, Rect: geom.Rect{X: 100, Y: 100, W: 640, H: 360}, Scale: 2})
	})
	u.waitState(StateRecording)
	return u.rec.Last()
}

// bar returns the bar's panel.
func (u *hudUI) bar() *nsgotest.Surface {
	u.t.Helper()
	return u.app.Surface("id:hud-panel")
}

// panels returns the open panels.
func (u *hudUI) panels() []*nsgotest.Surface {
	var out []*nsgotest.Surface
	for _, s := range u.app.Surfaces() {
		if s.Config().Kind == nsgotest.SurfacePanel {
			out = append(out, s)
		}
	}
	return out
}

// barFrame and toastFrame return where the HUD put the bar's and the toast's panels last. nsgotest keeps a panel's window commands in the panel's own model, which tests cannot read, so the HUD's record of them stands in (https://github.com/nsgo-dev/nsgo/issues/2876).
func (u *hudUI) barFrame() core.WindowFrame {
	return u.frame(func() *hudPanel {
		if u.hud.bar == nil {
			return nil
		}
		return &u.hud.bar.hudPanel
	})
}

func (u *hudUI) toastFrame() core.WindowFrame {
	return u.frame(func() *hudPanel { return u.hud.toast })
}

func (u *hudUI) frame(p func() *hudPanel) core.WindowFrame {
	u.t.Helper()
	var f core.WindowFrame
	u.do(func() {
		if pp := p(); pp != nil {
			f = pp.frame
		}
	})
	if f.Width == 0 {
		u.t.Fatal("the panel was not placed")
	}
	return f
}

func TestHUDShowsWhileRecording(t *testing.T) {
	u := startHUD(t, false)
	sess := u.record()
	bar := u.bar()
	cfg := bar.Config()
	if cfg.Kind != nsgotest.SurfacePanel || !cfg.NoActivate || !cfg.ExcludeFromCapture || !cfg.Transparent {
		t.Fatalf("bar config = %+v, want a transparent, non-activating panel out of captures", cfg)
	}
	bar.WaitFor("text:00:00", wait)
	sess.SetStats(recorder.Stats{Duration: time.Second})
	u.app.Advance(pollInterval)
	bar.WaitFor("text:00:01", wait)

	// Bottom-docked and centred on the display, the bar's surface 24 points above its visible frame's bottom.
	f := u.barFrame()
	area := hudDisplay.VisibleFrame
	if f.Y+f.Height-shadowInset != area.Origin.Y+area.Size.Height-hudBottom || f.X+f.Width/2 != area.Size.Width/2 {
		t.Errorf("bar frame = %+v, want centred %v above the bottom of %+v", f, hudBottom, area)
	}
	if !bar.Exists("id:hud") || !bar.Exists("id:hud-restart") || !bar.Exists("id:hud-discard") {
		t.Error("the bar is missing its controls")
	}
}

func TestHUDStopStops(t *testing.T) {
	u := startHUD(t, false)
	u.record()
	u.takeViews()
	u.bar().Press("id:hud-stop")
	u.waitState(StateEditing)
	if v := u.takeViews(); len(v) != 1 || !strings.HasPrefix(v[0], "editor ") {
		t.Fatalf("views = %q, want the editor", v)
	}
	if st := u.rec.Last().State(); st != recorderfake.Stopped {
		t.Errorf("session %v, want stopped", st)
	}
}

func TestHUDRestart(t *testing.T) {
	u := startHUD(t, false)
	first := u.record()
	u.bar().Press("id:hud-restart")
	u.app.WaitUntil(wait, func() bool { return u.rec.Count() == 2 && u.state() == StateRecording })
	if st := first.State(); st != recorderfake.Canceled {
		t.Errorf("first session %v, want canceled", st)
	}
	u.bar().WaitFor("text:00:00", wait)
}

func TestHUDDiscardShowsUndoToast(t *testing.T) {
	u := startHUD(t, false)
	sess := u.record()
	u.bar().Press("id:hud-discard")
	u.waitState(StateIdle)
	toast := u.app.Surface("id:toast-panel")
	cfg := toast.Config()
	if !cfg.NoActivate || !cfg.ExcludeFromCapture || !cfg.Transparent {
		t.Fatalf("toast config = %+v", cfg)
	}
	if n := len(u.panels()); n != 1 {
		t.Fatalf("%d panels after discarding, want the toast alone", n)
	}
	// Idle, the toast sits 28 points above the bottom of the main display.
	f := u.toastFrame()
	area := hudDisplay.VisibleFrame
	if f.Y+f.Height-shadowInset != area.Origin.Y+area.Size.Height-toastBottom {
		t.Errorf("toast frame = %+v, want %v above the bottom of %+v", f, toastBottom, area)
	}
	u.takeViews()
	toast.Press("id:toast-action")
	u.waitState(StateEditing)
	want := "editor " + filepath.Base(sess.Options.OutPath)
	if v := u.takeViews(); !slices.Equal(v, []string{want}) {
		t.Fatalf("views = %q, want %q", v, want)
	}
	if _, ok := u.c.Notice(); ok {
		t.Error("the notice still shows after Undo")
	}
	if n := len(u.panels()); n != 0 {
		t.Errorf("%d panels in the editor, want none", n)
	}
}

func TestHUDCollapseExpand(t *testing.T) {
	u := startHUD(t, false)
	u.record()
	bar := u.bar()
	bar.Press("id:hud-collapse")
	bar.WaitFor("id:hud-capsule", wait)
	if bar.Exists("id:hud-stop") {
		t.Fatal("the controls still show collapsed")
	}
	// The capsule sits at the right of the display, on the bar's edge.
	f := u.barFrame()
	area := hudDisplay.VisibleFrame
	if f.X+f.Width-shadowInset != area.Size.Width-capsuleRight {
		t.Errorf("capsule frame = %+v, want %v in from the right of %+v", f, capsuleRight, area)
	}
	bar.Press("id:hud-capsule")
	bar.WaitFor("id:hud-stop", wait)
	if n := len(u.panels()); n != 1 {
		t.Errorf("%d panels, want the bar alone", n)
	}
}

func TestHUDClosesWhenRecordingEnds(t *testing.T) {
	u := startHUD(t, false)
	u.record()
	u.do(u.c.Cancel)
	u.waitState(StateIdle)
	if n := len(u.panels()); n != 0 {
		t.Fatalf("%d panels after canceling, want none", n)
	}
	u.record()
	u.do(u.c.Stop)
	u.waitState(StateEditing)
	if n := len(u.panels()); n != 0 {
		t.Fatalf("%d panels in the editor, want none", n)
	}
}

func TestHUDDockTop(t *testing.T) {
	u := startHUD(t, false)
	u.record()
	bar := u.bar()
	bar.Pan("id:hud-grip", core.Point{Y: -300}, core.Point{Y: -700})
	u.app.Settle()
	f := u.barFrame()
	area := hudDisplay.VisibleFrame
	if f.Y+shadowInset != area.Origin.Y+hudTop {
		t.Fatalf("bar frame = %+v, want docked %v below the top of %+v", f, hudTop, area)
	}
	// Docked at the top, a toast goes to the bottom; and the dock holds for the next recording.
	u.do(func() { u.c.Notify("Hello", "", nil) })
	u.app.Surface("id:toast-panel")
	if f := u.toastFrame(); f.Y+f.Height-shadowInset != area.Origin.Y+area.Size.Height-toastBottom {
		t.Errorf("toast frame = %+v, want at the bottom", f)
	}
	u.do(u.c.Cancel)
	u.waitState(StateIdle)
	u.record()
	u.bar()
	if f := u.barFrame(); f.Y+shadowInset != area.Origin.Y+hudTop {
		t.Errorf("next bar frame = %+v, want docked at the top", f)
	}
	// Dragged down past the middle, it docks at the bottom again.
	u.bar().Pan("id:hud-grip", core.Point{Y: 700})
	u.app.Settle()
	if f := u.barFrame(); f.Y+f.Height-shadowInset != area.Origin.Y+area.Size.Height-hudBottom {
		t.Errorf("bar frame = %+v, want docked at the bottom", f)
	}
}

func TestToastDuringRecordingGoesTop(t *testing.T) {
	u := startHUD(t, false)
	u.record()
	u.do(func() { u.c.Notify("Hello", "", nil) })
	u.app.Surface("id:toast-panel")
	f := u.toastFrame()
	if f.Y+shadowInset != hudDisplay.VisibleFrame.Origin.Y+toastTop {
		t.Errorf("toast frame = %+v, want %v below the top while the bar holds the bottom", f, toastTop)
	}
}

func TestToastExpires(t *testing.T) {
	u := startHUD(t, false)
	u.do(func() { u.c.Notify("Saved to Movies", "", nil) })
	u.app.Surface("id:toast-panel").WaitFor("text:Saved to Movies", wait)
	u.app.Advance(3 * time.Second)
	u.app.WaitUntil(wait, func() bool { return len(u.panels()) == 0 })

	pressed := false
	u.do(func() { u.c.Notify("Discarded", "Undo", func() { pressed = true }) })
	u.app.Surface("id:toast-panel")
	u.app.Advance(UndoWindow - time.Second)
	if len(u.panels()) != 1 {
		t.Fatal("the toast with an action went before UndoWindow")
	}
	u.app.Advance(time.Second)
	u.app.WaitUntil(wait, func() bool { return len(u.panels()) == 0 })
	if pressed {
		t.Error("the action ran unpressed")
	}
}

func TestHUDSpoken(t *testing.T) {
	for _, tc := range []struct {
		st   State
		d    time.Duration
		want string
	}{
		{StateStarting, 0, "Starting recording"},
		{StateRecording, 59 * time.Second, "Recording"},
		{StateRecording, 61 * time.Second, "Recording, 1 minute"},
		{StateRecording, 5*time.Minute + 30*time.Second, "Recording, 5 minutes"},
		{StateStopping, time.Minute, "Stopping recording"},
	} {
		if got := hudSpoken(en, tc.st, tc.d); got != tc.want {
			t.Errorf("hudSpoken(%v, %v) = %q, want %q", tc.st, tc.d, got, tc.want)
		}
	}
}

// TestHUDShot screenshots the bar, the capsule and the discard toast on a -target run, for comparison with the design's recording, mini capsule and toast.
func TestHUDShot(t *testing.T) {
	if nsgotest.Target() == "" {
		t.Skip("screenshots the native panels on -target runs")
	}
	captureShots(t)
	u := startHUD(t, true)
	sess := u.record()
	sess.SetStats(recorder.Stats{Duration: 87 * time.Second})
	// The test clock is virtual on a target too: advancing it runs the stats poll and the bar's entry motion.
	u.app.Advance(time.Second)
	bar := u.bar()
	bar.WaitFor("text:01:27", wait)
	bar.Screenshot("hud/bar-bottom")
	u.do(u.c.NoteZoomMark)
	bar.WaitFor("id:hud-zoom-mark", wait)
	u.app.Advance(200 * time.Millisecond)
	bar.Screenshot("hud/bar-zoom-mark")
	u.app.Advance(markFlashTime)
	bar.WaitForGone("id:hud-zoom-mark", wait)
	bar.Press("id:hud-collapse")
	bar.WaitFor("id:hud-capsule", wait)
	u.app.Advance(time.Second)
	bar.Screenshot("hud/capsule")
	u.do(u.c.DiscardRecording)
	u.waitState(StateIdle)
	toast := u.app.Surface("id:toast-panel")
	toast.WaitFor("text:Undo", wait)
	u.app.Advance(500 * time.Millisecond)
	toast.Screenshot("hud/toast-discarded")
}

func TestHUDFlashesAZoomMark(t *testing.T) {
	u := startHUD(t, false)
	// Outside a recording a mark notes nothing.
	u.do(u.c.NoteZoomMark)
	if core.Untracked(u.c.cx, u.c.ZoomMarked) {
		t.Fatal("a zoom mark noted while idle")
	}
	u.record()
	bar := u.bar()
	if bar.Exists("id:hud-zoom-mark") {
		t.Fatal("the bar shows a zoom mark before any")
	}
	u.do(u.c.NoteZoomMark)
	bar.WaitFor("id:hud-zoom-mark", wait)
	// A second mark keeps it up for markFlashTime from then.
	u.app.Advance(markFlashTime / 2)
	u.do(u.c.NoteZoomMark)
	u.app.Advance(markFlashTime / 2)
	if !bar.Exists("id:hud-zoom-mark") {
		t.Fatal("a second mark did not restart the flash")
	}
	u.app.Advance(markFlashTime / 2)
	bar.WaitForGone("id:hud-zoom-mark", wait)

	// Collapsed, the capsule shows it.
	u.do(func() { u.hud.bar.collapsed.Set(true) })
	bar.WaitFor("id:hud-capsule", wait)
	u.do(u.c.NoteZoomMark)
	bar.WaitFor("id:hud-zoom-mark", wait)
}
