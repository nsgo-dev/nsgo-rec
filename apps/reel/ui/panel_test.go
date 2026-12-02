package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/outputfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/output"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// iconBounds is where the tests' menu bar icon is, near the main display's top right.
var iconBounds = bounds(1300, 0, 22, 24)

// startPanel runs a Controller over s with the quick panel, logging the views it opens, and returns the harness and the panel. Options add to the macOS environment with the test displays.
func startPanel(t *testing.T, s settings.Settings, opts ...nsgotest.Option) (*harness, *QuickPanel) {
	t.Helper()
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, rec: &recorderfake.Recorder{}, med: mediafake.New(640, 480, 10*time.Second, 30), out: outputfake.New(t.TempDir())}
	var p *QuickPanel
	opts = append([]nsgotest.Option{
		nsgotest.Environment(macDesktop(testDisplays)),
		nsgotest.Storage(map[string]string{settings.Key: string(data)}),
	}, opts...)
	h.app = nsgotest.StartApp(t, func(app *core.Scope) {
		h.c = NewController(app, Deps{Recorder: h.rec, Media: h.med, Output: h.out})
		h.c.Views = Views{
			OpenOverlay:    func(k recorder.TargetKind) { h.log("overlay " + k.String()) },
			CloseOverlay:   func() { h.log("close overlay") },
			OpenPermission: func() { h.log("permission") },
			OpenSettings:   func() { h.log("settings") },
			ShowError:      func(msg string) { h.log("error " + msg) },
		}
		p = NewQuickPanel(app, h.c)
	}, opts...)
	h.app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	return h, p
}

// skipOnTarget skips a test that drives the panel on the test displays, which nsgotest models headless only.
func skipOnTarget(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("drives the panel on fake displays, which nsgotest models headless only")
	}
}

// openPanel opens p under the test icon and returns its surface.
func openPanel(h *harness, p *QuickPanel) *nsgotest.Surface {
	h.t.Helper()
	h.do(func() { p.Toggle(iconBounds) })
	return h.app.Surface("id:panel")
}

// panelCount is how many panels are open.
func panelCount(h *harness) int {
	n := 0
	for _, s := range h.app.Surfaces() {
		if s.Config().Kind == nsgotest.SurfacePanel {
			n++
		}
	}
	return n
}

// writeFiles creates empty files named names in dir, the first modified now, each next one an hour and a half earlier, and returns their paths.
func writeFiles(t *testing.T, dir string, names ...string) []string {
	t.Helper()
	now := time.Now()
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(dir, name)
		if err := os.WriteFile(paths[i], nil, 0o644); err != nil {
			t.Fatal(err)
		}
		at := now.Add(-time.Duration(i) * 90 * time.Minute)
		if err := os.Chtimes(paths[i], at, at); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func TestQuickPanelModePersists(t *testing.T) {
	skipOnTarget(t)
	h, p := startPanel(t, settings.Defaults())
	panel := openPanel(h, p)
	if v := panel.Find("id:panel-mode-region"); v.Props.Role != core.RoleRadio {
		t.Fatalf("mode role = %v, want radio", v.Props.Role)
	}
	panel.Press("id:panel-mode-window")
	if !panel.Find("id:panel-mode-window").Props.Checked || panel.Find("id:panel-mode-region").Props.Checked {
		t.Fatal("the chosen mode is not the checked one")
	}
	if m := core.Untracked(h.c.cx, h.c.Settings).Mode; m != recorder.TargetWindow {
		t.Fatalf("mode = %v after choosing Window", m)
	}
	var stored settings.Settings
	h.do(func() { stored = settings.Load(h.c.cx) })
	if stored.Mode != recorder.TargetWindow {
		t.Fatalf("stored mode = %v", stored.Mode)
	}
}

func TestQuickPanelRecordStartsTheMode(t *testing.T) {
	skipOnTarget(t)
	s := settings.Defaults()
	s.Mode = recorder.TargetWindow
	h, p := startPanel(t, s)
	panel := openPanel(h, p)
	if !panel.Exists("text:⌥⇧R") {
		t.Fatal("the record button does not show the shortcut")
	}
	panel.Press("id:panel-record")
	h.expectViews("overlay window")
	h.expectState(StateSelecting)
	if n := panelCount(h); n != 0 {
		t.Fatalf("%d panels after recording started", n)
	}
}

func TestQuickPanelWithoutShortcutShowsNoChip(t *testing.T) {
	skipOnTarget(t)
	s := settings.Defaults()
	s.HotKey = ""
	h, p := startPanel(t, s)
	panel := openPanel(h, p)
	if panel.Exists("text:⌥⇧R") {
		t.Fatal("a chip shows without a shortcut")
	}
}

func TestQuickPanelRecents(t *testing.T) {
	skipOnTarget(t)
	dir := t.TempDir()
	paths := writeFiles(t, dir, "Demo.mp4", "Bug repro.gif", "Review.mp4", "Old.mp4")
	s := settings.Defaults()
	s.Recent = append([]string{filepath.Join(dir, "gone.mp4")}, paths...)
	h, p := startPanel(t, s)
	panel := openPanel(h, p)
	// A missing file is skipped and three rows show.
	for i, title := range []string{"Demo", "Bug repro", "Review"} {
		if v := panel.Find("id:panel-recent-" + strconv.Itoa(i)); v.Props.Label != title {
			t.Fatalf("row %d = %q, want %q", i, v.Props.Label, title)
		}
	}
	if panel.Exists("id:panel-recent-3") {
		t.Fatal("more than three rows")
	}
	panel.WaitFor("text:00:10 · "+shotWords.PanelJustNow(), wait)
	// The second file is 90 minutes old, which reads "Yesterday" between midnight and 1:30 like the third, so the label comes from the same rule and is looked for in its own row.
	panel.WaitFor("id:panel-recent-1 >> text:00:10 · "+relativeTime(en, time.Now(), time.Now().Add(-90*time.Minute)), wait)

	panel.Press("id:panel-recent-copy-1")
	h.app.WaitUntil(wait, func() bool { return len(h.out.Copied()) == 1 })
	if got := h.out.Copied(); got[0] != paths[1] {
		t.Fatalf("copied %q, want %s", got, paths[1])
	}
	if got := h.out.Names(); !slices.Equal(got, []string{"Bug repro"}) {
		t.Fatalf("copy names = %q", got)
	}
	var n Notice
	var ok bool
	h.do(func() { n, ok = h.c.Notice() })
	if !ok || n.Text != "Copied" {
		t.Fatalf("notice = %+v %v, want Copied", n, ok)
	}

	panel.Press("id:panel-recent-0")
	if !slices.Equal(h.app.RevealedFiles, []string{paths[0]}) {
		t.Fatalf("revealed %q", h.app.RevealedFiles)
	}
	if n := panelCount(h); n != 0 {
		t.Fatalf("%d panels after revealing a recording", n)
	}
}

func TestQuickPanelWithoutRecents(t *testing.T) {
	skipOnTarget(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	h, p := startPanel(t, settings.Defaults(), nsgotest.UserDirs(map[core.StandardDir]string{core.VideosDir: filepath.Join(home, "Movies")}))
	panel := openPanel(h, p)
	if !panel.Exists("text:No recordings yet") || panel.Exists("id:panel-recent-0") {
		t.Fatal("an empty list shows rows")
	}
	if !panel.Exists("text:" + filepath.FromSlash("~/Movies/Reel")) {
		t.Fatal("the footer does not show the default save folder")
	}
}

func TestQuickPanelGearOpensSettings(t *testing.T) {
	skipOnTarget(t)
	h, p := startPanel(t, settings.Defaults())
	openPanel(h, p).Press("id:panel-settings")
	h.expectViews("settings")
	if n := panelCount(h); n != 0 {
		t.Fatalf("%d panels after opening the settings", n)
	}
}

func TestQuickPanelEscapeCloses(t *testing.T) {
	skipOnTarget(t)
	h, p := startPanel(t, settings.Defaults())
	openPanel(h, p).Key("escape")
	if n := panelCount(h); n != 0 {
		t.Fatalf("%d panels after Esc", n)
	}
	// It opens again afterwards.
	openPanel(h, p)
}

func TestQuickPanelClosesWhenASelectionStarts(t *testing.T) {
	skipOnTarget(t)
	h, p := startPanel(t, settings.Defaults())
	openPanel(h, p)
	h.do(func() { h.c.Toggle() })
	h.expectState(StateSelecting)
	if n := panelCount(h); n != 0 {
		t.Fatalf("%d panels while selecting", n)
	}
}

func TestQuickPanelPlace(t *testing.T) {
	skipOnTarget(t)
	h, p := startPanel(t, settings.Defaults())
	var got []struct {
		at    core.Bounds
		caret core.Points
	}
	h.do(func() {
		for _, a := range []core.Bounds{bounds(1000, 0, 22, 24), bounds(1350, 0, 22, 24), bounds(1460, -180, 22, 24), {}} {
			at, caret, placed := p.place(a)
			if !placed {
				t.Error("not placed with displays known")
			}
			got = append(got, struct {
				at    core.Bounds
				caret core.Points
			}{at, caret})
		}
	})
	// Room to the right: the caret sits at its default, under the icon's center.
	if c := got[0].caret; c != caretDefault || got[0].at.Origin.X+shadowInset+c != 1011 {
		t.Errorf("free placement: %+v", got[0])
	}
	// At the display's right edge the panel is held inside it and the caret follows the icon.
	if a := got[1].at; a.Origin.X != 1440-panelWidth || a.Origin.X+shadowInset+got[1].caret != 1361 {
		t.Errorf("right edge: %+v", got[1])
	}
	// At the second display's left edge the panel starts there and the caret stays clear of the corner.
	if a := got[2].at; a.Origin.X != 1440 || got[2].caret != caretMargin {
		t.Errorf("left edge: %+v", got[2])
	}
	// Without an icon: the main display's top right, no caret.
	if a := got[3].at; a.Origin.X != 1440-panelWidth || a.Origin.Y != 25 || got[3].caret != 0 {
		t.Errorf("no icon: %+v", got[3])
	}
}

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		t    time.Time
		want string
	}{
		{now.Add(-30 * time.Second), "Just now"},
		{now.Add(-5 * time.Minute), "5 min ago"},
		{now.Add(-2 * time.Hour), "2 hr ago"},
		{time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC), "Yesterday"},
		{time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC), "3 days ago"},
		{time.Date(2026, 10, 3, 9, 0, 0, 0, time.UTC), "Oct 3"},
		{time.Date(2025, 10, 3, 9, 0, 0, 0, time.UTC), "Oct 3, 2025"},
	} {
		if got := relativeTime(en, now, c.t); got != c.want {
			t.Errorf("relativeTime(%v) = %q, want %q", c.t, got, c.want)
		}
	}
}

func TestSaveFolder(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	var cx *core.Scope
	nsgotest.Start(t, func(c *core.Scope) core.Node { cx = c; return core.View{} })
	def, err := output.DefaultDir(cx)
	if err != nil {
		t.Skip(err)
	}
	wantDef := def
	if rel, ok := strings.CutPrefix(def, home+string(filepath.Separator)); ok {
		wantDef = filepath.Join("~", rel)
	}
	for dir, want := range map[string]string{
		"":                                     wantDef,
		filepath.Join(home, "Desktop", "Reel"): filepath.FromSlash("~/Desktop/Reel"),
		"/Volumes/Media/Reel":                  "/Volumes/Media/Reel",
	} {
		if got := saveFolder(cx, dir); got != want {
			t.Errorf("saveFolder(%q) = %q, want %q", dir, got, want)
		}
	}
	if filepath.Base(def) != output.AppName {
		t.Errorf("default folder %q is not named %q", def, output.AppName)
	}
}

// TestQuickPanelShot renders the panel as the design shows it: Region chosen and three recent recordings. It runs on a target too, for review against the design.
func TestQuickPanelShot(t *testing.T) {
	captureShots(t)
	dir := t.TempDir()
	paths := writeFiles(t, dir, "Q3 review.mp4", "Bug repro steps.mp4", "New feature demo.mp4")
	s := shotSettings(settings.Defaults())
	s.Recent = paths
	// A home of the test's own, holding the Movies folder the target is told to use, so the footer reads ~/Movies/Reel as on a Mac, rather than the target's temporary folder spelled out, and the user's own folders stay out of it.
	home := t.TempDir()
	t.Setenv("HOME", home)
	h, p := startPanelShot(t, s, nsgotest.UserDirs(map[core.StandardDir]string{core.VideosDir: filepath.Join(home, "Movies")}))
	// On a target the panel takes the focus from the app in front, which can take it back at any moment: the panel then hides, and Reel closes it, before or even during the screenshot. The test keeps it open instead.
	panelHidesOnBlur = false
	t.Cleanup(func() { panelHidesOnBlur = true })
	// nsgotest cannot click the tray on a desktop target, so the test opens the panel itself (https://github.com/nsgo-dev/nsgo/issues/2880).
	h.do(func() { p.Toggle(core.Bounds{}) })
	h.app.WaitUntil(wait, func() bool { return panelCount(h) == 1 })
	panel := h.app.Surface("id:panel")
	panel.WaitFor("text:00:10 · "+shotWords.PanelJustNow(), wait)
	panel.Screenshot("tray/panel-default")
}

// startPanelShot is startPanel without the fake displays on a target, where the real ones place the panel.
func startPanelShot(t *testing.T, s settings.Settings, opts ...nsgotest.Option) (*harness, *QuickPanel) {
	t.Helper()
	if nsgotest.Target() == "" {
		return startPanel(t, s, opts...)
	}
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, rec: &recorderfake.Recorder{}, med: mediafake.New(640, 480, 10*time.Second, 30), out: outputfake.New(t.TempDir())}
	var p *QuickPanel
	h.app = nsgotest.StartApp(t, func(app *core.Scope) {
		h.c = NewController(app, Deps{Recorder: h.rec, Media: h.med, Output: h.out})
		p = NewQuickPanel(app, h.c)
	}, append([]nsgotest.Option{nsgotest.Storage(map[string]string{settings.Key: string(data)})}, opts...)...)
	return h, p
}
