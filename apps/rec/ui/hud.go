package ui

import "github.com/nsgo-dev/nsgo/core"

// HUD is the floating recording bar: the elapsed time, a stop button and the recording's controls, shown while a recording runs whether or not the menu bar shows Rec's icon.
type HUD struct {
	app *core.Scope
	c   *Controller
}

// NewHUD returns the recording HUD of c, whose panels open in app, the app's scope, as the Controller's state asks.
func NewHUD(app *core.Scope, c *Controller) *HUD {
	return &HUD{app: app, c: c}
}
