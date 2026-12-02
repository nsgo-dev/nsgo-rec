package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// menuLabels lists a menu's labels, separators as "-".
func menuLabels(items []nsgotest.MenuItem) []string {
	var out []string
	for _, it := range items {
		if it.Separator {
			out = append(out, "-")
			continue
		}
		out = append(out, it.Label)
	}
	return out
}

func findItem(items []nsgotest.MenuItem, label string) (nsgotest.MenuItem, bool) {
	i := slices.IndexFunc(items, func(it nsgotest.MenuItem) bool { return it.Label == label })
	if i < 0 {
		return nsgotest.MenuItem{}, false
	}
	return items[i], true
}

// trayView returns the tray icon's view surface.
func (u *recUI) trayView() *nsgotest.Surface {
	u.t.Helper()
	views := u.surfaces(nsgotest.SurfaceTrayIcon)
	if len(views) != 1 {
		u.t.Fatalf("%d tray views", len(views))
	}
	return views[0]
}

func TestTrayIdleMenu(t *testing.T) {
	s := noCountdown()
	dir := t.TempDir()
	a := filepath.Join(dir, "a.mp4")
	if err := os.WriteFile(a, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s.Recent = []string{a}
	u := startRecUI(t, s)
	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	// The format and the recent recordings moved to the settings and the quick panel.
	want := []string{"Record Region", "Record Screen", "Record Window", "-", "Settings…", "Quit Reel"}
	if got := menuLabels(u.app.PopupMenu); !slices.Equal(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	u.app.ClosePopup()
}

func TestTrayPrimaryClickOpensQuickPanel(t *testing.T) {
	u := startRecUI(t, noCountdown())
	if len(u.surfaces(nsgotest.SurfacePanel)) != 0 {
		t.Fatal("a panel shows before the click")
	}
	u.app.ClickTrayIndex(0, core.MouseButtonLeft, bounds(1300, 0, 22, 24))
	if s := u.state(); s != StateIdle {
		t.Fatalf("a click when idle: %v, want idle with the panel", s)
	}
	panel := u.app.Surface("id:panel")
	if !panel.Exists("id:panel-record") {
		t.Fatal("the panel has no record button")
	}
	// A second click closes it.
	u.app.ClickTrayIndex(0, core.MouseButtonLeft, bounds(1300, 0, 22, 24))
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d panels after the second click", n)
	}
}

func TestTrayMenuRecordsAScreen(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	u.app.ChoosePopup("Record Screen")
	if s, k := u.state(), u.c.Kind(); s != StateSelecting || k != recorder.TargetDisplay {
		t.Fatalf("after Record Screen: %v %v", s, k)
	}
	// Selecting offers Cancel.
	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	if got := menuLabels(u.app.PopupMenu); !slices.Equal(got, []string{"Cancel", "-", "Settings…", "Quit Reel"}) {
		t.Fatalf("menu while selecting = %q", got)
	}
	u.app.ChoosePopup("Cancel")
	if s := u.state(); s != StateIdle {
		t.Fatalf("state = %v after Cancel", s)
	}
}

func TestTrayWhileRecording(t *testing.T) {
	u := startRecUI(t, noCountdown())
	view := u.trayView()
	if view.Exists("id:tray-recording") {
		t.Fatal("idle icon shows a recording")
	}
	u.app.ClickTrayIndex(0, core.MouseButtonLeft)
	u.app.Surface("id:panel").Press("id:panel-record")
	if s := u.state(); s != StateSelecting {
		t.Fatalf("the panel's record button: %v, want selecting", s)
	}
	u.panel("1").Key("space")
	u.panel("1").Key("enter")
	u.recorded()
	if !view.Exists("id:tray-recording") {
		t.Fatal("no recording icon")
	}
	u.rec.Last().SetStats(recorder.Stats{Duration: 65 * time.Second, Bytes: 1 << 20})
	u.app.Advance(pollInterval)
	// The elapsed time is the icon's title; a secondary click shows the recording's menu.
	u.app.ClickTrayTitle("01:05", core.MouseButtonRight)
	if got := menuLabels(u.app.PopupMenu); !slices.Equal(got, []string{"Stop", "Restart", "Discard", "Cancel"}) {
		t.Fatalf("menu while recording = %q", got)
	}
	u.app.ClosePopup()
	u.app.ClickTrayIndex(0, core.MouseButtonLeft)
	u.waitState(StateEditing)
	if view.Exists("id:tray-recording") {
		t.Fatal("the recording icon stays after stopping")
	}
}

func TestTrayReopensARecordingClosedUnsaved(t *testing.T) {
	u := startRecUI(t, noCountdown())
	var opened []string
	u.app.Post(func() { u.c.Views.OpenEditor = func(p string) { opened = append(opened, p) } })
	u.selectKind(recorder.TargetRegion)
	u.panel("1").Key("space")
	u.panel("1").Key("enter")
	u.recorded()
	u.app.ClickTrayIndex(0, core.MouseButtonLeft)
	u.waitState(StateEditing)
	master := core.Untracked(u.c.cx, u.c.Master)
	u.app.Post(u.c.EditorClosed)
	u.app.Settle()
	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	if _, ok := findItem(u.app.PopupMenu, "Open Last Recording"); !ok {
		t.Fatalf("menu = %q, want Open Last Recording", menuLabels(u.app.PopupMenu))
	}
	u.app.ChoosePopup("Open Last Recording")
	u.waitState(StateEditing)
	if len(opened) != 2 || opened[1] != master {
		t.Fatalf("opened %q, want %s again", opened, master)
	}
}

func TestTrayWithoutBackendsDoesNotRecord(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("drives the tray, which nsgotest clicks headless only")
	}
	var c *Controller
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		c = NewController(app, Deps{})
		NewTray(app, c)
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	app.ClickTrayIndex(0, core.MouseButtonLeft)
	if s := c.state.GetUntracked(); s != StateIdle {
		t.Fatalf("state = %v, want idle", s)
	}
	for _, s := range app.Surfaces() {
		if s.Config().Kind == nsgotest.SurfacePanel {
			t.Fatal("the quick panel opens without backends")
		}
	}
	app.ClickTrayIndex(0, core.MouseButtonRight)
	for _, label := range []string{"Record Region", "Record Screen", "Record Window"} {
		if it, _ := findItem(app.PopupMenu, label); !it.Disabled {
			t.Errorf("%s is enabled without backends", label)
		}
	}
	app.ClosePopup()
}

func TestHotKeyWithoutBackendsDoesNotRecord(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("runs the shortcut's callback, which nsgotest cannot press headless or on a target")
	}
	var c *Controller
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		c = NewController(app, Deps{})
		RegisterHotKey(app, c)
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	// nsgotest has no step that presses a registered global shortcut, so the test runs its callback (https://github.com/nsgo-dev/nsgo/issues/2855).
	app.Post(func() { pressed(c) })
	app.Settle()
	if s := c.state.GetUntracked(); s != StateIdle {
		t.Fatalf("state = %v, want idle", s)
	}
}

// Without a video encoder the tray's click, its menu and the shortcut each say so instead of starting a selection.
func TestTrayWithoutEncoderSaysSo(t *testing.T) {
	u := startRecUIWith(t, noCountdown(), func(r *recorderfake.Recorder) recorder.Recorder {
		r.CodecList = []recorder.Codec{}
		return r
	})
	u.do(u.c.Start)
	u.app.WaitUntil(wait, func() bool { return u.c.noEncoder.GetUntracked() })
	want := en.ErrorNoEncoder()
	expectError := func(after string) {
		t.Helper()
		if s := u.state(); s != StateIdle {
			t.Fatalf("after %s: state %v, want idle", after, s)
		}
		if msg := u.c.Error(); msg != want {
			t.Fatalf("after %s: error %q, want %q", after, msg, want)
		}
		u.do(u.c.DismissError)
	}

	u.app.ClickTrayIndex(0, core.MouseButtonLeft, bounds(1300, 0, 22, 24))
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d panels open without an encoder", n)
	}
	expectError("a click")

	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	if it, _ := findItem(u.app.PopupMenu, "Record Screen"); it.Disabled {
		t.Fatal("Record Screen is disabled, so it cannot say why it does nothing")
	}
	u.app.ChoosePopup("Record Screen")
	expectError("Record Screen")

	u.do(func() { pressed(u.c) })
	expectError("the shortcut")
}

func TestHotKeyTogglesTheSelection(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.do(func() { pressed(u.c) })
	if s := u.state(); s != StateSelecting {
		t.Fatalf("state = %v, want selecting", s)
	}
	u.do(func() { pressed(u.c) })
	if s := u.state(); s != StateIdle {
		t.Fatalf("state = %v, want idle", s)
	}
}

func TestClock(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                                     "00:00",
		59*time.Second + 999*time.Millisecond: "00:59",
		65 * time.Second:                      "01:05",
		time.Hour + 2*time.Minute + 3*time.Second: "1:02:03",
		-time.Second: "00:00",
	} {
		if got := Clock(d); got != want {
			t.Errorf("Clock(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestHotKeyRegistersTheSettingsKey(t *testing.T) {
	u := startRecUI(t, noCountdown())
	if k, s := core.Untracked(u.c.cx, u.hk.Key), core.Untracked(u.c.cx, u.hk.State); k != "alt+shift+r" || s != core.HotKeyRegistered {
		t.Fatalf("hot key %q %v", k, s)
	}
	s := u.c.Settings()
	s.HotKey = "ctrl+alt+r"
	u.do(func() {
		if err := u.c.SetSettings(s); err != nil {
			t.Error(err)
		}
	})
	if k, s := core.Untracked(u.c.cx, u.hk.Key), core.Untracked(u.c.cx, u.hk.State); k != "ctrl+alt+r" || s != core.HotKeyRegistered {
		t.Fatalf("after changing it: %q %v", k, s)
	}
	s.HotKey = ""
	u.do(func() { u.c.SetSettings(s) })
	if s := core.Untracked(u.c.cx, u.hk.State); s != core.HotKeyUnsupported {
		t.Fatalf("an empty key is %v", s)
	}
}

func TestZoomMarkerRegistersOnlyWhileRecording(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.rec.Input = &input.Track{}
	mark := func() (string, core.HotKeyState) {
		return core.Untracked(u.c.cx, u.hk.MarkKey), core.Untracked(u.c.cx, u.hk.MarkState)
	}
	if k, s := mark(); k != "" || s != core.HotKeyUnsupported {
		t.Fatalf("zoom marker before recording: %q %v", k, s)
	}
	u.selectKind(recorder.TargetRegion)
	p := u.panel("2")
	p.Key("space")
	p.Key("enter")
	u.recorded()
	if !u.rec.Last().Options.Input {
		t.Error("a recorder with Caps.Input records without Options.Input")
	}
	if k, s := mark(); k != "alt+shift+z" || s != core.HotKeyRegistered {
		t.Fatalf("zoom marker while recording: %q %v", k, s)
	}
	// nsgotest has no step that presses a registered global shortcut, so the test runs its callback (https://github.com/nsgo-dev/nsgo/issues/2855).
	u.do(u.c.MarkZoom)
	u.do(u.c.MarkZoom)
	if n := u.rec.Last().Marks(); n != 2 {
		t.Fatalf("%d marks, want 2", n)
	}
	if !u.c.ZoomMarked() {
		t.Error("a zoom mark does not flash the HUD")
	}
	sess := u.rec.Last()
	u.do(u.c.Stop)
	u.app.WaitUntil(wait, func() bool { return u.state() != StateStopping })
	if k, s := mark(); k != "" || s != core.HotKeyUnsupported {
		t.Fatalf("zoom marker after recording: %q %v", k, s)
	}
	u.do(u.c.MarkZoom)
	if n := sess.Marks(); n != 2 {
		t.Fatalf("a mark after Stop reached the session: %d marks", n)
	}
	// The marks reach the sidecar Stop wrote beside the movie, which is what the editor reads.
	tr, err := input.Load(input.Path(sess.Options.OutPath))
	if err != nil {
		t.Fatal(err)
	}
	marks := 0
	for _, e := range tr.Events {
		if e.Kind == input.Mark {
			marks++
		}
	}
	if marks != 2 {
		t.Fatalf("the sidecar holds %d marks, want 2: %+v", marks, tr.Events)
	}
}

func TestZoomMarkerSkipsTheMainShortcut(t *testing.T) {
	s := noCountdown()
	s.ZoomMarkKey = s.HotKey
	u := startRecUI(t, s)
	u.selectKind(recorder.TargetRegion)
	p := u.panel("2")
	p.Key("space")
	p.Key("enter")
	u.recorded()
	if k := core.Untracked(u.c.cx, u.hk.MarkKey); k != "" {
		t.Fatalf("zoom marker registered on the main shortcut %q", k)
	}
	if !core.Untracked(u.c.cx, func() bool { return u.hk.State() == core.HotKeyRegistered }) {
		t.Fatal("the main shortcut lost its registration")
	}
}

func TestATakenHotKeyShowsNoAlert(t *testing.T) {
	u := startRecUI(t, noCountdown(), nsgotest.HotKeyTaken("alt+shift+r"))
	if s := core.Untracked(u.c.cx, u.hk.State); s != core.HotKeyTaken {
		t.Fatalf("state = %v, want taken", s)
	}
	// The settings window marks the shortcut; nothing interrupts the user at launch.
	if e := core.Untracked(u.c.cx, u.c.Error); e != "" {
		t.Fatalf("error = %q, want none", e)
	}
}
