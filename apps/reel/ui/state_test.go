package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/outputfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/zoom"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const wait = 5 * time.Second

var region = recorder.Target{Kind: recorder.TargetRegion, DisplayID: "1", Rect: geom.Rect{X: 10, Y: 20, W: 320, H: 240}, Scale: 2}

// harness runs a Controller with fakes and logs the views it opens.
type harness struct {
	t   *testing.T
	app *nsgotest.App
	c   *Controller
	rec *recorderfake.Recorder
	med *mediafake.Media
	out *outputfake.Output
	gif GIFEncoder

	mu    sync.Mutex
	views []string
}

func newHarness(t *testing.T, countdown int) *harness {
	t.Helper()
	s := settings.Defaults()
	s.Countdown = countdown
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	return newHarnessStored(t, map[string]string{settings.Key: string(data)})
}

// newHarnessStored runs a Controller over stored as the app's storage.
func newHarnessStored(t *testing.T, stored map[string]string) *harness {
	t.Helper()
	h := &harness{t: t, rec: &recorderfake.Recorder{}, med: mediafake.New(640, 480, 10*time.Second, 30), out: outputfake.New(t.TempDir())}
	gif := func(ctx context.Context, m media.Media, master string, r media.Range, fps, scale int, view media.View, out string, progress func(float64)) error {
		return h.gif(ctx, m, master, r, fps, scale, view, out, progress)
	}
	h.gif = writeGIF
	h.app = nsgotest.StartApp(t, func(app *core.Scope) {
		h.c = NewController(app, Deps{Recorder: h.rec, Media: h.med, Output: h.out, GIF: gif})
		h.c.Views = Views{
			OpenOverlay:    func(k recorder.TargetKind) { h.log("overlay " + k.String()) },
			CloseOverlay:   func() { h.log("close overlay") },
			OpenEditor:     func(path string) { h.log("editor " + filepath.Base(path)) },
			CloseEditor:    func() { h.log("close editor") },
			OpenPermission: func() { h.log("permission") },
			OpenOnboarding: func(step int) { h.log(fmt.Sprintf("onboarding %d", step)) },
			OpenSettings:   func() { h.log("settings") },
			ShowError:      func(msg string) { h.log("error " + msg) },
		}
	}, nsgotest.Storage(stored))
	h.app.Permissions[core.PermissionScreenRecording] = core.PermissionGranted
	return h
}

// writeGIF is a GIF encoder that writes a placeholder and reports progress.
func writeGIF(ctx context.Context, m media.Media, master string, r media.Range, fps, scale int, view media.View, out string, progress func(float64)) error {
	progress(0.5)
	return os.WriteFile(out, []byte("GIF89a"), 0o644)
}

func (h *harness) log(s string) {
	h.mu.Lock()
	h.views = append(h.views, s)
	h.mu.Unlock()
}

// takeViews returns and clears the views opened so far.
func (h *harness) takeViews() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	v := h.views
	h.views = nil
	return v
}

func (h *harness) expectViews(want ...string) {
	h.t.Helper()
	if got := h.takeViews(); !slices.Equal(got, want) {
		h.t.Fatalf("views = %q, want %q", got, want)
	}
}

// do runs fn on the graph goroutine and settles.
func (h *harness) do(fn func()) {
	h.app.Post(fn)
	h.app.Settle()
}

func (h *harness) state() State { return h.c.state.GetUntracked() }

func (h *harness) expectState(want State) {
	h.t.Helper()
	if got := h.state(); got != want {
		h.t.Fatalf("state = %v, want %v", got, want)
	}
}

func (h *harness) waitState(want State) {
	h.t.Helper()
	h.app.WaitUntil(wait, func() bool { return h.state() == want })
}

// record selects region and waits for the recording to run.
func (h *harness) record() *recorderfake.Session {
	h.t.Helper()
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.do(func() { h.c.Select(region) })
	if h.state() == StateCountdown {
		h.do(func() { h.c.StartRecording() })
	}
	h.waitState(StateRecording)
	h.takeViews()
	return h.rec.Last()
}

// edit records and stops, leaving the editor open.
func (h *harness) edit() string {
	h.t.Helper()
	h.record()
	h.do(func() { h.c.Stop() })
	h.waitState(StateEditing)
	h.takeViews()
	return h.c.master.GetUntracked()
}

func TestCountdownRecordStop(t *testing.T) {
	h := newHarness(t, 3)
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.expectState(StateSelecting)
	h.expectViews("overlay region")

	h.do(func() { h.c.Select(region) })
	h.expectState(StateCountdown)
	if left := h.c.left.GetUntracked(); left != 3 {
		t.Fatalf("countdown starts at %d", left)
	}
	if last := h.c.prefs.GetUntracked().LastRegion; last == nil || last.Rect != region.Rect || last.DisplayID != "1" {
		t.Fatalf("LastRegion = %+v", last)
	}
	if h.rec.Count() != 0 {
		t.Fatal("recording started before the countdown ended")
	}
	h.app.Advance(time.Second)
	if left := h.c.left.GetUntracked(); left != 2 {
		t.Fatalf("after 1 s the countdown shows %d", left)
	}
	h.app.Advance(2 * time.Second)
	h.waitState(StateRecording)
	sess := h.rec.Last()
	if sess.Target != region {
		t.Fatalf("recorded %+v, want %+v", sess.Target, region)
	}
	if o := sess.Options; o.FPS != 60 || o.Codec != recorder.CodecH264 || !o.ShowCursor || filepath.Ext(o.OutPath) != ".mp4" {
		t.Fatalf("options = %+v", o)
	}

	sess.SetStats(recorder.Stats{Duration: 3 * time.Second, Bytes: 4096})
	h.app.Advance(pollInterval)
	if st := h.c.stats.GetUntracked(); st.Duration != 3*time.Second || st.Bytes != 4096 {
		t.Fatalf("stats = %+v", st)
	}

	h.do(func() { h.c.Stop() })
	h.waitState(StateEditing)
	if sess.State() != recorderfake.Stopped {
		t.Fatalf("session state = %v", sess.State())
	}
	master := h.c.master.GetUntracked()
	if master != sess.Options.OutPath {
		t.Fatalf("master = %q, want %q", master, sess.Options.OutPath)
	}
	h.expectViews("close overlay", "editor "+filepath.Base(master))
}

func TestZeroCountdownStartsAtOnce(t *testing.T) {
	h := newHarness(t, 0)
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.do(func() { h.c.Select(region) })
	if s := h.state(); s != StateStarting && s != StateRecording {
		t.Fatalf("state after selecting = %v, want starting or recording", s)
	}
	h.waitState(StateRecording)
}

func TestPermissionDeniedOpensPermission(t *testing.T) {
	h := newHarness(t, 0)
	h.app.Permissions[core.PermissionScreenRecording] = core.PermissionDenied
	h.do(func() { h.c.StartSelect(recorder.TargetDisplay) })
	h.expectState(StateIdle)
	h.expectViews("permission")
}

func TestStartPermissionErrorOpensPermission(t *testing.T) {
	h := newHarness(t, 0)
	h.rec.StartErr = fmt.Errorf("start: %w", recorder.ErrPermission)
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.do(func() { h.c.Select(region) })
	h.waitState(StateIdle)
	h.expectViews("overlay region", "close overlay", "permission")
	if msg := h.c.errMsg.GetUntracked(); msg != "" {
		t.Fatalf("error = %q, want none", msg)
	}
}

func TestStartErrorShowsError(t *testing.T) {
	h := newHarness(t, 0)
	h.rec.StartErr = errors.New("no display")
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.do(func() { h.c.Select(region) })
	h.waitState(StateIdle)
	h.expectViews("overlay region", "close overlay", "error "+en.ErrorRecord("no display"))
}

// A system with no video encoder says so when a recording is asked for, instead of selecting and counting down to a failure.
func TestNoEncoderExplainsInsteadOfSelecting(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(r *recorderfake.Recorder)
	}{
		{"no codecs", func(r *recorderfake.Recorder) { r.CodecList = []recorder.Codec{} }},
		{"no encoder", func(r *recorderfake.Recorder) { r.Err = fmt.Errorf("codecs: %w", recorder.ErrNoEncoder) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, 3)
			c.set(h.rec)
			h.do(h.c.Start)
			h.app.WaitUntil(wait, func() bool { return h.c.noEncoder.GetUntracked() })
			h.takeViews()
			h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
			h.expectState(StateIdle)
			h.expectViews("error " + en.ErrorNoEncoder())
			if h.rec.Count() != 0 {
				t.Fatal("a recording started without an encoder")
			}
		})
	}
}

// Codecs failing for another reason leaves recording to Recorder.Start.
func TestEncoderCheckOnlyRefusesAMissingEncoder(t *testing.T) {
	h := newHarness(t, 0)
	h.rec.Err = errors.New("capture is unavailable")
	h.do(h.c.Start)
	// Wait for the probe to answer, then run what it may have posted, so a check that refused on any error would have set noEncoder by now.
	h.app.WaitUntil(wait, func() bool { return h.rec.CodecsCalls() > 0 })
	h.do(func() {})
	if h.c.noEncoder.GetUntracked() {
		t.Fatal("an unrelated Codecs error counts as no encoder")
	}
	h.takeViews()
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.expectState(StateSelecting)
}

// A failure of the capture or the encoder, as an unplugged display or a GPU reset, keeps what was recorded when it plays: the editor opens with a notice instead of an error.
func TestFailureKeepsPlayableRecording(t *testing.T) {
	h := newHarness(t, 0)
	sess := h.record()
	sess.Fail(errors.New("display unplugged"))
	h.waitState(StateEditing)
	h.expectKeptEarly(sess)
}

// A failure whose file does not play deletes it and reports the failure.
func TestFailureRemovesUnplayableRecording(t *testing.T) {
	h := newHarness(t, 0)
	sess := h.record()
	h.med.Corrupt(sess.Options.OutPath)
	sess.Fail(errors.New("display unplugged"))
	h.waitState(StateIdle)
	h.expectRemoved(sess, "display unplugged")
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	if msg := h.c.errMsg.GetUntracked(); msg != "" {
		t.Fatalf("a new selection kept the error %q", msg)
	}
}

// A Stop that fails keeps the file when it plays, as a failure while recording does, instead of leaving it unseen in the cache.
func TestStopErrorKeepsPlayableRecording(t *testing.T) {
	h := newHarness(t, 0)
	sess := h.record()
	sess.FailStop(errors.New("the recording did not finish writing"))
	h.do(func() { h.c.Stop() })
	h.waitState(StateEditing)
	h.expectKeptEarly(sess)
}

// A Stop that fails with a file that does not play deletes it and reports the failure.
func TestStopErrorRemovesUnplayableRecording(t *testing.T) {
	h := newHarness(t, 0)
	sess := h.record()
	h.med.Corrupt(sess.Options.OutPath)
	sess.FailStop(errors.New("the recording did not finish writing"))
	h.do(func() { h.c.Stop() })
	h.waitState(StateIdle)
	h.expectRemoved(sess, "the recording did not finish writing")
}

// expectKeptEarly checks that sess's file, from a recording that ended early, is open in the editor with the notice saying so.
func (h *harness) expectKeptEarly(sess *recorderfake.Session) {
	h.t.Helper()
	if st := sess.State(); st != recorderfake.Stopped {
		h.t.Fatalf("session state = %v, want stopped", st)
	}
	path := sess.Options.OutPath
	if master := h.c.master.GetUntracked(); master != path {
		h.t.Fatalf("master = %q, want %q", master, path)
	}
	if _, err := os.Stat(path); err != nil {
		h.t.Fatalf("the recording was not kept: %v", err)
	}
	if n := h.c.notice.GetUntracked(); n.Text != en.NoticeRecordingKept() {
		h.t.Fatalf("notice = %q, want %q", n.Text, en.NoticeRecordingKept())
	}
	if msg := h.c.errMsg.GetUntracked(); msg != "" {
		h.t.Fatalf("error = %q, want none", msg)
	}
	h.expectViews("close overlay", "editor "+filepath.Base(path))
}

// expectRemoved checks that sess's file was deleted and the failure, detail, reported.
func (h *harness) expectRemoved(sess *recorderfake.Session, detail string) {
	h.t.Helper()
	h.app.WaitUntil(wait, func() bool { return sess.State() == recorderfake.Canceled })
	if _, err := os.Stat(sess.Options.OutPath); !errors.Is(err, os.ErrNotExist) {
		h.t.Fatalf("the unplayable recording was kept: %v", err)
	}
	if msg := h.c.errMsg.GetUntracked(); msg != en.ErrorRecord(detail) {
		h.t.Fatalf("error = %q, want %q", msg, en.ErrorRecord(detail))
	}
	if master := h.c.master.GetUntracked(); master != "" {
		h.t.Fatalf("master = %q, want none", master)
	}
	h.expectViews("close overlay", "error "+en.ErrorRecord(detail))
}

func TestStopOutsideKeepsRecording(t *testing.T) {
	h := newHarness(t, 0)
	sess := h.record()
	sess.StopOutside()
	h.waitState(StateEditing)
	if sess.State() != recorderfake.Stopped {
		t.Fatalf("session state = %v", sess.State())
	}
	if master := h.c.master.GetUntracked(); master != sess.Options.OutPath {
		t.Fatalf("master = %q, want %q", master, sess.Options.OutPath)
	}
	h.expectViews("close overlay", "editor "+filepath.Base(sess.Options.OutPath))
}

func TestSystemPermissionEndOpensPermission(t *testing.T) {
	h := newHarness(t, 0)
	sess := h.record()
	sess.Fail(fmt.Errorf("stream stopped: %w", recorder.ErrPermission))
	h.waitState(StateIdle)
	h.expectViews("close overlay", "permission")
}

func TestCancelCountdown(t *testing.T) {
	h := newHarness(t, 3)
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.do(func() { h.c.Select(region) })
	h.do(func() { h.c.Cancel() })
	h.expectState(StateIdle)
	h.app.Advance(5 * time.Second)
	h.expectState(StateIdle)
	if h.rec.Count() != 0 {
		t.Fatal("a cancelled countdown started recording")
	}
	h.expectViews("overlay region", "close overlay")
}

func TestCancelRecordingDeletes(t *testing.T) {
	h := newHarness(t, 0)
	sess := h.record()
	h.do(func() { h.c.Cancel() })
	h.expectState(StateIdle)
	h.app.WaitUntil(wait, func() bool { return sess.State() == recorderfake.Canceled })
	h.expectViews("close overlay")
}

func TestRestartRecordsSameTarget(t *testing.T) {
	h := newHarness(t, 3)
	first := h.record()
	h.do(func() { h.c.Restart() })
	h.expectState(StateCountdown)
	h.app.WaitUntil(wait, func() bool { return first.State() == recorderfake.Canceled })
	h.app.Advance(3 * time.Second)
	h.waitState(StateRecording)
	second := h.rec.Last()
	if second == first || second.Target != region || h.rec.Count() != 2 {
		t.Fatalf("restart recorded %+v (%d sessions)", second.Target, h.rec.Count())
	}
}

func TestToggle(t *testing.T) {
	h := newHarness(t, 0)
	h.do(func() { h.c.Toggle() })
	h.expectState(StateSelecting)
	h.do(func() { h.c.Toggle() })
	h.expectState(StateIdle)
	h.record()
	h.do(func() { h.c.Toggle() })
	h.waitState(StateEditing)
}

func TestSaveWholeMP4MovesMaster(t *testing.T) {
	h := newHarness(t, 0)
	master := h.edit()
	h.do(func() { h.c.Save(Export{Format: settings.FormatMP4}) })
	h.waitState(StateIdle)
	saved := h.out.Saved()
	if len(saved) != 1 || len(h.med.Trims()) != 0 {
		t.Fatalf("saved %v with trims %v", saved, h.med.Trims())
	}
	if _, err := os.Stat(master); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("master still exists: %v", err)
	}
	if recent := h.c.prefs.GetUntracked().Recent; len(recent) != 1 || recent[0] != saved[0] {
		t.Fatalf("Recent = %v", recent)
	}
	if h.c.master.GetUntracked() != "" {
		t.Fatal("master kept after saving")
	}
	h.expectViews("close editor")
}

func TestCountdownOutlivesTheCallersOwner(t *testing.T) {
	h := newHarness(t, 3)
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.expectState(StateSelecting)
	// The overlay's handler selects, then the overlay rebuilds for the countdown: the handler's owner goes.
	h.do(func() {
		owner := h.c.cx.Child()
		owner.Run(func() { h.c.Select(region) })
		owner.Dispose()
	})
	h.expectState(StateCountdown)
	h.app.Advance(3 * time.Second)
	h.waitState(StateRecording)
}

func TestSaveStoresARefreshedDirectoryGrant(t *testing.T) {
	h := newHarness(t, 0)
	h.do(func() {
		s := h.c.prefs.GetUntracked()
		s.SaveDirToken = "old"
		if err := h.c.SetSettings(s); err != nil {
			t.Error(err)
		}
	})
	h.out.RefreshedToken = "new"
	h.edit()
	h.do(func() { h.c.Save(Export{Format: settings.FormatMP4}) })
	h.waitState(StateIdle)
	s := h.c.prefs.GetUntracked()
	if s.SaveDirToken != "new" || len(s.Recent) != 1 {
		t.Fatalf("token %q and recent %q after saving, want the new token and the saved file", s.SaveDirToken, s.Recent)
	}
}

func TestSaveTrimmedMP4(t *testing.T) {
	h := newHarness(t, 0)
	master := h.edit()
	r := media.Range{Start: time.Second, End: 4 * time.Second}
	h.do(func() { h.c.Save(Export{Format: settings.FormatMP4, Range: r}) })
	h.waitState(StateIdle)
	trims := h.med.Trims()
	if len(trims) != 1 || trims[0].Range != r || trims[0].In != master {
		t.Fatalf("trims = %+v", trims)
	}
	if !slices.Contains(h.out.Removed(), master) {
		t.Fatalf("master not removed: %v", h.out.Removed())
	}
	if saved := h.out.Saved(); len(saved) != 1 || filepath.Ext(saved[0]) != ".mp4" {
		t.Fatalf("saved %v", saved)
	}
}

func TestSaveAsCancelKeepsEditor(t *testing.T) {
	h := newHarness(t, 0)
	master := h.edit()
	h.do(func() { h.c.SaveAs(h.c.cx, Export{Format: settings.FormatGIF, GIFFPS: 15, GIFScale: 50}) })
	h.waitState(StateEditing)
	if len(h.out.Saved()) != 0 {
		t.Fatal("a cancelled Save As saved")
	}
	if _, err := os.Stat(master); err != nil {
		t.Fatalf("master gone after a cancelled Save As: %v", err)
	}
	removed := h.out.Removed()
	if len(removed) != 1 || filepath.Ext(removed[0]) != ".gif" {
		t.Fatalf("removed %v, want the GIF export", removed)
	}
	h.out.SaveAsPath = filepath.Join(t.TempDir(), "mine.gif")
	h.do(func() { h.c.SaveAs(h.c.cx, Export{Format: settings.FormatGIF, GIFFPS: 15, GIFScale: 50}) })
	h.waitState(StateIdle)
	if saved := h.out.Saved(); len(saved) != 1 || saved[0] != h.out.SaveAsPath {
		t.Fatalf("saved %v", saved)
	}
}

func TestCopyGIFStaysInEditor(t *testing.T) {
	h := newHarness(t, 0)
	master := h.edit()
	var got struct {
		r          media.Range
		fps, scale int
	}
	h.gif = func(ctx context.Context, m media.Media, in string, r media.Range, fps, scale int, view media.View, out string, progress func(float64)) error {
		if in != master {
			return fmt.Errorf("encoding %s, want the master", in)
		}
		got.r, got.fps, got.scale = r, fps, scale
		return writeGIF(ctx, m, in, r, fps, scale, view, out, progress)
	}
	r := media.Range{Start: 2 * time.Second}
	h.do(func() { h.c.Copy(Export{Format: settings.FormatGIF, Range: r, GIFFPS: 10, GIFScale: 25}) })
	h.waitState(StateEditing)
	if got.r != r || got.fps != 10 || got.scale != 25 {
		t.Fatalf("encoder got %+v", got)
	}
	copied := h.out.Copied()
	if len(copied) != 1 || filepath.Ext(copied[0]) != ".gif" || !slices.Contains(h.out.Removed(), copied[0]) {
		t.Fatalf("copied %v, removed %v", copied, h.out.Removed())
	}
	if h.c.master.GetUntracked() != master || h.c.errMsg.GetUntracked() != "" {
		t.Fatalf("master %q, error %q", h.c.master.GetUntracked(), h.c.errMsg.GetUntracked())
	}
}

func TestExportErrorReturnsToEditor(t *testing.T) {
	h := newHarness(t, 0)
	h.edit()
	h.gif = func(context.Context, media.Media, string, media.Range, int, int, media.View, string, func(float64)) error {
		return errors.New("encoder failed")
	}
	h.do(func() { h.c.Save(Export{Format: settings.FormatGIF, GIFFPS: 15, GIFScale: 50}) })
	h.waitState(StateEditing)
	if msg := h.c.errMsg.GetUntracked(); msg != en.ErrorExport("encoder failed") {
		t.Fatalf("error = %q", msg)
	}
}

func TestCancelExport(t *testing.T) {
	h := newHarness(t, 0)
	h.edit()
	started := make(chan string, 1)
	h.gif = func(ctx context.Context, m media.Media, in string, r media.Range, fps, scale int, view media.View, out string, progress func(float64)) error {
		progress(0.25)
		if err := os.WriteFile(out, []byte("partial"), 0o644); err != nil {
			return err
		}
		started <- out
		<-ctx.Done()
		return ctx.Err()
	}
	h.do(func() { h.c.Save(Export{Format: settings.FormatGIF, GIFFPS: 15, GIFScale: 50}) })
	var out string
	select {
	case out = <-started:
	case <-time.After(wait):
		t.Fatal("the encoder did not start")
	}
	h.app.WaitUntil(wait, func() bool { return h.c.progress.GetUntracked() == 0.25 })
	h.expectState(StateExporting)
	h.do(func() { h.c.Cancel() })
	h.expectState(StateEditing)
	h.app.WaitUntil(wait, func() bool { _, err := os.Stat(out); return errors.Is(err, os.ErrNotExist) })
	if len(h.out.Saved()) != 0 || h.c.errMsg.GetUntracked() != "" {
		t.Fatalf("saved %v, error %q", h.out.Saved(), h.c.errMsg.GetUntracked())
	}
}

func TestDiscardUndo(t *testing.T) {
	h := newHarness(t, 0)
	master := h.edit()
	h.do(func() { h.c.Discard() })
	if !h.c.discarding.GetUntracked() {
		t.Fatal("not discarding")
	}
	h.do(func() { h.c.Save(Export{Format: settings.FormatMP4}) })
	h.expectState(StateEditing)
	h.app.Advance(UndoWindow / 2)
	h.do(func() { h.c.Undo() })
	h.app.Advance(UndoWindow)
	h.expectState(StateEditing)
	if _, err := os.Stat(master); err != nil {
		t.Fatalf("undone master gone: %v", err)
	}
	h.expectViews()

	h.do(func() { h.c.Discard() })
	h.app.Advance(UndoWindow)
	h.expectState(StateIdle)
	if _, err := os.Stat(master); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discarded master still exists: %v", err)
	}
	h.expectViews("close editor")
}

func TestEditorClosedKeepsMaster(t *testing.T) {
	h := newHarness(t, 0)
	master := h.edit()
	h.do(func() { h.c.EditorClosed() })
	h.expectState(StateIdle)
	if h.c.master.GetUntracked() != master {
		t.Fatal("closing the editor forgot the master")
	}
	h.do(func() { h.c.OpenEditor(master) })
	h.expectState(StateEditing)
	h.do(func() { h.c.Discard() })
	h.do(func() { h.c.EditorClosed() })
	h.expectState(StateIdle)
	if _, err := os.Stat(master); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("closing a discarded editor kept the master: %v", err)
	}
}

func TestSaveAsFinishingLateLeavesANewerRecording(t *testing.T) {
	h := newHarness(t, 0)
	first := h.edit()
	h.out.HoldSaveAs = true
	h.out.SaveAsPath = filepath.Join(t.TempDir(), "first.mp4")
	h.do(func() { h.c.SaveAs(h.c.cx, Export{Format: settings.FormatMP4}) })
	h.app.WaitUntil(wait, h.out.HeldSaveAs)
	// The user closes the editor with the dialog still open, then records again.
	h.do(func() { h.c.EditorClosed() })
	h.expectState(StateIdle)
	second := h.edit()
	if second == first {
		t.Fatal("the second recording reused the first's path")
	}
	var held bool
	h.do(func() { held = h.out.FinishSaveAs() })
	if !held {
		t.Fatal("no Save As was waiting")
	}
	h.expectState(StateEditing)
	if got := h.c.master.GetUntracked(); got != second {
		t.Fatalf("master = %q, want the second recording %q", got, second)
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("the late save deleted the second recording: %v", err)
	}
	if recent := h.c.prefs.GetUntracked().Recent; len(recent) != 1 || recent[0] != h.out.SaveAsPath {
		t.Fatalf("Recent = %q, want the first recording's save", recent)
	}
	if _, err := os.Stat(h.out.SaveAsPath); err != nil {
		t.Fatalf("the first recording was not saved: %v", err)
	}
	h.expectViews()
}

func TestSaveAsFinishingDuringARecordingKeepsIt(t *testing.T) {
	h := newHarness(t, 0)
	h.edit()
	h.out.HoldSaveAs = true
	h.out.SaveAsPath = filepath.Join(t.TempDir(), "first.mp4")
	h.do(func() { h.c.SaveAs(h.c.cx, Export{Format: settings.FormatMP4}) })
	h.app.WaitUntil(wait, h.out.HeldSaveAs)
	h.do(func() { h.c.EditorClosed() })
	sess := h.record()
	h.do(func() { h.out.FinishSaveAs() })
	h.expectState(StateRecording)
	if sess.State() != recorderfake.Running {
		t.Fatalf("session state = %v", sess.State())
	}
	if h.c.master.GetUntracked() != "" {
		t.Fatal("the saved recording is still the master")
	}
	h.expectViews()
}

func TestANewRecordingReplacesOneClosedUnsaved(t *testing.T) {
	h := newHarness(t, 0)
	first := h.edit()
	h.do(func() { h.c.EditorClosed() })
	second := h.edit()
	if _, err := os.Stat(first); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the recording closed unsaved stayed in the cache: %v", err)
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatal(err)
	}
}

func TestToggleWhileEditingShowsTheEditor(t *testing.T) {
	h := newHarness(t, 0)
	master := h.edit()
	h.do(func() { h.c.Toggle() })
	h.expectState(StateEditing)
	h.expectViews("editor " + filepath.Base(master))
}

func TestTheEditorSnapsToTheRecordingsFrameRate(t *testing.T) {
	h := newHarness(t, 0)
	h.record()
	// The frame rate changes in the settings while recording at 60 fps.
	h.do(func() {
		s := h.c.prefs.GetUntracked()
		s.FPS = 30
		if err := h.c.SetSettings(s); err != nil {
			t.Error(err)
		}
	})
	h.do(func() { h.c.Stop() })
	h.waitState(StateEditing)
	if fps := h.c.MasterFPS(); fps != 60 {
		t.Fatalf("MasterFPS = %d, want 60", fps)
	}
}

func TestSettingsPersist(t *testing.T) {
	h := newHarness(t, 0)
	var err error
	h.do(func() {
		s := h.c.prefs.GetUntracked()
		s.Format = settings.FormatGIF
		s.Countdown = 9
		err = h.c.SetSettings(s)
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := h.app.Storage().GetItem(settings.Key)
	s, err := settings.Decode([]byte(stored))
	if err != nil || s.Format != settings.FormatGIF || s.Countdown != 3 {
		t.Fatalf("stored %+v, %v", s, err)
	}
	h.do(func() { h.c.OpenSettings() })
	h.expectViews("settings")
}

// A stored codec this system cannot encode, as HEVC chosen on another machine, would fail every recording: the recording starts in H.264 instead, the settings switch to it, and the user is told once.
func TestUnavailableCodecFallsBackToH264Once(t *testing.T) {
	s := settings.Defaults()
	s.Countdown, s.Codec = 0, recorder.CodecHEVC
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	h := newHarnessStored(t, map[string]string{settings.Key: string(data)})
	h.rec.CodecList = []recorder.Codec{recorder.CodecH264}
	sess := h.record()
	if sess.Options.Codec != recorder.CodecH264 {
		t.Fatalf("recorded with %q, want H.264", sess.Options.Codec)
	}
	h.app.Settle()
	if n := h.c.notice.GetUntracked(); n.Text != en.NoticeCodecFallback() {
		t.Fatalf("notice = %+v, want the codec fallback", n)
	}
	stored, _ := h.app.Storage().GetItem(settings.Key)
	if got, err := settings.Decode([]byte(stored)); err != nil || got.Codec != recorder.CodecH264 {
		t.Fatalf("stored %+v, %v, want H.264", got, err)
	}
	h.do(func() { h.c.Cancel() })
	h.waitState(StateIdle)
	h.do(func() { h.c.DismissNotice() })

	// The next recording finds H.264 stored and says nothing.
	if sess := h.record(); sess.Options.Codec != recorder.CodecH264 {
		t.Fatalf("second recording with %q", sess.Options.Codec)
	}
	h.app.Settle()
	if n := h.c.notice.GetUntracked(); n.ID != 0 {
		t.Fatalf("notice on the second recording = %+v, want none", n)
	}
}

// Where Reel's own windows are recorded (X11), the HUD hides the toast while recording, so the codec fallback's notice waits for the recording to end instead of expiring unseen.
func TestCodecFallbackNoticeWaitsForTheRecordingToEnd(t *testing.T) {
	s := settings.Defaults()
	s.Countdown, s.Codec = 0, recorder.CodecHEVC
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	h := newHarnessStored(t, map[string]string{settings.Key: string(data)})
	caps := recorderfake.CapsX11
	h.rec.Capabilities = &caps
	h.rec.CodecList = []recorder.Codec{recorder.CodecH264}
	if sess := h.record(); sess.Options.Codec != recorder.CodecH264 {
		t.Fatalf("recorded with %q, want H.264", sess.Options.Codec)
	}
	h.app.Settle()
	if n := h.c.notice.GetUntracked(); n.ID != 0 {
		t.Fatalf("notice = %+v while recording, want it held back", n)
	}
	h.app.Advance(2 * noticeTime)
	h.do(func() { h.c.Stop() })
	h.waitState(StateEditing)
	if n := h.c.notice.GetUntracked(); n.Text != en.NoticeCodecFallback() {
		t.Fatalf("notice = %+v once stopped, want the codec fallback", n)
	}

	// A recording cancelled shows it on going back to idle.
	h2 := newHarnessStored(t, map[string]string{settings.Key: string(data)})
	h2.rec.Capabilities = &caps
	h2.rec.CodecList = []recorder.Codec{recorder.CodecH264}
	h2.record()
	h2.app.Settle()
	h2.do(func() { h2.c.Cancel() })
	h2.waitState(StateIdle)
	if n := h2.c.notice.GetUntracked(); n.Text != en.NoticeCodecFallback() {
		t.Fatalf("notice = %+v once cancelled, want the codec fallback", n)
	}
}

// A codec the system can encode is kept, and one it cannot is kept too when H.264 is not listed either, leaving Start to report what is wrong.
func TestAvailableCodecIsKept(t *testing.T) {
	for _, c := range []struct {
		name string
		list []recorder.Codec
	}{{"listed", []recorder.Codec{recorder.CodecH264, recorder.CodecHEVC}}, {"no H.264", []recorder.Codec{}}} {
		t.Run(c.name, func(t *testing.T) {
			s := settings.Defaults()
			s.Countdown, s.Codec = 0, recorder.CodecHEVC
			data, err := settings.Encode(s)
			if err != nil {
				t.Fatal(err)
			}
			h := newHarnessStored(t, map[string]string{settings.Key: string(data)})
			h.rec.CodecList = c.list
			if sess := h.record(); sess.Options.Codec != recorder.CodecHEVC {
				t.Fatalf("recorded with %q, want HEVC kept", sess.Options.Codec)
			}
			if n := h.c.notice.GetUntracked(); n.ID != 0 {
				t.Fatalf("notice = %+v, want none", n)
			}
		})
	}
}

func TestSkipCountdownStartsNow(t *testing.T) {
	h := newHarness(t, 5)
	h.do(func() { h.c.SkipCountdown() })
	h.expectState(StateIdle)
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	h.do(func() { h.c.Select(region) })
	if total, left := h.c.total.GetUntracked(), h.c.left.GetUntracked(); total != 5 || left != 5 {
		t.Fatalf("countdown total %d, left %d, want 5 and 5", total, left)
	}
	h.app.Advance(time.Second)
	if total, left := h.c.total.GetUntracked(), h.c.left.GetUntracked(); total != 5 || left != 4 {
		t.Fatalf("after 1 s: total %d, left %d, want 5 and 4", total, left)
	}
	h.do(func() { h.c.SkipCountdown() })
	h.waitState(StateRecording)
	if total := h.c.total.GetUntracked(); total != 0 {
		t.Fatalf("CountdownTotal = %d while recording, want 0", total)
	}
	// The skipped countdown's timer is gone: nothing starts a second recording.
	h.app.Advance(5 * time.Second)
	if n := h.rec.Count(); n != 1 {
		t.Fatalf("%d recordings, want 1", n)
	}
}

// discard records, then discards the recording, and returns its file.
func (h *harness) discard() string {
	h.t.Helper()
	sess := h.record()
	sess.SetStats(recorder.Stats{Duration: 65 * time.Second})
	h.app.Advance(pollInterval)
	h.do(func() { h.c.DiscardRecording() })
	h.waitState(StateIdle)
	if sess.State() != recorderfake.Stopped {
		h.t.Fatalf("session state = %v, want stopped", sess.State())
	}
	return sess.Options.OutPath
}

func TestDiscardRecordingKeepsFileForUndo(t *testing.T) {
	h := newHarness(t, 0)
	path := h.discard()
	h.expectViews("close overlay")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the discarded recording is gone at once: %v", err)
	}
	n := h.c.notice.GetUntracked()
	if n.ID == 0 || n.Text != "Discarded 01:05 recording" || n.Action != "Undo" || n.OnAction == nil {
		t.Fatalf("notice = %+v", n)
	}
	if h.c.master.GetUntracked() != "" {
		t.Fatal("the discarded recording became the master")
	}
}

// A discard whose Stop fails deletes what the failed Stop left at once, rather than leaving it unseen in the cache, and reports the failure.
func TestDiscardRecordingStopErrorRemovesFile(t *testing.T) {
	h := newHarness(t, 0)
	sess := h.record()
	sess.FailStop(errors.New("the recording did not finish writing"))
	h.do(func() { h.c.DiscardRecording() })
	h.waitState(StateIdle)
	h.app.WaitUntil(wait, func() bool { return sess.State() == recorderfake.Canceled })
	if _, err := os.Stat(sess.Options.OutPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the failed discard kept its file: %v", err)
	}
	if msg, want := h.c.errMsg.GetUntracked(), en.ErrorRecord("the recording did not finish writing"); msg != want {
		t.Fatalf("error = %q, want %q", msg, want)
	}
}

func TestUndoDiscardRecordingOpensEditor(t *testing.T) {
	h := newHarness(t, 0)
	old := h.edit()
	h.do(func() { h.c.EditorClosed() })
	path := h.discard()
	h.takeViews()
	h.app.Advance(UndoWindow / 2)
	h.do(func() {
		n, _ := h.c.Notice()
		n.OnAction()
	})
	h.expectState(StateEditing)
	h.expectViews("close overlay", "editor "+filepath.Base(path))
	if got := h.c.master.GetUntracked(); got != path {
		t.Fatalf("master = %q, want the discarded recording %q", got, path)
	}
	if h.c.notice.GetUntracked().ID != 0 {
		t.Fatal("the notice stays after Undo")
	}
	// As after Stop, the recording closed unsaved before is replaced and deleted.
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the older recording stayed: %v", err)
	}
	h.app.Advance(UndoWindow)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the undone recording was deleted: %v", err)
	}
}

func TestDiscardRecordingRemovesAfterWindow(t *testing.T) {
	h := newHarness(t, 0)
	path := h.discard()
	h.app.Advance(UndoWindow - time.Second)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("deleted before the window ended: %v", err)
	}
	h.app.Advance(time.Second)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the discarded recording stayed: %v", err)
	}
	if h.c.notice.GetUntracked().ID != 0 {
		t.Fatal("the Undo notice stayed")
	}
	h.do(func() { h.c.UndoDiscardRecording() })
	h.expectState(StateIdle)

	// A new selection deletes a discarded recording at once.
	path = h.discard()
	h.do(func() { h.c.StartSelect(recorder.TargetRegion) })
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a new selection kept the discarded recording: %v", err)
	}
	if h.c.notice.GetUntracked().ID != 0 {
		t.Fatal("the Undo notice outlived the discard")
	}
}

func TestNoticeExpires(t *testing.T) {
	h := newHarness(t, 0)
	h.do(func() { h.c.Notify("Saved to Reel", "", nil) })
	first := h.c.notice.GetUntracked()
	if first.ID == 0 || first.Text != "Saved to Reel" {
		t.Fatalf("notice = %+v", first)
	}
	h.app.Advance(noticeTime)
	if n := h.c.notice.GetUntracked(); n.ID != 0 {
		t.Fatalf("a plain notice stayed: %+v", n)
	}
	// A notice with an action stays UndoWindow; a newer one replaces it and keeps its own time.
	h.do(func() { h.c.Notify("Discarded", "Undo", func() {}) })
	h.app.Advance(UndoWindow - time.Second)
	if n := h.c.notice.GetUntracked(); n.Text != "Discarded" {
		t.Fatalf("notice = %+v before its window ended", n)
	}
	h.do(func() { h.c.Notify("Copied", "", nil) })
	h.app.Advance(time.Second)
	if n := h.c.notice.GetUntracked(); n.Text != "Copied" {
		t.Fatalf("the older notice's timer took down %+v", n)
	}
	h.do(func() { h.c.DismissNotice() })
	if n := h.c.notice.GetUntracked(); n.ID != 0 {
		t.Fatalf("notice after DismissNotice = %+v", n)
	}
}

func TestSaveAndCopyNotify(t *testing.T) {
	h := newHarness(t, 0)
	h.edit()
	h.do(func() { h.c.Copy(Export{Format: settings.FormatMP4, Name: "Demo"}) })
	h.waitState(StateEditing)
	if n := h.c.notice.GetUntracked(); n.Text != "Copied" || n.Action != "" {
		t.Fatalf("notice after Copy = %+v", n)
	}
	h.do(func() { h.c.Save(Export{Format: settings.FormatMP4, Name: "Demo"}) })
	h.waitState(StateIdle)
	if n := h.c.notice.GetUntracked(); n.Text != "Saved to saved" {
		t.Fatalf("notice after Save = %+v", n)
	}
	if names := h.out.Names(); !slices.Equal(names, []string{"Demo", "Demo"}) {
		t.Fatalf("names = %q", names)
	}
	if saved := h.out.Saved(); len(saved) != 1 || filepath.Base(saved[0]) != "Demo.mp4" {
		t.Fatalf("saved %q", saved)
	}
}

func TestSetModeAndAspectPersist(t *testing.T) {
	h := newHarness(t, 0)
	h.do(func() {
		h.c.SetMode(recorder.TargetWindow)
		h.c.SetAspect("16:9")
	})
	stored, _ := h.app.Storage().GetItem(settings.Key)
	s, err := settings.Decode([]byte(stored))
	if err != nil || s.Mode != recorder.TargetWindow || s.Aspect != "16:9" {
		t.Fatalf("stored %+v, %v", s, err)
	}
	h.do(func() { h.c.SetAspect("2:1") })
	if a := h.c.Settings().Aspect; a != "" {
		t.Fatalf("an unknown aspect stored as %q, want free", a)
	}
}

func TestFirstRunOpensOnboarding(t *testing.T) {
	h := newHarnessStored(t, nil)
	h.do(h.c.Start)
	h.expectViews("onboarding 0")
	h.do(func() {
		h.c.SetMode(recorder.TargetDisplay)
		h.c.FinishOnboarding(true)
	})
	h.expectState(StateSelecting)
	h.expectViews("overlay display")
	if !h.c.Settings().OnboardingDone {
		t.Fatal("FinishOnboarding did not record it")
	}
	h.do(func() { h.c.Cancel() })
	h.takeViews()
	h.do(h.c.Start)
	h.expectViews()
}

func TestExistingSettingsSkipOnboarding(t *testing.T) {
	// Settings stored by a version before onboarding lack the key.
	h := newHarnessStored(t, map[string]string{settings.Key: `{"hotKey":"mod+shift+6","countdown":0}`})
	h.do(h.c.Start)
	h.expectViews()
	if s := h.c.Settings(); !s.OnboardingDone || s.HotKey != "mod+shift+6" {
		t.Fatalf("settings = %+v, want onboarding done and the old shortcut", s)
	}
	h.do(func() { h.c.FinishOnboarding(false) })
	h.expectState(StateIdle)
	h.expectViews()
}

// zoomAt is a zoom segment from start to end (in seconds) on the top-left of the frame.
func zoomAt(start, end float64) zoom.Segment {
	sec := func(x float64) time.Duration { return time.Duration(x * float64(time.Second)) }
	return zoom.Segment{Start: sec(start), End: sec(end), Scale: 2, Anchor: geom.Point{X: 0.2, Y: 0.2}, Follow: true}
}

// An MP4 whose range a zoom shows in is re-encoded with the camera, at the recording's frame rate, even when it is the whole recording.
func TestSaveZoomedMP4(t *testing.T) {
	for _, r := range []media.Range{{Start: time.Second, End: 4 * time.Second}, {}} {
		h := newHarness(t, 0)
		master := h.edit()
		h.do(func() { h.c.Save(Export{Format: settings.FormatMP4, Range: r, Zooms: []zoom.Segment{zoomAt(3, 6)}}) })
		h.waitState(StateIdle)
		if trims := h.med.Trims(); len(trims) != 0 {
			t.Fatalf("%v: trims = %+v, want none", r, trims)
		}
		renders := h.med.Renders()
		if len(renders) != 1 || renders[0].In != master || renders[0].Range != r || renders[0].FPS != h.c.MasterFPS() || renders[0].FPS <= 0 {
			t.Fatalf("%v: renders = %+v, want one of the master at %d fps", r, renders, h.c.MasterFPS())
		}
		if v := renders[0].View(4500 * time.Millisecond); v.W != 0.5 {
			t.Fatalf("%v: view in the zoom = %+v, want half the frame", r, v)
		}
		if v := renders[0].View(time.Second); v != (geom.Rect{W: 1, H: 1}) {
			t.Fatalf("%v: view before the zoom = %+v, want the whole frame", r, v)
		}
		if saved := h.out.Saved(); len(saved) != 1 || saved[0] == master {
			t.Fatalf("%v: saved %v, want the rendered file", r, saved)
		}
	}
}

// A zoom outside the range changes nothing: the range is cut, and the whole recording is the master itself.
func TestZoomOutsideRangeTrims(t *testing.T) {
	h := newHarness(t, 0)
	h.edit()
	r := media.Range{Start: time.Second, End: 4 * time.Second}
	// The segment ends where the range starts, and the next starts where it ends.
	h.do(func() {
		h.c.Save(Export{Format: settings.FormatMP4, Range: r, Zooms: []zoom.Segment{zoomAt(0, 1), zoomAt(4, 6)}})
	})
	h.waitState(StateIdle)
	if len(h.med.Renders()) != 0 || len(h.med.Trims()) != 1 {
		t.Fatalf("renders %+v, trims %+v, want one trim", h.med.Renders(), h.med.Trims())
	}
}

// The camera follows the pointer moves of the recording's sidecar.
func TestZoomFollowsSidecar(t *testing.T) {
	h := newHarness(t, 0)
	master := h.edit()
	tr := input.Track{Events: []input.Event{{T: 3 * time.Second, Kind: input.Move, P: geom.Point{X: 0.9, Y: 0.9}}}}
	if err := input.Save(input.Path(master), tr); err != nil {
		t.Fatal(err)
	}
	h.do(func() { h.c.Save(Export{Format: settings.FormatMP4, Zooms: []zoom.Segment{zoomAt(2, 8)}}) })
	h.waitState(StateIdle)
	renders := h.med.Renders()
	if len(renders) != 1 {
		t.Fatalf("renders = %+v", renders)
	}
	// Anchored at the top-left, the camera has moved toward the pointer at the bottom-right after a few seconds.
	if v := renders[0].View(6 * time.Second); v.X < 0.4 || v.Y < 0.4 {
		t.Fatalf("view = %+v, want it to have followed the pointer", v)
	}
}

// A GIF gets the camera as its view when a zoom shows in its range, and no view otherwise.
func TestGIFView(t *testing.T) {
	for _, c := range []struct {
		zooms []zoom.Segment
		view  bool
	}{
		{nil, false},
		{[]zoom.Segment{zoomAt(5, 7)}, false},
		{[]zoom.Segment{zoomAt(1, 3)}, true},
	} {
		h := newHarness(t, 0)
		h.edit()
		var got media.View
		h.gif = func(ctx context.Context, m media.Media, in string, r media.Range, fps, scale int, view media.View, out string, progress func(float64)) error {
			got = view
			return writeGIF(ctx, m, in, r, fps, scale, view, out, progress)
		}
		h.do(func() {
			h.c.Save(Export{Format: settings.FormatGIF, Range: media.Range{End: 4 * time.Second}, GIFFPS: 15, GIFScale: 50, Zooms: c.zooms})
		})
		h.waitState(StateIdle)
		if (got != nil) != c.view {
			t.Fatalf("zooms %+v: encoder got a view %v, want %v", c.zooms, got != nil, c.view)
		}
		if c.view {
			if v := got(2 * time.Second); v.W >= 1 {
				t.Fatalf("view in the zoom = %+v, want it zoomed", v)
			}
		}
	}
}

// The progress of an export counts as measured only once the export reports it; a trim never does.
func TestProgressMeasured(t *testing.T) {
	h := newHarness(t, 0)
	h.edit()
	reported := make(chan struct{})
	h.gif = func(ctx context.Context, m media.Media, in string, r media.Range, fps, scale int, view media.View, out string, progress func(float64)) error {
		<-reported
		progress(0.25)
		<-ctx.Done()
		return ctx.Err()
	}
	h.do(func() { h.c.Save(Export{Format: settings.FormatGIF, GIFFPS: 15, GIFScale: 50}) })
	h.expectState(StateExporting)
	if h.c.measured.GetUntracked() {
		t.Fatal("measured before the encoder reported progress")
	}
	close(reported)
	h.app.WaitUntil(wait, func() bool { return h.c.measured.GetUntracked() })
	h.do(h.c.CancelExport)
	h.expectState(StateEditing)
	if h.c.measured.GetUntracked() {
		t.Fatal("still measured after the export was cancelled")
	}
}
