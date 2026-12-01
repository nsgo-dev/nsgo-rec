package ui

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// The design's tokens: Reel's palette, radii, shadows, motion and fonts. Reel's windows and floating views use the light palette in both appearances, as the design defines no dark one; only the menu bar icon follows the menu bar's appearance.

// ---- Colors ----

var (
	// ink is body text and dark buttons; text2 secondary text on controls, muted secondary text, faint hints.
	ink   = core.RGB(0x0A1418)
	text2 = core.RGB(0x3E5058)
	muted = core.RGB(0x5B6B73)
	faint = core.RGB(0x7A8A92)

	// accent is the primary color: selection, a switch that is on, the primary button and the focus ring.
	accent        = core.RGB(0x0B5E73)
	accentHover   = core.RGB(0x0E6F87)
	accentPressed = core.RGB(0x094C5E)
	// accentSoft is a selected background and a secondary round button's; accentTint a light highlight.
	accentSoft = core.RGB(0xEAF6F6)
	accentTint = core.RGB(0xD5EEF0)

	// rec is only recording, stopping and danger; recDot the record dot, recOnDark the dot on dark surfaces.
	rec       = core.RGB(0xE11D48)
	recDot    = core.RGB(0xF43F5E)
	recOnDark = core.RGB(0xFB7185)
	// paused is a paused recording's dot.
	paused = core.RGB(0xF5A524)

	// surface is a panel's background, card a card's.
	surface = core.RGB(0xF6FBFB)
	card    = core.RGB(0xFFFFFF)
	// line is dividers and card borders, border strokes and disabled buttons.
	line   = core.RGB(0xE3ECEE)
	border = core.RGB(0xDCE7EA)
	// track is a segmented control's track, toggleOff a switch's that is off.
	track     = core.RGB(0xEEF4F5)
	toggleOff = core.RGB(0xC5D3D7)

	// warnBg and warnFg are a warning's background and text; ok and okDot success.
	warnBg = core.RGB(0xFFF4E6)
	warnFg = core.RGB(0xB86A1E)
	ok     = core.RGB(0x047857)
	okDot  = core.RGB(0x10B981)

	// scrim covers what is behind a panel, dim the screen outside a selection.
	scrim = core.RGBA(0x0A2832, 0.28)
	dim   = core.RGBA(0x0A2832, 0.42)
	// hudFill is a floating bar's, card's or panel's fill, opaque enough to read over any screen; hoverTint darkens what the pointer is over. The design blurs the desktop behind these surfaces with a material, which a transparent panel cannot do around a rounded view, so they use this near-solid fill (https://github.com/nsgo-dev/nsgo/issues/2862).
	hudFill   = core.RGBA(0xFFFFFF, 0.97)
	hoverTint = core.RGBA(0x0A2832, 0.05)

	// recordingRed is rec under the name the tray and the overlay used before the design's tokens.
	recordingRed = rec
)

// ---- Radii ----

// The design's corner radii; a pill's is half its height (pill).
const (
	radiusXS core.Points = 6
	radiusS  core.Points = 12
	radiusM  core.Points = 18
	radiusL  core.Points = 20
	radiusXL core.Points = 24
	radius2X core.Points = 28
)

// pill returns the corner radius that rounds a view of height h into a pill.
func pill(h core.Points) core.Points { return h / 2 }

// ---- Shadows ----

// shadowColor is the shadows' color, ink-teal at alpha a.
func shadowColor(a float32) core.Color { return core.RGBA(0x0A2832, a) }

// shadow is one drop shadow offset y down, blurred by blur.
func shadow(y, blur core.Points, c core.Color) []core.BoxShadow {
	return []core.BoxShadow{{Offset: core.Point{Y: y}, Blur: blur, Color: c}}
}

// shadowPanel is a panel's or a window card's shadow.
func shadowPanel() []core.BoxShadow { return shadow(30, 80, shadowColor(0.16)) }

// shadowBar is a floating bar's, as the recording HUD's.
func shadowBar() []core.BoxShadow { return shadow(16, 40, shadowColor(0.14)) }

// shadowToast is a toast's.
func shadowToast() []core.BoxShadow { return shadow(12, 32, shadowColor(0.14)) }

// shadowRecCTA is the record button's red glow.
func shadowRecCTA() []core.BoxShadow { return shadow(8, 24, core.RGBA(0xE11D48, 0.35)) }

// shadowAccentCTA is the glow under a teal primary button.
func shadowAccentCTA() []core.BoxShadow { return shadow(10, 24, core.RGBA(0x0B5E73, 0.28)) }

// shadowKnob is a switch's knob's.
func shadowKnob() []core.BoxShadow { return shadow(1, 3, shadowColor(0.3)) }

// shadowSegment is a selected segment's.
func shadowSegment() []core.BoxShadow { return shadow(1, 3, shadowColor(0.15)) }

// shadowInset is the room a transparent panel leaves around a floating surface for its shadow to show (FloatingSurface).
const shadowInset core.Points = 24

// ---- Motion ----

// easeOut is the design's panel curve, cubic-bezier(.2,.7,.2,1).
var easeOut = core.Curve{X1: 0.2, Y1: 0.7, X2: 0.2, Y2: 1}

// The design's durations: micro for hover and press, panelIn for panels and bars coming in, toastIn for toasts, pulse for a recording dot's beat.
const (
	micro   = 150 * time.Millisecond
	panelIn = 350 * time.Millisecond
	toastIn = 200 * time.Millisecond
	pulse   = 1200 * time.Millisecond
)

// transition returns a transition of d along easeOut, or none while the user asks for reduced motion.
func transition(cx *core.Scope, d time.Duration) core.Transition {
	if cx.Env().ReduceMotion() {
		return core.Transition{}
	}
	return core.Transition{Duration: d, Easing: easeOut}
}

// ---- Fonts ----

// sans is the design's text font: the system's, with PingFang SC for Chinese. mono is for timers and shortcuts.
const (
	sans = "-apple-system, PingFang SC, sans-serif"
	mono = core.FontMonospace
)
