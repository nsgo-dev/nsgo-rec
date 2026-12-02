package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
)

// shipsFFmpeg reports whether Reel's build for os ships FFmpeg's libraries, through nsgo-media, as its Windows and Linux builds do; macOS records and encodes with the system's frameworks.
func shipsFFmpeg(os core.OS) bool { return os == core.OSWindows || os == core.OSLinux }

// noticesText is what the acknowledgements window shows for os, in tr's language: the FFmpeg statement where Reel ships FFmpeg, which the LGPL 2.1 asks the app's about box to make (nsgo-media's docs/ffmpeg.md), then the notices nsgo build collected (core.ThirdPartyNotices), bundled, which stay in the words of their licenses.
func noticesText(tr locales.Messages, os core.OS, bundled string) string {
	var parts []string
	if shipsFFmpeg(os) {
		parts = append(parts, tr.NoticesFFmpeg())
	}
	if b := strings.TrimSpace(bundled); b != "" {
		parts = append(parts, b)
	} else {
		parts = append(parts, tr.NoticesNone())
	}
	return strings.Join(parts, "\n\n")
}

// OpenNotices opens the acknowledgements window under app, or brings it to the front: the licenses of the software Reel is built with and ships, as the settings window's About section offers.
func OpenNotices(app *core.Scope) *desktop.Window {
	return desktop.OpenWindow(app, desktop.WindowOptions{Title: locales.SettingsNotices(app), Key: "notices", Width: 640, Height: 560, ExcludeFromCapture: excludeFromCapture,
		Constraints: core.WindowConstraints{MinWidth: 420, MinHeight: 320}},
		func(cx *core.Scope) core.Node { return localized(noticesView) })
}

// noticesView is the acknowledgements window's content in the language the app shows.
func noticesView(cx *core.Scope) core.Node {
	desktop.SetTitle(cx, locales.SettingsNotices(cx))
	text := noticesText(locales.For(cx), core.Untracked(cx, cx.Env().OS), core.ThirdPartyNotices())
	return core.Scroll{TestID: "notices", Style: core.Style{FlexGrow: 1, Background: card}, Children: []core.Node{
		core.Text{TestID: "notices-text", Content: text, Style: core.Style{Margin: core.All(20), Color: ink, FontFamily: mono, FontSize: 12, LineHeightMultiple: 1.4}},
	}}
}
