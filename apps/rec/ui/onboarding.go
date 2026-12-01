package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// OpenOnboarding opens the first-run onboarding of c at step 0 (welcome), 1 (Screen Recording permission) or 2 (the shortcut), or brings it to the front at that step, and returns its window; it is what Views.OpenOnboarding does. Ending it calls Controller.FinishOnboarding. Until the onboarding's own window exists, step 1 is the permission window and the other steps open none.
func OpenOnboarding(app *core.Scope, c *Controller, step int) *desktop.Window {
	if step == 1 {
		return OpenPermission(app)
	}
	return nil
}
