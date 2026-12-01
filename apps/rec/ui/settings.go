package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/output"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/settings"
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

// Open shows the settings window, bringing it to the front when it is open already.
func (w *SettingsWindow) Open() {
	desktop.OpenWindow(w.cx, desktop.WindowOptions{Title: "Rec Settings", Key: "settings", Width: 480, Height: 600,
		Constraints: core.WindowConstraints{MinWidth: 420, MinHeight: 360}},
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

// settingsView is every setting, in a recording section and a saving section.
func settingsView(cx *core.Scope, c *Controller, hotKey shortcut) core.Node {
	p := prefsEditor{c}
	get := func() settings.Settings { return c.Settings() }
	return core.Scroll{TestID: "settings", Class: "flex-1 bg-white dark:bg-neutral-900", Children: []core.Node{
		core.View{Class: "p-5 gap-5", Children: []core.Node{
			ui.FormSection{Title: "Recording", Children: []core.Node{
				ui.FormRow{Title: "Shortcut", Control: hotKeyField(cx, p, hotKey)},
				ui.FormRow{Title: "Countdown", Control: choiceSelect(p, "countdown", "Countdown", settings.Countdowns, countdownLabel,
					func() int { return get().Countdown }, func(s *settings.Settings, v int) { s.Countdown = v })},
				ui.FormRow{Title: "Frame rate", Control: choiceSelect(p, "fps", "Frame rate", settings.FPSChoices, fpsLabel,
					func() int { return get().FPS }, func(s *settings.Settings, v int) { s.FPS = v })},
				ui.FormRow{Title: "Video codec", Control: codecField(cx, c, p)},
				ui.FormRow{Title: "Show pointer", Control: ui.Switch{TestID: "cursor", Label: "Show pointer",
					Checked: func() bool { return get().ShowCursor }, OnChange: func(on bool) { p.update(func(s *settings.Settings) { s.ShowCursor = on }) }}},
				ui.FormRow{Title: "Highlight clicks", Control: ui.Switch{TestID: "clicks", Label: "Highlight clicks",
					Checked: func() bool { return get().ShowClicks }, OnChange: func(on bool) { p.update(func(s *settings.Settings) { s.ShowClicks = on }) }}},
			}},
			ui.FormSection{Title: "Saving", Children: []core.Node{
				ui.FormRow{Title: "Save to", Value: func() string { return saveDirText(get()) }, Control: saveDirField(cx, c, p)},
				ui.FormRow{Title: "Default format", Control: ui.Tabs[settings.Format]{
					TestID: "default-format", Label: "Default format", Size: ui.SizeSmall,
					Options: []ui.Option[settings.Format]{
						{Value: settings.FormatMP4, Label: "MP4", TestID: "default-format-mp4"},
						{Value: settings.FormatGIF, Label: "GIF", TestID: "default-format-gif"},
					},
					Value:    func() settings.Format { return get().Format },
					OnChange: func(f settings.Format) { p.update(func(s *settings.Settings) { s.Format = f }) },
				}},
				ui.FormRow{Title: "GIF frame rate", Control: choiceSelect(p, "settings-gif-fps", "GIF frame rate", settings.GIFFPSs, fpsLabel,
					func() int { return get().GIFFPS }, func(s *settings.Settings, v int) { s.GIFFPS = v })},
				ui.FormRow{Title: "GIF size", Control: choiceSelect(p, "settings-gif-scale", "GIF size", settings.GIFScales, func(v int) string { return fmt.Sprintf("%d%%", v) },
					func() int { return get().GIFScale }, func(s *settings.Settings, v int) { s.GIFScale = v })},
			}},
		}},
	}}
}

// choiceSelect is a select of values, labelled by label, showing value and storing a choice with set.
func choiceSelect(p prefsEditor, id, name string, values []int, label func(int) string, value func() int, set func(*settings.Settings, int)) core.Node {
	options := make([]ui.Option[int], len(values))
	for i, v := range values {
		options[i] = ui.Option[int]{Value: v, Label: label(v)}
	}
	return ui.Select[int]{TestID: id, Label: name, Options: options, Value: value, Style: core.Style{Width: core.Pt(140)},
		OnChange: func(v int) { p.update(func(s *settings.Settings) { set(s, v) }) }}
}

func countdownLabel(v int) string {
	if v == 0 {
		return "Off"
	}
	return fmt.Sprintf("%d seconds", v)
}

func fpsLabel(v int) string { return fmt.Sprintf("%d fps", v) }

// codecField chooses the video codec among those the recorder reports this Mac can encode.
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
	return ui.Select[recorder.Codec]{TestID: "codec", Label: "Video codec", Style: core.Style{Width: core.Pt(140)},
		Options:  []ui.Option[recorder.Codec]{option(recorder.CodecH264, "H.264"), option(recorder.CodecHEVC, "HEVC")},
		Value:    func() recorder.Codec { return c.Settings().Codec },
		OnChange: func(codec recorder.Codec) { p.update(func(s *settings.Settings) { s.Codec = codec }) }}
}

// ---- Save directory ----

// saveDirText names the folder recordings are saved to.
func saveDirText(s settings.Settings) string {
	if s.SaveDir == "" {
		return "Movies/" + output.AppName
	}
	return filepath.Base(s.SaveDir)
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
		cx.PickDirectories(core.PickDirectoriesOptions{Title: "Save Recordings To", Button: "Choose", Start: start, Persist: true}, func(dirs []core.Directory, err error) {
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
	return core.View{Class: "flex-row items-center gap-2", Children: []core.Node{
		core.Show{When: func() bool { return c.Settings().SaveDir != "" }, Then: func(*core.Scope) core.Node {
			return ui.Button{TestID: "save-dir-default", Text: "Default", Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: reset}
		}},
		ui.Button{TestID: "save-dir", Text: "Choose…", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: choose},
	}}
}

// ---- Shortcut ----

// hotKeyField records the shortcut: pressed, it takes the next key combination with a modifier; Escape gives up, Delete removes the shortcut. The shortcut is unregistered while it records, so that typing it again reaches the field. It says when another app holds the shortcut.
func hotKeyField(cx *core.Scope, p prefsEditor, hotKey shortcut) core.Node {
	recording := core.NewSignal(cx, false)
	if hotKey.pause != nil {
		cx.Effect(func() { hotKey.pause(recording.Get()) })
		cx.Cleanup(func() { hotKey.pause(false) })
	}
	ref := &core.Ref{}
	current := func() string { return p.c.Settings().HotKey }
	return core.View{Class: "items-end gap-1", Children: []core.Node{
		core.View{Class: "flex-row items-center gap-1", Children: []core.Node{
			core.View{
				TestID: "hotkey", Ref: ref, Role: core.RoleButton,
				LabelFunc: func() string {
					if recording.Get() {
						return "Type a shortcut"
					}
					if k := current(); k != "" {
						return "Shortcut " + hotKeyText(k)
					}
					return "No shortcut"
				},
				Class: "min-w-[120px] h-7 px-3 items-center justify-center rounded-md border border-neutral-300 dark:border-neutral-600 focus-visible:ring-2 focus-visible:ring-blue-500",
				ClassFunc: func() string {
					if recording.Get() {
						return "border-blue-500 bg-blue-500/10"
					}
					return ""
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
						p.update(func(s *settings.Settings) { s.HotKey = "" })
					default:
						if key := hotKeyOf(k); key != "" {
							recording.Set(false)
							p.update(func(s *settings.Settings) { s.HotKey = key })
						}
					}
					return true
				},
				Children: []core.Node{core.Text{Class: "text-sm text-neutral-900 dark:text-neutral-100", ContentFunc: func() string {
					if recording.Get() {
						return "Type a shortcut"
					}
					if k := current(); k != "" {
						return hotKeyText(k)
					}
					return "None"
				}}},
			},
			core.Show{When: func() bool { return current() != "" && !recording.Get() }, Then: func(*core.Scope) core.Node {
				return ui.IconButton{TestID: "hotkey-clear", Icon: lucide.X, Label: "Remove shortcut", Variant: ui.IconButtonGhost, Size: 20,
					OnPress: func() { p.update(func(s *settings.Settings) { s.HotKey = "" }) }}
			}},
		}},
		core.Show{When: func() bool { return hotKey.state != nil && current() != "" && hotKey.state() == core.HotKeyTaken }, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "hotkey-taken", Class: "text-xs text-red-600 dark:text-red-400", Content: "Another app uses this shortcut"}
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

// hotKeyText shows a shortcut as macOS's menus do: "⇧⌘6", modifiers in Control, Option, Shift, Command order.
func hotKeyText(key string) string {
	parts := splitKey(key)
	mods := parts[:len(parts)-1]
	var b strings.Builder
	for _, m := range []struct{ name, symbol string }{{"ctrl", "⌃"}, {"alt", "⌥"}, {"shift", "⇧"}, {"mod", "⌘"}, {"meta", "⌘"}} {
		if slices.Contains(mods, m.name) {
			b.WriteString(m.symbol)
		}
	}
	name := parts[len(parts)-1]
	symbols := map[string]string{"space": "Space", "enter": "↩", "escape": "⎋", "tab": "⇥", "backspace": "⌫", "delete": "⌦",
		"left": "←", "right": "→", "up": "↑", "down": "↓", "home": "↖", "end": "↘", "pageup": "⇞", "pagedown": "⇟"}
	if s, ok := symbols[name]; ok {
		name = s
	} else {
		name = strings.ToUpper(name)
	}
	b.WriteString(name)
	return b.String()
}

// splitKey splits a shortcut at its "+" signs, keeping a "+" key itself: "mod++" is "mod" and "+".
func splitKey(key string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(key); i++ {
		if key[i] == '+' && i > start {
			parts = append(parts, key[start:i])
			start = i + 1
		}
	}
	return append(parts, key[start:])
}
