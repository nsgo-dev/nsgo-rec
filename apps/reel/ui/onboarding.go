package ui

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// The onboarding's copy, in one place for its translation.
const (
	onbTitle        = "Welcome to Reel"
	onbStepOf       = "Step %d of %d"
	onbWelcomeBody  = "Grant one permission and you're ready to record."
	onbGetStarted   = "Get started"
	onbIllustration = "Reel recording a region of a window"
	onbPermTitle    = "Allow screen recording"
	onbPermBody     = "Turn on Reel in System Settings › Privacy & Security › Screen Recording, then reopen Reel."
	onbOpenSettings = "Open System Settings"
	onbTurnedItOn   = "I've turned it on"
	onbTurnedOn     = "Turned on"
	onbRestart      = "Restart Reel"
	onbWaiting      = "Waiting for you to turn it on in System Settings…"
	onbGranted      = "Reel can record the screen"
	onbNeedsRestart = "macOS applies it once Reel reopens."
	onbMockTitle    = "Screen Recording"
	onbShortcut     = "Remember this shortcut"
	onbShortcutBody = "Press it in any app to start a region recording."
	onbNoShortcut   = "No shortcut is set."
	onbChange       = "Change shortcut"
	onbBack         = "Back"
	onbNext         = "Next"
	onbFinish       = "Finish and record"
)

// onbSteps are the stepper's labels, one per step.
var onbSteps = []string{"Welcome", "Screen Recording", "Shortcut"}

// OnboardingKey is the onboarding window's desktop.WindowOptions.Key: opening it again brings the open one to the front.
const OnboardingKey = "onboarding"

// onboardingSteps holds the step of each Controller's open onboarding window, so that opening it again moves it to the step asked for. Tests run apps on goroutines of their own, hence a sync.Map.
var onboardingSteps sync.Map // *Controller -> *core.Signal[int]

// OpenOnboarding opens the first-run onboarding of c at step 0 (welcome), 1 (Screen Recording permission) or 2 (the shortcut), or brings it to the front at that step, and returns its window; it is what Views.OpenOnboarding does. Finishing it calls Controller.FinishOnboarding(true); closing it otherwise calls FinishOnboarding(false) once Reel has the permission, so that without it the onboarding comes back next launch.
func OpenOnboarding(app *core.Scope, c *Controller, step int) *desktop.Window {
	step = min(max(step, 0), len(onbSteps)-1)
	if s, ok := onboardingSteps.Load(c); ok {
		s.(*core.Signal[int]).Set(step)
	}
	return desktop.OpenWindow(app, desktop.WindowOptions{Title: onbTitle, Key: OnboardingKey, Width: 720, Height: 680, ExcludeFromCapture: excludeFromCapture,
		Constraints: desktop.WindowConstraints{NoResize: true, NoMinimize: true, NoMaximize: true}},
		func(cx *core.Scope) core.Node {
			cur := core.NewSignal(cx, step)
			onboardingSteps.Store(c, cur)
			cx.Cleanup(func() { onboardingSteps.CompareAndDelete(c, cur) })
			return onboardingView(cx, c, cur)
		})
}

// permPhase is where the Screen Recording step is while Reel does not have the permission.
type permPhase int

const (
	// permAsk offers to open System Settings.
	permAsk permPhase = iota
	// permWaiting waits for the user to turn Reel on there.
	permWaiting
	// permRestart offers to restart Reel, as macOS gives the permission to a running app only once it starts again.
	permRestart
)

// screenPermission follows whether Reel may record the screen while the onboarding is open, asking every second until it may, and walks the user through granting it.
type screenPermission struct {
	status *core.Signal[core.PermissionStatus]
	phase  *core.Signal[permPhase]
	// guide opens System Settings at Screen Recording with desktop.GuidePermission, as the permission window did.
	guide func()
	// recheck asks again once the user says Reel is on.
	recheck func()
	// restart restarts Reel, which macOS gives the permission to once it starts again.
	restart func()
}

func newScreenPermission(cx *core.Scope) *screenPermission {
	p := &screenPermission{status: core.NewSignal(cx, core.PermissionUnknown), phase: core.NewSignal(cx, permAsk)}
	closed := false
	var stopGuide func()
	cx.Cleanup(func() {
		closed = true
		if stopGuide != nil {
			stopGuide()
		}
	})
	// Every request runs under cx, the window's content: one made under the pressed button's own scope would end as the button changes with the phase, as GuidePermission and the timers end with the owner current when they start.
	var poll func()
	poll = func() {
		if closed {
			return
		}
		cx.PermissionStatus(core.PermissionScreenRecording, func(s core.PermissionStatus) {
			if closed {
				return
			}
			p.status.Set(s)
			if !s.Allowed() {
				cx.Run(func() { cx.AfterFunc(time.Second, poll) })
			}
		})
	}
	cx.Run(poll)
	p.guide = func() {
		p.phase.Set(permWaiting)
		cx.Run(func() {
			stopGuide = desktop.GuidePermission(cx, core.PermissionScreenRecording, desktop.GuideOptions{}, func(s core.PermissionStatus) {
				stopGuide = nil
				p.answered(s)
			})
		})
	}
	p.recheck = func() { cx.Run(func() { cx.PermissionStatus(core.PermissionScreenRecording, p.answered) }) }
	p.restart = func() { desktop.Restart(cx) }
	return p
}

// answered takes the status a guide or a check the user asked for got: still refused, Reel needs a restart to have it.
func (p *screenPermission) answered(s core.PermissionStatus) {
	p.status.Set(s)
	if !s.Allowed() {
		p.phase.Set(permRestart)
	}
}

// granted reports, tracked, whether Reel may record the screen.
func (p *screenPermission) granted() bool { return p.status.Get().Allowed() }

// onboardingView is the onboarding window's content: the header, the stepper, and the current step with its buttons. The Screen Recording step is left out where the system does not gate screen capture (core.PermissionNotGated, as on Windows and Linux).
func onboardingView(cx *core.Scope, c *Controller, cur *core.Signal[int]) core.Node {
	perm := newScreenPermission(cx)
	notGated := func() bool { return perm.status.Get() == core.PermissionNotGated }
	// to goes to step i, or past the Screen Recording step in the direction of travel where it is left out.
	to := func(i int) func() {
		return func() {
			next := i
			if next == 1 && core.Untracked(cx, notGated) {
				// Forward from the welcome goes on to the shortcut, back from the shortcut to the welcome.
				next = 0
				if cur.GetUntracked() == 0 {
					next = 2
				}
			}
			cur.Set(next)
		}
	}
	finished := false
	if w := desktop.CurrentWindow(cx); w != nil {
		w.OnClosing(cx, func(*desktop.WindowClosing) {
			if !finished && perm.status.GetUntracked().Allowed() {
				c.FinishOnboarding(false)
			}
		})
	}
	finish := func() {
		finished = true
		// The window goes first, so that the selection FinishOnboarding starts is the only thing in front.
		desktop.CurrentWindow(cx).Close()
		c.FinishOnboarding(true)
	}
	step := func(i int, content func() core.Node) core.Node {
		return core.Show{When: func() bool { return cur.Get() == i }, Then: func(cx *core.Scope) core.Node { return onbStepIn(cx, content()) }}
	}
	return core.View{TestID: "onboarding",
		Style: core.Style{FlexGrow: 1, Padding: core.Edges{Top: 28, Left: 40, Right: 40, Bottom: 32}, Gap: 24, Background: card, Color: ink, FontFamily: sans},
		Children: []core.Node{
			onboardingHeader(cur, notGated),
			onbStepper(cur, notGated),
			step(0, func() core.Node { return welcomeStep(to(1)) }),
			step(1, func() core.Node { return permissionStep(perm, to(0), to(2)) }),
			step(2, func() core.Node { return shortcutStep(cx, c, to(1), finish) }),
		}}
}

// onbStepIn shows a step's content rising into place as it fades in, the design's "up" animation, or at once under reduced motion.
func onbStepIn(cx *core.Scope, content core.Node) core.Node {
	t := transition(cx, panelIn)
	in := core.NewSignal(cx, t.Duration == 0)
	if t.Duration != 0 {
		t.Properties = core.TransitionOpacity | core.TransitionTransform
		// The view mounts low and transparent, then moves into place, so that the change runs the transition.
		cx.Post(func() { in.Set(true) })
	}
	return core.View{Children: []core.Node{content}, StyleFunc: func() core.Style {
		s := core.Style{FlexGrow: 1, Transition: t}
		if !in.Get() {
			s.Opacity, s.Transform.TranslateY = core.Alpha(0), 14
		}
		return s
	}}
}

// onbShown returns the steps shown, as indexes into onbSteps: every one, or all but the Screen Recording step when notGated.
func onbShown(notGated bool) []int {
	if notGated {
		return []int{0, 2}
	}
	return []int{0, 1, 2}
}

// onbPlace returns step's position among the steps shown, and how many show.
func onbPlace(step int, notGated bool) (int, int) {
	shown := onbShown(notGated)
	for i, s := range shown {
		if s >= step {
			return i, len(shown)
		}
	}
	return len(shown) - 1, len(shown)
}

// onboardingHeader is the mark and the app's name, and which step of how many shows.
func onboardingHeader(cur *core.Signal[int], notGated func() bool) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
		BrandMark(24, ink, rec),
		core.Text{Content: "Reel", Style: core.Style{FontSize: 16, FontWeight: core.FontWeight(800), Color: ink}},
		core.View{Style: core.Style{FlexGrow: 1}},
		core.Text{TestID: "onboarding-step", ContentFunc: func() string {
			at, of := onbPlace(cur.Get(), notGated())
			return fmt.Sprintf(onbStepOf, at+1, of)
		},
			Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: muted}},
	}}
}

// onbStepper shows the steps: the current one filled with the accent, those done checked and those to come grey, joined by short lines.
func onbStepper(cur *core.Signal[int], notGated func() bool) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		var items []core.Node
		for n, i := range onbShown(notGated()) {
			label := onbSteps[i]
			if n > 0 {
				items = append(items, core.View{StyleFunc: func() core.Style {
					s := core.Style{Width: core.Pt(28), Height: core.Pt(2), CornerRadius: 1, Margin: core.Symmetric(0, 4), Background: border}
					if i <= cur.Get() {
						s.Background = accent
					}
					return s
				}})
			}
			items = append(items, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				core.View{StyleFunc: func() core.Style {
					s := core.Style{Width: core.Pt(26), Height: core.Pt(26), CornerRadius: 13, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
						Background: track, Color: muted, FontSize: 12, FontWeight: core.FontWeight(800)}
					switch c := cur.Get(); {
					case i == c:
						s.Background, s.Color = accent, card
					case i < c:
						s.Background, s.Color = accentSoft, accent
					}
					return s
				}, Children: []core.Node{core.Text{ContentFunc: func() string {
					if i < cur.Get() {
						return "✓"
					}
					return fmt.Sprint(n + 1)
				}}}},
				core.Text{Content: label, StyleFunc: func() core.Style {
					s := core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: muted}
					if i == cur.Get() {
						s.FontWeight, s.Color = core.FontWeight(800), ink
					}
					return s
				}},
			}})
		}
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 8}, Children: items}
	})
}

// onbStepBody lays a step out: its content centered in the room above a row of buttons, Back on the left when back is not nil and the main action on the right.
func onbStepBody(content core.Node, back func(), action core.Node) core.Node {
	var footer []core.Node
	if back != nil {
		footer = append(footer, Button(BtnSpec{TestID: "onboarding-back", Text: onbBack, Kind: btnSecondary, Height: 48, OnPress: back}))
	}
	footer = append(footer, core.View{Style: core.Style{FlexGrow: 1}}, action)
	return core.View{Style: core.Style{FlexGrow: 1, Gap: 24}, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, JustifyContent: core.JustifyCenter}, Children: []core.Node{content}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: footer},
	}}
}

// onbHeading is a step's title in size points.
func onbHeading(text string, size core.Points) core.Node {
	return core.Text{Content: text, Style: core.Style{FontSize: size, FontWeight: core.FontWeight(800), LetterSpacingEm: -0.02, Color: ink, TextAlign: core.TextAlignCenter}}
}

// ---- Step 0: welcome ----

func welcomeStep(next func()) core.Node {
	return onbStepBody(core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 22}, Children: []core.Node{
		welcomeIllustration(),
		onbHeading(onbTitle, 32),
		core.Text{Content: onbWelcomeBody, Style: core.Style{FontSize: 15, Color: muted, TextAlign: core.TextAlignCenter}},
	}}, nil, Button(BtnSpec{TestID: "onboarding-start", Text: onbGetStarted, Kind: btnAccent, Height: 48, OnPress: next}))
}

// welcomeIllustration is a small app window with a region outlined in red and a recording bar over it, what Reel does, drawn with views.
func welcomeIllustration() core.Node {
	block := func(w, h core.Points, bg core.Color) core.Node {
		s := core.Style{Height: core.Pt(h), CornerRadius: 3, Background: bg}
		if w > 0 {
			s.Width = core.Pt(w)
		} else {
			s.AlignSelf = core.AlignStretch
		}
		return core.View{Style: s}
	}
	pane := core.RGB(0xF7F9FA)
	stroke := core.RGB(0xE4E9EC)
	tile := func(h core.Points, children ...core.Node) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Height: core.Pt(h), CornerRadius: 8, Background: card, BorderWidth: 1, BorderColor: stroke, Padding: core.All(8), Gap: 6},
			Children: children}
	}
	light := func(c core.Color) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 3.5, Background: c}}
	}
	titleBar := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, Height: core.Pt(22), Padding: core.Symmetric(0, 10), Background: core.RGB(0xE9EDF0)},
		Children: []core.Node{light(core.RGB(0xFF5F57)), light(core.RGB(0xFEBC2E)), light(core.RGB(0x28C840)),
			core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, Margin: core.Edges{Right: 31}}, Children: []core.Node{block(110, 10, card)}}}}
	sidebar := core.View{Style: core.Style{Width: core.Pt(76), Padding: core.All(10), Gap: 9, Background: core.RGB(0xEEF1F3)}, Children: []core.Node{
		block(50, 8, ink), block(46, 6, toggleOff), block(40, 6, toggleOff), block(44, 6, toggleOff), block(36, 6, toggleOff),
	}}
	main := core.View{Style: core.Style{FlexGrow: 1, Padding: core.All(12), Gap: 8, Background: pane}, Children: []core.Node{
		block(70, 8, ink),
		core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
			tile(44, block(30, 5, toggleOff), block(52, 9, ink)),
			tile(44, block(30, 5, toggleOff), block(40, 9, ink)),
			tile(44, block(30, 5, toggleOff), block(34, 9, ink)),
		}},
		core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
			tile(108, block(40, 5, toggleOff), core.View{Style: core.Style{FlexGrow: 1, CornerRadius: 4, Gradients: []core.Gradient{core.LinearGradient(180, accentTint, card)}}}),
			tile(108, block(40, 5, toggleOff), block(0, 6, line), block(0, 6, line), block(0, 6, line), block(0, 6, line)),
		}},
	}}
	region := core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(98), Top: core.Pt(46), Width: core.Pt(300), Height: core.Pt(150),
		CornerRadius: 8, BorderWidth: 2, BorderColor: rec, Shadows: []core.BoxShadow{{Spread: 999, Color: core.RGBA(0x0F172A, 0.15)}}}}
	bar := core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(150), Bottom: core.Pt(16), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
		Height: core.Pt(34), Padding: core.Edges{Left: 12, Right: 5}, CornerRadius: 17, Background: card, Shadows: shadowBar()},
		Children: []core.Node{
			RecDot(8, nil),
			core.Text{Content: "00:12", Style: core.Style{FontFamily: mono, FontSize: 11, FontWeight: core.FontWeightSemibold, Color: ink}},
			core.View{Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 12, Background: rec}},
			core.View{Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 12, Background: accentSoft}},
		}}
	return core.View{TestID: "onboarding-illustration", Role: core.RoleImage, Label: onbIllustration,
		Style: core.Style{Width: core.Pt(420), Height: core.Pt(240), CornerRadius: radiusL, Overflow: core.Hidden, Background: pane, Shadows: shadow(20, 50, shadowColor(0.14))},
		Children: []core.Node{
			titleBar,
			core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row}, Children: []core.Node{sidebar, main}},
			region,
			bar,
		}}
}

// ---- Step 1: Screen Recording ----

func permissionStep(perm *screenPermission, back, next func()) core.Node {
	tile := core.View{Style: core.Style{Width: core.Pt(48), Height: core.Pt(48), CornerRadius: 14, Background: accentSoft, Color: accent, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		Children: []core.Node{core.Icon{SVG: lucide.Monitor(), Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}}}}
	left := core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), Gap: 14, AlignItems: core.AlignStart}, Children: []core.Node{
		tile,
		core.Text{Content: onbPermTitle, Style: core.Style{FontSize: 26, FontWeight: core.FontWeight(800), LetterSpacingEm: -0.02, Color: ink}},
		core.Text{Content: onbPermBody, Style: core.Style{FontSize: 14, LineHeightMultiple: 1.7, Color: muted}},
		core.View{Style: core.Style{Margin: core.Edges{Top: 6}}, Children: []core.Node{permissionAction(perm)}},
		permissionStatus(perm),
	}}
	content := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 28}, Children: []core.Node{left, onbSettingsMock(perm)}}
	return onbStepBody(content, back, Button(BtnSpec{TestID: "onboarding-next", Text: onbNext, Kind: btnAccent, Height: 48, OnPress: next,
		Disabled: func() bool { return !perm.granted() }}))
}

// permissionAction is the step's button: it opens System Settings, then checks again once the user says Reel is on, then offers a restart while macOS still refuses, and says so once Reel has the permission.
func permissionAction(perm *screenPermission) core.Node {
	btn := func(text string, onPress func()) func(*core.Scope) core.Node {
		return func(*core.Scope) core.Node {
			return Button(BtnSpec{TestID: "onboarding-permission", Text: text, Kind: btnAccent, Height: 44, OnPress: onPress})
		}
	}
	in := func(p permPhase) func() bool { return func() bool { return perm.phase.Get() == p } }
	return core.Show{When: perm.granted, Then: btn(onbTurnedOn, nil), Else: func(*core.Scope) core.Node {
		return core.Show{When: in(permAsk), Then: btn(onbOpenSettings, perm.guide), Else: func(*core.Scope) core.Node {
			return core.Show{When: in(permWaiting), Then: btn(onbTurnedItOn, perm.recheck), Else: btn(onbRestart, perm.restart)}
		}}
	}}
}

// permissionStatus is the line under the button: a onbSpinner while Reel waits for the user, a green check once it has the permission, and why a restart helps; it keeps its height while it says nothing.
func permissionStatus(perm *screenPermission) core.Node {
	line := func(text string, color core.Color, mark func() core.Node) func(*core.Scope) core.Node {
		return func(*core.Scope) core.Node {
			return core.View{TestID: "onboarding-status", Role: core.RoleStatus, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				mark(), core.Text{Content: text, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: color}},
			}}
		}
	}
	dot := func() core.Node {
		return core.View{Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), CornerRadius: 8, Background: okDot}}
	}
	nothing := func() core.Node { return core.View{} }
	in := func(p permPhase) func() bool { return func() bool { return perm.phase.Get() == p } }
	return core.View{Style: core.Style{Height: core.Pt(22), JustifyContent: core.JustifyCenter}, Children: []core.Node{
		core.Show{When: perm.granted, Then: line(onbGranted, ok, dot), Else: func(*core.Scope) core.Node {
			return core.Show{When: in(permWaiting), Then: line(onbWaiting, muted, onbSpinner), Else: func(*core.Scope) core.Node {
				return core.Show{When: in(permRestart), Then: line(onbNeedsRestart, muted, nothing)}
			}}
		}},
	}}
}

// onbSpinner is a 14-point ring turning while something is pending, still under reduced motion.
func onbSpinner() core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		s := core.Style{Width: core.Pt(14), Height: core.Pt(14), CornerRadius: 7, BorderWidth: 2, BorderColors: core.EdgeColors{Top: accent, Right: toggleOff, Bottom: toggleOff, Left: toggleOff}}
		if !cx.Env().ReduceMotion() {
			s.Animation = core.KeyframeAnimation{Keyframes: core.KeyframesSpin, Duration: 900 * time.Millisecond}
		}
		return core.View{Style: s}
	})
}

// onbSettingsMock pictures System Settings' Screen Recording list with Reel in it: highlighted while Reel waits for the user, switched on once it has the permission. It is decoration, hidden from assistive technology.
func onbSettingsMock(perm *screenPermission) core.Node {
	light := func(c core.Color) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 4.5, Background: c}}
	}
	toggle := func(on func() bool) core.Node {
		return core.View{StyleFunc: func() core.Style {
			s := core.Style{Width: core.Pt(34), Height: core.Pt(20), CornerRadius: 10, Padding: core.All(2), Background: core.RGB(0xD0D5DD), AlignItems: core.AlignStart}
			if on() {
				s.Background, s.AlignItems = core.RGB(0x34C759), core.AlignEnd
			}
			return s
		}, Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), CornerRadius: 8, Background: card, Shadows: shadowKnob()}}}}
	}
	letter := func(text string, bg core.Color) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 6, Background: bg, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			Children: []core.Node{core.Text{Content: text, Style: core.Style{FontSize: 11, FontWeight: core.FontWeightBold, Color: card}}}}
	}
	row := func(icon core.Node, name string, highlight, on func() bool) core.Node {
		return core.View{StyleFunc: func() core.Style {
			s := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(44), Padding: core.Symmetric(0, 12)}
			if highlight() {
				s.Background = accentSoft
			}
			return s
		}, Children: []core.Node{icon,
			core.Text{Content: name, Style: core.Style{FlexGrow: 1, FontSize: 13, FontWeight: core.FontWeightBold, Color: ink}},
			toggle(on)}}
	}
	never := func() bool { return false }
	always := func() bool { return true }
	waiting := func() bool { return !perm.granted() && perm.phase.Get() != permAsk }
	edge := core.RGB(0xE5E7EB)
	rule := func() core.Node { return core.View{Style: core.Style{Height: core.Pt(1), Background: edge}} }
	return core.View{ImportantForAccessibility: core.ImportantNoHideDescendants,
		Style: core.Style{Width: core.Pt(300), FlexShrink: core.NoShrink, CornerRadius: 16, Overflow: core.Hidden, Background: core.RGB(0xF7F8FA),
			BorderWidth: 1, BorderColor: edge, Shadows: shadow(16, 40, shadowColor(0.12))},
		Children: []core.Node{
			core.View{Style: core.Style{Height: core.Pt(34), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Symmetric(0, 12), Background: card,
				Borders: core.Edges{Bottom: 1}, BorderColor: edge},
				Children: []core.Node{light(core.RGB(0xFF5F57)), light(core.RGB(0xFEBC2E)), light(core.RGB(0x28C840)),
					core.Text{Content: onbMockTitle, Style: core.Style{FlexGrow: 1, TextAlign: core.TextAlignCenter, Margin: core.Edges{Right: 39}, FontSize: 11, FontWeight: core.FontWeightBold, Color: ink}}}},
			core.View{Style: core.Style{Margin: core.All(10), CornerRadius: 10, Overflow: core.Hidden, Background: card, BorderWidth: 1, BorderColor: core.RGB(0xEEF0F3)}, Children: []core.Node{
				row(letter("M", core.RGB(0x6366F1)), "Meeting app", never, never),
				rule(),
				row(BrandMark(22, ink, rec), "Reel", waiting, perm.granted),
				rule(),
				row(letter("B", core.RGB(0x0EA5E9)), "Browser", never, always),
			}},
		}}
}

// ---- Step 2: the shortcut ----

func shortcutStep(cx *core.Scope, c *Controller, back, finish func()) core.Node {
	keys := core.View{Role: core.RoleGroup, LabelFunc: func() string { return "Shortcut " + ShortcutText(cx, c.Settings().HotKey) },
		Style: core.Style{Direction: core.Row, Gap: 12, MinHeight: core.Pt(90), AlignItems: core.AlignCenter},
		Children: []core.Node{
			core.Each(func() []string { return onbKeys(cx, c.Settings().HotKey) }, func(k string) string { return k },
				func(_ *core.Scope, k func() string, _ func() int) core.Node { return onbKeycap(k) }),
			core.Show{When: func() bool { return c.Settings().HotKey == "" }, Then: func(*core.Scope) core.Node {
				return core.Text{Content: onbNoShortcut, Style: core.Style{FontSize: 15, Color: muted}}
			}},
		}}
	content := core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 20}, Children: []core.Node{
		onbHeading(onbShortcut, 26),
		keys,
		core.Text{Content: onbShortcutBody, Style: core.Style{FontSize: 14, Color: muted, TextAlign: core.TextAlignCenter}},
		Button(BtnSpec{TestID: "onboarding-change-shortcut", Text: onbChange, Kind: btnSecondary, Height: 36, OnPress: c.OpenSettings}),
	}}
	return onbStepBody(content, back, Button(BtnSpec{TestID: "onboarding-finish", Text: onbFinish, Kind: btnAccent, Height: 48, OnPress: finish}))
}

// onbKeycap draws one key of the shortcut large: a modifier's symbol, or the key in monospace.
func onbKeycap(k func() string) core.Node {
	return core.View{TestID: "keycap",
		Style: core.Style{Width: core.Pt(84), Height: core.Pt(84), CornerRadius: radiusL, Background: card, BorderWidth: 1.5, BorderColor: accent,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Shadows: []core.BoxShadow{{Offset: core.Point{Y: 6}, Color: toggleOff}, {Offset: core.Point{Y: 14}, Blur: 30, Color: core.RGBA(0x0B5E73, 0.15)}}},
		Children: []core.Node{core.Text{ContentFunc: k, StyleFunc: func() core.Style {
			if onbIsModifier(k()) {
				return core.Style{FontSize: 34, FontWeight: core.FontWeightBold, Color: ink}
			}
			return core.Style{FontFamily: mono, FontSize: 32, FontWeight: core.FontWeightSemibold, Color: ink}
		}}}}
}

// onbModifiers are the symbols ShortcutText writes for modifiers with Apple's keys; onbModifierNames the words it writes elsewhere.
const onbModifiers = "⌃⌥⇧⌘"

var onbModifierNames = []string{"Ctrl", "Alt", "Shift", "Win", "Super", "Meta"}

// onbIsModifier reports whether k is one modifier's symbol or name.
func onbIsModifier(k string) bool {
	r, n := utf8.DecodeRuneInString(k)
	return n > 0 && n == len(k) && strings.ContainsRune(onbModifiers, r) || slices.Contains(onbModifierNames, k)
}

// onbKeys splits a shortcut in NSGo's key syntax into the keys ShortcutText shows in cx, modifiers first: "alt+shift+r" is "⌥", "⇧" and "R" with Apple's keys, and "Alt", "Shift" and "R" elsewhere. "" has none.
func onbKeys(cx *core.Scope, key string) []string {
	if key == "" {
		return nil
	}
	return onbSplit(ShortcutText(cx, key))
}

// onbSplit splits a shortcut as ShortcutText writes it into its keys: a run of modifier symbols, as Apple's keys write them, or else names joined by "+".
func onbSplit(text string) []string {
	if r, _ := utf8.DecodeRuneInString(text); !strings.ContainsRune(onbModifiers, r) {
		return splitKey(text)
	}
	var keys []string
	for text != "" {
		r, n := utf8.DecodeRuneInString(text)
		if !strings.ContainsRune(onbModifiers, r) {
			break
		}
		keys, text = append(keys, string(r)), text[n:]
	}
	return append(keys, text)
}
