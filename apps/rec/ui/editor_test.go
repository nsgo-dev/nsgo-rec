package ui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/fakes/mediafake"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/fakes/outputfake"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/media"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/output"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var desktopMac = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

// gifCall is one call of the editor test's GIF encoder.
type gifCall struct {
	r          media.Range
	fps, scale int
}

// editorHarness runs a Controller with fakes whose editor and settings views are the real windows.
type editorHarness struct {
	t      *testing.T
	app    *nsgotest.App
	root   *core.Scope
	c      *Controller
	rec    *recorderfake.Recorder
	med    *mediafake.Media
	out    *outputfake.Output
	gifs   chan gifCall
	master string
}

func newEditorHarness(t *testing.T, s settings.Settings) *editorHarness {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("drives the editor's windows headless")
	}
	h := &editorHarness{t: t, rec: &recorderfake.Recorder{}, med: mediafake.New(640, 480, 10*time.Second, 30), out: outputfake.New(t.TempDir()), gifs: make(chan gifCall, 4)}
	data, err := settings.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	gif := func(ctx context.Context, m media.Media, master string, r media.Range, fps, scale int, out string, progress func(float64)) error {
		h.gifs <- gifCall{r, fps, scale}
		return os.WriteFile(out, []byte("GIF89a"), 0o644)
	}
	h.app = nsgotest.StartApp(t, func(app *core.Scope) {
		h.root = app
		h.c = NewController(app, Deps{Recorder: h.rec, Media: h.med, Output: h.out, GIF: gif})
		ed := NewEditorWindow(app, h.c)
		h.c.Views = Views{OpenEditor: ed.Open, CloseEditor: ed.Close, OpenSettings: NewSettingsWindow(app, h.c, nil, nil).Open}
	}, desktopMac, nsgotest.Storage(map[string]string{settings.Key: string(data)}))
	return h
}

// open opens the editor on a new recording and waits for it to read the recording.
func (h *editorHarness) open() *nsgotest.Surface {
	h.t.Helper()
	return h.openWith(func(p string) { h.c.OpenEditor(p) })
}

// openWith makes a new recording, has open open it in the editor on the graph goroutine, and waits for the editor to read it.
func (h *editorHarness) openWith(open func(path string)) *nsgotest.Surface {
	h.t.Helper()
	p, err := h.out.TempPath(".mp4")
	if err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, 1_000_000), 0o644); err != nil {
		h.t.Fatal(err)
	}
	h.master = p
	h.app.Post(func() { open(p) })
	h.app.Settle()
	s := h.app.Surface("id:editor")
	s.WaitFor("text:0:00.0 – 0:10.0", wait)
	return s
}

func (h *editorHarness) waitState(want State) {
	h.t.Helper()
	h.app.WaitUntil(wait, func() bool { return h.c.state.GetUntracked() == want })
}

func defaults() settings.Settings {
	s := settings.Defaults()
	s.FPS = 60
	return s
}

func TestEditorHandlesTrimTheSavedRange(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	if got := s.Find("id:size").Text; got != "1.0 MB" {
		t.Errorf("size of the whole recording = %q, want 1.0 MB", got)
	}
	w := float64(s.Find("id:timeline").Bounds().Size.Width)
	if w <= 0 {
		t.Fatalf("timeline width %v", w)
	}
	s.Pan("id:trim-start", core.Point{X: core.Points(w * 0.10)}, core.Point{X: core.Points(w * 0.25)})
	s.Pan("id:trim-end", core.Point{X: core.Points(-w * 0.20)})
	s.WaitFor("text:0:02.5 – 0:08.0", wait)
	if got := s.Find("id:size").Text; got != "≈ 550 KB" {
		t.Errorf("size of the trimmed range = %q, want ≈ 550 KB", got)
	}

	// The arrow keys move a focused handle a frame at a time (1/60 s), Shift a second.
	s.Focus("id:trim-start")
	s.Key("shift+left")
	s.Key("right")
	r := media.Range{Start: 1500*time.Millisecond + snap(time.Second/60, 60), End: 8 * time.Second}

	s.Press("id:save")
	h.waitState(StateIdle)
	trims := h.med.Trims()
	if len(trims) != 1 || trims[0].In != h.master || trims[0].Range != r {
		t.Fatalf("trims = %+v, want one of %s over %v", trims, h.master, r)
	}
	if saved := h.out.Saved(); len(saved) != 1 || filepath.Ext(saved[0]) != ".mp4" {
		t.Errorf("saved %q", saved)
	}
	if len(h.app.Surfaces()) != 0 {
		t.Error("the editor stayed open after Save")
	}
}

func TestEditorHandlesKeepAFrameApart(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	w := float64(s.Find("id:timeline").Bounds().Size.Width)
	// Dragged past the end handle, the start handle stops a frame (1/60 s) before it.
	s.Pan("id:trim-start", core.Point{X: core.Points(w * 2)})
	if got, want := s.Find("id:range").Text, clock(10*time.Second-time.Second/60)+" – 0:10.0"; got != want {
		t.Errorf("range = %q, want %q", got, want)
	}
	if got, want := snap(1234*time.Millisecond, 60), time.Second*74/60; got != want {
		t.Errorf("snap = %v, want %v", got, want)
	}
}

func TestEditorEscapeDiscardsUntilUndo(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Key("escape")
	if !h.c.Discarding() {
		t.Fatal("Escape did not discard")
	}
	s.WaitFor("text:Recording discarded", wait)
	if s.Exists("id:save") {
		t.Error("Save shows during the undo")
	}
	s.Press("id:undo")
	if h.c.Discarding() {
		t.Fatal("Undo did not bring the recording back")
	}
	s.WaitFor("id:save", wait)

	// Command-Z undoes too; left alone, the discard deletes the recording and closes the editor.
	s.Key("escape")
	s.Key("mod+z")
	if h.c.Discarding() {
		t.Fatal("Command-Z did not undo")
	}
	s.Key("escape")
	h.app.Advance(UndoWindow)
	h.waitState(StateIdle)
	if !slices.Contains(h.out.Removed(), h.master) {
		t.Errorf("removed %q, want the recording %s", h.out.Removed(), h.master)
	}
	if _, err := os.Stat(h.master); !os.IsNotExist(err) {
		t.Errorf("the recording stayed: %v", err)
	}
	if len(h.app.Surfaces()) != 0 {
		t.Error("the editor stayed open after the discard")
	}
}

func TestEditorFormatShowsGIFChoices(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	if s.Exists("id:gif-fps") || s.Exists("id:gif-scale") {
		t.Fatal("GIF choices show for MP4")
	}
	s.Press("id:format-gif")
	s.WaitFor("id:gif-fps", wait)
	if !s.Exists("id:gif-scale") {
		t.Fatal("GIF size does not show for GIF")
	}
	if got := s.FindMounted("id:size").Text; got != "" {
		t.Errorf("a GIF not yet made shows size %q", got)
	}
	s.Press("id:gif-fps")
	s.Press("text:24 fps")
	s.Press("id:gif-scale")
	s.Press("text:25%")
	s.Key("mod+s")
	select {
	case g := <-h.gifs:
		if g.fps != 24 || g.scale != 25 || !g.r.Whole(10*time.Second) {
			t.Errorf("GIF export %+v, want 24 fps at 25%% of the whole", g)
		}
	case <-time.After(wait):
		t.Fatal("Command-S made no GIF")
	}
	h.waitState(StateIdle)
	if saved := h.out.Saved(); len(saved) != 1 || filepath.Ext(saved[0]) != ".gif" {
		t.Errorf("saved %q", saved)
	}
}

func TestEditorFormatHidesGIFChoicesAgain(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Press("id:format-gif")
	s.WaitFor("id:gif-fps", wait)
	s.Press("id:format-mp4")
	s.WaitForGone("id:gif-fps", wait)
	if s.Exists("id:gif-scale") {
		t.Error("GIF size shows for MP4")
	}
}

func TestEditorDragsTheWholeRecordingOut(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	files := s.DragFilesOut("id:preview", core.DragCopied)
	if len(files) != 1 || filepath.Dir(files[0]) != filepath.Join(filepath.Dir(h.master), output.DragDir) || filepath.Ext(files[0]) != ".mp4" {
		t.Fatalf("dragged %q", files)
	}
	if st, err := os.Stat(files[0]); err != nil || st.Size() != 1_000_000 {
		t.Fatalf("dragged file: %v", err)
	}
	// A trimmed range is no file yet, so nothing drags.
	s.Focus("id:trim-end")
	s.Key("left")
	if files := s.Find("id:preview").Props.DragFileList(); len(files) != 0 {
		t.Errorf("a trimmed range drags %q", files)
	}
	// Closing the editor keeps the recording and deletes the drag link.
	if !s.Close() {
		t.Fatal("the editor did not close")
	}
	h.waitState(StateIdle)
	if _, err := os.Stat(h.master); err != nil {
		t.Errorf("closing deleted the recording: %v", err)
	}
	h.app.WaitUntil(wait, func() bool {
		_, err := os.Stat(files[0])
		return os.IsNotExist(err)
	})
}

func TestEditorDragsATrimmedExportMadeAhead(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Focus("id:trim-end")
	s.Key("shift+left")
	s.WaitFor("text:0:00.0 – 0:09.0", wait)
	drags := func() []string { return s.Find("id:preview").Props.DragFileList() }
	if files := drags(); len(files) != 0 {
		t.Fatalf("drags %q before the export was made", files)
	}
	h.app.Advance(prepareDelay)
	h.app.WaitUntil(wait, func() bool { return len(drags()) == 1 })
	files := s.DragFilesOut("id:preview", core.DragCopied)
	ready := filepath.Join(filepath.Dir(h.master), output.DragDir, output.ReadyDir)
	if len(files) != 1 || filepath.Dir(files[0]) != ready || !strings.HasPrefix(filepath.Base(files[0]), "Recording ") || filepath.Ext(files[0]) != ".mp4" {
		t.Fatalf("dragged %q", files)
	}
	// The size is the file's, no longer an estimate.
	s.WaitFor("text:1.0 MB", wait)

	// Another range is another file: the one made goes.
	s.Key("left")
	h.app.WaitUntil(wait, func() bool { _, err := os.Stat(files[0]); return os.IsNotExist(err) })
	h.app.Advance(prepareDelay)
	h.app.WaitUntil(wait, func() bool { return len(drags()) == 1 })
	again := drags()[0]
	if !s.Close() {
		t.Fatal("the editor did not close")
	}
	h.app.WaitUntil(wait, func() bool { _, err := os.Stat(again); return os.IsNotExist(err) })
}

func TestEditorCopyAndSaveAsKeys(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Key("mod+c")
	h.app.WaitUntil(wait, func() bool { return len(h.out.Copied()) == 1 })
	if got := h.out.Copied()[0]; got != h.master {
		t.Errorf("copied %s, want the untrimmed recording %s", got, h.master)
	}
	h.waitState(StateEditing)

	h.out.SaveAsPath = filepath.Join(t.TempDir(), "Mine.mp4")
	s.Key("mod+shift+s")
	h.waitState(StateIdle)
	if saved := h.out.Saved(); !slices.Equal(saved, []string{h.out.SaveAsPath}) {
		t.Errorf("saved %q", saved)
	}
}

func TestEditorShowsAndDragsACopiedGIF(t *testing.T) {
	h := newEditorHarness(t, defaults())
	out, err := output.NewIn(t.TempDir(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	h.app.Post(func() { h.c.deps.Output = out })
	h.app.Settle()
	s := h.open()
	s.Press("id:format-gif")
	s.WaitFor("id:gif-fps", wait)
	if files := s.Find("id:preview").Props.DragFileList(); len(files) != 0 {
		t.Fatalf("a GIF not yet made drags %q", files)
	}
	s.Press("id:copy")
	h.app.WaitUntil(wait, func() bool { return out.ClipboardFile() != "" })
	h.waitState(StateEditing)
	s.WaitFor("text:6 bytes", wait)
	if files := s.Find("id:preview").Props.DragFileList(); len(files) != 1 || files[0] != out.ClipboardFile() {
		t.Errorf("drags %q, want the copied GIF %s", files, out.ClipboardFile())
	}

	// Another frame rate is another file, not made yet.
	s.Press("id:gif-fps")
	s.Press("text:10 fps")
	s.WaitForGone("text:6 bytes", wait)
}

func TestEditorReopenKeepsTheEdit(t *testing.T) {
	h := newEditorHarness(t, defaults())
	s := h.open()
	s.Focus("id:trim-end")
	s.Key("shift+left")
	s.WaitFor("text:0:00.0 – 0:09.0", wait)
	s.Press("id:format-gif")
	s.WaitFor("id:gif-fps", wait)

	// The tray brings the editor of the same recording back as it is.
	h.app.Post(func() { h.c.Views.OpenEditor(h.master) })
	h.app.Settle()
	if n := len(h.app.Surfaces()); n != 1 {
		t.Fatalf("%d editor windows, want 1", n)
	}
	s = h.app.Surface("id:editor")
	if got := s.Find("id:range").Text; got != "0:00.0 – 0:09.0" {
		t.Errorf("range after reopening = %q, want the trim kept", got)
	}
	if !s.Exists("id:gif-fps") {
		t.Error("the GIF format was not kept")
	}
}

func TestEditorOpenedFromAViewStillReportsItsClose(t *testing.T) {
	h := newEditorHarness(t, defaults())
	// A view's handler opens the editor, then the view rebuilds: its owner goes.
	s := h.openWith(func(p string) {
		owner := h.root.Child()
		owner.Run(func() { h.c.OpenEditor(p) })
		owner.Dispose()
	})
	if !s.Close() {
		t.Fatal("the editor did not close")
	}
	h.waitState(StateIdle)
}
