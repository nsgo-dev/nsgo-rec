package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// OpenPermission opens the onboarding of c at its Screen Recording step, or brings it to the front there; it is what Views.OpenPermission does when a recording finds Rec without the permission. The step guides the user to System Settings with desktop.GuidePermission, notices the permission once macOS reports it, and offers to restart Rec, as macOS gives the permission to a running app only once it starts again.
func OpenPermission(app *core.Scope, c *Controller) *desktop.Window {
	return OpenOnboarding(app, c, 1)
}
