package ui

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
)

// trayIconWidth is the width of the drawn menu bar icon, a standard icon's; the time of a running recording is the icon's title beside it, which the menu bar sizes. Windows rasterizes the view at the notification area's icon size, 16 points, so it gets a view that wide, drawn at its own size rather than shrunk from 22.
const (
	trayIconWidth        = 22
	trayIconWidthWindows = 16
)

// NewTray adds Reel's menu bar icon for c under app, the notification area's on Windows and the StatusNotifierItem on Linux. The icon draws the state: the brand mark when idle, the mark with a red dot and the elapsed time beside it while recording, the countdown's seconds before it, and a progress ring while exporting. Only macOS shows a title beside the icon, so elsewhere the tooltip carries the time and the countdown; Linux, whose tray shows a picture rather than a view, gets the mark as a PNG that changes with the state (trayPNG). A primary click opens the quick panel under the icon when idle (QuickPanel), and otherwise toggles (Controller.Toggle): it stops a recording, cancels a selection and brings the editor to the front while one is open. A secondary click shows the menu for the state.
func NewTray(app *core.Scope, c *Controller) (tr *desktop.Tray) {
	panel := NewQuickPanel(app, c)
	os := core.Untracked(app, app.Env().OS)
	width := core.Points(trayIconWidth)
	if os == core.OSWindows {
		width = trayIconWidthWindows
	}
	opts := desktop.TrayOptions{
		Tooltip: locales.AppName(app),
		Width:   width,
		View:    func(cx *core.Scope) core.Node { return trayIcon(cx, c) },
		// The quick panel is not TrayOptions.Panel, which would take every primary click: one must still stop a recording.
		OnClick: func() { clicked(c, panel, tr) },
		Menu:    func() []desktop.MenuItem { return TrayMenu(app, c) },
	}
	if os == core.OSLinux {
		opts.Icon = trayPNG(trayIdle, core.Untracked(app, app.Dark))
	}
	tr = desktop.NewTray(app, opts)
	app.Run(func() {
		app.Effect(func() { tr.SetTitle(trayTitle(c)) })
		if os != core.OSMacOS {
			app.Effect(func() { tr.SetTooltip(trayTooltip(locales.For(app), c)) })
		}
		if os == core.OSLinux {
			app.Effect(func() { tr.SetIcon(trayPNG(trayLookOf(c.State()), app.Dark()), false) })
		}
	})
	return tr
}

// clicked is a primary click on the icon: while idle it shows or hides the quick panel under the icon, as long as c can record (mayRecord); otherwise it toggles, as the shortcut does.
func clicked(c *Controller, panel *QuickPanel, tr *desktop.Tray) {
	if c.state.GetUntracked() != StateIdle {
		c.Toggle()
		return
	}
	if !c.mayRecord() {
		return
	}
	anchor, _ := tr.ClickBounds()
	panel.Toggle(anchor)
}

// hasBackends reports whether c has the backends a recording needs.
func (c *Controller) hasBackends() bool {
	return c.deps.Recorder != nil && c.deps.Media != nil && c.deps.Output != nil
}

// canRecord reports whether c has what a recording needs: the backends, and a video encoder unless the recorder reported none.
func (c *Controller) canRecord() bool {
	return c.hasBackends() && !c.noEncoder.GetUntracked()
}

// mayRecord is canRecord, telling the user when what is missing is the video encoder, so a record action says why it does nothing instead of failing after the selection and countdown.
func (c *Controller) mayRecord() bool {
	if c.canRecord() {
		return true
	}
	if c.hasBackends() {
		c.ShowError(errors.New(locales.ErrorNoEncoder(c.cx)))
	}
	return false
}

// pressed is a press of the shortcut: Controller.Toggle, which starts selecting a region when idle, except that it starts nothing when c cannot record (mayRecord).
func pressed(c *Controller) {
	if c.state.GetUntracked() == StateIdle && !c.mayRecord() {
		return
	}
	c.Toggle()
}

// trayTooltip is the icon's tooltip where no title shows beside it, in tr's language: the app's name, and what is in progress with the countdown's seconds, the recording's time or the export's progress.
func trayTooltip(tr locales.Messages, c *Controller) string {
	switch c.State() {
	case StateCountdown:
		return tr.TrayTooltipCountdown(c.CountdownLeft())
	case StateStarting:
		return tr.TrayTooltipStarting()
	case StateRecording:
		return tr.TrayTooltipRecording(Clock(c.Stats().Duration))
	case StateStopping:
		return tr.TrayTooltipStopping()
	case StateExporting:
		if c.ProgressMeasured() {
			// Whole percents, rounded down, so 100% shows only once the export is done.
			return tr.TrayTooltipExportingPercent(math.Floor(c.Progress()*100) / 100)
		}
		return tr.TrayTooltipExporting()
	}
	return tr.AppName()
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

// trayIcon draws the icon for c's state: the brand mark in the menu bar's text color, its dot red while a recording starts, runs or stops, and a progress ring while exporting.
func trayIcon(cx *core.Scope, c *Controller) core.Node {
	return localized(func(cx *core.Scope) core.Node { return trayIconView(cx, c) })
}

// trayIconView is trayIcon in the language the app shows.
func trayIconView(cx *core.Scope, c *Controller) core.Node {
	tr := locales.For(cx)
	ink := func() core.Color {
		if cx.Dark() {
			return card
		}
		return core.RGB(0x000000)
	}
	busy := func() bool { s := c.State(); return s == StateStarting || s == StateRecording || s == StateStopping }
	return core.View{Class: "flex-1 items-center justify-center", Children: []core.Node{
		core.Show{
			When: busy,
			Then: func(cx *core.Scope) core.Node {
				return core.View{TestID: "tray-recording", Label: tr.TrayStopRecording(), Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						dot := rec
						if cx.Dark() {
							dot = recOnDark
						}
						return BrandMark(16, ink(), dot)
					}),
				}}
			},
			Else: func(cx *core.Scope) core.Node {
				return core.Show{
					When: func() bool { return c.State() == StateExporting },
					Then: func(cx *core.Scope) core.Node {
						return nsui.ProgressRing{TestID: "tray-exporting", Label: tr.TrayExporting(), Size: 16, LineWidth: 2, Tint: ink,
							Value: func() float32 { return float32(c.Progress() * 100) }}
					},
					Else: func(cx *core.Scope) core.Node {
						return core.View{TestID: "tray-idle", Label: tr.AppName(), Children: []core.Node{
							core.Dynamic(func(cx *core.Scope) core.Node { return BrandMark(16, ink(), ink()) }),
						}}
					},
				}
			},
		},
	}}
}

// TrayMenu is the icon's menu for c's state: Stop, Restart, Discard and Cancel while recording; Cancel while selecting, counting down or starting; else the record actions and the recording whose editor was closed unsaved. The settings and Quit end every menu but the recording's. The format and the recent recordings are in the settings and the quick panel.
func TrayMenu(app *core.Scope, c *Controller) []desktop.MenuItem {
	tr := locales.For(app)
	tail := []desktop.MenuItem{
		{Separator: true},
		{Label: tr.MenuSettings(), OnSelect: c.OpenSettings},
		{Label: tr.MenuQuit(), Role: desktop.MenuQuit},
	}
	state := c.state.GetUntracked()
	switch state {
	case StateRecording:
		return []desktop.MenuItem{
			{Label: tr.MenuStop(), OnSelect: c.Stop},
			{Label: tr.MenuRestart(), OnSelect: c.Restart},
			{Label: tr.MenuDiscard(), OnSelect: c.DiscardRecording},
			{Label: tr.Cancel(), OnSelect: c.Cancel},
		}
	case StateSelecting, StateCountdown, StateStarting:
		return append([]desktop.MenuItem{{Label: tr.Cancel(), OnSelect: c.Cancel}}, tail...)
	}
	// Without an encoder the record items stay enabled, so choosing one says why nothing can be recorded (mayRecord).
	idle := state == StateIdle && c.hasBackends()
	var items []desktop.MenuItem
	// Only the kinds of target that can be chosen here are offered (Controller.CanChoose).
	for _, k := range []struct {
		label string
		kind  recorder.TargetKind
	}{{tr.MenuRecordRegion(), recorder.TargetRegion}, {tr.MenuRecordScreen(), recorder.TargetDisplay}, {tr.MenuRecordWindow(), recorder.TargetWindow}} {
		if c.CanChoose(k.kind) {
			items = append(items, desktop.MenuItem{Label: k.label, Disabled: !idle, OnSelect: func() { c.StartSelect(k.kind) }})
		}
	}
	if master := c.master.GetUntracked(); state == StateIdle && master != "" {
		items = append(items, desktop.MenuItem{Label: tr.MenuOpenLast(), OnSelect: func() { c.OpenEditor(master) }})
	}
	return append(items, tail...)
}
