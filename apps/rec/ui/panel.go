package ui

import "github.com/nsgo-dev/nsgo/core"

// QuickPanel is the menu bar icon's panel: the mode (region, window or screen), the region's aspect ratio, the countdown and the record button, with the recordings saved last.
type QuickPanel struct {
	app *core.Scope
	c   *Controller
}

// NewQuickPanel returns the quick panel of c, opening in app, the app's scope.
func NewQuickPanel(app *core.Scope, c *Controller) *QuickPanel {
	return &QuickPanel{app: app, c: c}
}

// Toggle shows the panel under anchor, the menu bar icon's screen rectangle as desktop.Tray.ClickBounds reports it, or hides it when it shows. A zero anchor, where the system reports no rectangle, places it at the top right of the main display.
func (p *QuickPanel) Toggle(anchor core.Bounds) {}
