package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// The acknowledgements window's copy.
const (
	noticesTitle = "Acknowledgements"
	// noticesFFmpeg is what the LGPL 2.1 asks the app's about box to say where Reel ships FFmpeg's libraries (nsgo-media's docs/ffmpeg.md): that it uses them, with LAME, where their source is, and that the user may replace them and reverse engineer Reel to debug that.
	noticesFFmpeg = "Reel uses libraries of the FFmpeg project (ffmpeg.org) under the GNU Lesser General Public License 2.1, with LAME linked into them under the same license, and libvpx, Opus, libxml2, Intel's libvpl (Windows) and Cisco's OpenH264 (Linux) under the BSD and MIT licenses below. The libraries ship beside Reel as shared libraries, which you may replace with versions of your own, and you may reverse engineer Reel to debug such changes. Their complete source, FFmpeg's and LAME's release archives with the patch applied to FFmpeg, is attached to every Reel release for Windows and Linux at https://github.com/nsgo-dev/nsgo-reel/releases."
	noticesNone   = "This build of Reel lists no third-party notices."
)

// shipsFFmpeg reports whether Reel's build for os ships FFmpeg's libraries, through nsgo-media, as its Windows and Linux builds do; macOS records and encodes with the system's frameworks.
func shipsFFmpeg(os core.OS) bool { return os == core.OSWindows || os == core.OSLinux }

// noticesText is what the acknowledgements window shows for os: the FFmpeg statement where Reel ships FFmpeg, then the notices nsgo build collected (core.ThirdPartyNotices), bundled.
func noticesText(os core.OS, bundled string) string {
	var parts []string
	if shipsFFmpeg(os) {
		parts = append(parts, noticesFFmpeg)
	}
	if b := strings.TrimSpace(bundled); b != "" {
		parts = append(parts, b)
	} else {
		parts = append(parts, noticesNone)
	}
	return strings.Join(parts, "\n\n")
}

// OpenNotices opens the acknowledgements window under app, or brings it to the front: the licenses of the software Reel is built with and ships, as the settings window's About section offers.
func OpenNotices(app *core.Scope) *desktop.Window {
	return desktop.OpenWindow(app, desktop.WindowOptions{Title: noticesTitle, Key: "notices", Width: 640, Height: 560, ExcludeFromCapture: excludeFromCapture,
		Constraints: core.WindowConstraints{MinWidth: 420, MinHeight: 320}},
		func(cx *core.Scope) core.Node {
			text := noticesText(core.Untracked(cx, cx.Env().OS), core.ThirdPartyNotices())
			return core.Scroll{TestID: "notices", Style: core.Style{FlexGrow: 1, Background: card}, Children: []core.Node{
				core.Text{TestID: "notices-text", Content: text, Style: core.Style{Margin: core.All(20), Color: ink, FontFamily: mono, FontSize: 12, LineHeightMultiple: 1.4}},
			}}
		})
}
