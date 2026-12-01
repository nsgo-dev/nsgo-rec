package ui

import (
	"testing"

	// The blank import links NSGo's platform test host, so that nsgo test -target macos runs this package's tests in real windows and saves their screenshots; without it the tool runs them headless.
	_ "github.com/nsgo-dev/nsgo"
)

// captureShots lets the windows and panels t opens show in its screenshots: Rec keeps them out of captures, which leaves a -target screenshot of them blank. The app itself always excludes them.
func captureShots(t *testing.T) {
	excludeFromCapture = false
	t.Cleanup(func() { excludeFromCapture = true })
}
