package ui

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// openSettings opens the settings window and returns it.
func (h *editorHarness) openSettings() *nsgotest.Surface {
	h.t.Helper()
	h.app.Post(h.c.OpenSettings)
	h.app.Settle()
	return h.app.Surface("id:settings")
}

func TestSettingsRoundTrip(t *testing.T) {
	h := newEditorHarness(t, settings.Defaults())
	h.rec.CodecList = []recorder.Codec{recorder.CodecH264, recorder.CodecHEVC}
	s := h.openSettings()

	s.Press("id:countdown-0")
	s.Press("id:fps-30")
	s.Press("id:codec")
	s.Press("text:HEVC")
	s.Press("id:cursor")
	s.Press("id:clicks")
	s.Press("id:default-format-gif")
	s.Press("id:settings-gif-fps")
	s.Press("text:24 fps")
	s.Press("id:settings-gif-scale")
	s.Press("text:75%")

	// The shortcut field takes the next combination with a modifier; a key without one is ignored.
	s.Press("id:hotkey")
	s.Key("k")
	s.Key("mod+alt+r")

	dir := filepath.Join(t.TempDir(), "Clips")
	h.app.PickDirectories = func(r nsgotest.DirectoryPick) []core.Directory {
		if !r.Persist {
			t.Error("the save folder is picked without a persisted grant")
		}
		return []core.Directory{{Name: "Clips", Path: dir, Token: "clips"}}
	}
	s.Press("id:save-dir")
	s.WaitFor("text:Clips", wait)

	want := settings.Defaults()
	want.Countdown, want.FPS, want.Codec = 0, 30, recorder.CodecHEVC
	want.ShowCursor, want.ShowClicks = false, true
	want.Format, want.GIFFPS, want.GIFScale = settings.FormatGIF, 24, 75
	want.HotKey = "mod+alt+r"
	want.SaveDir, want.SaveDirToken = dir, "clips"
	var stored, current settings.Settings
	h.app.Post(func() { stored, current = settings.Load(h.c.cx), h.c.Settings() })
	h.app.Settle()
	if !current.Equal(want) {
		t.Errorf("settings = %+v, want %+v", current, want)
	}
	if !stored.Equal(want) {
		t.Errorf("stored settings = %+v, want %+v", stored, want)
	}

	// A window opened again shows what was stored.
	if !s.Close() {
		t.Fatal("the settings window did not close")
	}
	s = h.openSettings()
	for _, text := range []string{"HEVC", "24 fps", "75%", "⌥⌘R", "Clips"} {
		if !s.Exists("text:" + text) {
			t.Errorf("the reopened settings do not show %q", text)
		}
	}
	for _, id := range []string{"countdown-0", "fps-30", "default-format-gif", "clicks"} {
		if !s.Find("id:" + id).Props.Checked {
			t.Errorf("the reopened settings do not check %s", id)
		}
	}
	if s.Find("id:cursor").Props.Checked {
		t.Error("the reopened settings show the pointer")
	}

	// Default goes back to ~/Movies/Reel and releases the grant; the clear button removes the shortcut.
	s.Press("id:save-dir-default")
	s.Press("id:hotkey-clear")
	h.app.Settle()
	if got := h.c.prefs.GetUntracked(); got.SaveDir != "" || got.SaveDirToken != "" || got.HotKey != "" {
		t.Errorf("after Default and clear: dir %q, token %q, shortcut %q", got.SaveDir, got.SaveDirToken, got.HotKey)
	}
	if released := h.app.ReleasedDirectories; len(released) != 1 || released[0] != "clips" {
		t.Errorf("released %q, want the clips grant", released)
	}
}

func TestSettingsShowsATakenShortcut(t *testing.T) {
	h := newEditorHarness(t, settings.Defaults())
	var state *core.Signal[core.HotKeyState]
	h.app.Post(func() {
		state = core.NewSignal(h.c.cx, core.HotKeyRegistered)
		h.c.Views.OpenSettings = NewSettingsWindow(h.c.cx, h.c, state.Get, nil).Open
	})
	s := h.openSettings()
	if s.Exists("id:hotkey-taken") {
		t.Fatal("a registered shortcut shows as taken")
	}
	h.app.Post(func() { state.Set(core.HotKeyTaken) })
	s.WaitFor("id:hotkey-taken", wait)
}

func TestShortcutFieldPausesTheShortcut(t *testing.T) {
	h := newEditorHarness(t, settings.Defaults())
	var paused []bool
	h.app.Post(func() {
		h.c.Views.OpenSettings = NewSettingsWindow(h.c.cx, h.c, nil, func(on bool) { paused = append(paused, on) }).Open
	})
	s := h.openSettings()
	last := func() bool {
		var on bool
		h.app.Post(func() { on = len(paused) > 0 && paused[len(paused)-1] })
		h.app.Settle()
		return on
	}
	if last() {
		t.Fatal("the shortcut is paused before the field records")
	}
	s.Press("id:hotkey")
	if !last() {
		t.Fatal("the shortcut stays registered while the field records")
	}
	// Typing the current shortcut reaches the field, which stores it and lets the shortcut register again.
	s.Key("mod+shift+6")
	if last() {
		t.Fatal("the shortcut stays paused after the field took one")
	}
	if got := h.c.prefs.GetUntracked().HotKey; got != "mod+shift+6" {
		t.Fatalf("shortcut = %q", got)
	}
	s.Press("id:hotkey")
	s.Key("escape")
	if last() {
		t.Fatal("the shortcut stays paused after Escape")
	}
}

func TestHotKeyOf(t *testing.T) {
	for _, c := range []struct {
		k    core.KeyEvent
		want string
	}{
		{core.KeyEvent{Key: "6", Modifiers: core.Modifiers{Platform: true, Shift: true}}, "mod+shift+6"},
		{core.KeyEvent{Key: "r", Modifiers: core.Modifiers{Control: true, Alt: true}}, "ctrl+alt+r"},
		{core.KeyEvent{Key: "f5"}, "f5"},
		{core.KeyEvent{Key: "a", Modifiers: core.Modifiers{Shift: true}}, ""},
		{core.KeyEvent{Key: "shift", Modifiers: core.Modifiers{Platform: true, Shift: true}}, ""},
		{core.KeyEvent{Key: "f99"}, ""},
	} {
		if got := hotKeyOf(c.k); got != c.want {
			t.Errorf("hotKeyOf(%+v) = %q, want %q", c.k, got, c.want)
		}
	}
}

// TestSettingsShot saves the settings window under nsgo test -target macos, to compare with the design's app-prototype-settings.png; headless it only checks the window renders.
func TestSettingsShot(t *testing.T) {
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		c := NewController(app, Deps{})
		c.Views.OpenSettings = NewSettingsWindow(app, c, nil, nil).Open
		c.OpenSettings()
	}, desktopMac, nsgotest.Storage(shotStorage(t)))
	app.Surface("id:settings").Screenshot("settings/default")
}

func TestSettingsZoom(t *testing.T) {
	h := newEditorHarness(t, settings.Defaults())
	s := h.openSettings()
	if got, want := s.Find("id:zoom-mark-key").Props.Label, "Shortcut "+shortcutIn(t, core.OSMacOS, "alt+shift+z"); got != want {
		t.Errorf("zoom-marker shortcut field = %q, want %q", got, want)
	}
	s.Press("id:auto-zoom-default")
	s.Press("id:zoom-scale-default-200")
	s.Press("id:zoom-mark-key")
	s.Key("mod+alt+m")
	var got settings.Settings
	h.app.Post(func() { got = settings.Load(h.c.cx) })
	h.app.Settle()
	if got.AutoZoom || got.ZoomScale != 200 || got.ZoomMarkKey != "mod+alt+m" || got.HotKey != settings.Defaults().HotKey {
		t.Fatalf("stored zoom settings = auto %v scale %d marker %q shortcut %q", got.AutoZoom, got.ZoomScale, got.ZoomMarkKey, got.HotKey)
	}
	s.Press("id:zoom-mark-key-clear")
	h.app.Post(func() { got = settings.Load(h.c.cx) })
	h.app.Settle()
	if got.ZoomMarkKey != "" || got.HotKey == "" {
		t.Fatalf("clearing the marker left %q and the shortcut %q", got.ZoomMarkKey, got.HotKey)
	}
}

func TestLanguagePickerAppliesAndKeepsTheLanguage(t *testing.T) {
	h := newEditorHarness(t, settings.Defaults())
	s := h.openSettings()
	if h.app.LanguageForced {
		t.Fatal("the system's language is forced before any choice")
	}
	// Every language is offered in its own name.
	s.Press("id:language")
	for _, l := range settings.Languages {
		if !s.Exists("text:" + l.Name) {
			t.Errorf("the language picker does not offer %s", l.Name)
		}
	}
	s.Press("text:Deutsch")
	h.app.Settle()
	// The platform labels its menus in the catalog language the choice matches, which stays English until a de.yaml is added, so the test checks that the choice is forced and kept.
	if stored := h.c.Settings().Language; stored != "de" || !h.app.LanguageForced {
		t.Fatalf("after choosing Deutsch: stored %q, forced %v", stored, h.app.LanguageForced)
	}
	s = h.app.Surface("id:settings")
	s.Press("id:language")
	s.Press("text:" + en.SettingsLanguageSystem())
	h.app.Settle()
	if stored := h.c.Settings().Language; stored != "" || h.app.LanguageForced {
		t.Fatalf("after choosing System: stored %q, forced %v", stored, h.app.LanguageForced)
	}
}

func TestStoredLanguageAppliesAtLaunch(t *testing.T) {
	s := settings.Defaults()
	s.Language = "ja"
	h := newEditorHarness(t, s)
	h.app.Settle()
	if h.c.Settings().Language != "ja" || !h.app.LanguageForced {
		t.Fatalf("stored %q, forced %v at launch with Japanese stored", h.c.Settings().Language, h.app.LanguageForced)
	}
}
