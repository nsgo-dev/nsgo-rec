package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/output"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// SettingsWindow opens the settings window; app.go sets Views.OpenSettings to Open.
type SettingsWindow struct {
	cx     *core.Scope
	c      *Controller
	hotKey shortcut
}

// shortcut is what the settings window knows of the registered shortcut.
type shortcut struct {
	// state reports the registration state of the shortcut the settings name, so the window can say when another app holds it; nil says nothing.
	state func() core.HotKeyState
	// pause unregisters the shortcut while the shortcut field records one (HotKey.Pause); nil pauses nothing.
	pause func(on bool)
}

// NewSettingsWindow returns the settings of c, opening its window in cx, the app's scope. hotKey reports the registration state of the shortcut the settings name and pause unregisters it while the shortcut field records a new one (HotKey.State and HotKey.Pause); either may be nil.
func NewSettingsWindow(cx *core.Scope, c *Controller, hotKey func() core.HotKeyState, pause func(on bool)) *SettingsWindow {
	return &SettingsWindow{cx: cx, c: c, hotKey: shortcut{state: hotKey, pause: pause}}
}

// The settings window's copy, in one place for its translation.
const (
	setTitle          = "Reel Settings"
	setVideo          = "Video"
	setFrameRate      = "Frame rate"
	setCountdown      = "Countdown"
	setCodec          = "Video codec"
	setWhileRecording = "While recording"
	setPointer        = "Show pointer"
	setPointerSub     = "Include the pointer in recordings"
	setClicks         = "Highlight clicks"
	setClicksSub      = "A ring appears where you click"
	setShortcut       = "Shortcut"
	setStartStop      = "Start / stop recording"
	setTypeShortcut   = "Type a shortcut"
	setNoShortcut     = "None"
	setRemoveShortcut = "Remove shortcut"
	setShortcutTaken  = "Another app uses this shortcut"
	setSaving         = "Saving"
	setSaveTo         = "Save to"
	setDefault        = "Default"
	setChoose         = "Choose…"
	setPickTitle      = "Save Recordings To"
	setPickButton     = "Choose"
	setFormat         = "Default format"
	setGIFFPS         = "GIF frame rate"
	setGIFSize        = "GIF size"
	setCountdownOff   = "Off"
	setZoom           = "Zoom"
	setAutoZoom       = "Auto-zoom on clicks"
	setAutoZoomSub    = "Zoom in where you click in new recordings"
	setZoomScale      = "Zoom level"
	setZoomMark       = "Mark a zoom"
	setZoomMarkSub    = "While recording, zoom in on the pointer"
	setClicksNone     = "Not available on this system"
	setAbout          = "About"
	setNotices        = "Acknowledgements"
	setNoticesSub     = "Open source software Reel uses"
	setNoticesShow    = "Show"
)

// clicksSub is the Highlight clicks row's second line: what it does, or that the recorder cannot do it.
func clicksSub(caps recorder.Caps) string {
	if caps.ShowClicks {
		return setClicksSub
	}
	return setClicksNone
}

// Open shows the settings window, bringing it to the front when it is open already.
func (w *SettingsWindow) Open() {
	desktop.OpenWindow(w.cx, desktop.WindowOptions{Title: setTitle, Key: "settings", Width: 560, Height: 640, ExcludeFromCapture: excludeFromCapture,
		Constraints: core.WindowConstraints{MinWidth: 480, MinHeight: 360}},
		func(cx *core.Scope) core.Node { return settingsView(cx, w.c, w.hotKey) })
}

// prefsEditor changes the Controller's settings one field at a time.
type prefsEditor struct{ c *Controller }

// update applies change to the current settings and stores them, reporting a failure to store to the user and returning it.
func (p prefsEditor) update(change func(s *settings.Settings)) error {
	s := p.c.prefs.GetUntracked()
	change(&s)
	err := p.c.SetSettings(s)
	if err != nil {
		p.c.ShowError(err)
	}
	return err
}

// settingsView is every setting, in groups of rows on cards; a change applies at once.
func settingsView(cx *core.Scope, c *Controller, hotKey shortcut) core.Node {
	p := prefsEditor{c}
	get := func() settings.Settings { return c.Settings() }
	return core.Scroll{TestID: "settings", Style: core.Style{FlexGrow: 1, Background: card}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Symmetric(22, 24), Gap: 20, Color: ink, FontFamily: sans}, Children: []core.Node{
			settingsGroup(setVideo, radiusS,
				settingsRow(setFrameRate, nil, choiceSegments(p, "fps", setFrameRate, settings.FPSChoices, fpsLabel,
					func() int { return get().FPS }, func(s *settings.Settings, v int) { s.FPS = v })),
				settingsRow(setCountdown, nil, choiceSegments(p, "countdown", setCountdown, settings.Countdowns, countdownLabel,
					func() int { return get().Countdown }, func(s *settings.Settings, v int) { s.Countdown = v })),
				settingsRow(setCodec, nil, codecField(cx, c, p)),
			),
			settingsGroup(setWhileRecording, radiusS,
				settingsRow(setPointer, setSub(setPointerSub), Switch("cursor", setPointer, func() bool { return get().ShowCursor },
					func(on bool) { p.update(func(s *settings.Settings) { s.ShowCursor = on }) })),
				// Where the recorder cannot ring clicks (Caps.ShowClicks false) the switch is greyed out; the setting is kept for a recorder that can.
				settingsRow(setClicks, setSub(clicksSub(c.Caps())), SwitchWhen("clicks", setClicks, func() bool { return get().ShowClicks },
					func(on bool) { p.update(func(s *settings.Settings) { s.ShowClicks = on }) }, func() bool { return !c.Caps().ShowClicks })),
			),
			settingsGroup(setShortcut, radiusL,
				settingsRow(setStartStop, core.Show{When: func() bool { return hotKey.state != nil && get().HotKey != "" && hotKey.state() == core.HotKeyTaken }, Then: func(*core.Scope) core.Node {
					return core.Text{TestID: "hotkey-taken", Content: setShortcutTaken, Style: core.Style{FontSize: 12, Color: rec}}
				}}, hotKeyField(cx, p, hotKey.pause, "hotkey", func(s settings.Settings) string { return s.HotKey }, func(s *settings.Settings, k string) { s.HotKey = k })),
				settingsRow(setZoomMark, setSub(setZoomMarkSub), hotKeyField(cx, p, hotKey.pause, "zoom-mark-key",
					func(s settings.Settings) string { return s.ZoomMarkKey }, func(s *settings.Settings, k string) { s.ZoomMarkKey = k })),
			),
			settingsGroup(setZoom, radiusS,
				settingsRow(setAutoZoom, setSub(setAutoZoomSub), Switch("auto-zoom-default", setAutoZoom, func() bool { return get().AutoZoom },
					func(on bool) { p.update(func(s *settings.Settings) { s.AutoZoom = on }) })),
				settingsRow(setZoomScale, nil, choiceSegments(p, "zoom-scale-default", setZoomScale, settings.ZoomScales, zoomScaleLabel,
					func() int { return get().ZoomScale }, func(s *settings.Settings, v int) { s.ZoomScale = v })),
			),
			settingsGroup(setSaving, radiusS,
				settingsRow(setSaveTo, core.Text{ContentFunc: func() string { return saveDirText(cx, get()) }, Style: setSubStyle()}, saveDirField(cx, c, p)),
				settingsRow(setFormat, nil, Segmented("default-format", setFormat, []Option[settings.Format]{
					{Value: settings.FormatMP4, Label: "MP4", TestID: "default-format-mp4"},
					{Value: settings.FormatGIF, Label: "GIF", TestID: "default-format-gif"},
				}, func() settings.Format { return get().Format }, func(f settings.Format) { p.update(func(s *settings.Settings) { s.Format = f }) })),
				settingsRow(setGIFFPS, nil, choiceSelect(p, "settings-gif-fps", setGIFFPS, settings.GIFFPSs, fpsLabel,
					func() int { return get().GIFFPS }, func(s *settings.Settings, v int) { s.GIFFPS = v })),
				settingsRow(setGIFSize, nil, choiceSelect(p, "settings-gif-scale", setGIFSize, settings.GIFScales, func(v int) string { return fmt.Sprintf("%d%%", v) },
					func() int { return get().GIFScale }, func(s *settings.Settings, v int) { s.GIFScale = v })),
			),
			settingsGroup(setAbout, radiusS,
				settingsRow(setNotices, setSub(setNoticesSub), Button(BtnSpec{TestID: "notices", Text: setNoticesShow, Kind: btnSecondary, Height: 36,
					OnPress: func() { OpenNotices(c.cx) }})),
			),
		}},
	}}
}

// settingsGroup is a titled card of rows, rounded by radius, with a line between rows.
func settingsGroup(title string, radius core.Points, rows ...core.Node) core.Node {
	items := make([]core.Node, 0, 2*len(rows))
	for i, r := range rows {
		if i > 0 {
			items = append(items, Divider(false, 0))
		}
		items = append(items, r)
	}
	return core.View{Role: core.RoleGroup, Label: title, Style: core.Style{Gap: 8}, Children: []core.Node{
		core.Text{Content: title, Style: core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold, Color: muted, Padding: core.Edges{Left: 2}}},
		core.View{Style: core.Style{CornerRadius: radius, Overflow: core.Hidden, Background: surface, BorderWidth: 1, BorderColor: line}, Children: items},
	}}
}

// settingsRow is a setting's row: its title, with sub under it when not nil, and its control on the right.
func settingsRow(title string, sub core.Node, control core.Node) core.Node {
	text := []core.Node{core.Text{Content: title, Style: core.Style{FontSize: 14, Color: ink}}}
	if sub != nil {
		text = append(text, sub)
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(56), Padding: core.Edges{Left: 14, Right: 10, Top: 6, Bottom: 6}},
		Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), Gap: 2}, Children: text},
			control,
		}}
}

// setSubStyle is a row's second line: smaller and muted.
func setSubStyle() core.Style { return core.Style{FontSize: 12, Color: muted} }

// setSub is a row's second line saying text.
func setSub(text string) core.Node { return core.Text{Content: text, Style: setSubStyle()} }

// choiceSegments is a segmented control of values, labelled by label, showing value and storing a choice with set; each segment's test ID is id, "-" and its value.
func choiceSegments(p prefsEditor, id, name string, values []int, label func(int) string, value func() int, set func(*settings.Settings, int)) core.Node {
	options := make([]Option[int], len(values))
	for i, v := range values {
		options[i] = Option[int]{Value: v, Label: label(v), TestID: fmt.Sprintf("%s-%d", id, v)}
	}
	return Segmented(id, name, options, value, func(v int) { p.update(func(s *settings.Settings) { set(s, v) }) })
}

// setSelectStyle is a select's look in a settings row: as wide as the segmented controls, pill-shaped on the card.
func setSelectStyle() core.Style {
	return core.Style{Width: core.Pt(140), Height: core.Pt(34), CornerRadius: pill(34), Background: card, BorderColor: border, FontFamily: sans, FontSize: 13, Color: ink}
}

// choiceSelect is a select of values, labelled by label, showing value and storing a choice with set.
func choiceSelect(p prefsEditor, id, name string, values []int, label func(int) string, value func() int, set func(*settings.Settings, int)) core.Node {
	options := make([]ui.Option[int], len(values))
	for i, v := range values {
		options[i] = ui.Option[int]{Value: v, Label: label(v)}
	}
	return ui.Select[int]{TestID: id, Label: name, Options: options, Value: value, Style: setSelectStyle(),
		OnChange: func(v int) { p.update(func(s *settings.Settings) { set(s, v) }) }}
}

func countdownLabel(v int) string {
	if v == 0 {
		return setCountdownOff
	}
	return fmt.Sprintf("%d s", v)
}

func fpsLabel(v int) string { return fmt.Sprintf("%d fps", v) }

// zoomScaleLabel is a zoom factor in percent as the editor shows it: 150 is "1.5×".
func zoomScaleLabel(v int) string { return scaleText(float64(v) / 100) }

// codecField chooses the video codec among those the recorder reports this system can encode.
func codecField(cx *core.Scope, c *Controller, p prefsEditor) core.Node {
	available := core.NewSignalFunc(cx, []recorder.Codec{recorder.CodecH264, recorder.CodecHEVC}, slices.Equal[[]recorder.Codec])
	if rec := c.Recorder(); rec != nil {
		ctx := cx.Context()
		go func() {
			codecs, err := rec.Codecs(ctx)
			if err == nil {
				cx.Post(func() { available.Set(codecs) })
			}
		}()
	}
	option := func(codec recorder.Codec, label string) ui.Option[recorder.Codec] {
		return ui.Option[recorder.Codec]{Value: codec, Label: label, Disabled: func() bool { return !slices.Contains(available.Get(), codec) }}
	}
	return ui.Select[recorder.Codec]{TestID: "codec", Label: setCodec, Style: setSelectStyle(),
		Options:  []ui.Option[recorder.Codec]{option(recorder.CodecH264, "H.264"), option(recorder.CodecHEVC, "HEVC")},
		Value:    func() recorder.Codec { return c.Settings().Codec },
		OnChange: func(codec recorder.Codec) { p.update(func(s *settings.Settings) { s.Codec = codec }) }}
}

// ---- Save directory ----

// saveDirText names the folder recordings are saved to, as the quick panel's footer does.
func saveDirText(cx *core.Scope, s settings.Settings) string {
	return saveFolder(cx, s.SaveDir)
}

// saveDirField chooses the save folder with the system's folder picker, keeping a persisted grant to it, and goes back to the default folder.
func saveDirField(cx *core.Scope, c *Controller, p prefsEditor) core.Node {
	release := func(token string) {
		if token != "" {
			cx.ReleaseDirectory(token, func(error) {})
		}
	}
	choose := func() {
		cur := c.prefs.GetUntracked()
		start := cur.SaveDir
		if start == "" {
			start, _ = output.DefaultDir(cx)
		}
		cx.PickDirectories(core.PickDirectoriesOptions{Title: setPickTitle, Button: setPickButton, Start: start, Persist: true}, func(dirs []core.Directory, err error) {
			if err != nil {
				c.ShowError(err)
				return
			}
			if len(dirs) == 0 || dirs[0].Path == "" {
				return
			}
			d := dirs[0]
			old := c.prefs.GetUntracked().SaveDirToken
			// The old grant goes only once the settings no longer name it; when they could not be stored, the new grant is the one let go.
			if p.update(func(s *settings.Settings) { s.SaveDir, s.SaveDirToken = d.Path, d.Token }) != nil {
				if d.Token != old {
					release(d.Token)
				}
				return
			}
			if old != d.Token {
				release(old)
			}
		})
	}
	reset := func() {
		old := c.prefs.GetUntracked().SaveDirToken
		if p.update(func(s *settings.Settings) { s.SaveDir, s.SaveDirToken = "", "" }) == nil {
			release(old)
		}
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
		core.Show{When: func() bool { return c.Settings().SaveDir != "" }, Then: func(*core.Scope) core.Node {
			return Button(BtnSpec{TestID: "save-dir-default", Text: setDefault, Kind: btnGhost, Height: 36, OnPress: reset})
		}},
		Button(BtnSpec{TestID: "save-dir", Text: setChoose, Kind: btnSecondary, Height: 36, OnPress: choose}),
	}}
}

// ---- Shortcut ----

// hotKeyField records the shortcut get reads from the settings and set stores: pressed, it takes the next key combination with a modifier; Escape gives up, Delete removes the shortcut. pause, unless nil, unregisters the shortcuts while it records, so that typing one of them again reaches the field. It shows the shortcut on a key chip, outlined in the accent while it records; id is its test ID, and its clear button's with "-clear".
func hotKeyField(cx *core.Scope, p prefsEditor, pause func(on bool), id string, get func(settings.Settings) string, set func(s *settings.Settings, key string)) core.Node {
	recording := core.NewSignal(cx, false)
	if pause != nil {
		cx.Effect(func() { pause(recording.Get()) })
		cx.Cleanup(func() { pause(false) })
	}
	ref := &core.Ref{}
	current := func() string { return get(p.c.Settings()) }
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
		core.View{
			TestID: id, Ref: ref, Role: core.RoleButton, HitSlop: hitSlop(0, 30),
			LabelFunc: func() string {
				if recording.Get() {
					return setTypeShortcut
				}
				if k := current(); k != "" {
					return "Shortcut " + ShortcutText(cx, k)
				}
				return "No shortcut"
			},
			StyleFunc: func() core.Style {
				s := core.Style{MinWidth: core.Pt(56), Height: core.Pt(30), Padding: core.Symmetric(0, 10), CornerRadius: radiusXS, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Background: line, BorderWidth: 1, BorderColor: line, Color: text2, FontFamily: mono, FontSize: 12, FontWeight: core.FontWeightSemibold,
					Hover: &core.Style{Shadows: []core.BoxShadow{hoverShade()}}, FocusVisible: focusRing()}
				if recording.Get() {
					s.Background, s.BorderColor, s.Color, s.FontFamily = accentSoft, accent, accent, sans
				}
				return s
			},
			OnPress: func(core.PressEvent) {
				recording.Set(true)
				ref.Focus()
			},
			OnBlur: func() { recording.Set(false) },
			OnKeyDown: func(k core.KeyEvent) bool {
				if !recording.GetUntracked() {
					return false
				}
				switch k.Key {
				case "escape":
					recording.Set(false)
				case "backspace", "delete":
					recording.Set(false)
					p.update(func(s *settings.Settings) { set(s, "") })
				default:
					if key := hotKeyOf(k); key != "" {
						recording.Set(false)
						p.update(func(s *settings.Settings) { set(s, key) })
					}
				}
				return true
			},
			Children: []core.Node{core.Text{ContentFunc: func() string {
				if recording.Get() {
					return setTypeShortcut
				}
				if k := current(); k != "" {
					return ShortcutText(cx, k)
				}
				return setNoShortcut
			}}},
		},
		core.Show{When: func() bool { return current() != "" && !recording.Get() }, Then: func(*core.Scope) core.Node {
			return IconBtn(id+"-clear", setRemoveShortcut, "", lucide.X(), 36, toneNeutral, func() { p.update(func(s *settings.Settings) { set(s, "") }) })
		}},
	}}
}

// hotKeyOf returns the shortcut a key press makes in NSGo's key syntax ("mod+shift+6"), or "" for a press that makes none: a modifier alone, or a key without Command, Control or Option other than a function key.
func hotKeyOf(k core.KeyEvent) string {
	switch k.Key {
	case "", "shift", "ctrl", "alt", "meta":
		return ""
	}
	m := k.Modifiers
	if !m.Platform && !m.Control && !m.Alt && !isFunctionKey(k.Key) {
		return ""
	}
	var parts []string
	for _, p := range []struct {
		on   bool
		name string
	}{{m.Platform, "mod"}, {m.Control, "ctrl"}, {m.Alt, "alt"}, {m.Shift, "shift"}} {
		if p.on {
			parts = append(parts, p.name)
		}
	}
	return strings.Join(append(parts, k.Key), "+")
}

// isFunctionKey reports whether key is F1 to F20, which make a shortcut alone.
func isFunctionKey(key string) bool {
	var n int
	_, err := fmt.Sscanf(key, "f%d", &n)
	return err == nil && n >= 1 && n <= 20 && key == fmt.Sprintf("f%d", n)
}
