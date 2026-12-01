// Command Rec is a menu bar screen recorder: it records a region, a display or a window to MP4, trims it and saves it as MP4 or GIF.
package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/ui"
)

// main runs Rec with the dependencies this build has. The capture, media, output and GIF backends join deps as their packages provide them; until then the tray offers no recording.
func main() { nsgo.Run(App(ui.Deps{}), nsgo.HideDock()) }

// App returns the app's function: a menu bar icon driving a ui.Controller over deps. It records only when deps has a Recorder, a Media and an Output.
func App(deps ui.Deps) func(app *core.Scope) {
	return func(app *core.Scope) { start(app, deps) }
}

// start opens the app in its scope and returns its Controller.
func start(app *core.Scope, deps ui.Deps) *ui.Controller {
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
	c := ui.NewController(app, deps)
	canRecord := deps.Recorder != nil && deps.Media != nil && deps.Output != nil
	desktop.NewTray(app, desktop.TrayOptions{
		Title:   "Rec",
		Tooltip: "Rec",
		OnClick: func() {
			if canRecord {
				c.Toggle()
			}
		},
		Menu: func() []desktop.MenuItem { return trayMenu(c, canRecord) },
	})
	return c
}

// trayMenu is the tray icon's menu for the Controller's state.
func trayMenu(c *ui.Controller, canRecord bool) []desktop.MenuItem {
	if c.State() == ui.StateRecording {
		return []desktop.MenuItem{
			{Label: "Stop", OnSelect: c.Stop},
			{Label: "Restart", OnSelect: c.Restart},
			{Label: "Cancel", OnSelect: c.Cancel},
		}
	}
	idle := canRecord && c.State() == ui.StateIdle
	record := func(kind recorder.TargetKind) func() { return func() { c.StartSelect(kind) } }
	return []desktop.MenuItem{
		{Label: "Record Region", Disabled: !idle, OnSelect: record(recorder.TargetRegion)},
		{Label: "Record Screen", Disabled: !idle, OnSelect: record(recorder.TargetDisplay)},
		{Label: "Record Window", Disabled: !idle, OnSelect: record(recorder.TargetWindow)},
		{Separator: true},
		{Label: "Settings…", OnSelect: c.OpenSettings},
		{Label: "Quit Rec", Role: desktop.MenuQuit},
	}
}
