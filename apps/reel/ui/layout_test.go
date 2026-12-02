//go:build darwin

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/outputfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestEveryLanguageFits lays out the quick panel, the overlay's toolbar and countdown, the recording bar and its toast, the processing panel, the settings and the onboarding in every language Reel is translated to, measured with macOS's own text engine, and fails on a text that is cut, clipped or runs out of its window. REEL_LAYOUT_LANGS (comma-separated tags, such as en-XA,de) checks other languages instead, the pseudo locale included.
func TestEveryLanguageFits(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("lays the views out headless with the platform's text engine")
	}
	engine := nsgotest.PlatformTextEngine()
	if engine == nil {
		t.Skip("no windowless text engine on this machine")
	}
	var langs []string
	for _, l := range settings.Languages {
		langs = append(langs, l.Tag)
	}
	if env := os.Getenv("REEL_LAYOUT_LANGS"); env != "" {
		langs = splitTags(env)
	}
	for _, lang := range langs {
		t.Run(lang, func(t *testing.T) {
			f := fitCheck{t: t, engine: engine, lang: lang}
			f.panel()
			f.overlay()
			f.hud()
			f.editor()
			f.settings()
			f.onboarding()
		})
	}
}

func splitTags(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	return out
}

// fitCheck runs one language's views and checks their texts fit.
type fitCheck struct {
	t      *testing.T
	engine core.TextEngine
	lang   string
}

// opts are the options every view's app starts with: env with the language as the system's, and the platform's text engine.
func (f fitCheck) opts(env core.Environment, stored settings.Settings) []nsgotest.Option {
	env.Locale = f.lang
	data, err := settings.Encode(stored)
	if err != nil {
		f.t.Fatal(err)
	}
	return []nsgotest.Option{nsgotest.Environment(env), nsgotest.TextEngine(f.engine), nsgotest.Storage(map[string]string{settings.Key: string(data)})}
}

func (f fitCheck) panel() {
	dir := f.t.TempDir()
	s := settings.Defaults()
	s.Recent = writeFiles(f.t, dir, "Q3 review.mp4", "Bug repro steps.mp4", "New feature demo.mp4")
	// The save folder reads ~/Movies/Reel, as on a Mac, rather than the test's temporary folder spelled out.
	home := f.t.TempDir()
	f.t.Setenv("HOME", home)
	opts := append(f.opts(macDesktop(testDisplays), s), nsgotest.UserDirs(map[core.StandardDir]string{core.VideosDir: filepath.Join(home, "Movies")}))
	var p *QuickPanel
	var c *Controller
	app := nsgotest.StartApp(f.t, func(app *core.Scope) {
		c = NewController(app, Deps{Recorder: &recorderfake.Recorder{}, Media: mediafake.New(640, 480, 10*time.Second, 30), Output: outputfake.New(dir)})
		p = NewQuickPanel(app, c)
	}, opts...)
	app.Post(func() { p.Toggle(iconBounds) })
	app.Settle()
	f.check("quick panel", app.Surface("id:panel"), "id:panel")
}

func (f fitCheck) overlay() {
	s := settings.Defaults()
	s.Aspect = "16:9"
	s.Countdown = 3
	rec := &recorderfake.Recorder{}
	var c *Controller
	var ov *Overlay
	app := nsgotest.StartApp(f.t, func(app *core.Scope) {
		desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
		c = NewController(app, Deps{Recorder: rec, Media: mediafake.New(640, 480, 5*time.Second, 30), Output: outputfake.New(f.t.TempDir())})
		ov = NewOverlay(app, c)
		c.Views = Views{OpenOverlay: ov.Open, CloseOverlay: ov.Close}
	}, f.opts(macDesktop(testDisplays), s)...)
	app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	open := func(kind recorder.TargetKind) *nsgotest.Surface {
		app.Post(func() {
			c.kind.Set(kind)
			c.state.Set(StateSelecting)
			ov.Open(kind)
		})
		app.Settle()
		return app.Surface("id:overlay-1")
	}
	p := open(recorder.TargetWindow)
	f.check("overlay, window", p, "id:overlay-1")
	app.Post(ov.Close)
	app.Settle()
	p = open(recorder.TargetRegion)
	f.check("overlay, new region", p, "id:overlay-1")
	p.DragAt("id:overlay-1", core.Point{X: 300, Y: 180}, core.Point{X: 720, Y: 270})
	p.WaitFor("id:overlay-record", wait)
	f.check("overlay, region", p, "id:overlay-1")
	p.Key("enter")
	p.WaitFor("id:overlay-start-now", wait)
	f.check("overlay, countdown", p, "id:overlay-1")
}

func (f fitCheck) hud() {
	s := settings.Defaults()
	s.Countdown = 0
	s.OnboardingDone = true
	rec := &recorderfake.Recorder{}
	var c *Controller
	app := nsgotest.StartApp(f.t, func(app *core.Scope) {
		c = NewController(app, Deps{Recorder: rec, Media: mediafake.New(640, 480, 5*time.Second, 30), Output: outputfake.New(f.t.TempDir())})
		NewHUD(app, c)
	}, f.opts(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Displays: []core.DisplayInfo{hudDisplay}}, s)...)
	app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	app.Post(func() { c.StartSelect(recorder.TargetRegion) })
	app.Settle()
	app.Post(func() {
		c.Select(recorder.Target{Kind: recorder.TargetRegion, DisplayID: hudDisplay.ID, Rect: geom.Rect{X: 100, Y: 100, W: 640, H: 360}, Scale: 2})
	})
	app.WaitUntil(wait, func() bool { return c.state.GetUntracked() == StateRecording })
	rec.Last().SetStats(recorder.Stats{Duration: 87 * time.Second})
	app.Advance(time.Second)
	bar := app.Surface("id:hud-panel")
	f.check("recording bar", bar, "id:hud")
	bar.Press("id:hud-collapse")
	bar.WaitFor("id:hud-capsule", wait)
	app.Advance(time.Second)
	f.check("recording capsule", bar, "id:hud-capsule")
	app.Post(c.DiscardRecording)
	app.WaitUntil(wait, func() bool { return c.state.GetUntracked() == StateIdle })
	app.Advance(500 * time.Millisecond)
	toast := app.Surface("id:toast-panel")
	f.check("discard toast", toast, "id:toast-panel")
	app.Post(func() { c.Notify(locales.NoticeRecordingKept(c.cx), "", nil) })
	app.Advance(500 * time.Millisecond)
	f.check("recording kept toast", app.Surface("id:toast-panel"), "id:toast-panel")
}

func (f fitCheck) editor() {
	dir := f.t.TempDir()
	path := filepath.Join(dir, "rec.mp4")
	if err := os.WriteFile(path, make([]byte, 24_000_000), 0o644); err != nil {
		f.t.Fatal(err)
	}
	track := clicksAt(14*time.Second, 16*time.Second, 47*time.Second, 88*time.Second)
	track.Version = input.Version
	if err := input.Save(input.Path(path), track); err != nil {
		f.t.Fatal(err)
	}
	opts := append(f.opts(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}, settings.Defaults()), nsgotest.Size(880, 688))
	app := nsgotest.Start(f.t, func(cx *core.Scope) core.Node {
		c := NewController(cx, Deps{Recorder: &recorderfake.Recorder{}, Media: mediafake.New(1440, 810, 126*time.Second, 60), Output: outputfake.New(dir)})
		return editor(cx, c, path)
	}, opts...)
	app.WaitFor("id:zoom-2", wait)
	f.checkApp("processing panel", app, "id:editor")
	app.Press("id:zoom-1")
	f.checkApp("processing panel, zoom selected", app, "id:editor")
	app.Key("escape")
	app.Press("id:format-gif")
	app.WaitFor("id:gif-fps", wait)
	f.checkApp("processing panel, GIF", app, "id:editor")
}

func (f fitCheck) settings() {
	home := f.t.TempDir()
	f.t.Setenv("HOME", home)
	opts := append(f.opts(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}, settings.Defaults()), nsgotest.UserDirs(map[core.StandardDir]string{core.VideosDir: filepath.Join(home, "Movies")}))
	app := nsgotest.StartApp(f.t, func(app *core.Scope) {
		c := NewController(app, Deps{})
		c.Views.OpenSettings = NewSettingsWindow(app, c, nil, nil).Open
		c.OpenSettings()
	}, opts...)
	f.check("settings", app.Surface("id:settings"), "id:settings")
}

func (f fitCheck) onboarding() {
	var c *Controller
	app := nsgotest.StartApp(f.t, func(app *core.Scope) {
		c = NewController(app, Deps{})
		c.Views = Views{OpenOnboarding: func(step int) { OpenOnboarding(app, c, step) }}
		OpenOnboarding(app, c, 0)
	}, append(f.opts(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}, settings.Defaults()), permissionIs(core.PermissionDenied))...)
	w := app.Surface("index:0")
	f.check("onboarding, welcome", w, "id:onboarding-start")
	w.Press("id:onboarding-start")
	w.WaitFor("id:onboarding-permission", wait)
	f.check("onboarding, permission", w, "id:onboarding-permission")
	app.Post(func() { c.Views.OpenOnboarding(2) })
	w.WaitFor("id:onboarding-finish", wait)
	f.check("onboarding, shortcut", w, "id:onboarding-finish")
}

// check fails for each text on surface s, found from the view sel selects, that does not fit.
func (f fitCheck) check(where string, s *nsgotest.Surface, sel string) {
	f.t.Helper()
	s.Settle()
	f.checkTree(where, s.Find(sel))
}

func (f fitCheck) checkApp(where string, app *nsgotest.App, sel string) {
	f.t.Helper()
	app.Settle()
	f.checkTree(where, app.Find(sel))
}

func (f fitCheck) checkTree(where string, v *nsgotest.View) {
	f.t.Helper()
	root := v
	for root.Parent != nil {
		root = root.Parent
	}
	rootBounds := root.Bounds()
	var walk func(v *nsgotest.View, inScroll bool)
	walk = func(v *nsgotest.View, inScroll bool) {
		if v.Frame.Size.Width <= 0 || v.Frame.Size.Height <= 0 {
			return
		}
		if v.Kind == nsgotest.KindText && v.Text != "" {
			if msg := f.misfit(v, rootBounds, inScroll); msg != "" {
				f.t.Errorf("%s, %s: %q %s", f.lang, where, v.Text, msg)
			}
		}
		for _, ch := range v.Children {
			walk(ch, inScroll || v.Kind == nsgotest.KindScroll)
		}
	}
	walk(root, false)
}

// misfit says how v's text does not fit, or "" when it fits: cut short where it may take one line, clipped where its lines need more height than its frame, or out of its window.
func (f fitCheck) misfit(v *nsgotest.View, window core.Bounds, inScroll bool) string {
	const slack = 0.5
	text := core.AttributedText{Text: v.Text, Style: v.TextStyle, Spans: v.Spans}
	p := f.engine.Prepare(&text)
	defer p.Release()
	natural := p.Measure(core.Auto)
	w, h := v.Frame.Size.Width, v.Frame.Size.Height
	if natural.Width > w+slack {
		if v.MaxLines == 1 {
			return fmt.Sprintf("is cut: needs %.0fpt, has %.0fpt", natural.Width, w)
		}
		lines := p.Measure(w)
		if v.MaxLines > 1 && lines.Height > h+slack {
			return fmt.Sprintf("is cut to %d lines: needs %.0fpt tall at %.0fpt wide, has %.0fpt", v.MaxLines, lines.Height, w, h)
		}
		if v.MaxLines == 0 && lines.Height > h+slack {
			return fmt.Sprintf("is clipped: needs %.0fpt tall at %.0fpt wide, has %.0fpt", lines.Height, w, h)
		}
	}
	if !inScroll {
		b := v.Bounds()
		if b.Origin.X < window.Origin.X-slack || b.Origin.X+b.Size.Width > window.Origin.X+window.Size.Width+slack {
			return fmt.Sprintf("runs out of its window: x %.0f…%.0f in %.0fpt", b.Origin.X, b.Origin.X+b.Size.Width, window.Size.Width)
		}
		for a := v.Parent; a != nil && a.Kind != nsgotest.KindScroll; a = a.Parent {
			ab := a.Bounds()
			if ab.Size.Width > 0 && (b.Origin.X < ab.Origin.X-slack || b.Origin.X+b.Size.Width > ab.Origin.X+ab.Size.Width+slack) {
				return fmt.Sprintf("runs out of its container: x %.0f…%.0f in %.0f…%.0f", b.Origin.X, b.Origin.X+b.Size.Width, ab.Origin.X, ab.Origin.X+ab.Size.Width)
			}
		}
	}
	return ""
}

