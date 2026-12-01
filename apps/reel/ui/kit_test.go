package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// shortcutIn returns ShortcutText of key in an app running on os.
func shortcutIn(t *testing.T, os core.OS, key string) string {
	t.Helper()
	var got string
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		got = ShortcutText(cx, key)
		return core.View{}
	}, nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}))
	return got
}

func TestShortcutText(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("sets the platform the shortcuts are written for, which only a headless run can")
	}
	for _, c := range []struct {
		key                 string
		mac, windows, linux string
	}{
		{"mod+shift+6", "⇧⌘6", "Ctrl+Shift+6", "Ctrl+Shift+6"},
		{"alt+shift+r", "⌥⇧R", "Alt+Shift+R", "Alt+Shift+R"},
		{"ctrl+alt+r", "⌃⌥R", "Ctrl+Alt+R", "Ctrl+Alt+R"},
		{"mod+space", "⌘Space", "Ctrl+Space", "Ctrl+Space"},
		{"f5", "F5", "F5", "F5"},
		{"mod+shift+up", "⇧⌘↑", "Ctrl+Shift+↑", "Ctrl+Shift+↑"},
		{"mod++", "⌘+", "Ctrl++", "Ctrl++"},
		{"mod+left", "⌘←", "Ctrl+←", "Ctrl+←"},
		{"meta+r", "⌘R", "Win+R", "Super+R"},
		{"enter", "↩", "Enter", "Enter"},
	} {
		for os, want := range map[core.OS]string{core.OSMacOS: c.mac, core.OSWindows: c.windows, core.OSLinux: c.linux} {
			if got := shortcutIn(t, os, c.key); got != want {
				t.Errorf("ShortcutText(%q) on %v = %q, want %q", c.key, os, got, want)
			}
		}
	}
}

func TestSwitchAndSegmented(t *testing.T) {
	var on *core.Signal[bool]
	var ratio *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		on = core.NewSignal(cx, false)
		ratio = core.NewSignal(cx, "")
		return core.View{Children: []core.Node{
			Switch("mic", "Microphone", on.Get, on.Set),
			Segmented("aspect", "Aspect ratio", []Option[string]{
				{Value: "", Label: "Free", TestID: "aspect-free"},
				{Value: "16:9", Label: "16:9", TestID: "aspect-16-9"},
			}, ratio.Get, ratio.Set),
		}}
	})
	sw := app.Find("id:mic")
	if sw.Props.Role != core.RoleSwitch || sw.Props.Label != "Microphone" || sw.Props.Checked {
		t.Fatalf("switch props %+v", sw.Props)
	}
	if b := sw.Frame.Size; b.Width < minHit || b.Height < minHit {
		t.Fatalf("switch hit area %v, want at least %v square", b, minHit)
	}
	app.Press("id:mic")
	if !on.GetUntracked() || !app.Find("id:mic").Props.Checked {
		t.Fatal("pressing the switch did not turn it on")
	}
	app.Press("id:mic")
	if on.GetUntracked() {
		t.Fatal("pressing the switch again did not turn it off")
	}

	if !app.Find("id:aspect-free").Props.Checked || app.Find("id:aspect-16-9").Props.Checked {
		t.Fatal("the segmented control does not show its value")
	}
	if r := app.Find("id:aspect").Props.Role; r != core.RoleRadioGroup {
		t.Fatalf("segmented role %v", r)
	}
	app.Press("id:aspect-16-9")
	if got := ratio.GetUntracked(); got != "16:9" {
		t.Fatalf("value = %q after pressing 16:9", got)
	}
	if !app.Find("id:aspect-16-9").Props.Checked || app.Find("id:aspect-free").Props.Checked {
		t.Fatal("the segmented control did not move to the choice")
	}
}

// TestKitGallery shows every kit component on the panel surface, for comparing with the design's component states; run it with -target macos to save the screenshot.
func TestKitGallery(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		on := core.NewSignal(cx, true)
		off := core.NewSignal(cx, false)
		ratio := core.NewSignal(cx, "16:9")
		row := func(children ...core.Node) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16, Wrap: core.Wrap}, Children: children}
		}
		never := func() bool { return true }
		return core.View{Style: core.Style{FlexGrow: 1, Padding: core.All(32), Gap: 24, Background: surface, FontFamily: sans, Color: ink}, Children: []core.Node{
			row(BrandMark(40, ink, rec), BrandMark(16, ink, rec), core.Text{Content: "Reel", Style: core.Style{FontSize: 28, FontWeight: core.FontWeightBold}}),
			row(
				Button(BtnSpec{TestID: "g-rec", Text: "Start Recording", Kind: btnRec, Height: 56, Chip: "⌥⇧R"}),
				Button(BtnSpec{Text: "Save", Kind: btnAccent, Height: 52}),
				Button(BtnSpec{Text: "Done", Kind: btnInk}),
				Button(BtnSpec{Text: "Copy", Icon: lucide.Copy(), Kind: btnSecondary, Height: 36}),
				Button(BtnSpec{Text: "Cancel", Kind: btnGhost, Height: 36}),
				Button(BtnSpec{Text: "Disabled", Kind: btnAccent, Disabled: never}),
			),
			row(
				IconBtn("g-mic", "Microphone", "Microphone", lucide.Mic(), 40, toneOn, nil),
				IconBtn("g-cam", "Camera", "", lucide.Camera(), 40, toneNeutral, nil),
				IconBtn("g-warn", "Microphone off", "", lucide.MicOff(), 40, toneWarn, nil),
				IconBtn("g-stop", "Stop", "", lucide.Square(), 44, toneRec, nil),
				IconBtn("g-small", "Close", "", lucide.X(), 36, toneNeutral, nil),
			),
			row(
				Switch("g-on", "On", on.Get, on.Set),
				Switch("g-off", "Off", off.Get, off.Set),
				Segmented("g-aspect", "Aspect ratio", []Option[string]{{Value: "16:9", Label: "16:9"}, {Value: "9:16", Label: "9:16"}, {Value: "1:1", Label: "1:1"}}, ratio.Get, ratio.Set),
				ToolbarSegmented("g-mode", "Mode", []Option[string]{{Value: "16:9", Label: "Region"}, {Value: "w", Label: "Window"}}, ratio.Get, ratio.Set),
			),
			row(
				HintPill(core.Text{Content: "Drag to select"}, core.Text{Content: "Space for full screen"}, core.Text{Content: "Esc to cancel"}),
				KeyChip("⌥⇧R", false),
				core.View{Style: core.Style{Padding: core.All(6), Background: rec, CornerRadius: radiusXS}, Children: []core.Node{KeyChip("⌥⇧R", true)}},
			),
			row(
				Toast("Discarded 00:42 recording", "Undo", nil),
				Toast("Saved to Reel", "", nil),
			),
			row(
				FloatingSurface(radius2X, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(8, 14)}, Children: []core.Node{
					RecDot(10, nil),
					core.Text{Content: "00:42", Style: core.Style{FontFamily: mono, FontSize: 13, FontWeight: core.FontWeightSemibold}},
					Divider(true, 20),
					RecDot(10, never),
					IconBtn("g-hud-stop", "Stop", "", lucide.Square(), 36, toneRec, nil),
				}}),
				core.View{Style: core.Style{Width: core.Pt(160), Gap: 8}, Children: []core.Node{Divider(false, 0), Divider(false, 80)}},
			),
		}}
	}, nsgotest.Size(900, 620))
	if !app.Exists("id:g-rec") || !app.Exists("id:toast-action") {
		t.Fatal("the gallery is missing components")
	}
	app.Screenshot("kit/gallery")
}
