package ui

import (
	"os"
	"testing"

	// The blank import links NSGo's platform test host, so that nsgo test -target macos runs this package's tests in real windows and saves their screenshots; without it the tool runs them headless, and says nothing (https://github.com/nsgo-dev/nsgo/issues/2878).
	_ "github.com/nsgo-dev/nsgo"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
)

// en says Reel's words in English, the language the tests run in, for the tests that look for them.
var en = locales.In("en")

// shotLang is the language the screenshot tests show Reel in, from REEL_TEST_LANG, so that a translation can be reviewed in real windows; "" follows the system's. shotWords says Reel's words in it.
var (
	shotLang  = os.Getenv("REEL_TEST_LANG")
	shotWords = locales.In(shotLang)
)

// shotSettings is s in shotLang.
func shotSettings(s settings.Settings) settings.Settings {
	s.Language = shotLang
	return s
}

// shotStorage stores the default settings in shotLang as the app's.
func shotStorage(t *testing.T) map[string]string {
	t.Helper()
	data, err := settings.Encode(shotSettings(settings.Defaults()))
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{settings.Key: string(data)}
}

// captureShots lets the windows and panels t opens show in its screenshots: Reel keeps them out of captures, which leaves a -target screenshot of them blank (https://github.com/nsgo-dev/nsgo/issues/2879). The app itself always excludes them.
func captureShots(t *testing.T) {
	excludeFromCapture = false
	t.Cleanup(func() { excludeFromCapture = true })
}
