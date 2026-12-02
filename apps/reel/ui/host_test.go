package ui

import (
	"testing"

	// The blank import links NSGo's platform test host, so that nsgo test -target macos runs this package's tests in real windows and saves their screenshots; without it the tool runs them headless, and says nothing (https://github.com/nsgo-dev/nsgo/issues/2878).
	_ "github.com/nsgo-dev/nsgo"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
)

// en says Reel's words in English, the language the tests run in, for the tests that look for them.
var en = locales.In("en")

// captureShots lets the windows and panels t opens show in its screenshots: Reel keeps them out of captures, which leaves a -target screenshot of them blank (https://github.com/nsgo-dev/nsgo/issues/2879). The app itself always excludes them.
func captureShots(t *testing.T) {
	excludeFromCapture = false
	t.Cleanup(func() { excludeFromCapture = true })
}
