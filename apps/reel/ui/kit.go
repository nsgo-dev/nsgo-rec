package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// The kit: the design's shared controls, built on the tokens in theme.go. Every interactive control has a role and a label for assistive technology, a hit area of 44 points where the design allows, and a 2-point accent focus ring.

// minHit is the smallest hit area a control gets, in points.
const minHit core.Points = 44

// focusRing is the keyboard focus's look: a 2-point accent line 2 points outside the control.
func focusRing() *core.Style {
	return &core.Style{OutlineWidth: 2, OutlineOffset: 2, OutlineColor: accent}
}

// hoverShade is the inset tint that darkens a control the pointer is over, over its background.
func hoverShade() core.BoxShadow { return core.BoxShadow{Inset: true, Spread: 999, Color: hoverTint} }

// pressScale is a pressed control's look: scaled to 97%.
func pressScale() *core.Style { return &core.Style{Transform: core.Transform{Scale: 0.97}} }

// controlTransition animates hover and press feedback over micro, or not at all under reduced motion.
func controlTransition(cx *core.Scope) core.Transition {
	t := transition(cx, micro)
	if t.Duration != 0 {
		t.Easing = core.EaseOut
		t.Properties = core.TransitionTransform | core.TransitionBackground | core.TransitionShadow
	}
	return t
}

// hitSlop is how far outside a control of size w×h presses count, so that it takes a minHit square.
func hitSlop(w, h core.Points) core.Edges {
	x, y := max(0, (minHit-w)/2), max(0, (minHit-h)/2)
	return core.Edges{Top: y, Bottom: y, Left: x, Right: x}
}

// ---- Button ----

// BtnKind is a Button's look.
type BtnKind int

const (
	// btnRec is the record button: red, with a white dot when it has no icon, and a red glow.
	btnRec BtnKind = iota
	// btnAccent is the primary action.
	btnAccent
	// btnInk is a dark button.
	btnInk
	// btnSecondary is white with a border.
	btnSecondary
	// btnGhost has no fill until the pointer is over it.
	btnGhost
	// btnQuiet is a btnGhost in muted text at 12 points, for a footer's action.
	btnQuiet
)

// BtnSpec describes a Button.
type BtnSpec struct {
	TestID string
	// Text is the button's title, and its label for assistive technology.
	Text string
	// Icon leads the title; nil is none, which a btnRec button replaces with its dot.
	Icon *core.SVG
	Kind BtnKind
	// Height is 56, 52, 44 or 36 points; 0 is 44.
	Height core.Points
	// Chip is a shortcut shown after the title in a KeyChip, "" for none.
	Chip string
	// Hint is a shortcut shown after the title as plain monospaced text, without a chip's background, "" for none.
	Hint    string
	OnPress func()
	// Disabled greys the button out and stops presses while it returns true; nil is never.
	Disabled func() bool
}

// Button is a pill-shaped push button.
func Button(b BtnSpec) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		h := b.Height
		if h == 0 {
			h = 44
		}
		size, padX := core.Points(14), core.Points(18)
		switch {
		case h >= 56:
			size, padX = 16, 24
		case h >= 52:
			size, padX = 15, 22
		case h <= 36:
			size, padX = 13, 14
		}
		bg, fg := card, ink
		var shadows []core.BoxShadow
		hover := &core.Style{Shadows: []core.BoxShadow{hoverShade()}}
		active := pressScale()
		style := core.Style{}
		switch b.Kind {
		case btnRec:
			bg, fg, shadows = rec, card, shadowRecCTA()
			hover.Shadows = append([]core.BoxShadow{hoverShade()}, shadows...)
		case btnAccent:
			bg, fg, shadows = accent, card, shadowAccentCTA()
			hover = &core.Style{Background: accentHover, Shadows: shadows}
			active.Background = accentPressed
		case btnInk:
			bg, fg = ink, card
		case btnSecondary:
			style.BorderWidth, style.BorderColor = 1, border
		case btnGhost:
			bg, fg = core.Transparent, accent
		case btnQuiet:
			bg, fg, size, padX = core.Transparent, muted, 12, 10
		}
		style.Direction = core.Row
		style.AlignItems = core.AlignCenter
		style.JustifyContent = core.JustifyCenter
		style.Gap = 8
		style.Height = core.Pt(h)
		style.MinWidth = core.Pt(h)
		style.Padding = core.Symmetric(0, padX)
		style.CornerRadius = pill(h)
		style.Background = bg
		style.Shadows = shadows
		style.Color = fg
		style.FontFamily = sans
		style.FontSize = size
		style.FontWeight = core.FontWeightSemibold
		style.Transition = controlTransition(cx)
		style.Hover = hover
		style.Active = active
		style.FocusVisible = focusRing()
		style.Disabled = &core.Style{Background: border, Color: faint, Shadows: []core.BoxShadow{}}
		var children []core.Node
		switch {
		case b.Icon != nil:
			children = append(children, core.Icon{SVG: b.Icon, Style: core.Style{Width: core.Pt(size + 4), Height: core.Pt(size + 4)}})
		case b.Kind == btnRec:
			children = append(children, core.View{Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 6, Background: card}})
		}
		children = append(children, core.Text{Content: b.Text})
		if b.Chip != "" {
			children = append(children, KeyChip(b.Chip, b.Kind == btnRec || b.Kind == btnAccent || b.Kind == btnInk))
		}
		if b.Hint != "" {
			hint := muted
			if b.Kind == btnRec || b.Kind == btnAccent || b.Kind == btnInk {
				hint = toggleOff
			}
			children = append(children, core.Text{Content: b.Hint, Style: core.Style{Color: hint, FontFamily: mono, FontSize: 11, FontWeight: core.FontWeightMedium}})
		}
		return core.View{TestID: b.TestID, Role: core.RoleButton, Label: b.Text, Disabled: b.Disabled, Style: style,
			HitSlop: hitSlop(h, h), OnPress: func(core.PressEvent) { call(b.OnPress) }, Children: children}
	})
}

// ---- Icon button ----

// Tone is an IconBtn's colors.
type Tone int

const (
	// toneNeutral is a plain icon that tints on hover.
	toneNeutral Tone = iota
	// toneOn is a toggle that is on: accent on accentSoft.
	toneOn
	// toneWarn is something that needs attention, as a muted microphone.
	toneWarn
	// toneRec is the red stop button.
	toneRec
)

// IconBtn is a round button showing icon alone, size points wide (36, 40 or 44), named label for assistive technology and showing tooltip, "" for none, when the pointer rests on it.
func IconBtn(testID, label, tooltip string, icon *core.SVG, size core.Points, tone Tone, onPress func()) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		bg, fg := core.Transparent, text2
		switch tone {
		case toneOn:
			bg, fg = accentSoft, accent
		case toneWarn:
			bg, fg = warnBg, warnFg
		case toneRec:
			bg, fg = rec, card
		}
		var tip core.Node
		if tooltip != "" {
			tip = Tooltip(tooltip)
		}
		glyph := size * 0.45
		return core.View{TestID: testID, Role: core.RoleButton, Label: label, Tooltip: tip, HitSlop: hitSlop(size, size),
			Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: pill(size), Background: bg, Color: fg,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
				Transition: controlTransition(cx), Hover: &core.Style{Shadows: []core.BoxShadow{hoverShade()}}, Active: pressScale(), FocusVisible: focusRing()},
			OnPress:  func(core.PressEvent) { call(onPress) },
			Children: []core.Node{core.Icon{SVG: icon, Style: core.Style{Width: core.Pt(glyph), Height: core.Pt(glyph)}}}}
	})
}

// Tooltip is a View's Tooltip: text on ink in a small rounded box.
func Tooltip(text string) core.Node {
	return core.View{Style: core.Style{Padding: core.Symmetric(4, 8), CornerRadius: radiusXS, Background: ink}, Children: []core.Node{
		core.Text{Content: text, Style: core.Style{Color: card, FontFamily: sans, FontSize: 12, FontWeight: core.FontWeightMedium}},
	}}
}

// ---- Switch ----

// Switch is an on/off control, a 36×20 track with a sliding knob in a 44-point hit area, showing value and asking onChange for the other.
func Switch(testID, label string, value func() bool, onChange func(bool)) core.Node {
	return SwitchWhen(testID, label, value, onChange, nil)
}

// SwitchWhen is a Switch greyed out and deaf to presses while disabled returns true; nil is never.
func SwitchWhen(testID, label string, value func() bool, onChange func(bool), disabled func() bool) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		move := transition(cx, micro)
		knob := core.View{StyleFunc: func() core.Style {
			s := core.Style{Width: core.Pt(16), Height: core.Pt(16), CornerRadius: 8, Background: card, Shadows: shadowKnob(), Transition: move}
			if value() {
				s.Transform.TranslateX = 16
			}
			return s
		}}
		trackView := core.View{Children: []core.Node{knob}, StyleFunc: func() core.Style {
			s := core.Style{Width: core.Pt(36), Height: core.Pt(20), CornerRadius: 10, Padding: core.All(2), Background: toggleOff, Transition: move}
			if value() {
				s.Background = accent
			}
			return s
		}}
		return core.View{TestID: testID, Role: core.RoleSwitch, Label: label, Checked: value, Disabled: disabled,
			Style: core.Style{Width: core.Pt(minHit), Height: core.Pt(minHit), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
				CornerRadius: radiusS, FocusVisible: focusRing(), Disabled: &core.Style{Opacity: core.Alpha(0.4)}},
			OnPress:  func(core.PressEvent) { onChange(!value()) },
			Children: []core.Node{trackView}}
	})
}

// ---- Segmented control ----

// Option is a choice of a Segmented control: Value, shown as Label.
type Option[T comparable] struct {
	Value  T
	Label  string
	TestID string
}

// Segmented is a row of mutually exclusive choices on a track, the chosen one raised in white, 34 points high; it shows value and asks onChange for a choice pressed.
func Segmented[T comparable](testID, label string, options []Option[T], value func() T, onChange func(T)) core.Node {
	return segmented(34, testID, label, options, value, onChange)
}

// ToolbarSegmented is Segmented 32 points high, for a floating toolbar.
func ToolbarSegmented[T comparable](testID, label string, options []Option[T], value func() T, onChange func(T)) core.Node {
	return segmented(32, testID, label, options, value, onChange)
}

func segmented[T comparable](h core.Points, testID, label string, options []Option[T], value func() T, onChange func(T)) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		move := controlTransition(cx)
		segs := make([]core.Node, len(options))
		for i, o := range options {
			on := func() bool { return value() == o.Value }
			segs[i] = core.View{TestID: o.TestID, Role: core.RoleRadio, Label: o.Label, Checked: on, Selected: on,
				OnPress: func(core.PressEvent) {
					if !on() {
						onChange(o.Value)
					}
				},
				StyleFunc: func() core.Style {
					s := core.Style{Height: core.Pt(h), MinWidth: core.Pt(minHit), Padding: core.Symmetric(0, 12), CornerRadius: pill(h),
						AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexGrow: 1,
						Color: text2, FontFamily: sans, FontSize: 13, FontWeight: core.FontWeightMedium, Transition: move, FocusVisible: focusRing(),
						Hover: &core.Style{Color: ink}}
					if on() {
						s.Background, s.Color, s.Shadows = card, ink, shadowSegment()
					}
					return s
				},
				Children: []core.Node{core.Text{Content: o.Label}}}
		}
		return core.View{TestID: testID, Role: core.RoleRadioGroup, Label: label,
			Style:    core.Style{Direction: core.Row, Padding: core.All(3), Gap: 2, CornerRadius: radiusL, Background: track},
			Children: segs}
	})
}

// ---- Small pieces ----

// HintPill is a pill of hints, such as the keys the selection takes, separated by "|" in toggleOff.
func HintPill(children ...core.Node) core.Node {
	parts := make([]core.Node, 0, 2*len(children))
	for i, c := range children {
		if i > 0 {
			parts = append(parts, core.Text{Content: "|", Style: core.Style{Color: toggleOff}})
		}
		parts = append(parts, c)
	}
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(36), Padding: core.Symmetric(0, 14),
			CornerRadius: radiusM, Background: core.RGBA(0xFFFFFF, 0.96), BorderWidth: 1, BorderColor: border,
			Color: text2, FontFamily: sans, FontSize: 13, FontWeight: core.FontWeightMedium},
		Children: parts}
}

// KeyChip shows a key or shortcut in monospace on a small chip; onDark lightens it for a red or dark background.
func KeyChip(text string, onDark bool) core.Node {
	bg, fg := line, text2
	if onDark {
		bg, fg = core.RGBA(0xFFFFFF, 0.2), card
	}
	return core.View{Style: core.Style{Padding: core.Symmetric(3, 8), CornerRadius: radiusXS, Background: bg, FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Text{Content: text, Style: core.Style{Color: fg, FontFamily: mono, FontSize: 12, FontWeight: core.FontWeightSemibold}},
	}}
}

// ShortcutText shows a shortcut in NSGo's key syntax as the platform cx runs on writes it (core.KeyLabel): "⇧⌘6" with Apple's keys, modifiers in Control, Option, Shift, Command order, and "Ctrl+Shift+6" elsewhere.
func ShortcutText(cx *core.Scope, key string) string {
	// core.KeyLabel splits the key at every "+", so a shortcut of the "+" key itself ("mod++") loses it; its modifiers are labelled over a stand-in key, which is then replaced by "+".
	if mods, ok := strings.CutSuffix(key, "++"); ok {
		label := cx.KeyLabel(mods + "+x")
		return strings.TrimSuffix(label, "X") + "+"
	}
	return cx.KeyLabel(key)
}

// splitKey splits a shortcut at its "+" signs, keeping a "+" key itself: "mod++" is "mod" and "+".
func splitKey(key string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(key); i++ {
		if key[i] == '+' && i > start {
			parts = append(parts, key[start:i])
			start = i + 1
		}
	}
	return append(parts, key[start:])
}

// Toast is a notice: a check, text and, when action is not "", a button running onAction. It announces itself to screen readers.
func Toast(text, action string, onAction func()) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		children := []core.Node{
			core.View{Style: core.Style{Width: core.Pt(20), Height: core.Pt(20), CornerRadius: 10, Background: accentSoft, Color: accent,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink},
				Children: []core.Node{core.Icon{SVG: lucide.Check(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}}}},
			core.Text{TestID: "toast-text", Content: text, Style: core.Style{Color: ink, FontSize: 13, FontWeight: core.FontWeightMedium, FlexShrink: core.Shrink(1)}},
		}
		if action != "" {
			children = append(children, core.View{TestID: "toast-action", Role: core.RoleButton, Label: action, HitSlop: hitSlop(0, 30),
				Style: core.Style{Height: core.Pt(30), Padding: core.Symmetric(0, 14), CornerRadius: 17, Background: line, Color: accent,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FontWeight: core.FontWeightSemibold, FontSize: 13,
					Transition: controlTransition(cx), Hover: &core.Style{Shadows: []core.BoxShadow{hoverShade()}}, Active: pressScale(), FocusVisible: focusRing()},
				OnPress:  func(core.PressEvent) { call(onAction) },
				Children: []core.Node{core.Text{Content: action}}})
		}
		return core.View{TestID: "toast", Role: core.RoleStatus,
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(minHit), Padding: core.Edges{Top: 7, Bottom: 7, Left: 12, Right: 8},
				CornerRadius: radiusL, Background: surface, BorderWidth: 1, BorderColor: border, Shadows: shadowToast(), FontFamily: sans},
			Children: children}
	})
}

// FloatingSurface is a floating bar or card: hudFill with a border and shadowBar, rounded by radius, inside shadowInset of room on every side, so that a transparent panel sized to it shows the whole shadow.
func FloatingSurface(radius core.Points, children ...core.Node) core.Node {
	return core.View{Style: core.Style{Padding: core.All(shadowInset)}, Children: []core.Node{
		core.View{Style: core.Style{CornerRadius: radius, Background: hudFill, BorderWidth: 1, BorderColor: border, Shadows: shadowBar(), FontFamily: sans, Color: ink},
			Children: children},
	}}
}

// RecDot is the recording dot, size points wide: recDot beating while recording, or amber and still while isPaused returns true; nil is never paused.
//
// The beat is NSGo's KeyframesPulse, which fades to half opacity, as NSGo offers no custom keyframe stops for the design's own pulse (https://github.com/nsgo-dev/nsgo/issues/2873).
func RecDot(size core.Points, isPaused func() bool) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		reduce := cx.Env().ReduceMotion()
		return core.View{StyleFunc: func() core.Style {
			s := core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: pill(size), Background: recDot, FlexShrink: core.NoShrink}
			if isPaused != nil && isPaused() {
				s.Background = paused
				return s
			}
			if !reduce {
				s.Animation = core.KeyframeAnimation{Keyframes: core.KeyframesPulse, Duration: pulse}
			}
			return s
		}}
	})
}

// Divider is a 1-point line in the line color, length points long (0 stretches it), vertical or horizontal.
func Divider(vertical bool, length core.Points) core.Node {
	s := core.Style{Background: line, FlexShrink: core.NoShrink}
	l := core.Pt(length)
	if length == 0 {
		l = core.Length{}
		s.AlignSelf = core.AlignStretch
	}
	if vertical {
		s.Width, s.Height = core.Pt(1), l
	} else {
		s.Width, s.Height = l, core.Pt(1)
	}
	return core.View{Style: s}
}

// ---- Glyphs ----

// playGlyph is a filled play triangle in the text color, nudged right of center as the eye expects; lucide's Play is an outline.
func playGlyph() *core.SVG {
	return core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M7 4.2v15.6a1 1 0 0 0 1.52.85l12.5-7.8a1 1 0 0 0 0-1.7L8.52 3.35A1 1 0 0 0 7 4.2z" fill="currentColor"/></svg>`))
}

// pauseGlyph is two filled bars in the text color; lucide's Pause is an outline.
func pauseGlyph() *core.SVG {
	return core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="5" y="4" width="5" height="16" rx="1.5" fill="currentColor"/><rect x="14" y="4" width="5" height="16" rx="1.5" fill="currentColor"/></svg>`))
}
