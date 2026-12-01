package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/fakes/outputfake"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/settings"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/ui"
)

// TestMain gives the platform the main thread under nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }

var desktopMac = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

// startApp runs the app with fakes, a granted Screen Recording permission and no countdown.
func startApp(t *testing.T) (*nsgotest.App, *ui.Controller, *recorderfake.Recorder) {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("drives the tray, which nsgotest clicks headless only")
	}
	rec := &recorderfake.Recorder{}
	deps := ui.Deps{Recorder: rec, Media: mediafake.New(640, 480, 5*time.Second, 30), Output: outputfake.New(t.TempDir())}
	s := settings.Defaults()
	s.Countdown = 0
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	var c *ui.Controller
	app := nsgotest.StartApp(t, func(app *core.Scope) { c = start(app, deps) }, desktopMac,
		nsgotest.Storage(map[string]string{settings.Key: string(data)}))
	app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	return app, c, rec
}

func TestTrayClickTogglesSelection(t *testing.T) {
	app, c, _ := startApp(t)
	app.ClickTrayTitle("Rec", core.MouseButtonLeft)
	if s := c.State(); s != ui.StateSelecting {
		t.Fatalf("state after a click = %v, want selecting", s)
	}
	app.ClickTrayTitle("Rec", core.MouseButtonLeft)
	if s := c.State(); s != ui.StateIdle {
		t.Fatalf("state after a second click = %v, want idle", s)
	}
}

func TestTrayMenuRecordsAndStops(t *testing.T) {
	app, c, rec := startApp(t)
	app.ClickTrayTitle("Rec", core.MouseButtonRight)
	app.ChoosePopup("Record Screen")
	if s, k := c.State(), c.Kind(); s != ui.StateSelecting || k != recorder.TargetDisplay {
		t.Fatalf("after Record Screen: %v %v", s, k)
	}
	target := recorder.Target{Kind: recorder.TargetDisplay, DisplayID: "1", Scale: 2}
	app.Post(func() { c.Select(target) })
	app.WaitUntil(5*time.Second, func() bool { return c.State() == ui.StateRecording })
	if got := rec.Last().Target; got != target {
		t.Fatalf("recorded %+v", got)
	}
	app.ClickTrayTitle("Rec", core.MouseButtonRight)
	app.ChoosePopup("Stop")
	app.WaitUntil(5*time.Second, func() bool { return c.State() == ui.StateEditing })
}

func TestTrayWithoutBackendsDoesNotRecord(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("drives the tray, which nsgotest clicks headless only")
	}
	var c *ui.Controller
	app := nsgotest.StartApp(t, func(app *core.Scope) { c = start(app, ui.Deps{}) }, desktopMac)
	app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	app.ClickTrayTitle("Rec", core.MouseButtonLeft)
	if s := c.State(); s != ui.StateIdle {
		t.Fatalf("state = %v, want idle", s)
	}
}
