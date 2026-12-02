package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// The tests here drive the views over the recorder capabilities of each platform (recorderfake's Caps presets), so that Windows', X11's and Wayland's flows are checked on any machine.

// startCaps starts the recording views over a fake recorder reporting caps, with the main display's frame as the frozen frame a Still returns.
func startCaps(t *testing.T, caps recorder.Caps, s settings.Settings, opts ...nsgotest.Option) *recUI {
	t.Helper()
	still := image.NewRGBA(image.Rect(0, 0, 2880, 1800))
	return startRecUIWith(t, s, func(r *recorderfake.Recorder) recorder.Recorder {
		r.Capabilities = &caps
		r.StillImage = still
		return r
	}, opts...)
}

// trayRecordItems returns the tray menu's record items while idle.
func (u *recUI) trayRecordItems() []string {
	u.t.Helper()
	u.app.ClickTrayIndex(0, core.MouseButtonRight)
	defer u.app.ClosePopup()
	var out []string
	for _, l := range menuLabels(u.app.PopupMenu) {
		if strings.HasPrefix(l, "Record ") {
			out = append(out, l)
		}
	}
	return out
}

func TestRecordEntriesFollowCaps(t *testing.T) {
	all := []string{"Record Region", "Record Screen", "Record Window"}
	for _, c := range []struct {
		name string
		caps recorder.Caps
		want []string
	}{
		{"mac", recorderfake.CapsMac, all},
		{"windows", recorderfake.CapsWindows, all},
		{"x11", recorderfake.CapsX11, all},
		{"wayland", recorderfake.CapsWayland, all},
		// A recorder that can neither list windows nor have one picked records no window.
		{"no windows", recorder.Caps{ShowClicks: true}, []string{"Record Region", "Record Screen"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := startCaps(t, c.caps, noCountdown())
			if got := u.trayRecordItems(); !slices.Equal(got, c.want) {
				t.Fatalf("tray offers %q, want %q", got, c.want)
			}
		})
	}
}

func TestPickerTargetsSkipTheOverlay(t *testing.T) {
	for _, kind := range []recorder.TargetKind{recorder.TargetDisplay, recorder.TargetWindow} {
		t.Run(kind.String(), func(t *testing.T) {
			s := settings.Defaults()
			s.Countdown = 3
			u := startCaps(t, recorderfake.CapsWayland, s)
			u.do(func() { u.c.StartSelect(kind) })
			got := u.recorded()
			want := recorder.Target{Kind: kind, DisplayID: "1", Scale: 2}
			if got != want {
				t.Fatalf("target = %+v, want %+v", got, want)
			}
			if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
				t.Fatalf("%d panels open for a target the system's picker chooses", n)
			}
		})
	}
}

func TestPickedRecordingKnowsTheDisplays(t *testing.T) {
	u := startCaps(t, recorderfake.CapsWayland, noCountdown())
	u.do(func() { u.c.StartSelect(recorder.TargetDisplay) })
	u.recorded()
	want := []recorder.Display{{ID: "1", Frame: geom.Rect{W: 1440, H: 900}}, {ID: "2", Frame: geom.Rect{X: 1440, Y: -180, W: 1920, H: 1080}}}
	if got := u.rec.Last().Options.Displays; !slices.Equal(got, want) {
		t.Fatalf("Start was given displays %+v, want %+v", got, want)
	}
}

func TestRestartPickedSkipsTheCountdown(t *testing.T) {
	for _, kind := range []recorder.TargetKind{recorder.TargetDisplay, recorder.TargetWindow} {
		t.Run(kind.String(), func(t *testing.T) {
			s := settings.Defaults()
			s.Countdown = 3
			u := startCaps(t, recorderfake.CapsWayland, s)
			u.do(func() { u.c.StartSelect(kind) })
			first := u.recorded()
			sess := u.rec.Last()
			counted := false
			u.do(func() {
				u.c.Restart()
				counted = u.state() == StateCountdown
			})
			if counted {
				t.Fatal("Restart counted down before reopening the system's picker")
			}
			// No time passes: a countdown would hold the second start for three seconds.
			u.app.WaitUntil(wait, func() bool { return u.rec.Count() == 2 && u.state() == StateRecording })
			if got := u.rec.Last().Target; got != first {
				t.Fatalf("restart recorded %+v, want %+v", got, first)
			}
			u.app.WaitUntil(wait, func() bool { return sess.State() == recorderfake.Canceled })
		})
	}
}

func TestDismissedPickerIsSilent(t *testing.T) {
	u := startCaps(t, recorderfake.CapsWayland, noCountdown())
	var shown []string
	u.c.Views.ShowError = func(msg string) { shown = append(shown, msg) }
	permission := false
	u.c.Views.OpenPermission = func() { permission = true }
	u.rec.Err = fmt.Errorf("portal: %w", recorder.ErrPickerCancelled)
	u.do(func() { u.c.StartSelect(recorder.TargetDisplay) })
	u.waitState(StateIdle)
	u.app.Settle()
	if len(shown) != 0 || permission || u.c.Error() != "" {
		t.Fatalf("a dismissed picker said %q (permission window: %v)", shown, permission)
	}
}

// pickerRecorder is a fake recorder whose Start stands for a system picker left open: it reports that it opened and waits for its context to end.
type pickerRecorder struct {
	*recorderfake.Recorder
	opened chan struct{}
	closed chan error
}

func (r *pickerRecorder) Start(ctx context.Context, _ recorder.Target, _ recorder.Options) (recorder.Session, error) {
	r.opened <- struct{}{}
	<-ctx.Done()
	r.closed <- ctx.Err()
	return nil, fmt.Errorf("portal: %w", recorder.ErrPickerCancelled)
}

func TestCancelClosesAnOpenPicker(t *testing.T) {
	caps := recorderfake.CapsWayland
	pr := &pickerRecorder{opened: make(chan struct{}, 1), closed: make(chan error, 1)}
	u := startRecUIWith(t, noCountdown(), func(r *recorderfake.Recorder) recorder.Recorder {
		r.Capabilities = &caps
		pr.Recorder = r
		return pr
	})
	var shown []string
	u.c.Views.ShowError = func(msg string) { shown = append(shown, msg) }
	u.do(func() { u.c.StartSelect(recorder.TargetDisplay) })
	select {
	case <-pr.opened:
	case <-time.After(wait):
		t.Fatal("Start was not called")
	}
	u.waitState(StateStarting)
	u.do(u.c.Cancel)
	if got := u.state(); got != StateIdle {
		t.Fatalf("state = %v after Cancel, want idle", got)
	}
	select {
	case err := <-pr.closed:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("the picker's context ended with %v, want context.Canceled", err)
		}
	case <-time.After(wait):
		t.Fatal("Cancel left the system picker open")
	}
	u.app.Settle()
	if len(shown) != 0 || u.state() != StateIdle {
		t.Fatalf("the abandoned start said %q and left the state %v", shown, u.state())
	}
}

// stillWindow returns the region picker's window.
func (u *recUI) stillWindow() *nsgotest.Surface {
	u.t.Helper()
	u.app.WaitUntil(wait, func() bool { return len(u.surfaces(nsgotest.SurfaceWindow)) == 1 })
	return u.app.Surface("id:still")
}

func TestRegionOnAStill(t *testing.T) {
	u := startCaps(t, recorderfake.CapsWayland, noCountdown())
	u.selectKind(recorder.TargetRegion)
	w := u.stillWindow()
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d overlay panels open where a still stands in for them", n)
	}
	if cfg := u.surfaces(nsgotest.SurfaceWindow)[0].Config(); !cfg.ExcludeFromCapture {
		t.Fatalf("the region picker is not kept out of captures: %+v", cfg)
	}
	if w.Enabled("id:still-record") {
		t.Fatal("Record is enabled before a region is dragged")
	}
	w.DragAt("id:still", core.Point{X: 100.25, Y: 80}, core.Point{X: 300, Y: 200})
	if txt := strings.Join(w.Texts(), " "); !strings.Contains(txt, "600 × 400") {
		t.Fatalf("size label missing: %q", txt)
	}
	w.Key("enter")
	got := u.recorded()
	want := recorder.Target{Kind: recorder.TargetRegion, DisplayID: "1", Rect: geom.Rect{X: 100.5, Y: 80, W: 300, H: 200}, Scale: 2}
	if got != want {
		t.Fatalf("target = %+v, want %+v", got, want)
	}
	if n := len(u.surfaces(nsgotest.SurfaceWindow)); n != 0 {
		t.Fatal("the region picker stays open while recording")
	}
	if n := len(u.surfaces(nsgotest.SurfacePanel)); n != 0 {
		t.Fatalf("%d panels show over a recording where panels cannot be placed", n)
	}
}

func TestRegionOnTheStillOfThePickedDisplay(t *testing.T) {
	for _, c := range []struct {
		name   string
		picked string
		want   recorder.Target
		size   string
	}{
		// The portal's picker let the user pick the second display, though Reel asked for the main one: the picker opens over it and the region is its.
		{"another display", "2", recorder.Target{Kind: recorder.TargetRegion, DisplayID: "2", Rect: geom.Rect{X: 100, Y: 80, W: 200, H: 120}, Scale: 1}, "200 × 120"},
		// The recorder could not tell which display it cast: the one asked for is assumed.
		{"unmatched", "", recorder.Target{Kind: recorder.TargetRegion, DisplayID: "1", Rect: geom.Rect{X: 100, Y: 80, W: 200, H: 120}, Scale: 2}, "400 × 240"},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := startCaps(t, recorderfake.CapsWayland, noCountdown())
			var hint string
			var given []recorder.Display
			u.rec.StillPick = func(h string, d []recorder.Display) string {
				hint, given = h, d
				return c.picked
			}
			u.selectKind(recorder.TargetRegion)
			w := u.stillWindow()
			want := []recorder.Display{{ID: "1", Frame: geom.Rect{W: 1440, H: 900}}, {ID: "2", Frame: geom.Rect{X: 1440, Y: -180, W: 1920, H: 1080}}}
			if hint != "1" || !slices.Equal(given, want) {
				t.Fatalf("Still was asked for %q among %+v, want \"1\" among %+v", hint, given, want)
			}
			w.DragAt("id:still", core.Point{X: 100, Y: 80}, core.Point{X: 200, Y: 120})
			if txt := strings.Join(w.Texts(), " "); !strings.Contains(txt, c.size) {
				t.Fatalf("size label %q, want %q", txt, c.size)
			}
			w.Key("enter")
			if got := u.recorded(); got != c.want {
				t.Fatalf("target = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestStillEscapeCancels(t *testing.T) {
	u := startCaps(t, recorderfake.CapsWayland, noCountdown())
	u.selectKind(recorder.TargetRegion)
	u.stillWindow().Key("escape")
	u.waitState(StateIdle)
	u.app.WaitUntil(wait, func() bool { return len(u.surfaces(nsgotest.SurfaceWindow)) == 0 })
}

func TestStillRefusedEndsTheSelection(t *testing.T) {
	for _, c := range []struct {
		name       string
		err        error
		permission bool
	}{
		{"picker dismissed", recorder.ErrPickerCancelled, false},
		{"permission refused", recorder.ErrPermission, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := startCaps(t, recorderfake.CapsWayland, noCountdown())
			permission := false
			u.c.Views.OpenPermission = func() { permission = true }
			u.rec.Err = fmt.Errorf("still: %w", c.err)
			u.do(func() { u.c.StartSelect(recorder.TargetRegion) })
			u.waitState(StateIdle)
			u.app.Settle()
			if permission != c.permission || u.c.Error() != "" {
				t.Fatalf("permission window %v, error %q", permission, u.c.Error())
			}
			if n := len(u.surfaces(nsgotest.SurfaceWindow)); n != 0 {
				t.Fatal("the region picker opened without a still")
			}
		})
	}
}

func TestRefusedCaptureWithoutGateShowsError(t *testing.T) {
	u := startCaps(t, recorderfake.CapsWayland, noCountdown())
	u.app.Permissions[core.PermissionScreenRecording] = core.PermissionNotGated
	permission := false
	u.c.Views.OpenPermission = func() { permission = true }
	u.rec.Err = fmt.Errorf("portal: %w", recorder.ErrPermission)
	u.do(func() { u.c.StartSelect(recorder.TargetDisplay) })
	u.waitState(StateIdle)
	u.app.WaitUntil(wait, func() bool { return u.c.Error() != "" })
	if permission {
		t.Fatal("the permission window opened where no app permission gates screen capture")
	}
	if got, want := u.c.Error(), en.ErrorCaptureRefused(); got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestNoDisplayFrameWhereReelIsRecorded(t *testing.T) {
	for _, c := range []struct {
		name  string
		caps  recorder.Caps
		frame bool
	}{
		{"mac", recorderfake.CapsMac, true},
		{"windows", recorderfake.CapsWindows, true},
		{"x11", recorderfake.CapsX11, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := startCaps(t, c.caps, noCountdown())
			u.selectKind(recorder.TargetDisplay)
			u.panel("1").Key("space")
			u.panel("1").Key("enter")
			u.recorded()
			if got := len(u.surfaces(nsgotest.SurfacePanel)) == 1; got != c.frame {
				t.Fatalf("frame around the display shows: %v, want %v", got, c.frame)
			}
		})
	}
}

func TestShowsFrame(t *testing.T) {
	for _, kind := range []recorder.TargetKind{recorder.TargetRegion, recorder.TargetDisplay, recorder.TargetWindow} {
		if !showsFrame(kind, recorderfake.CapsMac) {
			t.Errorf("no frame around a %v where Reel stays out of recordings", kind)
		}
		if got, want := showsFrame(kind, recorderfake.CapsX11), kind != recorder.TargetDisplay; got != want {
			t.Errorf("frame around a %v on X11: %v, want %v", kind, got, want)
		}
	}
}

func TestHUDStaysAwayWhereReelIsRecorded(t *testing.T) {
	for _, c := range []struct {
		name string
		caps recorder.Caps
		bar  bool
	}{
		{"mac", recorderfake.CapsMac, true},
		{"x11", recorderfake.CapsX11, false},
		{"wayland", recorderfake.CapsWayland, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := startHUD(t, false)
			caps := c.caps
			u.rec.Capabilities = &caps
			u.record()
			if got := len(u.panels()) == 1; got != c.bar {
				t.Fatalf("recording bar shows: %v, want %v", got, c.bar)
			}
		})
	}
}

func TestStillDrag(t *testing.T) {
	bounds := geom.Rect{W: 1440, H: 900}
	for _, c := range []struct {
		start, cur geom.Point
		ratio      float64
		want       geom.Rect
	}{
		{geom.Point{X: 100, Y: 100}, geom.Point{X: 400, Y: 300}, 0, geom.Rect{X: 100, Y: 100, W: 300, H: 200}},
		// Dragged up and left, and past the display's edge.
		{geom.Point{X: 100, Y: 100}, geom.Point{X: -50, Y: 40}, 0, geom.Rect{X: 0, Y: 40, W: 100, H: 60}},
		// Held to 16:9 by the wider side.
		{geom.Point{X: 0, Y: 0}, geom.Point{X: 320, Y: 10}, 16.0 / 9, geom.Rect{W: 320, H: 180}},
	} {
		if got := stillDrag(c.start, c.cur, c.ratio, bounds); got != c.want {
			t.Errorf("stillDrag(%v, %v, %v) = %+v, want %+v", c.start, c.cur, c.ratio, got, c.want)
		}
	}
}

func TestClicksGreyedOutWithoutRings(t *testing.T) {
	for _, c := range []struct {
		name    string
		caps    recorder.Caps
		enabled bool
	}{
		{"windows", recorderfake.CapsWindows, true},
		{"wayland", recorderfake.CapsWayland, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newEditorHarness(t, settings.Defaults())
			caps := c.caps
			h.rec.Capabilities = &caps
			s := h.openSettings()
			if got := s.Enabled("id:clicks"); got != c.enabled {
				t.Fatalf("Highlight clicks enabled: %v, want %v", got, c.enabled)
			}
			if !s.Exists("text:" + clicksSub(en, caps)) {
				t.Fatalf("the row does not say %q", clicksSub(en, caps))
			}
		})
	}
}

func TestOnboardingSkipsAnUngatedPermission(t *testing.T) {
	h := startOnboarding(t, nil, core.PermissionNotGated)
	w := h.window()
	w.WaitFor("text:Step 1 of 2", wait)
	w.Press("id:onboarding-start")
	w.WaitFor("id:onboarding-finish", wait)
	if !w.Exists("text:Step 2 of 2") || w.Exists("text:"+en.OnboardingStepPermission()) {
		t.Fatalf("the Screen Recording step shows where the system does not gate it: %q", w.Texts())
	}
	w.Press("id:onboarding-back")
	w.WaitFor("id:onboarding-start", wait)
}

func TestOnbPlace(t *testing.T) {
	for _, c := range []struct {
		step     int
		notGated bool
		at, of   int
	}{
		{0, false, 0, 3}, {1, false, 1, 3}, {2, false, 2, 3},
		{0, true, 0, 2}, {2, true, 1, 2},
	} {
		if at, of := onbPlace(c.step, c.notGated); at != c.at || of != c.of {
			t.Errorf("onbPlace(%d, %v) = %d of %d, want %d of %d", c.step, c.notGated, at, of, c.at, c.of)
		}
	}
}

func TestTrayTooltip(t *testing.T) {
	h := newHarness(t, 3)
	tip := func() (s string) {
		h.app.Post(func() { s = core.Untracked(h.c.cx, func() string { return trayTooltip(en, h.c) }) })
		h.app.Settle()
		return s
	}
	if got := tip(); got != "Reel" {
		t.Fatalf("idle tooltip %q", got)
	}
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.do(func() { h.c.Select(region) })
	if got := tip(); got != "Reel · Recording in 3" {
		t.Fatalf("countdown tooltip %q", got)
	}
	h.do(h.c.SkipCountdown)
	h.waitState(StateRecording)
	if got := tip(); got != "Reel · Recording 00:00" {
		t.Fatalf("recording tooltip %q", got)
	}
}

func TestTrayPNG(t *testing.T) {
	for _, c := range []struct {
		look      trayLook
		dark      bool
		ring, dot color.NRGBA
	}{
		{trayIdle, false, color.NRGBA{A: 0xFF}, color.NRGBA{A: 0xFF}},
		{trayBusy, false, color.NRGBA{A: 0xFF}, color.NRGBA{R: 0xE1, G: 0x1D, B: 0x48, A: 0xFF}},
		{trayIdle, true, color.NRGBA{R: 0xF2, G: 0xF4, B: 0xF5, A: 0xFF}, color.NRGBA{R: 0xF2, G: 0xF4, B: 0xF5, A: 0xFF}},
	} {
		img, err := png.Decode(bytes.NewReader(trayPNG(c.look, c.dark)))
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != trayPNGSize || b.Dy() != trayPNGSize {
			t.Fatalf("icon is %v, want %d pixels square", b, trayPNGSize)
		}
		at := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) }
		if got := at(16, 16); got != c.dot {
			t.Errorf("look %d dark %v: dot %v, want %v", c.look, c.dark, got, c.dot)
		}
		// The ring's middle, 2 pixels in from the edge, and the gap between it and the dot.
		if got := at(16, 2); got != c.ring {
			t.Errorf("look %d dark %v: ring %v, want %v", c.look, c.dark, got, c.ring)
		}
		if got := at(16, 7); got.A != 0 {
			t.Errorf("look %d dark %v: the gap is %v, want clear", c.look, c.dark, got)
		}
		if got := at(0, 0); got.A != 0 {
			t.Errorf("look %d dark %v: corner %v, want clear", c.look, c.dark, got)
		}
	}
	if trayLookOf(StateRecording) != trayBusy || trayLookOf(StateIdle) != trayIdle || trayLookOf(StateExporting) != trayIdle {
		t.Error("tray looks do not follow the state")
	}
}

func TestNoticesText(t *testing.T) {
	bundled := "github.com/nsgo-dev/nsgo\n\nApache License 2.0"
	mac := noticesText(en, core.OSMacOS, bundled)
	if strings.Contains(mac, "FFmpeg") || mac != bundled {
		t.Errorf("macOS notices = %q", mac)
	}
	for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
		got := noticesText(en, os, bundled)
		for _, want := range []string{"FFmpeg", "Lesser General Public License 2.1", "LAME", "https://github.com/nsgo-dev/nsgo-reel/releases", bundled} {
			if !strings.Contains(got, want) {
				t.Errorf("%v notices miss %q", os, want)
			}
		}
	}
	if got := noticesText(en, core.OSMacOS, " \n"); got != en.NoticesNone() {
		t.Errorf("empty notices = %q", got)
	}
}

func TestPreviewError(t *testing.T) {
	err := errors.New("no decoder")
	if got := previewError(en, core.OSMacOS, err); !errors.Is(got, err) || got.Error() != en.ErrorPreview("no decoder") {
		t.Errorf("macOS preview error = %v", got)
	}
	got := previewError(en, core.OSLinux, err)
	if !errors.Is(got, err) || !strings.Contains(got.Error(), "gst-libav") {
		t.Errorf("Linux preview error = %v", got)
	}
}
