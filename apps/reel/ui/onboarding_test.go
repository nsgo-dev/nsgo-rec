package ui

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/outputfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// onbHarness runs a Controller with fakes whose onboarding is the real window and whose other views log what they open, as app.go wires them; it starts as app.go does.
type onbHarness struct {
	t   *testing.T
	app *nsgotest.App
	c   *Controller

	mu    sync.Mutex
	views []string
}

// permissionIs makes Reel's Screen Recording permission s from the app's start.
func permissionIs(s core.PermissionStatus) nsgotest.Option {
	return func(a *nsgotest.App) { a.Permissions[core.PermissionScreenRecording] = s }
}

// startOnboarding starts the app over stored settings, none when stored is nil, with Reel's Screen Recording permission perm.
func startOnboarding(t *testing.T, stored *settings.Settings, perm core.PermissionStatus) *onbHarness {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("drives the onboarding with nsgotest's permission model, which nsgotest models headless only")
	}
	entries := map[string]string{}
	if stored != nil {
		data, err := settings.Encode(*stored)
		if err != nil {
			t.Fatal(err)
		}
		entries[settings.Key] = string(data)
	}
	h := &onbHarness{t: t}
	deps := Deps{Recorder: &recorderfake.Recorder{}, Media: mediafake.New(640, 480, 5*time.Second, 30), Output: outputfake.New(t.TempDir())}
	h.app = nsgotest.StartApp(t, func(app *core.Scope) {
		desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
		h.c = NewController(app, deps)
		h.c.Views = Views{
			OpenOverlay:    func(k recorder.TargetKind) { h.log("overlay " + k.String()) },
			CloseOverlay:   func() { h.log("close overlay") },
			OpenPermission: func() { OpenPermission(app, h.c) },
			OpenOnboarding: func(step int) { OpenOnboarding(app, h.c, step) },
			OpenSettings:   func() { h.log("settings") },
		}
		h.c.Start()
	}, desktopMac, nsgotest.Storage(entries), permissionIs(perm))
	return h
}

func (h *onbHarness) log(s string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.views = append(h.views, s)
}

func (h *onbHarness) logged() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.views)
}

func (h *onbHarness) do(fn func()) {
	h.app.Post(fn)
	h.app.Settle()
}

// window returns the onboarding window, failing the test when it is not open.
func (h *onbHarness) window() *nsgotest.Surface {
	h.t.Helper()
	return h.app.Surface("title:" + en.OnboardingTitle())
}

// windows counts the open onboarding windows.
func (h *onbHarness) windows() int {
	n := 0
	for _, s := range h.app.Surfaces() {
		if s.Config().Kind == nsgotest.SurfaceWindow && s.Config().Title == en.OnboardingTitle() {
			n++
		}
	}
	return n
}

// atStep fails the test unless the onboarding shows step n of 3 (counting from 1).
func (h *onbHarness) atStep(w *nsgotest.Surface, n int) {
	h.t.Helper()
	want := "Step " + string(rune('0'+n)) + " of 3"
	if !w.Exists("text:" + want) {
		h.t.Fatalf("the onboarding does not show %q", want)
	}
}

// stored returns the settings in the app's storage.
func (h *onbHarness) stored() settings.Settings {
	var s settings.Settings
	h.do(func() { s = settings.Load(h.c.cx) })
	return s
}

// firstRun is a new install's settings, stored before the onboarding ran.
func firstRun() *settings.Settings {
	s := settings.Defaults()
	return &s
}

func TestOnboardingSteps(t *testing.T) {
	h := startOnboarding(t, nil, core.PermissionDenied)
	w := h.window()
	h.atStep(w, 1)
	if w.Exists("id:onboarding-back") {
		t.Error("the welcome step offers Back")
	}
	w.Press("id:onboarding-start")
	h.atStep(w, 2)

	// Next waits for the permission.
	if w.Enabled("id:onboarding-next") {
		t.Fatal("Next is enabled without the permission")
	}
	w.Press("label:" + en.OnboardingOpenSettings())
	if h.app.Guide != core.PermissionScreenRecording {
		t.Fatalf("guide = %q", h.app.Guide)
	}
	if !w.Exists("text:" + en.OnboardingWaiting()) {
		t.Fatal("the step does not say it waits")
	}
	// The step asks every second, so it notices the permission without the user saying so.
	h.app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	h.app.Advance(time.Second)
	w.WaitFor("text:"+en.OnboardingGranted(), wait)
	if !w.Exists("label:"+en.OnboardingTurnedOn()) || !w.Enabled("id:onboarding-next") {
		t.Fatal("the granted step does not let the user go on")
	}
	w.Press("id:onboarding-next")
	h.atStep(w, 3)
	w.Press("id:onboarding-back")
	h.atStep(w, 2)
	w.Press("id:onboarding-back")
	h.atStep(w, 1)

	// Closed with the permission, the onboarding is done; nothing starts.
	if !w.Close() {
		t.Fatal("the onboarding window did not close")
	}
	if !h.stored().OnboardingDone {
		t.Fatal("closing the onboarding with the permission did not end it")
	}
	if v := h.logged(); len(v) != 0 {
		t.Fatalf("views = %q, want none", v)
	}
}

func TestOnboardingClosedWithoutPermissionComesBack(t *testing.T) {
	h := startOnboarding(t, firstRun(), core.PermissionDenied)
	if !h.window().Close() {
		t.Fatal("the onboarding window did not close")
	}
	if h.stored().OnboardingDone {
		t.Fatal("closing the onboarding without the permission ended it")
	}
	h.do(h.c.Start)
	if h.windows() != 1 {
		t.Fatal("the onboarding does not come back")
	}
}

func TestOnboardingFinishWithoutBackendsDoesNotRecord(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("drives the onboarding with nsgotest's permission model, which nsgotest models headless only")
	}
	// app.go leaves an output it could not make nil and still opens the onboarding on a first run; finishing it must not start a recording that needs one.
	var c *Controller
	var opened []string
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		c = NewController(app, Deps{})
		c.Views = Views{
			OpenOverlay:    func(k recorder.TargetKind) { opened = append(opened, "overlay "+k.String()) },
			OpenOnboarding: func(step int) { OpenOnboarding(app, c, step) },
		}
		c.Start()
	}, desktopMac, permissionIs(core.PermissionGranted))
	app.Post(func() { c.Views.OpenOnboarding(2) })
	w := app.Surface("title:" + en.OnboardingTitle())
	w.WaitFor("id:onboarding-finish", wait)
	w.Press("id:onboarding-finish")
	app.Settle()
	if s := c.state.GetUntracked(); s != StateIdle {
		t.Fatalf("state = %v, want idle", s)
	}
	if len(opened) != 0 {
		t.Fatalf("views = %q, want none", opened)
	}
}

func TestOnboardingFinishStartsSelection(t *testing.T) {
	h := startOnboarding(t, firstRun(), core.PermissionGranted)
	w := h.window()
	w.Press("id:onboarding-start")
	h.atStep(w, 2)
	if !w.Exists("text:" + en.OnboardingGranted()) {
		t.Fatal("the step does not see the permission Reel has")
	}
	w.Press("id:onboarding-next")
	h.atStep(w, 3)
	w.Press("id:onboarding-finish")
	if h.windows() != 0 {
		t.Fatal("the onboarding window stays open")
	}
	if v := h.logged(); !slices.Equal(v, []string{"overlay region"}) {
		t.Fatalf("views = %q, want the region selection", v)
	}
	if !h.stored().OnboardingDone {
		t.Fatal("finishing the onboarding did not store it")
	}
}

func TestOnboardingShowsRealShortcut(t *testing.T) {
	s := firstRun()
	s.HotKey = "mod+shift+6"
	h := startOnboarding(t, s, core.PermissionGranted)
	h.do(func() { h.c.Views.OpenOnboarding(2) })
	w := h.window()
	h.atStep(w, 3)
	keys := func() []string {
		var out []string
		for _, k := range []string{"⌃", "⌥", "⇧", "⌘", "6", "R"} {
			if w.Exists(`text:"` + k + `"`) {
				out = append(out, k)
			}
		}
		return out
	}
	if got := keys(); !slices.Equal(got, []string{"⇧", "⌘", "6"}) {
		t.Fatalf("keycaps %q, want ⇧ ⌘ 6", got)
	}
	// A shortcut changed in the settings shows at once.
	h.do(func() {
		s := h.c.Settings()
		s.HotKey = "alt+shift+r"
		if err := h.c.SetSettings(s); err != nil {
			t.Error(err)
		}
	})
	if got := keys(); !slices.Equal(got, []string{"⌥", "⇧", "R"}) {
		t.Fatalf("keycaps %q, want ⌥ ⇧ R", got)
	}
	w.Press("id:onboarding-change-shortcut")
	if v := h.logged(); !slices.Equal(v, []string{"settings"}) {
		t.Fatalf("views = %q, want the settings", v)
	}
}

func TestPermissionOpensStep2(t *testing.T) {
	done := settings.Defaults()
	done.OnboardingDone = true
	h := startOnboarding(t, &done, core.PermissionDenied)
	if h.windows() != 0 {
		t.Fatal("the onboarding opens for a user who went through it")
	}
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	if s := h.c.state.GetUntracked(); s != StateIdle {
		t.Fatalf("state = %v without permission, want idle", s)
	}
	w := h.window()
	h.atStep(w, 2)
	// Asked again while it shows another step, the same window comes back at Screen Recording.
	w.Press("id:onboarding-back")
	h.atStep(w, 1)
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.atStep(w, 2)
	if h.windows() != 1 {
		t.Fatalf("%d onboarding windows", h.windows())
	}
}

func TestOnbSplit(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"⌥⇧R", []string{"⌥", "⇧", "R"}},
		{"⇧⌘6", []string{"⇧", "⌘", "6"}},
		{"⌃⌥Space", []string{"⌃", "⌥", "Space"}},
		{"F5", []string{"F5"}},
		{"Alt+Shift+R", []string{"Alt", "Shift", "R"}},
		{"Ctrl++", []string{"Ctrl", "+"}},
		{"Super+Space", []string{"Super", "Space"}},
	} {
		if got := onbSplit(c.text); !slices.Equal(got, c.want) {
			t.Errorf("onbSplit(%q) = %q, want %q", c.text, got, c.want)
		}
	}
	for _, k := range []string{"⌘", "⌥", "Ctrl", "Shift", "Win", "Super"} {
		if !onbIsModifier(k) {
			t.Errorf("%q is not a modifier", k)
		}
	}
	for _, k := range []string{"R", "Space", "F5", "+"} {
		if onbIsModifier(k) {
			t.Errorf("%q is a modifier", k)
		}
	}
}

// TestOnboardingShots saves each step under nsgo test -target macos, to compare with the design's app-onboarding-macos-*.png; headless it only checks the steps render.
func TestOnboardingShots(t *testing.T) {
	var c *Controller
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		c = NewController(app, Deps{})
		c.Views = Views{OpenOnboarding: func(step int) { OpenOnboarding(app, c, step) }}
		OpenOnboarding(app, c, 0)
	}, desktopMac, permissionIs(core.PermissionDenied))
	w := app.Surface("title:" + en.OnboardingTitle())
	w.Screenshot("onboarding/step1")
	w.Press("id:onboarding-start")
	w.WaitFor("id:onboarding-permission", wait)
	w.Screenshot("onboarding/step2")
	app.Post(func() { c.Views.OpenOnboarding(2) })
	w.WaitFor("id:onboarding-finish", wait)
	w.Screenshot("onboarding/step3")
}
