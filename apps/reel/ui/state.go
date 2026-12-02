// Package ui is Reel's interface: the Controller that runs a recording from selection to saved file, and the views (tray, overlay, editor, settings, permission) that show it.
//
// The Controller owns the state; views read it through its getters, which subscribe the computation reading them, and act through its methods. Views do not reference each other: app.go builds the Controller, then fills Controller.Views with the functions that open each view, so each view file compiles on its own.
package ui

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/zoom"
	"github.com/nsgo-dev/nsgo/core"
)

// State is where the Controller is in a recording's life.
type State int

const (
	// StateIdle is nothing in progress; only the tray icon shows.
	StateIdle State = iota
	// StateSelecting is the overlay asking what to record.
	StateSelecting
	// StateCountdown is the countdown before recording; CountdownLeft says the seconds left.
	StateCountdown
	// StateStarting is the recorder starting.
	StateStarting
	// StateRecording is a recording running; Stats says its progress.
	StateRecording
	// StateStopping is the recorder finishing the file.
	StateStopping
	// StateEditing is the editor showing the recording, Master.
	StateEditing
	// StateExporting is the editor's recording being trimmed, converted or saved; Progress says how far.
	StateExporting
)

// String returns the state's name in lower case.
func (s State) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateSelecting:
		return "selecting"
	case StateCountdown:
		return "countdown"
	case StateStarting:
		return "starting"
	case StateRecording:
		return "recording"
	case StateStopping:
		return "stopping"
	case StateEditing:
		return "editing"
	case StateExporting:
		return "exporting"
	}
	return fmt.Sprintf("State(%d)", int(s))
}

// pollInterval is how often a running recording's stats are read.
const pollInterval = 500 * time.Millisecond

// UndoWindow is how long a discarded recording can be brought back, and how long a notice with an action stays.
const UndoWindow = 6 * time.Second

// noticeTime is how long a notice without an action stays.
const noticeTime = 3 * time.Second

// markFlashTime is how long the HUD shows that a zoom mark was recorded.
const markFlashTime = 1200 * time.Millisecond

// excludeFromCapture is what every window and panel Reel opens (overlay, recording frame, HUD, toast, quick panel, editor, settings, onboarding, the region picker) passes as ExcludeFromCapture, keeping them out of recordings and screenshots where the platform can (desktop.CanExcludeWindowsFromCapture: macOS, and Windows 10 version 2004 and later); where it cannot, Caps.ExcludesSelf is false and the views keep out of the way instead. It is always true in the app; only the screenshot tests turn it off before opening them, because a window excluded from capture comes out blank in nsgotest's screenshots (https://github.com/nsgo-dev/nsgo/issues/2879).
var excludeFromCapture = true

// Export says what to make of the recording being edited.
type Export struct {
	// Format is the file format.
	Format settings.Format
	// Range is the part to keep.
	Range media.Range
	// GIFFPS and GIFScale are the GIF's frame rate and its size in percent; MP4 ignores them.
	GIFFPS, GIFScale int
	// Name is the user's title for the file, without extension; "" is the default name, "Recording YYYY-MM-DD at HH.MM.SS".
	Name string
	// Zooms are the zoom segments to apply, in the recording file's time and taken as they are; none means no zoom. When one of them shows within Range, an MP4 is re-encoded (Media.Render) instead of cut, and a GIF gets the camera as its view.
	Zooms []zoom.Segment
}

// GIFEncoder writes the part r of the recording master to out as an animated GIF at fps frames per second and scale percent of its size, showing at each frame the part of the recording view gives (the whole frame when view is nil), reading frames through m, and reports progress from 0 to 1. It stops with ctx's error when ctx is done. The gif package provides it; app.go wires it.
type GIFEncoder func(ctx context.Context, m media.Media, master string, r media.Range, fps, scale int, view media.View, out string, progress func(float64)) error

// Output places files: temporary ones, saved ones and the clipboard's. The output package implements it. The methods taking a scope run on that scope's graph goroutine and call done there.
type Output interface {
	// TempPath returns a new path, not yet existing, in the app's cache directory, ending in ext (".mp4" or ".gif"); its directory exists.
	TempPath(ext string) (string, error)
	// Save moves src into the save directory s names (s.SaveDir, or output.DefaultDir: Reel in the user's videos folder) under a new name, the user's title name with its format's extension, or for "" one for the recording's time made, such as "Recording 2026-12-01 at 10.39.27.mp4"; a name taken gets " 2", " 3" and so on. It reveals the file in the file manager and calls done with its path. token is the save directory's refreshed grant, which replaces s.SaveDirToken, or "" when it did not change.
	Save(cx *core.Scope, src string, made time.Time, name string, s settings.Settings, done func(path, token string, err error))
	// SaveAs asks the user where to save src with the system's dialog, suggesting the name Save would give it for name and made, moves it there and calls done with its path; done gets "" and nil when the user cancels, and src stays.
	SaveAs(cx *core.Scope, src string, made time.Time, name string, done func(path string, err error))
	// Copy puts the file at path on the clipboard, named as Save would name it for name and made, keeping a copy of its own so that path may be removed once done is called.
	Copy(cx *core.Scope, path string, made time.Time, name string, done func(error))
	// Remove deletes the file at path; a missing file is not an error.
	Remove(path string) error
}

// Deps are what the Controller works with. app.go passes the platform's; tests pass fakes.
type Deps struct {
	Recorder recorder.Recorder
	Media    media.Media
	Output   Output
	// GIF converts to GIF; nil makes a GIF export fail.
	GIF GIFEncoder
}

// Views open and close the app's views. app.go sets them; a nil function is skipped.
type Views struct {
	// OpenOverlay shows the selection overlay asking for a target of kind; it calls Select with the target, or Cancel. It keeps showing, as the countdown and then the recording's border, until CloseOverlay.
	OpenOverlay func(kind recorder.TargetKind)
	// CloseOverlay hides the overlay.
	CloseOverlay func()
	// OpenEditor shows the editor for the recording at path; it calls EditorClosed when the user closes it.
	OpenEditor func(path string)
	// CloseEditor closes the editor.
	CloseEditor func()
	// OpenPermission shows the window that guides the user to grant Screen Recording.
	OpenPermission func()
	// OpenOnboarding shows the first-run onboarding at step 0 (welcome), 1 (Screen Recording permission) or 2 (the shortcut); it calls FinishOnboarding when the user ends it.
	OpenOnboarding func(step int)
	// OpenSettings shows the settings window.
	OpenSettings func()
	// ShowError tells the user message, beyond the Error getter the views read.
	ShowError func(message string)
}

// Controller runs Reel: what is selected, recorded, edited and saved. Its methods and getters run on its scope's graph goroutine, where views and posted functions run; work that blocks runs on goroutines that post their results back.
type Controller struct {
	// Views opens the app's views; set it before the first action.
	Views Views

	cx   *core.Scope
	deps Deps
	// ctx is the app scope's context, which exports and starts get; see after for why not the caller's.
	ctx context.Context

	state      *core.Signal[State]
	kind       *core.Signal[recorder.TargetKind]
	target     *core.Signal[recorder.Target]
	left       *core.Signal[int]
	stats      *core.Signal[recorder.Stats]
	master     *core.Signal[string]
	progress   *core.Signal[float64]
	measured   *core.Signal[bool]
	discarding *core.Signal[bool]
	errMsg     *core.Signal[string]
	// noEncoder is set once the recorder reported that this system encodes no codec at all, which canRecord refuses and the record actions explain (checkEncoder).
	noEncoder *core.Signal[bool]
	// marked is set for markFlashTime after a zoom mark is recorded (ZoomMarked).
	marked *core.Signal[bool]
	prefs  *core.Signal[settings.Settings]
	// total is the seconds the running countdown started from, 0 when none runs.
	total *core.Signal[int]
	// notice is the notice showing, its zero value when none; noticeID numbers the notices made.
	notice   *core.Signal[Notice]
	noticeID int
	// codecNoticeDue is set while the codec fallback's notice waits for the recording to end, where the toast would be recorded and so stays hidden (Caps.ExcludesSelf false).
	codecNoticeDue bool
	// discarded is the recording DiscardRecording threw away, kept for Undo until UndoWindow passes; nil when none.
	discarded *discardedRecording

	// gen changes whenever a start, countdown or export is abandoned, so that what a goroutine posts for an older one is dropped.
	gen     int
	session recorder.Session
	// recFPS is the frame rate of the recording started last, and masterFPS that of master, which the editor's trim handles snap to.
	recFPS, masterFPS int
	// masterTarget is what master captured, which titles it in the editor; the selection's kind and target describe the latest selection instead, which a new selection changes while master stays.
	masterTarget recorder.Target
	// saving is the recording a Save or Save As is placing, which a new recording must not delete as it replaces the master; saved deals with it.
	saving       string
	stopTimer    func() bool
	stopPoll     func() bool
	stopDiscard  func() bool
	stopNotice   func() bool
	stopRemove   func() bool
	stopMarked   func() bool
	cancelExport context.CancelFunc
	// cancelStart cancels the Recorder.Start in progress, which closes a system picker it opened (Caps.PickDisplay, Caps.PickWindow); nil when none runs.
	cancelStart context.CancelFunc
	// pointer holds the pointer moves of the master's sidecar for the exports' camera.
	pointer pointerCache
}

// pointerCache holds the pointer moves of one recording, read from its sidecar once; exports read it from their goroutines.
type pointerCache struct {
	mu     sync.Mutex
	master string
	moves  []zoom.Move
}

// discardedRecording is a recording DiscardRecording finished and is about to delete.
type discardedRecording struct {
	path   string
	dur    time.Duration
	fps    int
	target recorder.Target
	// notice is the ID of the notice offering Undo.
	notice int
}

// Notice is a short message the views show over everything, as a toast, with an optional action such as Undo.
type Notice struct {
	// ID tells notices apart; a new notice, even of the same text, has a new one.
	ID int
	// Text is the message.
	Text string
	// Action labels the notice's button, "" for none; OnAction runs when it is pressed.
	Action   string
	OnAction func()
}

// NewController returns an idle Controller living in cx, normally the app's scope, with the settings stored in cx's storage. It opens no view: app.go wires Views, then calls Start.
func NewController(cx *core.Scope, deps Deps) *Controller {
	c := &Controller{
		cx:         cx,
		deps:       deps,
		state:      core.NewSignal(cx, StateIdle),
		kind:       core.NewSignal(cx, recorder.TargetRegion),
		target:     core.NewSignal(cx, recorder.Target{}),
		left:       core.NewSignal(cx, 0),
		stats:      core.NewSignal(cx, recorder.Stats{}),
		master:     core.NewSignal(cx, ""),
		progress:   core.NewSignal(cx, 0.0),
		measured:   core.NewSignal(cx, false),
		discarding: core.NewSignal(cx, false),
		errMsg:     core.NewSignal(cx, ""),
		noEncoder:  core.NewSignal(cx, false),
		marked:     core.NewSignal(cx, false),
		prefs:      core.NewSignalFunc(cx, settings.Load(cx), settings.Settings.Equal),
		total:      core.NewSignal(cx, 0),
		notice:     core.NewSignalFunc(cx, Notice{}, func(a, b Notice) bool { return a.ID == b.ID }),
	}
	cx.Run(func() { c.ctx = cx.Context() })
	// The language chosen in the settings, kept with them, applies from the start; "" follows the system's.
	if lang := c.prefs.GetUntracked().Language; lang != "" {
		cx.SetLocale(lang)
	}
	return c
}

// after runs fn on the graph goroutine after d, under the Controller's scope. Scope.AfterFunc and Scope.Context belong to the owner running when they are called, and the Controller's methods are called from views' handlers, whose owners go as those views rebuild, often because of the very state change the method makes; Run gives the timer to the Controller's scope instead.
func (c *Controller) after(d time.Duration, fn func()) (stop func() bool) {
	c.cx.Run(func() { stop = c.cx.AfterFunc(d, fn) })
	return stop
}

// ---- Getters; each subscribes the computation reading it ----

// State returns where the Controller is.
func (c *Controller) State() State { return c.state.Get() }

// Kind returns the kind of target being selected or recorded.
func (c *Controller) Kind() recorder.TargetKind { return c.kind.Get() }

// Target returns the target selected last.
func (c *Controller) Target() recorder.Target { return c.target.Get() }

// CountdownLeft returns the seconds the countdown has left, 0 outside StateCountdown.
func (c *Controller) CountdownLeft() int { return c.left.Get() }

// CountdownTotal returns the seconds the current countdown started from, for a ring that empties; 0 when none runs.
func (c *Controller) CountdownTotal() int { return c.total.Get() }

// Notice returns the notice showing and true, or false when there is none.
func (c *Controller) Notice() (Notice, bool) {
	n := c.notice.Get()
	return n, n.ID != 0
}

// Stats returns the running recording's progress, read every half second.
func (c *Controller) Stats() recorder.Stats { return c.stats.Get() }

// Master returns the path of the recording last stopped, which the editor shows; "" once it was saved or discarded.
func (c *Controller) Master() string { return c.master.Get() }

// MasterFPS returns the frame rate master was recorded at, 0 when unknown.
func (c *Controller) MasterFPS() int { return c.masterFPS }

// MasterTarget returns what master captured, its zero value (a region) when unknown.
func (c *Controller) MasterTarget() recorder.Target { return c.masterTarget }

// Progress returns how far an export is, from 0 to 1.
func (c *Controller) Progress() float64 { return c.progress.Get() }

// ProgressMeasured reports whether the running export has said how far it is: a GIF or a zoomed MP4 does, a trim does not, and Progress stays 0 through it.
func (c *Controller) ProgressMeasured() bool { return c.measured.Get() }

// ZoomMarked reports whether a zoom mark was recorded less than markFlashTime ago, which the HUD shows.
func (c *Controller) ZoomMarked() bool { return c.marked.Get() }

// Discarding reports whether the editor's recording was discarded and can still be brought back with Undo.
func (c *Controller) Discarding() bool { return c.discarding.Get() }

// Error returns the message of the last error, "" when there is none or it was dismissed.
func (c *Controller) Error() string { return c.errMsg.Get() }

// Settings returns the user's settings.
func (c *Controller) Settings() settings.Settings { return c.prefs.Get() }

// Recent returns the files saved last, newest first.
func (c *Controller) Recent() []string { return c.prefs.Get().Recent }

// Recorder returns the recorder, for the overlay's window list.
func (c *Controller) Recorder() recorder.Recorder { return c.deps.Recorder }

// Caps returns what the recorder can do on this system, the zero Caps without one. The views choose their flow by it rather than by GOOS.
func (c *Controller) Caps() recorder.Caps {
	if c.deps.Recorder == nil {
		return recorder.Caps{}
	}
	return c.deps.Recorder.Caps()
}

// CanChoose reports whether a target of kind can be chosen here: a window where windows are listed or a system picker chooses one, and a region and a display always, a region on the overlay or, where Caps.Still says the recorder takes frozen frames, on one of them. Whether the overlay's panels can be placed is a window's own capability in NSGo (desktop.CanPlaceWindows), which the app's scope cannot ask before opening one, so the recorder's Caps.Still decides instead.
func (c *Controller) CanChoose(kind recorder.TargetKind) bool {
	if c.deps.Recorder == nil {
		// Without a recorder nothing records; the views offer every kind, disabled.
		return true
	}
	caps := c.Caps()
	if kind == recorder.TargetWindow {
		return caps.ListWindows || caps.PickWindow
	}
	return true
}

// picked reports whether a target of kind is chosen by the system's picker, which Recorder.Start opens, rather than by the overlay.
func (c *Controller) picked(kind recorder.TargetKind) bool {
	caps := c.Caps()
	return kind == recorder.TargetDisplay && caps.PickDisplay || kind == recorder.TargetWindow && caps.PickWindow
}

// Media returns the media reader, for the editor's preview and estimates.
func (c *Controller) Media() media.Media { return c.deps.Media }

// ---- Settings and errors ----

// SetSettings normalizes s, stores it and makes it current; a new language applies at once. The error it returns says so in the user's language.
func (c *Controller) SetSettings(s settings.Settings) error {
	s = s.Normalize()
	if err := settings.Save(c.cx, s); err != nil {
		return c.failed(locales.ErrorSettings, err)
	}
	lang := c.prefs.GetUntracked().Language
	c.prefs.Set(s)
	if s.Language != lang {
		c.cx.SetLocale(s.Language)
	}
	return nil
}

// OpenSettings shows the settings window.
func (c *Controller) OpenSettings() { call(c.Views.OpenSettings) }

// ShowError makes err the current error and tells the user.
func (c *Controller) ShowError(err error) {
	msg := err.Error()
	c.errMsg.Set(msg)
	if c.Views.ShowError != nil {
		c.Views.ShowError(msg)
	}
}

// userError is an error as the user reads it: what failed, in the language the app shows, with the error that made it fail, whose words the system or a library wrote, in it.
type userError struct {
	msg string
	err error
}

func (e *userError) Error() string { return e.msg }
func (e *userError) Unwrap() error { return e.err }

// failed returns err as the user reads it: what says what failed in the language the app shows, with err's words as its detail.
func (c *Controller) failed(what func(cx *core.Scope, detail string) string, err error) error {
	return &userError{msg: what(c.cx, err.Error()), err: err}
}

// DismissError clears the current error.
func (c *Controller) DismissError() { c.errMsg.Set("") }

// Start opens the first-run onboarding at its first step unless the user has been through it, and checks that the system has a video encoder; app.go calls it once Views are set.
func (c *Controller) Start() {
	c.checkEncoder()
	if !c.prefs.GetUntracked().OnboardingDone && c.Views.OpenOnboarding != nil {
		c.Views.OpenOnboarding(0)
	}
}

// checkEncoder asks the recorder for its codecs on a goroutine, as the first answer may probe the encoders, and sets noEncoder when it found none or has no encoder at all. Until the answer comes a recording may start, and Recorder.Start reports a missing encoder itself; other errors, such as a platform without capture, are left to the paths that report them.
func (c *Controller) checkEncoder() {
	rec := c.deps.Recorder
	if rec == nil {
		return
	}
	ctx := c.ctx
	go func() {
		codecs, err := rec.Codecs(ctx)
		if (err == nil && len(codecs) == 0) || errors.Is(err, recorder.ErrNoEncoder) {
			c.cx.Post(func() { c.noEncoder.Set(true) })
		}
	}()
}

// FinishOnboarding records that the user went through onboarding, so it does not open again, and starts selecting a target of the quick panel's mode when record is true. The onboarding closes its own window.
func (c *Controller) FinishOnboarding(record bool) {
	s := c.prefs.GetUntracked()
	s.OnboardingDone = true
	if err := c.SetSettings(s); err != nil {
		c.ShowError(err)
	}
	if record {
		c.StartSelect(c.prefs.GetUntracked().Mode)
	}
}

// SetMode stores k as the quick panel's mode, which it offers next time.
func (c *Controller) SetMode(k recorder.TargetKind) {
	s := c.prefs.GetUntracked()
	s.Mode = k
	if err := c.SetSettings(s); err != nil {
		c.ShowError(err)
	}
}

// SetAspect stores a, one of settings.Aspects' names, as the region's aspect ratio; anything else stores a free region.
func (c *Controller) SetAspect(a string) {
	s := c.prefs.GetUntracked()
	s.Aspect = a
	if err := c.SetSettings(s); err != nil {
		c.ShowError(err)
	}
}

// ---- Notices ----

// Notify shows a notice of text, replacing the one showing. With an action, labelled action and running onAction when pressed, it stays UndoWindow; without, 3 seconds.
func (c *Controller) Notify(text, action string, onAction func()) {
	c.stop(&c.stopNotice)
	c.noticeID++
	id := c.noticeID
	c.notice.Set(Notice{ID: id, Text: text, Action: action, OnAction: onAction})
	d := noticeTime
	if action != "" {
		d = UndoWindow
	}
	c.stopNotice = c.after(d, func() {
		if c.notice.GetUntracked().ID == id {
			c.stopNotice = nil
			c.notice.Set(Notice{})
		}
	})
}

// DismissNotice hides the notice showing.
func (c *Controller) DismissNotice() {
	c.stop(&c.stopNotice)
	c.notice.Set(Notice{})
}

// noticeIs reports whether the notice showing is the one numbered id.
func (c *Controller) noticeIs(id int) bool { return id != 0 && c.notice.GetUntracked().ID == id }

// ---- Selecting and recording ----

// Toggle is the hot key's and the tray icon's action: it starts selecting a region when idle, stops a running recording, cancels a selection, countdown or start, and brings the editor to the front while a recording is in it.
func (c *Controller) Toggle() {
	switch c.state.GetUntracked() {
	case StateIdle:
		c.StartSelect(recorder.TargetRegion)
	case StateSelecting, StateCountdown, StateStarting:
		c.Cancel()
	case StateRecording:
		c.Stop()
	case StateEditing, StateExporting:
		if master := c.master.GetUntracked(); master != "" && c.Views.OpenEditor != nil {
			c.Views.OpenEditor(master)
		}
	}
}

// StartSelect asks for a target of kind with the overlay, when idle and c has the backends a recording needs. Without Screen Recording permission it opens the permission window instead.
func (c *Controller) StartSelect(kind recorder.TargetKind) {
	if c.state.GetUntracked() != StateIdle || !c.mayRecord() {
		return
	}
	// A recording discarded a moment ago goes now: Undo would open its editor over the new selection.
	c.finishDiscardRecording()
	c.DismissError()
	c.cx.PermissionStatus(core.PermissionScreenRecording, func(s core.PermissionStatus) {
		if c.state.GetUntracked() != StateIdle {
			return
		}
		if !s.Allowed() {
			call(c.Views.OpenPermission)
			return
		}
		c.kind.Set(kind)
		c.state.Set(StateSelecting)
		if c.picked(kind) {
			c.startPicked(kind)
			return
		}
		if c.Views.OpenOverlay != nil {
			c.Views.OpenOverlay(kind)
		}
	})
}

// startPicked starts recording a target of kind that the system's picker chooses as Recorder.Start opens it, without the overlay or a countdown: the picker is the user's last step, and a countdown before it would run out before the choice. The target names the main display as a hint and for its scale; a dismissed picker goes back to idle without a word.
func (c *Controller) startPicked(kind recorder.TargetKind) {
	t := recorder.Target{Kind: kind, Scale: 1}
	d := mainDisplay(core.Untracked(c.cx, c.cx.Env().Displays))
	t.DisplayID = d.ID
	if d.Scale > 0 {
		t.Scale = float64(d.Scale)
	}
	c.target.Set(t)
	c.StartRecording()
}

// recorderDisplays is displays as a recorder whose system picker chooses the display is told them, to name the one picked.
func recorderDisplays(displays []core.DisplayInfo) []recorder.Display {
	out := make([]recorder.Display, len(displays))
	for i, d := range displays {
		out[i] = recorder.Display{ID: d.ID, Frame: geom.FromBounds(d.Frame)}
	}
	return out
}

// Select records t, the overlay's choice, after the countdown the settings ask for. A region is remembered for the next selection.
func (c *Controller) Select(t recorder.Target) {
	if c.state.GetUntracked() != StateSelecting {
		return
	}
	c.kind.Set(t.Kind)
	c.target.Set(t)
	if t.Kind == recorder.TargetRegion {
		s := c.prefs.GetUntracked()
		s.LastRegion = &settings.SavedRegion{DisplayID: t.DisplayID, Rect: t.Rect}
		if err := c.SetSettings(s); err != nil {
			c.ShowError(err)
		}
	}
	c.countdown()
}

// countdown counts down the settings' seconds, then starts recording; with 0 seconds it starts at once.
func (c *Controller) countdown() {
	n := c.prefs.GetUntracked().Countdown
	if n <= 0 {
		c.StartRecording()
		return
	}
	c.gen++
	gen := c.gen
	c.state.Set(StateCountdown)
	c.total.Set(n)
	c.left.Set(n)
	var tick func()
	tick = func() {
		if c.gen != gen || c.state.GetUntracked() != StateCountdown {
			return
		}
		left := c.left.GetUntracked() - 1
		c.left.Set(left)
		if left <= 0 {
			c.stopTimer = nil
			c.StartRecording()
			return
		}
		c.stopTimer = c.after(time.Second, tick)
	}
	c.stopTimer = c.after(time.Second, tick)
}

// SkipCountdown starts recording at once during the countdown; at any other time it does nothing.
func (c *Controller) SkipCountdown() {
	if c.state.GetUntracked() == StateCountdown {
		c.StartRecording()
	}
}

// StartRecording starts recording the selected target now, skipping what is left of the countdown.
func (c *Controller) StartRecording() {
	switch c.state.GetUntracked() {
	case StateSelecting, StateCountdown:
	default:
		return
	}
	c.stop(&c.stopTimer)
	c.left.Set(0)
	c.total.Set(0)
	out, err := c.deps.Output.TempPath(".mp4")
	if err != nil {
		c.fail(err)
		return
	}
	c.gen++
	gen := c.gen
	c.state.Set(StateStarting)
	t, opts := c.target.GetUntracked(), c.prefs.GetUntracked().Options(out)
	// The pointer sidecar needs no permission and costs little, so every recording records it where the recorder can.
	opts.Input = c.deps.Recorder.Caps().Input
	opts.Displays = recorderDisplays(core.Untracked(c.cx, c.cx.Env().Displays))
	c.recFPS = opts.FPS
	// The start gets its own context, which Cancel cancels: a system picker Start opened goes away with the start instead of waiting for the user's choice. It bounds only the start, so ending it once Start returns leaves the session running.
	ctx, cancel := context.WithCancel(c.ctx)
	c.cancelStart = cancel
	rec := c.deps.Recorder
	go func() {
		if codec, ok := fallbackCodec(ctx, rec, opts.Codec); ok {
			opts.Codec = codec
			c.cx.Post(c.codecFellBack)
		}
		sess, err := rec.Start(ctx, t, opts)
		c.cx.Post(func() { c.started(gen, sess, err) })
	}()
}

// fallbackCodec returns H.264 and true when rec reports that it cannot encode codec but can encode H.264, as when HEVC was chosen on another machine or before a driver change, which Start would reject. It returns false for H.264 itself, which needs no query, and when the query fails, leaving Start to report what is wrong. It may block while the recorder probes its encoders, so it runs on the start's goroutine.
func fallbackCodec(ctx context.Context, rec recorder.Recorder, codec recorder.Codec) (recorder.Codec, bool) {
	if codec == recorder.CodecH264 {
		return "", false
	}
	codecs, err := rec.Codecs(ctx)
	if err != nil || slices.Contains(codecs, codec) || !slices.Contains(codecs, recorder.CodecH264) {
		return "", false
	}
	return recorder.CodecH264, true
}

// codecFellBack stores H.264 as the codec, which a recording is starting with in place of the stored one this system cannot encode, and tells the user. Storing it is what makes the notice show once: the next recording finds H.264 stored. Where the HUD hides the toast while recording, the notice waits for the recording to end (showDueNotice), so that it does not expire unseen.
func (c *Controller) codecFellBack() {
	s := c.prefs.GetUntracked()
	if s.Codec == recorder.CodecH264 {
		return
	}
	s.Codec = recorder.CodecH264
	if err := c.SetSettings(s); err != nil {
		c.ShowError(err)
	}
	if !c.Caps().ExcludesSelf && recordingState(c.state.GetUntracked()) {
		c.codecNoticeDue = true
		return
	}
	c.Notify(locales.NoticeCodecFallback(c.cx), "", nil)
}

// showDueNotice shows the codec fallback's notice codecFellBack held back while recording; the state has just left the recording states.
func (c *Controller) showDueNotice() {
	if !c.codecNoticeDue {
		return
	}
	c.codecNoticeDue = false
	c.Notify(locales.NoticeCodecFallback(c.cx), "", nil)
}

// started takes the result of Recorder.Start on the graph goroutine.
func (c *Controller) started(gen int, sess recorder.Session, err error) {
	if gen == c.gen {
		c.endStart()
	}
	if gen != c.gen || c.state.GetUntracked() != StateStarting {
		if sess != nil {
			go sess.Cancel()
		}
		return
	}
	if err != nil {
		c.fail(err)
		return
	}
	c.session = sess
	c.stats.Set(recorder.Stats{})
	c.state.Set(StateRecording)
	c.poll(sess)
	go func() {
		err := <-sess.Done()
		c.cx.Post(func() { c.ended(sess, err) })
	}()
}

// poll reads sess's stats every pollInterval while it runs.
func (c *Controller) poll(sess recorder.Session) {
	c.stopPoll = c.after(pollInterval, func() {
		if c.session != sess {
			return
		}
		c.stats.Set(sess.Stats())
		c.poll(sess)
	})
}

// ended takes the end of sess the system reported; ends Stop, Restart and Cancel caused are ignored, as they no longer hold the session. A recording stopped outside the app, as from the menu bar's screen recording indicator, is complete and is kept as Stop keeps it. A revoked permission throws the recording away and opens the permission window; any other failure, of the capture or of the encoder, keeps what was recorded when it plays (finish).
func (c *Controller) ended(sess recorder.Session, err error) {
	if c.session != sess || err == nil {
		return
	}
	if errors.Is(err, recorder.ErrStoppedBySystem) {
		c.Stop()
		return
	}
	if errors.Is(err, recorder.ErrPermission) {
		c.dropSession()
		go sess.Cancel()
		c.fail(err)
		return
	}
	c.finish(c.dropSession(), err)
}

// MarkZoom records a zoom mark at the pointer in the running recording's sidecar, for the zoom-marker shortcut, and flashes the HUD to confirm it; at any other time, or when the recorder writes no sidecar, it does nothing.
func (c *Controller) MarkZoom() {
	if c.state.GetUntracked() != StateRecording || c.session == nil || !c.deps.Recorder.Caps().Input {
		return
	}
	c.session.Mark()
	c.NoteZoomMark()
}

// NoteZoomMark tells the HUD that the capture side recorded a zoom mark in the running recording, so that it shows so for markFlashTime; a mark noted while the flash shows starts it again. It does nothing outside a recording. MarkZoom calls it once the session took the mark.
func (c *Controller) NoteZoomMark() {
	if c.state.GetUntracked() != StateRecording {
		return
	}
	c.stop(&c.stopMarked)
	c.marked.Set(true)
	c.stopMarked = c.after(markFlashTime, func() {
		c.stopMarked = nil
		c.marked.Set(false)
	})
}

// Stop ends the running recording and opens it in the editor.
func (c *Controller) Stop() {
	if c.state.GetUntracked() != StateRecording {
		return
	}
	c.finish(c.dropSession(), nil)
}

// finish stops sess, whose recording ended with cause (nil for the user's Stop), and opens its file in the editor. When the recording failed, or Stop did, the file is kept only when it plays, with a notice that the recording ended early: a display unplugged, a GPU reset or a full disk then leaves what was recorded instead of nothing. A file that does not play is deleted, with its sidecar, and the failure is reported.
func (c *Controller) finish(sess recorder.Session, cause error) {
	fps, target := c.recFPS, c.target.GetUntracked()
	c.state.Set(StateStopping)
	go func() {
		path, err := sess.Stop()
		if cause == nil {
			cause = err
		}
		kept := cause == nil || c.playable(path)
		if !kept {
			if rerr := sess.Cancel(); rerr != nil {
				cause = errors.Join(cause, rerr)
			}
		}
		c.cx.Post(func() {
			if c.state.GetUntracked() != StateStopping {
				return
			}
			if !kept {
				c.fail(cause)
				return
			}
			c.masterFPS, c.masterTarget = fps, target
			c.OpenEditor(path)
			if cause != nil {
				log.Printf("ui: kept a recording that ended early: %v", cause)
				c.Notify(locales.NoticeRecordingKept(c.cx), "", nil)
			}
		})
	}()
}

// playable reports whether the recording at path can be opened in the editor: the media layer reads it and it lasts. It runs on any goroutine.
func (c *Controller) playable(path string) bool {
	if path == "" {
		return false
	}
	info, err := c.deps.Media.Probe(path)
	return err == nil && info.Duration > 0
}

// DiscardRecording ends the running recording and throws it away after UndoWindow: the file is finished, the overlay closes and a notice offers Undo, which opens it in the editor (UndoDiscardRecording). A new selection deletes it at once.
func (c *Controller) DiscardRecording() {
	if c.state.GetUntracked() != StateRecording {
		return
	}
	dur, fps, target := c.stats.GetUntracked().Duration, c.recFPS, c.target.GetUntracked()
	sess := c.dropSession()
	c.gen++
	gen := c.gen
	c.state.Set(StateStopping)
	go func() {
		path, err := sess.Stop()
		if err != nil {
			// The user is throwing the recording away, so what a failed Stop left of it goes now rather than with the cache's cleanup.
			if rerr := sess.Cancel(); rerr != nil {
				err = errors.Join(err, rerr)
			}
		}
		c.cx.Post(func() {
			if gen != c.gen || c.state.GetUntracked() != StateStopping {
				if err == nil {
					c.remove(path)
				}
				return
			}
			if err != nil {
				c.fail(err)
				return
			}
			c.toIdle()
			c.finishDiscardRecording()
			c.Notify(locales.NoticeDiscarded(c.cx, Clock(dur)), locales.NoticeUndo(c.cx), c.UndoDiscardRecording)
			c.discarded = &discardedRecording{path: path, dur: dur, fps: fps, target: target, notice: c.noticeID}
			c.stopRemove = c.after(UndoWindow, c.finishDiscardRecording)
		})
	}()
}

// UndoDiscardRecording brings back the recording DiscardRecording threw away, opening it in the editor as Stop would, while idle and within UndoWindow; otherwise it does nothing.
func (c *Controller) UndoDiscardRecording() {
	d := c.discarded
	if d == nil || c.state.GetUntracked() != StateIdle {
		return
	}
	c.stop(&c.stopRemove)
	c.discarded = nil
	if c.noticeIs(d.notice) {
		c.DismissNotice()
	}
	// Through StateStopping, OpenEditor replaces a recording closed unsaved, deleting it, as after Stop.
	c.state.Set(StateStopping)
	c.masterFPS, c.masterTarget = d.fps, d.target
	c.OpenEditor(d.path)
}

// finishDiscardRecording deletes the recording DiscardRecording threw away, if any, and takes its notice down.
func (c *Controller) finishDiscardRecording() {
	c.stop(&c.stopRemove)
	d := c.discarded
	if d == nil {
		return
	}
	c.discarded = nil
	if c.noticeIs(d.notice) {
		c.DismissNotice()
	}
	c.remove(d.path)
}

// Restart throws the running recording away and records the same target again, after the countdown; a target the system's picker chooses starts at once, as startPicked does, since its picker opens again and a countdown before it would run out before the choice.
func (c *Controller) Restart() {
	if c.state.GetUntracked() != StateRecording {
		return
	}
	c.cancelSession(c.dropSession())
	c.state.Set(StateSelecting)
	if c.picked(c.target.GetUntracked().Kind) {
		c.StartRecording()
		return
	}
	c.countdown()
}

// Cancel abandons what is in progress: a selection, countdown, start or recording (whose file is deleted) goes back to idle, and an export back to the editor.
func (c *Controller) Cancel() {
	switch c.state.GetUntracked() {
	case StateSelecting, StateCountdown, StateStarting:
		c.gen++
		c.stop(&c.stopTimer)
		c.endStart()
		c.toIdle()
	case StateRecording:
		c.cancelSession(c.dropSession())
		c.toIdle()
	case StateExporting:
		c.CancelExport()
	}
}

// endStart cancels the context of the Recorder.Start in progress, if any: it gives up a start still running and releases the context of one that returned.
func (c *Controller) endStart() {
	if c.cancelStart != nil {
		c.cancelStart()
		c.cancelStart = nil
	}
}

// dropSession detaches the running session and stops polling it.
func (c *Controller) dropSession() recorder.Session {
	sess := c.session
	c.session = nil
	c.stop(&c.stopPoll)
	c.stats.Set(recorder.Stats{})
	return sess
}

// cancelSession cancels sess on a goroutine and reports a failure to delete its file.
func (c *Controller) cancelSession(sess recorder.Session) {
	go func() {
		if err := sess.Cancel(); err != nil {
			c.cx.Post(func() { c.ShowError(c.failed(locales.ErrorDelete, err)) })
		}
	}()
}

// captureRefused is what a refused capture shows where no app permission gates screen capture (core.PermissionNotGated), as when a Wayland desktop's portal refuses it: the permission window, which guides the user to a setting that is not there, does not open.
func (c *Controller) captureRefused() error { return errors.New(locales.ErrorCaptureRefused(c.cx)) }

// fail goes back to idle and reports err; a refused permission opens the permission window instead where the system gates screen capture by one, and a system picker the user dismissed says nothing.
func (c *Controller) fail(err error) {
	c.toIdle()
	if errors.Is(err, recorder.ErrPickerCancelled) {
		return
	}
	if errors.Is(err, recorder.ErrPermission) {
		c.cx.PermissionStatus(core.PermissionScreenRecording, func(s core.PermissionStatus) {
			if s == core.PermissionNotGated {
				c.ShowError(c.captureRefused())
				return
			}
			call(c.Views.OpenPermission)
		})
		return
	}
	c.ShowError(c.failed(locales.ErrorRecord, err))
}

// toIdle goes back to idle and hides the overlay.
func (c *Controller) toIdle() {
	c.left.Set(0)
	c.total.Set(0)
	c.state.Set(StateIdle)
	call(c.Views.CloseOverlay)
	c.showDueNotice()
}

// ---- Editing ----

// OpenEditor opens the recording at path in the editor, after a recording stops or to reopen one closed unsaved. A new recording replaces the one closed unsaved, which is deleted.
func (c *Controller) OpenEditor(path string) {
	switch c.state.GetUntracked() {
	case StateIdle:
	case StateStopping:
		if old := c.master.GetUntracked(); old != "" && old != path && old != c.saving {
			if err := c.deps.Output.Remove(old); err != nil {
				c.ShowError(c.failed(locales.ErrorDelete, err))
			}
		}
	default:
		return
	}
	c.state.Set(StateEditing)
	c.master.Set(path)
	c.discarding.Set(false)
	call(c.Views.CloseOverlay)
	// The editor shows this notice in its window (watchNotices).
	c.showDueNotice()
	if c.Views.OpenEditor != nil {
		c.Views.OpenEditor(path)
	}
}

// EditorClosed is the editor's report that the user closed it. A discarded recording is deleted now; one closed unsaved stays in the cache as Master until the next is stopped, and OpenEditor reopens it, as the tray menu's Open Last Recording does.
func (c *Controller) EditorClosed() {
	if c.discarding.GetUntracked() {
		c.finishDiscard()
		return
	}
	switch c.state.GetUntracked() {
	case StateEditing, StateExporting:
		c.abandonExport()
		c.state.Set(StateIdle)
	}
}

// Discard throws the edited recording away after UndoWindow, during which Undo brings it back.
func (c *Controller) Discard() {
	if c.state.GetUntracked() != StateEditing || c.discarding.GetUntracked() {
		return
	}
	c.discarding.Set(true)
	c.stopDiscard = c.after(UndoWindow, c.finishDiscard)
}

// Undo brings back the recording Discard threw away.
func (c *Controller) Undo() {
	if !c.discarding.GetUntracked() {
		return
	}
	c.stop(&c.stopDiscard)
	c.discarding.Set(false)
}

// finishDiscard deletes the discarded recording and closes the editor.
func (c *Controller) finishDiscard() {
	c.stop(&c.stopDiscard)
	c.discarding.Set(false)
	if master := c.master.GetUntracked(); master != "" {
		if err := c.deps.Output.Remove(master); err != nil {
			c.ShowError(c.failed(locales.ErrorDelete, err))
		}
	}
	c.master.Set("")
	c.masterTarget = recorder.Target{}
	c.state.Set(StateIdle)
	call(c.Views.CloseEditor)
}

// Save exports e and saves it to the save directory, revealing it in the file manager, then closes the editor.
func (c *Controller) Save(e Export) {
	c.export(e, func(x exportRun) {
		c.saving = x.master
		s := c.prefs.GetUntracked()
		c.deps.Output.Save(c.cx, x.path, x.made, e.Name, s, func(saved, token string, err error) {
			c.refreshToken(s.SaveDirToken, token)
			c.saved(x, saved, err)
		})
	})
}

// refreshToken stores token, the save directory's refreshed grant, in place of old, unless the user chose another directory meanwhile.
func (c *Controller) refreshToken(old, token string) {
	s := c.prefs.GetUntracked()
	if token == "" || s.SaveDirToken != old {
		return
	}
	s.SaveDirToken = token
	if err := c.SetSettings(s); err != nil {
		c.ShowError(err)
	}
}

// SaveAs exports e and saves it where the user picks, then closes the editor; when the user cancels, the editor stays. cx is the editor's scope, so the save dialog is a sheet on the editor, which cannot close under it.
func (c *Controller) SaveAs(cx *core.Scope, e Export) {
	c.export(e, func(x exportRun) {
		c.saving = x.master
		c.deps.Output.SaveAs(cx, x.path, x.made, e.Name, func(saved string, err error) {
			c.saved(x, saved, err)
		})
	})
}

// Copy exports e and puts the file on the clipboard; the editor stays.
func (c *Controller) Copy(e Export) {
	c.export(e, func(x exportRun) {
		c.deps.Output.Copy(c.cx, x.path, x.made, e.Name, func(err error) {
			x.done()
			x.remove()
			if err != nil {
				c.ShowError(c.failed(locales.ErrorCopy, err))
				return
			}
			c.Notify(locales.NoticeCopied(c.cx), "", nil)
		})
	})
}

// saved finishes Save and SaveAs: x's file was moved to saved, or the user cancelled when saved is "". The saved file goes to Recent in any case, but the editor is closed only while x's recording is still the master: a recording stopped since, with its editor, stays as it is, and x's recording, which it replaced, is deleted whether or not the save succeeded.
func (c *Controller) saved(x exportRun, saved string, err error) {
	x.done()
	if c.saving == x.master {
		c.saving = ""
	}
	current := c.master.GetUntracked() == x.master
	if err != nil || saved == "" {
		x.remove()
		if !current {
			c.remove(x.master)
		}
		if err != nil {
			c.ShowError(c.failed(locales.ErrorSave, err))
		}
		return
	}
	if err := c.SetSettings(c.prefs.GetUntracked().AddRecent(saved)); err != nil {
		c.ShowError(err)
	}
	c.Notify(locales.NoticeSaved(c.cx, filepath.Base(filepath.Dir(saved))), "", nil)
	if x.master != x.path {
		c.remove(x.master)
	}
	if !current {
		return
	}
	c.master.Set("")
	c.masterTarget = recorder.Target{}
	// The master is kept while the editor is closed and through a new selection, countdown or recording, which the save must not end.
	switch c.state.GetUntracked() {
	case StateEditing, StateExporting:
		c.abandonExport()
		c.state.Set(StateIdle)
		call(c.Views.CloseEditor)
	}
}

// CancelExport stops a running export and goes back to the editor.
func (c *Controller) CancelExport() {
	if c.state.GetUntracked() != StateExporting {
		return
	}
	c.abandonExport()
	c.state.Set(StateEditing)
}

// abandonExport cancels the running export, if any, so that its result is dropped.
func (c *Controller) abandonExport() {
	c.gen++
	if c.cancelExport != nil {
		c.cancelExport()
		c.cancelExport = nil
	}
	c.progress.Set(0)
	c.measured.Set(false)
}

// remove deletes the file at path, reporting a failure.
func (c *Controller) remove(path string) {
	if err := c.deps.Output.Remove(path); err != nil {
		c.ShowError(c.failed(locales.ErrorDelete, err))
	}
}

// exportRun is a finished export that Save, Save As or Copy is placing.
type exportRun struct {
	c *Controller
	// gen is the Controller's gen when the export started, and master the recording it was made from.
	gen    int
	master string
	// path is the file made, master itself for a whole MP4; made is the recording's time, the master's modification time, which the editor's drag link is named for too.
	path string
	made time.Time
}

// done goes back from StateExporting to StateEditing, unless the export was abandoned or the state moved on meanwhile.
func (x exportRun) done() {
	c := x.c
	if c.gen == x.gen && c.state.GetUntracked() == StateExporting {
		c.state.Set(StateEditing)
		c.progress.Set(0)
		c.measured.Set(false)
	}
}

// remove deletes the export's file, unless it is the master itself.
func (x exportRun) remove() {
	if x.path != x.master {
		x.c.remove(x.path)
	}
}

// export renders e from the master on a goroutine, then hands the result to then on the graph goroutine, in StateExporting; then calls its done once it has finished with the file.
func (c *Controller) export(e Export, then func(x exportRun)) {
	if c.state.GetUntracked() != StateEditing || c.discarding.GetUntracked() {
		return
	}
	c.gen++
	gen := c.gen
	master, fps := c.master.GetUntracked(), c.masterFPS
	ctx, cancel := context.WithCancel(c.ctx)
	c.cancelExport = cancel
	c.progress.Set(0)
	c.measured.Set(false)
	c.state.Set(StateExporting)
	progress := func(p float64) {
		c.cx.Post(func() {
			if c.gen == gen {
				c.progress.Set(p)
				c.measured.Set(true)
			}
		})
	}
	go func() {
		path, err := c.render(ctx, master, e, fps, progress)
		made := time.Now()
		if st, err := os.Stat(master); err == nil {
			made = st.ModTime()
		}
		c.cx.Post(func() {
			cancel()
			if c.gen != gen || c.state.GetUntracked() != StateExporting {
				if err == nil && path != master {
					c.deps.Output.Remove(path)
				}
				return
			}
			c.cancelExport = nil
			if err != nil {
				c.state.Set(StateEditing)
				c.progress.Set(0)
				c.measured.Set(false)
				c.ShowError(c.failed(locales.ErrorExport, err))
				return
			}
			c.progress.Set(1)
			then(exportRun{c: c, gen: gen, master: master, path: path, made: made})
		})
	}()
}

// render makes the file e asks for from master, recorded at fps frames a second (0 when unknown): master itself for a whole MP4 without zoom, a trimmed MP4, an MP4 re-encoded with its zoom when one shows in the range, or a GIF, in a temporary file. It runs on any goroutine.
func (c *Controller) render(ctx context.Context, master string, e Export, fps int, progress func(float64)) (string, error) {
	view := c.view(master, e)
	switch e.Format {
	case settings.FormatMP4:
		info, err := c.deps.Media.Probe(master)
		if err != nil {
			return "", err
		}
		if view == nil && e.Range.Whole(info.Duration) {
			return master, nil
		}
		out, err := c.deps.Output.TempPath(settings.FormatMP4.Ext())
		if err != nil {
			return "", err
		}
		if view != nil {
			// The recording's own rate, so the zoom moves as smoothly as the recording did; the nominal rate of a variable frame rate file is only its average, the fallback when the recording's is unknown.
			if fps <= 0 {
				fps = int(math.Round(info.FPS))
			}
			if fps <= 0 {
				fps = settings.Defaults().FPS
			}
			err = c.deps.Media.Render(ctx, master, out, e.Range, view, fps, progress)
		} else {
			err = c.deps.Media.Trim(ctx, master, out, e.Range)
		}
		if err != nil {
			c.deps.Output.Remove(out)
			return "", err
		}
		return out, nil
	case settings.FormatGIF:
		if c.deps.GIF == nil {
			return "", errors.New("GIF export is not available")
		}
		out, err := c.deps.Output.TempPath(settings.FormatGIF.Ext())
		if err != nil {
			return "", err
		}
		if err := c.deps.GIF(ctx, c.deps.Media, master, e.Range, e.GIFFPS, e.GIFScale, view, out, progress); err != nil {
			c.deps.Output.Remove(out)
			return "", err
		}
		return out, nil
	}
	return "", fmt.Errorf("unknown format %q", e.Format)
}

// view returns the camera over e.Zooms, following the pointer moves of master's sidecar, or nil when no segment shows within e.Range, so that the export cuts or scales whole frames. Its settings are zoom.Default(), as the editor's preview's are. It runs on any goroutine.
func (c *Controller) view(master string, e Export) media.View {
	end := e.Range.End
	if end <= 0 {
		end = math.MaxInt64
	}
	if !slices.ContainsFunc(e.Zooms, func(s zoom.Segment) bool { return s.Start < end && e.Range.Start < s.End }) {
		return nil
	}
	cam := zoom.NewCamera(e.Zooms, c.moves(master), zoom.Default())
	if !cam.Active(e.Range.Start, end) {
		return nil
	}
	return cam.At
}

// moves returns the pointer moves of master's sidecar, reading it only when master changed. A recording without a sidecar, or with one that cannot be read, has none, and the camera then stays on each segment's anchor rather than failing the export. It runs on any goroutine.
func (c *Controller) moves(master string) []zoom.Move {
	p := &c.pointer
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.master != master {
		t, _ := input.Load(input.Path(master))
		_, p.moves, _ = zoom.FromTrack(t)
		p.master = master
	}
	return p.moves
}

// stop stops the timer *stop holds, if any, and forgets it.
func (c *Controller) stop(stop *func() bool) {
	if *stop != nil {
		(*stop)()
		*stop = nil
	}
}

// call calls fn unless it is nil.
func call(fn func()) {
	if fn != nil {
		fn()
	}
}
