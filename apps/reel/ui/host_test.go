package ui

import (
	"testing"

	// The blank import links NSGo's platform test host, so that nsgo test -target macos runs this package's tests in real windows and saves their screenshots; without it the tool runs them headless, and says nothing (https://github.com/nsgo-dev/nsgo/issues/2878).
	_ "github.com/nsgo-dev/nsgo"
)

// captureShots lets the windows and panels t opens show in its screenshots: Reel keeps them out of captures, which leaves a -target screenshot of them blank (https://github.com/nsgo-dev/nsgo/issues/2879). The app itself always excludes them.
func captureShots(t *testing.T) {
	excludeFromCapture = false
	t.Cleanup(func() { excludeFromCapture = true })
}
