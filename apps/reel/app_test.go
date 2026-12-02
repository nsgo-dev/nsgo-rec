package main

import (
	"errors"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/outputfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/ui"
)

// TestMain gives the platform the main thread under nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }

const wait = 5 * time.Second

// One display at 2x, the size of a 14-inch MacBook Pro's default.
var display = core.DisplayInfo{ID: "1", Frame: core.Bounds{Size: core.Size{Width: 1512, Height: 982}},
	VisibleFrame: core.Bounds{Origin: core.Point{Y: 33}, Size: core.Size{Width: 1512, Height: 949}}, Scale: 2, Main: true}

var macDesktop = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Displays: []core.DisplayInfo{display}})

// harness is the whole app over fakes: a fake recorder and media reader, an Output in a temporary directory, and the real GIF exporter.
type harness struct {
	t   *testing.T
	app *nsgotest.App
	c   *ui.Controller
	rec *recorderfake.Recorder
	med *mediafake.Media
	out *outputfake.Output
}

// skipOnTarget skips tests that drive the tray and panels on a fake display, which nsgotest models headless only.
func skipOnTarget(t *testing.T) {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("drives the tray and panels on a fake display, which nsgotest models headless only")
	}
}

// startApp runs the app with s stored as the settings and Screen Recording granted.
func startApp(t *testing.T, s settings.Settings) *harness {
	t.Helper()
	skipOnTarget(t)
	h := &harness{t: t, rec: &recorderfake.Recorder{}, med: mediafake.New(640, 480, 5*time.Second, 30), out: outputfake.New(t.TempDir())}
	// The user has been through onboarding, so that only the views a test opens show.
	s.OnboardingDone = true
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	deps := ui.Deps{Recorder: h.rec, Media: h.med, Output: h.out}
	h.app = nsgotest.StartApp(t, func(app *core.Scope) { h.c = start(app, deps) }, macDesktop,
		nsgotest.Storage(map[string]string{settings.Key: string(data)}))
	h.app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	return h
}

func (h *harness) waitState(want ui.State) {
	h.t.Helper()
	h.app.WaitUntil(wait, func() bool { return h.c.State() == want })
}

// click clicks the menu bar icon with button.
func (h *harness) click(button core.MouseButton) { h.app.ClickTrayIndex(0, button) }

// startFromTray opens the quick panel with a click on the menu bar icon and presses its record button, which selects a target of the stored mode, a region by default.
func (h *harness) startFromTray() {
	h.t.Helper()
	h.click(core.MouseButtonLeft)
	h.app.Surface("id:panel").Press("id:panel-record")
}

// selectDisplay starts selecting from the tray icon's panel, picks the whole display with Space, confirms it with Return and lets the countdown run out.
func (h *harness) selectDisplay() {
	h.t.Helper()
	h.startFromTray()
	h.waitState(ui.StateSelecting)
	p := h.app.Surface("id:overlay-1")
	p.Key("space")
	p.Key("enter")
	h.app.Advance(3 * time.Second)
}

// record selects a region by dragging on the display's overlay after starting from the tray icon's panel, records it through the default countdown, stops it with another click and returns the editor.
func (h *harness) record() *nsgotest.Surface {
	h.t.Helper()
	h.startFromTray()
	h.waitState(ui.StateSelecting)
	p := h.app.Surface("id:overlay-1")
	p.DragAt("id:overlay-1", core.Point{X: 100, Y: 100}, core.Point{X: 640, Y: 360})
	p.Key("enter")
	if s := h.c.State(); s != ui.StateCountdown {
		h.t.Fatalf("state after Return = %v, want countdown", s)
	}
	h.app.Advance(3 * time.Second)
	h.waitState(ui.StateRecording)
	want := recorder.Target{Kind: recorder.TargetRegion, DisplayID: "1", Rect: geom.Rect{X: 100, Y: 100, W: 640, H: 360}, Scale: 2}
	if got := h.rec.Last().Target; got != want {
		h.t.Fatalf("recording %+v, want %+v", got, want)
	}
	h.click(core.MouseButtonLeft)
	h.waitState(ui.StateEditing)
	if st := h.rec.Last().State(); st != recorderfake.Stopped {
		h.t.Fatalf("session %v after the tray click, want stopped", st)
	}
	s := h.app.Surface("id:editor")
	s.WaitFor("text:00:00 – 00:05", wait)
	return s
}

func TestRecordTrimAndSaveMP4(t *testing.T) {
	h := startApp(t, settings.Defaults())
	ed := h.record()
	w := float64(ed.Find("id:timeline").Bounds().Size.Width)
	ed.Pan("id:trim-start", core.Point{X: core.Points(w * 0.2)})
	ed.Pan("id:trim-end", core.Point{X: core.Points(-w * 0.2)})
	ed.WaitFor("text:00:01 – 00:04", wait)
	ed.Press("id:save")
	h.waitState(ui.StateIdle)

	trims := h.med.Trims()
	if len(trims) != 1 || trims[0].Range.Start != time.Second || trims[0].Range.End != 4*time.Second {
		t.Fatalf("trims = %+v, want one of 1 s to 4 s", trims)
	}
	saved := h.out.Saved()
	if len(saved) != 1 || filepath.Ext(saved[0]) != ".mp4" {
		t.Fatalf("saved %q", saved)
	}
	if recent := h.c.Settings().Recent; !slices.Equal(recent, saved) {
		t.Errorf("recent = %q, want the saved file", recent)
	}
	// Saving closes the editor and shows the "Saved to" toast panel, which goes away on its own and leaves the tray icon alone.
	h.app.Surface("id:toast-panel").WaitFor("text:Saved to "+filepath.Base(filepath.Dir(saved[0])), wait)
	h.app.Advance(3 * time.Second)
	h.app.WaitUntil(wait, func() bool { return len(h.app.Surfaces()) == 1 })
}

func TestRecordAndSaveGIF(t *testing.T) {
	s := settings.Defaults()
	s.Format = settings.FormatGIF
	s.GIFFPS, s.GIFScale = 10, 25
	h := startApp(t, s)
	ed := h.record()
	ed.Press("id:save")
	h.waitState(ui.StateIdle)

	saved := h.out.Saved()
	if len(saved) != 1 || filepath.Ext(saved[0]) != ".gif" {
		t.Fatalf("saved %q", saved)
	}
	f, err := os.Open(saved[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatalf("the saved GIF does not decode: %v", err)
	}
	if g.Config.Width != 160 || g.Config.Height != 120 {
		t.Errorf("GIF is %dx%d, want 25%% of 640x480", g.Config.Width, g.Config.Height)
	}
	total := 0
	for _, d := range g.Delay {
		total += d
	}
	if total < 495 || total > 505 {
		t.Errorf("GIF lasts %d hundredths of a second, want 5 s", total)
	}
}

func TestPermissionDeniedOpensTheGuide(t *testing.T) {
	h := startApp(t, settings.Defaults())
	h.app.Permissions[core.PermissionScreenRecording] = core.PermissionDenied
	h.startFromTray()
	w := h.app.Surface("title:Welcome to Reel")
	if !w.Exists("text:Open System Settings") {
		t.Fatalf("permission window shows %q", w.Texts())
	}
	if s := h.c.State(); s != ui.StateIdle {
		t.Fatalf("state = %v without permission, want idle", s)
	}
	if h.rec.Count() != 0 {
		t.Fatal("recorded without permission")
	}
}

func TestPermissionErrorFromTheRecorderOpensTheGuide(t *testing.T) {
	h := startApp(t, settings.Defaults())
	h.rec.StartErr = recorder.ErrPermission
	h.selectDisplay()
	h.waitState(ui.StateIdle)
	h.app.Surface("title:Welcome to Reel")
	if alerts := h.app.Alerts(); len(alerts) != 0 {
		t.Errorf("a permission error also showed alerts %+v", alerts)
	}
}

// A recording that fails with a file that does not play is deleted, with an alert.
func TestSessionErrorShowsAnAlertAndGoesIdle(t *testing.T) {
	h := startApp(t, settings.Defaults())
	h.selectDisplay()
	h.waitState(ui.StateRecording)
	sess := h.rec.Last()
	h.med.Corrupt(sess.Options.OutPath)
	sess.Fail(errors.New("the display was disconnected"))
	h.waitState(ui.StateIdle)
	alerts := h.app.Alerts()
	if len(alerts) != 1 || !strings.Contains(alerts[0].Message, "the display was disconnected") {
		t.Fatalf("alerts = %+v", alerts)
	}
	if n := len(h.app.Surfaces()); n != 1 {
		t.Errorf("%d surfaces after the failure, want the tray icon alone", n)
	}
}

// A recording that fails with a file that plays opens in the editor without an alert, keeping what was recorded.
func TestSessionErrorKeepsAPlayableRecording(t *testing.T) {
	h := startApp(t, settings.Defaults())
	h.selectDisplay()
	h.waitState(ui.StateRecording)
	sess := h.rec.Last()
	sess.Fail(errors.New("the display was disconnected"))
	h.waitState(ui.StateEditing)
	if alerts := h.app.Alerts(); len(alerts) != 0 {
		t.Fatalf("alerts = %+v, want none", alerts)
	}
	if got := h.c.Master(); got != sess.Options.OutPath {
		t.Fatalf("master = %q, want %q", got, sess.Options.OutPath)
	}
}

func TestTrayMenuOpensSettings(t *testing.T) {
	h := startApp(t, settings.Defaults())
	h.click(core.MouseButtonRight)
	h.app.ChoosePopup("Settings…")
	h.app.Surface("title:Reel Settings")
}

func TestTheAppKeepsRecordingsInItsCache(t *testing.T) {
	skipOnTarget(t)
	var c *ui.Controller
	var cache string
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		cache = app.CacheDir()
		c = start(app, ui.Deps{Recorder: &recorderfake.Recorder{}, Media: mediafake.New(640, 480, time.Second, 30)})
	}, macDesktop)
	app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	if alerts := app.Alerts(); len(alerts) != 0 {
		t.Fatalf("alerts at start: %+v", alerts)
	}
	h := &harness{t: t, app: app, c: c}
	h.selectDisplay()
	h.waitState(ui.StateRecording)
	h.click(core.MouseButtonLeft)
	h.waitState(ui.StateEditing)
	master := c.Master()
	if cache == "" || filepath.Dir(master) != filepath.Join(cache, "recordings") {
		t.Fatalf("recording at %s, want it in %s", master, filepath.Join(cache, "recordings"))
	}
	if _, err := os.Stat(master); err != nil {
		t.Fatal(err)
	}
}

func TestWithoutBackendsTheTrayDoesNotRecord(t *testing.T) {
	skipOnTarget(t)
	var c *ui.Controller
	app := nsgotest.StartApp(t, func(app *core.Scope) { c = start(app, ui.Deps{}) }, macDesktop)
	app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	app.ClickTrayIndex(0, core.MouseButtonLeft)
	if s := c.State(); s != ui.StateIdle {
		t.Fatalf("state = %v, want idle", s)
	}
}
