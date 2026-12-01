package ui

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/settings"
)

// trayIconWidth is the width of the drawn menu bar icon, a standard icon's; the time of a running recording is the icon's title beside it, which the menu bar sizes.
const trayIconWidth = 22

// recordingRed is the red of a running recording, macOS's system red.
var recordingRed = core.RGB(0xff3b30)

// NewTray adds Rec's menu bar icon for c under app. The icon draws the state: a record mark when idle, a red stop button with the elapsed time beside it while recording, the countdown's seconds before it, and a progress ring while exporting. A click toggles (Controller.Toggle), stops a recording, and brings the editor to the front while one is open; a secondary click shows the menu for the state.
func NewTray(app *core.Scope, c *Controller) *desktop.Tray {
	tr := desktop.NewTray(app, desktop.TrayOptions{
		Tooltip: "Rec",
		Width:   trayIconWidth,
		View:    func(cx *core.Scope) core.Node { return trayIcon(cx, c) },
		OnClick: func() { pressed(c) },
		Menu:    func() []desktop.MenuItem { return TrayMenu(app, c) },
	})
	app.Run(func() { app.Effect(func() { tr.SetTitle(trayTitle(c)) }) })
	return tr
}

// canRecord reports whether c has what a recording needs.
func (c *Controller) canRecord() bool {
	return c.deps.Recorder != nil && c.deps.Media != nil && c.deps.Output != nil
}

// pressed is a primary click on the icon and a press of the shortcut: Controller.Toggle, except that when idle it starts nothing without the backends a recording needs.
func pressed(c *Controller) {
	if c.state.GetUntracked() == StateIdle && !c.canRecord() {
		return
	}
	c.Toggle()
}

// trayTitle is the text beside the icon: the countdown's seconds or the recording's elapsed time, nothing otherwise.
func trayTitle(c *Controller) string {
	switch c.State() {
	case StateCountdown:
		return fmt.Sprint(c.CountdownLeft())
	case StateRecording:
		return Clock(c.Stats().Duration)
	}
	return ""
}

// Clock formats d as minutes and seconds, "mm:ss", or "h:mm:ss" from an hour on.
func Clock(d time.Duration) string {
	s := int(d / time.Second)
	if s < 0 {
		s = 0
	}
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// trayIcon draws the icon for c's state.
func trayIcon(cx *core.Scope, c *Controller) core.Node {
	ink := func() core.Color {
		if cx.Dark() {
			return core.RGB(0xffffff)
		}
		return core.RGB(0x000000)
	}
	return core.View{Class: "flex-1 items-center justify-center", Children: []core.Node{
		core.Show{
			When: func() bool { s := c.State(); return s == StateStarting || s == StateRecording || s == StateStopping },
			Then: func(cx *core.Scope) core.Node {
				return core.View{TestID: "tray-recording", Label: "Stop recording",
					Style:    core.Style{Width: core.Pt(16), Height: core.Pt(16), CornerRadius: 8, Background: recordingRed, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
					Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 1, Background: core.RGB(0xffffff)}}}}
			},
			Else: func(cx *core.Scope) core.Node {
				return core.Show{
					When: func() bool { return c.State() == StateExporting },
					Then: func(cx *core.Scope) core.Node {
						return nsui.ProgressRing{TestID: "tray-exporting", Label: "Exporting", Size: 16, LineWidth: 2, Tint: ink,
							Value: func() float32 { return float32(c.Progress() * 100) }}
					},
					Else: func(cx *core.Scope) core.Node {
						return core.Icon{SVG: lucide.CircleDot(), Label: "Rec", StyleFunc: func() core.Style {
							return core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: ink()}
						}}
					},
				}
			},
		},
	}}
}

// TrayMenu is the icon's menu for c's state: Stop, Restart and Cancel while recording; Cancel while selecting or counting down; else the record actions, the recording whose editor was closed unsaved, the recordings saved last, the format and the settings.
func TrayMenu(app *core.Scope, c *Controller) []desktop.MenuItem {
	tail := []desktop.MenuItem{
		{Separator: true},
		{Label: "Settings…", OnSelect: c.OpenSettings},
		{Label: "Quit Rec", Role: desktop.MenuQuit},
	}
	state := c.state.GetUntracked()
	switch state {
	case StateRecording:
		return []desktop.MenuItem{
			{Label: "Stop", OnSelect: c.Stop},
			{Label: "Restart", OnSelect: c.Restart},
			{Label: "Cancel", OnSelect: c.Cancel},
		}
	case StateSelecting, StateCountdown, StateStarting:
		return append([]desktop.MenuItem{{Label: "Cancel", OnSelect: c.Cancel}}, tail...)
	}
	idle := state == StateIdle && c.canRecord()
	record := func(kind recorder.TargetKind) func() { return func() { c.StartSelect(kind) } }
	prefs := c.prefs.GetUntracked()
	format := func(f settings.Format) func() {
		return func() {
			s := c.prefs.GetUntracked()
			s.Format = f
			if err := c.SetSettings(s); err != nil {
				c.ShowError(err)
			}
		}
	}
	items := []desktop.MenuItem{
		{Label: "Record Region", Disabled: !idle, OnSelect: record(recorder.TargetRegion)},
		{Label: "Record Screen", Disabled: !idle, OnSelect: record(recorder.TargetDisplay)},
		{Label: "Record Window", Disabled: !idle, OnSelect: record(recorder.TargetWindow)},
	}
	if master := c.master.GetUntracked(); state == StateIdle && master != "" {
		items = append(items, desktop.MenuItem{Label: "Open Last Recording", OnSelect: func() { c.OpenEditor(master) }})
	}
	items = append(items,
		desktop.MenuItem{Separator: true},
		recentMenu(app, c, prefs.Recent),
		desktop.MenuItem{Label: "Format", Items: []desktop.MenuItem{
			{Label: "MP4", Radio: true, Checked: prefs.Format == settings.FormatMP4, OnSelect: format(settings.FormatMP4)},
			{Label: "GIF", Radio: true, Checked: prefs.Format == settings.FormatGIF, OnSelect: format(settings.FormatGIF)},
		}},
	)
	return append(items, tail...)
}

// recentMenu is the submenu of the recordings saved last, each revealed in Finder when chosen.
func recentMenu(app *core.Scope, c *Controller, recent []string) desktop.MenuItem {
	if len(recent) == 0 {
		return desktop.MenuItem{Label: "Recent Recordings", Disabled: true}
	}
	items := make([]desktop.MenuItem, 0, len(recent)+2)
	for _, path := range recent {
		items = append(items, desktop.MenuItem{Label: filepath.Base(path), OnSelect: func() {
			desktop.RevealFile(app, path, func(err error) {
				if err != nil {
					c.ShowError(err)
				}
			})
		}})
	}
	items = append(items, desktop.MenuItem{Separator: true}, desktop.MenuItem{Label: "Clear Menu", OnSelect: func() {
		s := c.prefs.GetUntracked()
		s.Recent = nil
		if err := c.SetSettings(s); err != nil {
			c.ShowError(err)
		}
	}})
	return desktop.MenuItem{Label: "Recent Recordings", Items: items}
}
