// Command Reel is a menu bar screen recorder: it records a region, a display or a window to MP4, trims it and saves it as MP4 or GIF.
package main

import (
	"context"
	"errors"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/gif/export"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/output"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/ui"
)

// main runs Reel on this platform's recorder and media reader, with no Dock icon.
func main() {
	nsgo.Run(App(ui.Deps{Recorder: recorder.New(), Media: media.New()}), nsgo.HideDock())
}

// App returns the app's function: the menu bar icon, the global shortcut and the views over a ui.Controller working with deps. A nil deps.Output becomes an output.Output in the app's cache directory and a nil deps.GIF the pure Go exporter; the app records only when it has a Recorder, a Media and an Output.
func App(deps ui.Deps) func(app *core.Scope) {
	return func(app *core.Scope) { start(app, deps) }
}

// start opens the app in its scope and returns its Controller. The app runs until the user quits from the menu, whatever windows close.
func start(app *core.Scope, deps ui.Deps) *ui.Controller {
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
	if deps.GIF == nil {
		deps.GIF = writeGIF
	}
	// output.New also deletes the files earlier runs left in the cache more than output.StaleAge (24 hours) ago. Without an Output the tray offers no recording, and the error says why once the views are wired.
	var outErr error
	if deps.Output == nil {
		out, err := output.New(app)
		if err == nil {
			deps.Output = out
		}
		outErr = err
	}
	c := ui.NewController(app, deps)
	overlay := ui.NewOverlay(app, c)
	editor := ui.NewEditorWindow(app, c)
	hotKey := ui.RegisterHotKey(app, c)
	// The HUD opens its panels itself as the Controller's state changes; nothing else calls it.
	hud := ui.NewHUD(app, c)
	_ = hud
	c.Views = ui.Views{
		OpenOverlay:    overlay.Open,
		CloseOverlay:   overlay.Close,
		OpenEditor:     editor.Open,
		CloseEditor:    editor.Close,
		OpenPermission: func() { ui.OpenPermission(app, c) },
		OpenOnboarding: func(step int) { ui.OpenOnboarding(app, c, step) },
		OpenSettings:   ui.NewSettingsWindow(app, c, hotKey.State, hotKey.Pause).Open,
		ShowError:      func(msg string) { showError(app, c, msg) },
	}
	ui.NewTray(app, c)
	if outErr != nil {
		c.ShowError(errors.New(locales.ErrorStorage(app, outErr.Error())))
	}
	c.Start()
	return c
}

// writeGIF is the ui.GIFEncoder: export.WriteFile at the frame rate, size and view the editor asks for.
func writeGIF(ctx context.Context, m media.Media, master string, r media.Range, fps, scale int, view media.View, out string, progress func(float64)) error {
	return export.WriteFile(ctx, m, master, r, export.Options{FPS: fps, Scale: scale, View: view}, out, progress)
}

// showError tells the user msg in an alert owned by the app's scope, so it outlives the view that failed, and clears the Controller's error once dismissed unless a newer one replaced it.
func showError(app *core.Scope, c *ui.Controller, msg string) {
	app.Run(func() {
		base.ShowAlertDialog(app, base.AlertDialog{Title: locales.AppName(app), Description: msg, Actions: []core.AlertAction{{Label: locales.ErrorOK(app)}}}, func(string) {
			if c.Error() == msg {
				c.DismissError()
			}
		})
	})
}
