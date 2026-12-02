package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/output"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
)

// panelModes are the mode choices in the panel's order, each with its label in tr's language and test ID.
func panelModes(tr locales.Messages) []Option[recorder.TargetKind] {
	return []Option[recorder.TargetKind]{
		{Value: recorder.TargetDisplay, Label: tr.ModeScreen(), TestID: "panel-mode-display"},
		{Value: recorder.TargetWindow, Label: tr.ModeWindow(), TestID: "panel-mode-window"},
		{Value: recorder.TargetRegion, Label: tr.ModeRegion(), TestID: "panel-mode-region"},
	}
}

const (
	// panelCardWidth is the visible card's width; the panel adds shadowInset on each side for its shadow.
	panelCardWidth core.Points = 340
	panelWidth                 = panelCardWidth + 2*shadowInset
	// panelMaxHeight is the most the panel grows to as it fits its content.
	panelMaxHeight core.Points = 640
	// panelTop is the room above the card for the caret, which the card's shadow, falling down, does not need.
	panelTop core.Points = 10
	// panelBottom is the room under the card for its shadow.
	panelBottom core.Points = 48
	// caretSize is the side of the square that, turned 45 degrees, points from the card to the icon.
	caretSize core.Points = 12
	// caretDefault is where the caret's center sits from the card's left edge when the panel is free to go anywhere: right of center, as the design has it under an icon near the menu bar's right end.
	caretDefault core.Points = 229
	// caretMargin keeps the caret clear of the card's rounded corners.
	caretMargin = radiusL + caretSize
	// panelRecentRows is how many recent recordings the panel lists.
	panelRecentRows = 3
	// panelReopenGuard is how soon after the panel hid on losing the focus a click on the icon counts as the click that hid it, which closes rather than reopens it (https://github.com/nsgo-dev/nsgo/issues/2875).
	panelReopenGuard = 400 * time.Millisecond
	// modeMotion is how long a mode pill takes to change color.
	modeMotion = 200 * time.Millisecond
	// fontHeavy is the weight of the panel's title, the design's 800.
	fontHeavy core.FontWeight = 800
)

// panelHidesOnBlur is what the quick panel passes as HideOnBlur, so it hides, and then closes, as it loses the focus. It is always true in the app; only TestQuickPanelShot turns it off, because on a -target run the test app cannot keep the focus from the other apps on the desktop: when one takes it, the panel hides and closes under the test before its screenshot (https://github.com/nsgo-dev/nsgo/issues/2928).
var panelHidesOnBlur = true

// QuickPanel is the menu bar icon's panel: the record button with its shortcut, the mode (screen, window or region), the recordings saved last and the save folder.
type QuickPanel struct {
	app *core.Scope
	c   *Controller

	// w is the open panel, nil while none is; stopWatch stops the effect that closes it as it hides.
	w         *desktop.Window
	stopWatch func()
	// hidAt is when the panel last hid on losing the focus.
	hidAt time.Time
	// caret is the caret's center from the card's left edge, 0 for no caret.
	caret core.Points

	// durations caches each recent file's length as Media.Probe reports it, keyed by path; probing holds the paths a probe runs for. durationsChanged ticks as one arrives. All three belong to the graph goroutine.
	durations        map[string]time.Duration
	probing          map[string]bool
	durationsChanged *core.Signal[int]
}

// NewQuickPanel returns the quick panel of c, opening in app, the app's scope.
func NewQuickPanel(app *core.Scope, c *Controller) *QuickPanel {
	return &QuickPanel{app: app, c: c, durations: map[string]time.Duration{}, probing: map[string]bool{}, durationsChanged: core.NewSignal(app, 0)}
}

// Toggle shows the panel under anchor, the menu bar icon's screen rectangle as desktop.Tray.ClickBounds reports it, or hides it when it shows. A zero anchor, where the system reports no rectangle, places it at the top right of the main display.
func (p *QuickPanel) Toggle(anchor core.Bounds) {
	if p.w != nil {
		p.Close()
		return
	}
	// Clicking the icon can take the focus from the panel, which then hides before the click arrives: that click only closes it.
	if !p.hidAt.IsZero() && time.Since(p.hidAt) < panelReopenGuard {
		p.hidAt = time.Time{}
		return
	}
	p.open(anchor)
}

// Close closes the panel if it is open.
func (p *QuickPanel) Close() {
	if p.stopWatch != nil {
		p.stopWatch()
		p.stopWatch = nil
	}
	if p.w != nil {
		p.w.Close()
		p.w = nil
	}
}

// open opens the panel under anchor.
func (p *QuickPanel) open(anchor core.Bounds) {
	at, caret, placed := p.place(anchor)
	p.caret = caret
	w := desktop.OpenPanel(p.app, desktop.PanelOptions{Width: panelWidth, Height: panelMaxHeight, FitContent: true, Transparent: true, HideOnBlur: panelHidesOnBlur, ExcludeFromCapture: excludeFromCapture}, p.content)
	if w == nil {
		return
	}
	p.w = w
	if placed {
		w.ShowAt(at, core.PlaceBottom)
	} else {
		w.Show()
	}
	// The panel hides itself as it loses the focus; it closes then, so that it opens afresh, with the settings of the moment, next time.
	p.app.Run(func() {
		p.stopWatch = p.app.Effect(func() {
			if w.Visible() {
				return
			}
			p.hidAt = time.Now()
			p.app.Post(func() {
				if p.w == w {
					p.Close()
				}
			})
		})
	})
}

// place returns the rectangle ShowAt centres the panel under, chosen so that the caret points at anchor's center, and the caret's offset from the card's left edge; placed is false where no display is known, and the panel goes to its platform's default spot. The panel is kept inside the display's visible frame, the caret following the icon. ShowAt only centres a panel along its anchor and does not report where it put it, so the anchor and the caret are worked out here (https://github.com/nsgo-dev/nsgo/issues/2874).
func (p *QuickPanel) place(anchor core.Bounds) (at core.Bounds, caret core.Points, placed bool) {
	displays := core.Untracked(p.app, p.app.Env().Displays)
	if len(displays) == 0 {
		return core.Bounds{}, caretDefault, false
	}
	area := displays[0].VisibleFrame
	for _, d := range displays {
		if d.Main {
			area = d.VisibleFrame
		}
	}
	if anchor.Size.Width <= 0 || anchor.Size.Height <= 0 {
		// No icon to point at: the top right of the main display, without a caret. ShowAt puts the panel a small gap below the anchor.
		right := area.Origin.X + area.Size.Width - panelWidth
		return core.Bounds{Origin: core.Point{X: right, Y: area.Origin.Y}, Size: core.Size{Width: panelWidth}}, 0, true
	}
	center := core.Point{X: anchor.Origin.X + anchor.Size.Width/2, Y: anchor.Origin.Y + anchor.Size.Height/2}
	for _, d := range displays {
		if d.Frame.Contains(center) {
			area = d.VisibleFrame
		}
	}
	right := area.Origin.X + area.Size.Width - panelWidth
	left := max(min(center.X-shadowInset-caretDefault, right), area.Origin.X)
	caret = min(max(center.X-left-shadowInset, caretMargin), panelCardWidth-caretMargin)
	// ShowAt centres the panel along its anchor, so an anchor as wide as the panel puts the panel's left edge at left.
	return core.Bounds{Origin: core.Point{X: left, Y: anchor.Origin.Y}, Size: core.Size{Width: panelWidth, Height: anchor.Size.Height}}, caret, true
}

// content is the panel's view.
func (p *QuickPanel) content(cx *core.Scope) core.Node {
	c := p.c
	cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, p.Close)
	// Leaving idle, as the shortcut starting a selection does, takes the panel away.
	cx.Effect(func() {
		if c.State() != StateIdle {
			cx.Post(p.Close)
		}
	})
	return core.View{TestID: "panel", Role: core.RoleDialog, Label: locales.PanelLabel(cx),
		Style:    core.Style{Padding: core.Edges{Top: panelTop, Left: shadowInset, Right: shadowInset, Bottom: panelBottom}, FontFamily: sans, Color: ink},
		Children: []core.Node{p.card(cx)}}
}

// card is the panel's visible card, which comes in from 14 points below as it fades in.
func (p *QuickPanel) card(cx *core.Scope) core.Node {
	in := core.NewAnimatedValue(cx, 0)
	if cx.Env().ReduceMotion() {
		in.Set(1)
	} else {
		cx.StartAnimation(core.Timing(in, 1, core.TimingConfig{Duration: panelIn, Easing: core.BezierEasing(easeOut)}), nil)
	}
	tr := locales.For(cx)
	children := []core.Node{
		p.header(tr),
		p.recordButton(tr),
		p.modes(cx, tr),
		Divider(false, 0),
		p.recents(tr),
		Divider(false, 0),
		p.footer(tr),
	}
	if p.caret > 0 {
		children = append(children, p.caretView())
	}
	return core.View{
		Style: core.Style{Width: core.Pt(panelCardWidth), Padding: core.All(14), Gap: 12, CornerRadius: radiusL,
			Background: hudFill, BorderWidth: 1, BorderColor: border, Shadows: shadowPanel(),
			Animated: &core.AnimatedStyle{Opacity: in, TranslateY: core.Interpolate(in, core.Interpolation{Input: []float64{0, 1}, Output: []float64{14, 0}})}},
		Children: children}
}

// caretView is the square turned 45 degrees whose top half pokes out of the card's top edge towards the icon, in the card's fill and border.
func (p *QuickPanel) caretView() core.Node {
	return core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(-caretSize/2 - 1), Left: core.Pt(p.caret - caretSize/2),
		Width: core.Pt(caretSize), Height: core.Pt(caretSize), Background: card,
		Borders: core.Edges{Top: 1, Left: 1}, BorderColor: border, Transform: core.Transform{Rotate: 45}}}
}

// header is the brand mark, the app's name and the settings button.
func (p *QuickPanel) header(tr locales.Messages) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(2, 4)}, Children: []core.Node{
		BrandMark(22, ink, rec),
		core.Text{Content: tr.AppName(), Style: core.Style{FontSize: 15, FontWeight: fontHeavy, Color: ink}},
		core.View{Style: core.Style{FlexGrow: 1}},
		IconBtn("panel-settings", tr.PanelSettings(), tr.PanelSettings(), lucide.Settings(), 32, toneNeutral, func() {
			p.Close()
			p.c.OpenSettings()
		}),
	}}
}

// recordButton starts selecting a target of the chosen mode, showing the shortcut that does the same.
func (p *QuickPanel) recordButton(tr locales.Messages) core.Node {
	chip := ""
	if key := p.c.prefs.GetUntracked().HotKey; key != "" {
		chip = ShortcutText(p.app, key)
	}
	return Button(BtnSpec{TestID: "panel-record", Text: tr.PanelRecord(), Kind: btnRec, Height: 52, Chip: chip, OnPress: func() {
		mode := core.Untracked(p.app, p.mode)
		p.Close()
		p.c.StartSelect(mode)
	}})
}

// mode is the mode the panel records: the settings' mode, or a screen where that kind of target cannot be chosen here (Controller.CanChoose).
func (p *QuickPanel) mode() recorder.TargetKind {
	if m := p.c.Settings().Mode; p.c.CanChoose(m) {
		return m
	}
	return recorder.TargetDisplay
}

// modes is the choice of what to record, a pill for each kind of target that can be chosen here (Controller.CanChoose), of which the chosen one is tinted, kept as Settings.Mode.
func (p *QuickPanel) modes(cx *core.Scope, tr locales.Messages) core.Node {
	move := transition(cx, modeMotion)
	if move.Duration != 0 {
		move.Properties = core.TransitionBackground | core.TransitionBorder
	}
	return core.Dynamic(func(*core.Scope) core.Node { return p.modePills(tr, move) })
}

// modePills are the mode pills of the kinds of target that can be chosen here.
func (p *QuickPanel) modePills(tr locales.Messages, move core.Transition) core.Node {
	var items []core.Node
	for _, o := range panelModes(tr) {
		if !p.c.CanChoose(o.Value) {
			continue
		}
		on := func() bool { return p.mode() == o.Value }
		items = append(items, core.View{TestID: o.TestID, Role: core.RoleRadio, Label: o.Label, Checked: on, Selected: on,
			OnPress: func(core.PressEvent) {
				if !on() {
					p.c.SetMode(o.Value)
				}
			},
			StyleFunc: func() core.Style {
				s := core.Style{Direction: core.Row, FlexGrow: 1, FlexBasis: core.Pt(0), Height: core.Pt(40), CornerRadius: pill(40), Gap: 6,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Background: card, BorderWidth: 1.5, BorderColor: border,
					Color: ink, FontSize: 13, FontWeight: core.FontWeightBold, Transition: move, FocusVisible: focusRing(),
					Hover: &core.Style{Shadows: []core.BoxShadow{hoverShade()}}, Active: pressScale()}
				if on() {
					s.Background, s.BorderColor, s.Color = accentSoft, accent, accent
				}
				return s
			},
			Children: []core.Node{
				core.Show{When: on, Then: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: accent}}
				}},
				core.Text{Content: o.Label},
			}})
	}
	return core.View{Role: core.RoleRadioGroup, Label: tr.PanelModeLabel(), Style: core.Style{Direction: core.Row, Gap: 6}, Children: items}
}

// recentFile is a row of the recent list: the file at path, titled by its name without the extension, last modified then.
type recentFile struct {
	path, title string
	modified    time.Time
}

// recentFiles returns the first panelRecentRows of paths that are still files.
func recentFiles(paths []string) []recentFile {
	var out []recentFile
	for _, path := range paths {
		if len(out) == panelRecentRows {
			break
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		base := filepath.Base(path)
		out = append(out, recentFile{path: path, title: strings.TrimSuffix(base, filepath.Ext(base)), modified: info.ModTime()})
	}
	return out
}

// recents is the section of the recordings saved last.
func (p *QuickPanel) recents(tr locales.Messages) core.Node {
	return core.View{Style: core.Style{Gap: 2}, Children: []core.Node{
		core.Text{Content: tr.PanelRecent(), Role: core.RoleHeader, Style: core.Style{Padding: core.Edges{Left: 6, Right: 6, Bottom: 4}, FontSize: 12, FontWeight: core.FontWeightBold, Color: muted}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			files := recentFiles(p.c.Recent())
			if len(files) == 0 {
				return core.Text{TestID: "panel-recent-empty", Content: tr.PanelNoRecent(), Style: core.Style{Padding: core.Symmetric(8, 6), FontSize: 13, Color: muted}}
			}
			now := time.Now()
			rows := make([]core.Node, len(files))
			for i, f := range files {
				rows[i] = p.recentRow(tr, i, f, now)
			}
			return core.View{Style: core.Style{Gap: 2}, Children: rows}
		}),
	}}
}

// recentRow is recording f, the i-th of the list: pressed, it is revealed in the file manager; its button copies the file.
func (p *QuickPanel) recentRow(tr locales.Messages, i int, f recentFile, now time.Time) core.Node {
	p.probe(f.path)
	rel := relativeTime(tr, now, f.modified)
	meta := func() string {
		p.durationsChanged.Get()
		if d, ok := p.durations[f.path]; ok {
			return tr.PanelRecentMeta(Clock(d), rel)
		}
		return rel
	}
	thumb := core.View{Style: core.Style{Width: core.Pt(54), Height: core.Pt(34), CornerRadius: 7, FlexShrink: core.NoShrink, Color: ink,
		Gradients: []core.Gradient{core.LinearGradient(135, accentTint, accentSoft)}, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		Children: []core.Node{core.Icon{SVG: playGlyph(), Style: core.Style{Width: core.Pt(10), Height: core.Pt(10)}}}}
	text := core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
		core.Text{Content: f.title, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightBold, Color: ink}},
		core.Text{ContentFunc: meta, MaxLines: 1, Style: core.Style{FontSize: 11, Color: muted}},
	}}
	copyFile := IconBtn(fmt.Sprintf("panel-recent-copy-%d", i), tr.PanelCopyLabel(f.title), tr.PanelCopyTooltip(), lucide.Copy(), 32, toneOn, func() { p.copy(f) })
	return core.View{TestID: fmt.Sprintf("panel-recent-%d", i), Role: core.RoleButton, Label: f.title,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(52), Padding: core.Symmetric(0, 8), CornerRadius: radiusS,
			Hover: &core.Style{Background: hoverTint}, FocusVisible: focusRing()},
		OnPress:  func(core.PressEvent) { p.reveal(f.path) },
		Children: []core.Node{thumb, text, copyFile}}
}

// probe reads path's length on a goroutine, once, for the recent rows to show.
func (p *QuickPanel) probe(path string) {
	m := p.c.Media()
	if m == nil || p.probing[path] {
		return
	}
	if _, ok := p.durations[path]; ok {
		return
	}
	p.probing[path] = true
	go func() {
		info, err := m.Probe(path)
		p.app.Post(func() {
			delete(p.probing, path)
			if err != nil {
				return
			}
			p.durations[path] = info.Duration
			p.durationsChanged.Set(p.durationsChanged.GetUntracked() + 1)
		})
	}()
}

// reveal closes the panel and shows the file at path in the file manager.
func (p *QuickPanel) reveal(path string) {
	p.Close()
	desktop.RevealFile(p.app, path, func(err error) {
		if err != nil {
			p.c.ShowError(p.c.failed(locales.ErrorReveal, err))
		}
	})
}

// copy puts recording f on the clipboard under its own name.
func (p *QuickPanel) copy(f recentFile) {
	out := p.c.deps.Output
	if out == nil {
		return
	}
	out.Copy(p.app, f.path, f.modified, f.title, func(err error) {
		if err != nil {
			p.c.ShowError(p.c.failed(locales.ErrorCopy, err))
			return
		}
		p.c.Notify(locales.NoticeCopied(p.app), "", nil)
	})
}

// footer is the folder recordings are saved to and the Quit button.
func (p *QuickPanel) footer(tr locales.Messages) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Edges{Left: 6, Right: 2, Bottom: 2}}, Children: []core.Node{
		core.Icon{SVG: lucide.Folder(), Style: core.Style{Width: core.Pt(13), Height: core.Pt(13), Color: muted, FlexShrink: core.NoShrink}},
		core.Text{TestID: "panel-folder", ContentFunc: func() string { return saveFolder(p.app, p.c.Settings().SaveDir) }, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle,
			Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: 12, Color: muted}},
		Button(BtnSpec{TestID: "panel-quit", Text: tr.PanelQuit(), Kind: btnQuiet, Height: 28, OnPress: func() { desktop.RequestQuit(p.app) }}),
	}}
}

// saveFolder is the folder recordings are saved to, dir or else output.DefaultDir, Reel in the user's videos folder (~/Movies/Reel on macOS, Videos\Reel on Windows, ~/Videos/Reel on Linux), with the home folder written ~.
func saveFolder(cx *core.Scope, dir string) string {
	if dir == "" {
		d, err := output.DefaultDir(cx)
		if err != nil {
			return output.AppName
		}
		dir = d
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return dir
	}
	if dir == home {
		return "~"
	}
	if rel, ok := strings.CutPrefix(dir, home+string(filepath.Separator)); ok {
		return filepath.Join("~", rel)
	}
	return dir
}

// relativeTime says, in tr's language, how long before now t was: "Just now", "5 min ago", "2 hr ago" the same day, "Yesterday", "3 days ago", then the date.
func relativeTime(tr locales.Messages, now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return tr.PanelJustNow()
	case d < time.Hour:
		return tr.PanelMinutesAgo(int(d / time.Minute))
	}
	y, m, day := now.Date()
	midnight := time.Date(y, m, day, 0, 0, 0, 0, now.Location())
	if !t.Before(midnight) {
		return tr.PanelHoursAgo(int(d / time.Hour))
	}
	days := int(midnight.Sub(t)/(24*time.Hour)) + 1
	switch {
	case days == 1:
		return tr.PanelYesterday()
	case days < 7:
		return tr.PanelDaysAgo(days)
	case t.Year() == now.Year():
		return tr.PanelDate(t)
	}
	return tr.PanelDateYear(t)
}
