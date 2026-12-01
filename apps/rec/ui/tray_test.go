package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/settings"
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
	s.Format = settings.FormatGIF
	dir := t.TempDir()
	b, a := filepath.Join(dir, "b.gif"), filepath.Join(dir, "a.mp4")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.Recent = []string{b, a}
	u := startRecUI(t, s)
	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	menu := u.app.PopupMenu
	want := []string{"Record Region", "Record Screen", "Record Window", "-", "Recent Recordings", "Format", "-", "Settings…", "Quit Rec"}
	if got := menuLabels(menu); !slices.Equal(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	recent, _ := findItem(menu, "Recent Recordings")
	if got := menuLabels(recent.Items); !slices.Equal(got, []string{"b.gif", "a.mp4", "-", "Clear Menu"}) {
		t.Fatalf("recent = %q", got)
	}
	format, _ := findItem(menu, "Format")
	mp4, _ := findItem(format.Items, "MP4")
	gif, _ := findItem(format.Items, "GIF")
	if !mp4.Radio || mp4.Checked || !gif.Radio || !gif.Checked {
		t.Fatalf("format items: %+v", format.Items)
	}
	u.app.ChoosePopup("Format", "MP4")
	if f := u.c.Settings().Format; f != settings.FormatMP4 {
		t.Fatalf("format = %q after choosing MP4", f)
	}
	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	u.app.ChoosePopup("Recent Recordings", "b.gif")
	if !slices.Equal(u.app.RevealedFiles, []string{b}) {
		t.Fatalf("revealed %q", u.app.RevealedFiles)
	}
	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	u.app.ChoosePopup("Recent Recordings", "Clear Menu")
	if r := u.c.Settings().Recent; len(r) != 0 {
		t.Fatalf("recent after clearing = %q", r)
	}
	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	if recent, _ := findItem(u.app.PopupMenu, "Recent Recordings"); !recent.Disabled || len(recent.Items) != 0 {
		t.Fatalf("empty recent item: %+v", recent)
	}
	u.app.ClosePopup()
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
	if got := menuLabels(u.app.PopupMenu); !slices.Equal(got, []string{"Cancel", "-", "Settings…", "Quit Rec"}) {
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
	if s := u.state(); s != StateSelecting {
		t.Fatalf("a click when idle: %v, want selecting", s)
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
	if got := menuLabels(u.app.PopupMenu); !slices.Equal(got, []string{"Stop", "Restart", "Cancel"}) {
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
	u.app.ClickTrayIndex(0, core.MouseButtonLeft)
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
	if k, s := core.Untracked(u.c.cx, u.hk.Key), core.Untracked(u.c.cx, u.hk.State); k != "mod+shift+6" || s != core.HotKeyRegistered {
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

func TestATakenHotKeyShowsNoAlert(t *testing.T) {
	u := startRecUI(t, noCountdown(), nsgotest.HotKeyTaken("mod+shift+6"))
	if s := core.Untracked(u.c.cx, u.hk.State); s != core.HotKeyTaken {
		t.Fatalf("state = %v, want taken", s)
	}
	// The settings window marks the shortcut; nothing interrupts the user at launch.
	if e := core.Untracked(u.c.cx, u.c.Error); e != "" {
		t.Fatalf("error = %q, want none", e)
	}
}

func TestPermissionGuideThenRestart(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.app.Permissions[core.PermissionScreenRecording] = core.PermissionDenied
	u.do(func() { u.c.StartSelect(recorder.TargetRegion) })
	if s := u.state(); s != StateIdle {
		t.Fatalf("state = %v without permission, want idle", s)
	}
	w := u.app.Surface("title:Screen Recording")
	w.Press("Open System Settings")
	if u.app.Guide != core.PermissionScreenRecording {
		t.Fatalf("guide = %q", u.app.Guide)
	}
	u.app.GrantPermission(core.PermissionScreenRecording)
	w.Press("Restart to Enable")
	if u.app.Restarts != 1 {
		t.Fatalf("restarts = %d", u.app.Restarts)
	}
	// Opening it again brings back the same window.
	u.do(func() { u.c.Views.OpenPermission() })
	n := 0
	for _, s := range u.surfaces(nsgotest.SurfaceWindow) {
		if s.Config().Title == "Screen Recording" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d permission windows", n)
	}
}
