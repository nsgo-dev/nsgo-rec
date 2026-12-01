// Package ui is Rec's interface: the Controller that runs a recording from selection to saved file, and the views (tray, overlay, editor, settings, permission) that show it.
//
// The Controller owns the state; views read it through its getters, which subscribe the computation reading them, and act through its methods. Views do not reference each other: app.go builds the Controller, then fills Controller.Views with the functions that open each view, so each view file compiles on its own.
package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/media"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/settings"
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

// UndoWindow is how long a discarded recording can be brought back.
const UndoWindow = 5 * time.Second

// Export says what to make of the recording being edited.
type Export struct {
	// Format is the file format.
	Format settings.Format
	// Range is the part to keep.
	Range media.Range
	// GIFFPS and GIFScale are the GIF's frame rate and its size in percent; MP4 ignores them.
	GIFFPS, GIFScale int
}

// GIFEncoder writes the part r of the recording master to out as an animated GIF at fps frames per second and scale percent of its size, reading frames through m, and reports progress from 0 to 1. It stops with ctx's error when ctx is done. The gif package provides it; app.go wires it.
type GIFEncoder func(ctx context.Context, m media.Media, master string, r media.Range, fps, scale int, out string, progress func(float64)) error

// Output places files: temporary ones, saved ones and the clipboard's. The output package implements it. The methods taking a scope run on that scope's graph goroutine and call done there.
type Output interface {
	// TempPath returns a new path, not yet existing, in the app's cache directory, ending in ext (".mp4" or ".gif"); its directory exists.
	TempPath(ext string) (string, error)
	// Save moves src into the save directory s names (s.SaveDir, or ~/Movies/Rec) under a new name for the recording's time made and its format, such as "Recording 2026-12-01 at 10.39.27.mp4", reveals it in Finder and calls done with its path. token is the save directory's refreshed grant, which replaces s.SaveDirToken, or "" when it did not change.
	Save(cx *core.Scope, src string, made time.Time, s settings.Settings, done func(path, token string, err error))
	// SaveAs asks the user where to save src with the system's dialog, suggesting the name Save would give it, moves it there and calls done with its path; done gets "" and nil when the user cancels, and src stays.
	SaveAs(cx *core.Scope, src string, made time.Time, done func(path string, err error))
	// Copy puts the file at path on the clipboard, named for the recording's time made, keeping a copy of its own so that path may be removed once done is called.
	Copy(cx *core.Scope, path string, made time.Time, done func(error))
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
	// OpenSettings shows the settings window.
	OpenSettings func()
	// ShowError tells the user message, beyond the Error getter the views read.
	ShowError func(message string)
}

// Controller runs Rec: what is selected, recorded, edited and saved. Its methods and getters run on its scope's graph goroutine, where views and posted functions run; work that blocks runs on goroutines that post their results back.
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
	discarding *core.Signal[bool]
	errMsg     *core.Signal[string]
	prefs      *core.Signal[settings.Settings]

	// gen changes whenever a start, countdown or export is abandoned, so that what a goroutine posts for an older one is dropped.
	gen     int
	session recorder.Session
	// recFPS is the frame rate of the recording started last, and masterFPS that of master, which the editor's trim handles snap to.
	recFPS, masterFPS int
	// saving is the recording a Save or Save As is placing, which a new recording must not delete as it replaces the master; saved deals with it.
	saving       string
	stopTimer    func() bool
	stopPoll     func() bool
	stopDiscard  func() bool
	cancelExport context.CancelFunc
}

// NewController returns an idle Controller living in cx, normally the app's scope, with the settings stored in cx's storage.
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
		discarding: core.NewSignal(cx, false),
		errMsg:     core.NewSignal(cx, ""),
		prefs:      core.NewSignalFunc(cx, settings.Load(cx), settings.Settings.Equal),
	}
	cx.Run(func() { c.ctx = cx.Context() })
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

// Stats returns the running recording's progress, read every half second.
func (c *Controller) Stats() recorder.Stats { return c.stats.Get() }

// Master returns the path of the recording last stopped, which the editor shows; "" once it was saved or discarded.
func (c *Controller) Master() string { return c.master.Get() }

// MasterFPS returns the frame rate master was recorded at, 0 when unknown.
func (c *Controller) MasterFPS() int { return c.masterFPS }

// Progress returns how far an export is, from 0 to 1.
func (c *Controller) Progress() float64 { return c.progress.Get() }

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

// Media returns the media reader, for the editor's preview and estimates.
func (c *Controller) Media() media.Media { return c.deps.Media }

// ---- Settings and errors ----

// SetSettings normalizes s, stores it and makes it current.
func (c *Controller) SetSettings(s settings.Settings) error {
	s = s.Normalize()
	if err := settings.Save(c.cx, s); err != nil {
		return err
	}
	c.prefs.Set(s)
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

// DismissError clears the current error.
func (c *Controller) DismissError() { c.errMsg.Set("") }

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

// StartSelect asks for a target of kind with the overlay, when idle. Without Screen Recording permission it opens the permission window instead.
func (c *Controller) StartSelect(kind recorder.TargetKind) {
	if c.state.GetUntracked() != StateIdle {
		return
	}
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
		if c.Views.OpenOverlay != nil {
			c.Views.OpenOverlay(kind)
		}
	})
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

// StartRecording starts recording the selected target now, skipping what is left of the countdown.
func (c *Controller) StartRecording() {
	switch c.state.GetUntracked() {
	case StateSelecting, StateCountdown:
	default:
		return
	}
	c.stop(&c.stopTimer)
	c.left.Set(0)
	out, err := c.deps.Output.TempPath(".mp4")
	if err != nil {
		c.fail(err)
		return
	}
	c.gen++
	gen := c.gen
	c.state.Set(StateStarting)
	t, opts := c.target.GetUntracked(), c.prefs.GetUntracked().Options(out)
	c.recFPS = opts.FPS
	rec, ctx := c.deps.Recorder, c.ctx
	go func() {
		sess, err := rec.Start(ctx, t, opts)
		c.cx.Post(func() { c.started(gen, sess, err) })
	}()
}

// started takes the result of Recorder.Start on the graph goroutine.
func (c *Controller) started(gen int, sess recorder.Session, err error) {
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

// ended takes the end of sess the system reported; ends Stop, Restart and Cancel caused are ignored, as they no longer hold the session. A recording stopped outside the app, as from the menu bar's screen recording indicator, is complete and is kept as Stop keeps it.
func (c *Controller) ended(sess recorder.Session, err error) {
	if c.session != sess || err == nil {
		return
	}
	if errors.Is(err, recorder.ErrStoppedBySystem) {
		c.Stop()
		return
	}
	c.dropSession()
	go sess.Cancel()
	c.fail(err)
}

// Stop ends the running recording and opens it in the editor.
func (c *Controller) Stop() {
	if c.state.GetUntracked() != StateRecording {
		return
	}
	sess, fps := c.dropSession(), c.recFPS
	c.state.Set(StateStopping)
	go func() {
		path, err := sess.Stop()
		c.cx.Post(func() {
			if c.state.GetUntracked() != StateStopping {
				return
			}
			if err != nil {
				c.fail(err)
				return
			}
			c.masterFPS = fps
			c.OpenEditor(path)
		})
	}()
}

// Restart throws the running recording away and records the same target again, after the countdown.
func (c *Controller) Restart() {
	if c.state.GetUntracked() != StateRecording {
		return
	}
	c.cancelSession(c.dropSession())
	c.state.Set(StateSelecting)
	c.countdown()
}

// Cancel abandons what is in progress: a selection, countdown, start or recording (whose file is deleted) goes back to idle, and an export back to the editor.
func (c *Controller) Cancel() {
	switch c.state.GetUntracked() {
	case StateSelecting, StateCountdown, StateStarting:
		c.gen++
		c.stop(&c.stopTimer)
		c.toIdle()
	case StateRecording:
		c.cancelSession(c.dropSession())
		c.toIdle()
	case StateExporting:
		c.CancelExport()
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
			c.cx.Post(func() { c.ShowError(err) })
		}
	}()
}

// fail goes back to idle and reports err; a refused permission opens the permission window instead.
func (c *Controller) fail(err error) {
	c.toIdle()
	if errors.Is(err, recorder.ErrPermission) {
		call(c.Views.OpenPermission)
		return
	}
	c.ShowError(err)
}

// toIdle goes back to idle and hides the overlay.
func (c *Controller) toIdle() {
	c.left.Set(0)
	c.state.Set(StateIdle)
	call(c.Views.CloseOverlay)
}

// ---- Editing ----

// OpenEditor opens the recording at path in the editor, after a recording stops or to reopen one closed unsaved. A new recording replaces the one closed unsaved, which is deleted.
func (c *Controller) OpenEditor(path string) {
	switch c.state.GetUntracked() {
	case StateIdle:
	case StateStopping:
		if old := c.master.GetUntracked(); old != "" && old != path && old != c.saving {
			if err := c.deps.Output.Remove(old); err != nil {
				c.ShowError(err)
			}
		}
	default:
		return
	}
	c.state.Set(StateEditing)
	c.master.Set(path)
	c.discarding.Set(false)
	call(c.Views.CloseOverlay)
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
			c.ShowError(err)
		}
	}
	c.master.Set("")
	c.state.Set(StateIdle)
	call(c.Views.CloseEditor)
}

// Save exports e and saves it to the save directory, revealing it in Finder, then closes the editor.
func (c *Controller) Save(e Export) {
	c.export(e, func(x exportRun) {
		c.saving = x.master
		s := c.prefs.GetUntracked()
		c.deps.Output.Save(c.cx, x.path, x.made, s, func(saved, token string, err error) {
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
		c.deps.Output.SaveAs(cx, x.path, x.made, func(saved string, err error) {
			c.saved(x, saved, err)
		})
	})
}

// Copy exports e and puts the file on the clipboard; the editor stays.
func (c *Controller) Copy(e Export) {
	c.export(e, func(x exportRun) {
		c.deps.Output.Copy(c.cx, x.path, x.made, func(err error) {
			x.done()
			x.remove()
			if err != nil {
				c.ShowError(err)
			}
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
			c.ShowError(err)
		}
		return
	}
	if err := c.SetSettings(c.prefs.GetUntracked().AddRecent(saved)); err != nil {
		c.ShowError(err)
	}
	if x.master != x.path {
		c.remove(x.master)
	}
	if !current {
		return
	}
	c.master.Set("")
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
}

// remove deletes the file at path, reporting a failure.
func (c *Controller) remove(path string) {
	if err := c.deps.Output.Remove(path); err != nil {
		c.ShowError(err)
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
	master := c.master.GetUntracked()
	ctx, cancel := context.WithCancel(c.ctx)
	c.cancelExport = cancel
	c.progress.Set(0)
	c.state.Set(StateExporting)
	progress := func(p float64) {
		c.cx.Post(func() {
			if c.gen == gen {
				c.progress.Set(p)
			}
		})
	}
	go func() {
		path, err := c.render(ctx, master, e, progress)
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
				c.ShowError(err)
				return
			}
			c.progress.Set(1)
			then(exportRun{c: c, gen: gen, master: master, path: path, made: made})
		})
	}()
}

// render makes the file e asks for from master: master itself for a whole MP4, a trimmed MP4, or a GIF, in a temporary file.
func (c *Controller) render(ctx context.Context, master string, e Export, progress func(float64)) (string, error) {
	switch e.Format {
	case settings.FormatMP4:
		info, err := c.deps.Media.Probe(master)
		if err != nil {
			return "", err
		}
		if e.Range.Whole(info.Duration) {
			return master, nil
		}
		out, err := c.deps.Output.TempPath(settings.FormatMP4.Ext())
		if err != nil {
			return "", err
		}
		if err := c.deps.Media.Trim(ctx, master, out, e.Range); err != nil {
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
		if err := c.deps.GIF(ctx, c.deps.Media, master, e.Range, e.GIFFPS, e.GIFScale, out, progress); err != nil {
			c.deps.Output.Remove(out)
			return "", err
		}
		return out, nil
	}
	return "", fmt.Errorf("unknown format %q", e.Format)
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
