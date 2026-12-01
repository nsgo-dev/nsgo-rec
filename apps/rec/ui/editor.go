package ui

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/media"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/output"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

// EditorWindow opens the editor, the window that shows a stopped recording to trim and save. app.go sets Views.OpenEditor to Open and Views.CloseEditor to Close.
type EditorWindow struct {
	cx   *core.Scope
	c    *Controller
	w    *core.Window
	path string
}

// NewEditorWindow returns the editor of c's recordings, opening its windows in cx, the app's scope.
func NewEditorWindow(cx *core.Scope, c *Controller) *EditorWindow { return &EditorWindow{cx: cx, c: c} }

// Open shows the recording at path in the editor. An editor still open on that recording comes to the front as it is, keeping its trim, format and any export running; one open on another recording is closed first. Closing the window tells the Controller (EditorClosed).
func (e *EditorWindow) Open(path string) {
	if !e.w.Closed() && e.path == path {
		e.w.Focus()
		return
	}
	e.Close()
	// Run makes the app's scope the owner of the window's closing hook: Window.OnClosing ties a hook to the owner running when it is added, and Open may be called from a view's handler, such as the tray's, whose owner goes as that view rebuilds.
	e.cx.Run(func() {
		w := desktop.OpenWindow(e.cx, desktop.WindowOptions{
			Title: "Rec", Width: 760, Height: 560,
			Constraints: core.WindowConstraints{MinWidth: 560, MinHeight: 420},
			// The editor is not part of what a later recording of the screen should show; the capture filter leaves out the whole app, this also keeps it out of other apps' captures and screenshots.
			ExcludeFromCapture: true,
		}, func(cx *core.Scope) core.Node { return editor(cx, e.c, path) })
		w.OnClosing(e.cx, func(*core.WindowClosing) { e.c.EditorClosed() })
		e.w, e.path = w, path
	})
}

// Close closes the editor window, if one is open.
func (e *EditorWindow) Close() {
	if w := e.w; w != nil {
		e.w = nil
		w.Close()
	}
}

// clipboardFiler is an Output that tells which file it put on the clipboard last (output.Output does): the editor shows a copied GIF's actual size and drags that file out.
type clipboardFiler interface{ ClipboardFile() string }

// prepareDelay is how long the export must stay unchanged before the editor makes its file for a drag.
const prepareDelay = 500 * time.Millisecond

// exported is a file an export of this editor made that is still around: the clipboard's copy of the last export copied, or the file made ahead for a drag.
type exported struct {
	export Export
	path   string
	size   int64
}

// editState is one editor's: the recording, its trim and the export chosen.
type editState struct {
	c    *Controller
	cx   *core.Scope
	path string
	ref  *core.Ref

	info   *core.Signal[media.Info]
	size   *core.Signal[int64]
	rng    *core.Signal[media.Range]
	pos    *core.Signal[time.Duration]
	paused *core.Signal[bool]
	format *core.Signal[settings.Format]
	gifFPS *core.Signal[int]
	scale  *core.Signal[int]
	copied *core.Signal[exported]
	// ready is the export made ahead under a readable name for a drag, and the size text; empty until made.
	ready *core.Signal[exported]
	// link is a hard link to the recording under a readable name, which a drag carries out while the export is the recording itself; "" until made.
	link *core.Signal[string]
	// made is the recording's time, its modification time, which the drag names are made of; zero until loaded.
	made time.Time

	// fps is the frame rate the handles snap to; width the timeline's.
	fps   float64
	width float64
	// grab is the time a dragged handle had as the drag began, and resume whether the preview played then; grabbing reports a drag going on.
	grab     time.Duration
	grabbing bool
	resume   bool
	// copying is the export of a Copy going on, and copyFrom the clipboard file before it.
	copying  *Export
	copyFrom string
}

// editor is the editor's content for the recording at path: the preview, the timeline with its trim handles, and a row choosing the format, then Copy and Save.
func editor(cx *core.Scope, c *Controller, path string) core.Node {
	prefs := c.prefs.GetUntracked()
	// The handles snap to the frames of the recording, whose rate the settings may no longer name.
	fps := c.MasterFPS()
	if fps <= 0 {
		fps = prefs.FPS
	}
	e := &editState{
		c: c, cx: cx, path: path, ref: &core.Ref{}, fps: float64(fps),
		info:   core.NewSignal(cx, media.Info{}),
		size:   core.NewSignal(cx, int64(0)),
		rng:    core.NewSignal(cx, media.Range{}),
		pos:    core.NewSignal(cx, time.Duration(0)),
		paused: core.NewSignal(cx, false),
		format: core.NewSignal(cx, prefs.Format),
		gifFPS: core.NewSignal(cx, prefs.GIFFPS),
		scale:  core.NewSignal(cx, prefs.GIFScale),
		copied: core.NewSignal(cx, exported{}),
		ready:  core.NewSignal(cx, exported{}),
		link:   core.NewSignal(cx, ""),
	}
	e.load(cx)
	e.keys(cx)
	e.watchCopy(cx)
	e.prepare(cx)
	cx.Cleanup(func() {
		if l := e.link.GetUntracked(); l != "" {
			os.Remove(l)
		}
		e.dropReady()
	})
	return core.View{TestID: "editor", Class: "flex-1 p-4 gap-3 bg-white dark:bg-neutral-900", Children: []core.Node{
		e.preview(),
		e.timeline(),
		e.bottom(cx),
	}}
}

// load reads the recording's properties and size on a goroutine, then sets the trim to the whole recording and makes the drag link. The link is made in the posted function, which does not run once the editor has closed, so that a closed editor leaves no link behind.
func (e *editState) load(cx *core.Scope) {
	m, path := e.c.deps.Media, e.path
	go func() {
		info, err := m.Probe(path)
		var st os.FileInfo
		if err == nil {
			st, err = os.Stat(path)
		}
		cx.Post(func() {
			if err != nil {
				e.c.ShowError(err)
				return
			}
			e.made = st.ModTime()
			e.info.Set(info)
			e.size.Set(st.Size())
			e.rng.Set(media.Range{End: info.Duration})
			e.link.Set(dragLink(path, e.made))
		})
	}()
}

// dragLink hard-links the recording at path into the drag directory beside it under the name Save gives it (FileName of the recording's time, its modification time), and returns the link, or "" when the file system cannot link.
func dragLink(path string, made time.Time) string {
	dir := filepath.Join(filepath.Dir(path), output.DragDir)
	if os.MkdirAll(dir, 0o755) != nil {
		return ""
	}
	link := filepath.Join(dir, output.FileName("", made, filepath.Ext(path)))
	os.Remove(link)
	if os.Link(path, link) != nil {
		return ""
	}
	return link
}

// export is what Save, Save As and Copy make now: the chosen format of the trimmed range.
func (e *editState) export() Export {
	return Export{Format: e.format.Get(), Range: e.rng.Get(), GIFFPS: e.gifFPS.Get(), GIFScale: e.scale.Get()}
}

func (e *editState) save() { e.c.Save(e.exportNow()) }

func (e *editState) saveAs() { e.c.SaveAs(e.cx, e.exportNow()) }

// copy exports to the clipboard and remembers the export, so that the copy's file can be shown and dragged once it is made.
func (e *editState) copy() {
	f, ok := e.c.deps.Output.(clipboardFiler)
	if !ok {
		e.c.Copy(e.exportNow())
		return
	}
	x, from := e.exportNow(), f.ClipboardFile()
	e.c.Copy(x)
	// Copy starts an export only from the editing state; anything else leaves no copy to wait for.
	if e.c.state.GetUntracked() == StateExporting {
		e.copying, e.copyFrom = &x, from
	}
}

// exportNow is export read without subscribing the computation running it, for key handlers and presses.
func (e *editState) exportNow() Export {
	return Export{Format: e.format.GetUntracked(), Range: e.rng.GetUntracked(), GIFFPS: e.gifFPS.GetUntracked(), GIFScale: e.scale.GetUntracked(), Name: ""}
}

// watchCopy notes the clipboard's file once a Copy this editor started ends: a new file there is the export's.
func (e *editState) watchCopy(cx *core.Scope) {
	cx.Effect(func() {
		if e.c.State() != StateEditing || e.copying == nil {
			return
		}
		x := *e.copying
		e.copying = nil
		f := e.c.deps.Output.(clipboardFiler)
		path := f.ClipboardFile()
		if path == "" || path == e.copyFrom {
			return
		}
		if st, err := os.Stat(path); err == nil {
			e.copied.Set(exported{export: x, path: path, size: st.Size()})
		}
	})
}

// keys binds the editor's shortcuts: Return and Command-S save, Command-Shift-S saves as, Command-C copies, Escape discards or cancels an export, Command-Z undoes a discard, and Space plays and pauses.
func (e *editState) keys(cx *core.Scope) {
	cx.OnKey("enter", e.save)
	cx.OnKey("mod+s", e.save)
	cx.OnKey("mod+shift+s", e.saveAs)
	cx.OnKey("mod+c", e.copy)
	cx.OnKey("escape", func() {
		if e.c.state.GetUntracked() == StateExporting {
			e.c.CancelExport()
			return
		}
		e.c.Discard()
	})
	cx.OnKey("mod+z", e.c.Undo)
	cx.OnKey("space", func() { e.paused.Set(!e.paused.GetUntracked()) })
}

// prepare makes the export's file ahead of time once the export has stayed the same for prepareDelay while the editor waits for the user, so that a drag can carry a trimmed MP4 or a GIF out: it renders into the cache, then moves the file into the drag directory's ReadyDir under the name Save gives it. A change of the export cancels the render and deletes the file made for the previous one. The whole recording as MP4 needs no file; the drag link is it.
func (e *editState) prepare(cx *core.Scope) {
	cx.Effect(func() {
		x, total := e.export(), e.info.Get().Duration
		if r := e.ready.GetUntracked(); r.path != "" && !sameExport(r.export, x) {
			e.dropReady()
		}
		if total <= 0 || e.c.State() != StateEditing || e.c.Discarding() || x.Format == settings.FormatMP4 && x.Range.Whole(total) {
			return
		}
		if e.ready.GetUntracked().path != "" {
			return
		}
		// The timer and ctx belong to this run of the effect: a new run, or the editor closing, stops the timer and cancels the render.
		ctx := cx.Context()
		cx.AfterFunc(prepareDelay, func() {
			c, master, made := e.c, e.path, e.made
			go func() {
				tmp, err := c.render(ctx, master, x, func(float64) {})
				if err != nil {
					return
				}
				cx.Post(func() { e.placeReady(ctx, x, tmp, made) })
			}()
		})
	})
}

// placeReady moves tmp, the file rendered for x, to the drag directory under the readable name for made and makes it the ready file, unless ctx ended meanwhile; it runs on the graph goroutine, so a render cancelled late cannot replace a newer one's file.
func (e *editState) placeReady(ctx context.Context, x Export, tmp string, made time.Time) {
	if ctx.Err() != nil {
		os.Remove(tmp)
		return
	}
	dir := filepath.Join(filepath.Dir(e.path), output.DragDir, output.ReadyDir)
	dst := filepath.Join(dir, output.FileName("", made, filepath.Ext(tmp)))
	var st os.FileInfo
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err == nil {
		st, err = os.Stat(dst)
	}
	if err != nil {
		os.Remove(tmp)
		os.Remove(dst)
		return
	}
	e.ready.Set(exported{export: x, path: dst, size: st.Size()})
}

// dropReady deletes the file made ahead, if any.
func (e *editState) dropReady() {
	if r := e.ready.GetUntracked(); r.path != "" {
		os.Remove(r.path)
		e.ready.Set(exported{})
	}
}

// ---- Preview ----

// preview plays the trimmed range over and over; a press pauses and plays it, and a drag carries the export's file out once there is one.
func (e *editState) preview() core.Node {
	return core.View{
		TestID: "preview", Label: "Preview", Class: "flex-1 rounded-lg overflow-hidden bg-black",
		OnPress: func(core.PressEvent) { e.paused.Set(!e.paused.GetUntracked()) },
		Desktop: core.DesktopViewProps{DragFiles: e.dragFiles},
		Children: []core.Node{core.Video{
			Source: e.path, Muted: true, ResizeMode: core.Contain, Class: "flex-1",
			PausedFunc:       e.paused.Get,
			Ref:              e.ref,
			ProgressInterval: 30 * time.Millisecond,
			OnProgress:       e.progress,
			OnEnd:            func() { e.ref.Seek(e.rng.GetUntracked().Start) },
			OnError:          func(err error) { e.c.ShowError(err) },
		}},
	}
}

// progress follows playback, going back to the range's start at its end.
func (e *editState) progress(pos, _ time.Duration) {
	e.pos.Set(pos)
	if e.grabbing {
		return
	}
	if r := e.rng.GetUntracked(); r.End > 0 && (pos >= r.End || pos < r.Start) {
		e.ref.Seek(r.Start)
	}
}

// dragFiles is what a drag on the preview carries out: the recording itself under a readable name while the export is the whole MP4, else the file made ahead or the clipboard's copy of the same export, else nothing, until prepare has made it.
func (e *editState) dragFiles() []string {
	x := e.export()
	if x.Format == settings.FormatMP4 && x.Range.Whole(e.info.Get().Duration) {
		if l := e.link.Get(); l != "" {
			return []string{l}
		}
		return nil
	}
	if f, ok := e.madeFile(x); ok {
		return []string{f.path}
	}
	return nil
}

// madeFile returns a file already made for x: the one made ahead, else the clipboard's copy.
func (e *editState) madeFile(x Export) (exported, bool) {
	for _, f := range []exported{e.ready.Get(), e.copied.Get()} {
		if f.path != "" && sameExport(f.export, x) {
			return f, true
		}
	}
	return exported{}, false
}

// sameExport reports whether a and b make the same file; GIF settings do not change an MP4.
func sameExport(a, b Export) bool {
	if a.Format != b.Format || a.Range != b.Range {
		return false
	}
	return a.Format == settings.FormatMP4 || a.GIFFPS == b.GIFFPS && a.GIFScale == b.GIFScale
}

// ---- Timeline ----

// handleWidth is a trim handle's width in points.
const handleWidth = 12

// timeline is the recording's length as a track, the trimmed range marked between two handles, with the playhead and the range's times.
func (e *editState) timeline() core.Node {
	frac := func(d time.Duration) float32 {
		total := e.info.Get().Duration
		if total <= 0 {
			return 0
		}
		return float32(float64(d) / float64(total) * 100)
	}
	return core.View{Class: "gap-1", Children: []core.Node{
		core.View{
			TestID: "timeline", Class: "h-10 justify-center",
			Style:    core.Style{Margin: core.Symmetric(0, handleWidth/2)},
			OnLayout: func(b core.Bounds) { e.width = float64(b.Size.Width) },
			Children: []core.Node{
				core.View{Class: "h-6 rounded bg-neutral-200 dark:bg-neutral-700"},
				core.View{Class: "absolute top-1 bottom-1 rounded border-2 border-yellow-400 bg-yellow-400/20",
					StyleFunc: func() core.Style {
						r := e.rng.Get()
						return core.Style{Left: core.Pct(frac(r.Start)), Width: core.Pct(frac(r.End) - frac(r.Start))}
					}},
				core.View{Class: "absolute top-0 bottom-0 w-0.5 bg-red-500", PointerEvents: core.PointerEventsNone,
					StyleFunc: func() core.Style { return core.Style{Left: core.Pct(frac(e.pos.Get()))} }},
				e.handle("trim-start", "Trim start", true, frac),
				e.handle("trim-end", "Trim end", false, frac),
			},
		},
		core.Text{TestID: "range", Class: "self-center text-xs text-neutral-500 dark:text-neutral-400", ContentFunc: func() string {
			r := e.rng.Get().Clamp(e.info.Get().Duration)
			return clock(r.Start) + " – " + clock(r.End)
		}},
	}}
}

// handle is the trim range's start or end: dragged, or moved a frame at a time with the arrow keys (a second with Shift), it snaps to the recording's frames and shows its time in the preview.
func (e *editState) handle(id, label string, start bool, frac func(time.Duration) float32) core.Node {
	at := func() time.Duration {
		r := e.rng.GetUntracked()
		if start {
			return r.Start
		}
		return r.End
	}
	return core.View{
		TestID: id, Label: label, Role: core.RoleAdjustable,
		Class:     "absolute top-0 bottom-0 rounded bg-yellow-400 focus-visible:ring-2 focus-visible:ring-blue-500",
		Focusable: func() bool { return true },
		StyleFunc: func() core.Style {
			r := e.rng.Get()
			t := r.End
			if start {
				t = r.Start
			}
			return core.Style{Width: core.Pt(handleWidth), Left: core.Pct(frac(t)), Margin: core.Edges{Left: -handleWidth / 2}}
		},
		AccessibilityValue: func() core.AccessibilityValue {
			r := e.rng.Get()
			if start {
				return core.AccessibilityValue{Text: clock(r.Start)}
			}
			return core.AccessibilityValue{Text: clock(r.End)}
		},
		AccessibilityActions: []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}},
		OnAccessibilityAction: func(name string) {
			switch name {
			case core.ActionIncrement:
				e.moveHandle(start, at()+e.frame())
			case core.ActionDecrement:
				e.moveHandle(start, at()-e.frame())
			}
		},
		OnKeyDown: func(k core.KeyEvent) bool {
			step := e.frame()
			if k.Modifiers.Shift {
				step = time.Second
			}
			switch k.Key {
			case "left":
				e.moveHandle(start, at()-step)
			case "right":
				e.moveHandle(start, at()+step)
			default:
				return false
			}
			return true
		},
		OnPan: func(ev core.PanEvent) {
			total := e.info.GetUntracked().Duration
			if total <= 0 || e.width <= 0 {
				return
			}
			if !e.grabbing {
				e.grab, e.grabbing, e.resume = at(), true, !e.paused.GetUntracked()
				e.paused.Set(true)
			}
			e.moveHandle(start, e.grab+time.Duration(float64(ev.Translation.X)/e.width*float64(total)))
			if ev.Phase == core.GestureEnded || ev.Phase == core.GestureCancelled {
				e.grabbing = false
				e.ref.Seek(e.rng.GetUntracked().Start)
				if e.resume {
					e.paused.Set(false)
				}
			}
		},
	}
}

// frame is the time of one frame at the recording's frame rate.
func (e *editState) frame() time.Duration {
	return time.Duration(float64(time.Second) / e.fps)
}

// moveHandle moves the start or the end of the range to t, snapped to a frame and kept at least a frame from the other end and within the recording, and shows that time in the preview.
func (e *editState) moveHandle(start bool, t time.Duration) {
	total := e.info.GetUntracked().Duration
	if total <= 0 {
		return
	}
	t = snap(t, e.fps)
	r := e.rng.GetUntracked().Clamp(total)
	if start {
		r.Start = max(0, min(t, r.End-e.frame()))
	} else {
		r.End = min(total, max(t, r.Start+e.frame()))
	}
	e.rng.Set(r)
	if start {
		e.ref.Seek(r.Start)
	} else {
		e.ref.Seek(r.End)
	}
}

// snap rounds t to the nearest multiple of 1/fps seconds.
func snap(t time.Duration, fps float64) time.Duration {
	if fps <= 0 {
		return t
	}
	return time.Duration(math.Round(t.Seconds()*fps) / fps * float64(time.Second))
}

// clock formats d as minutes, seconds and tenths: "1:05.3".
func clock(d time.Duration) string {
	tenths := (d + 50*time.Millisecond) / (100 * time.Millisecond)
	return fmt.Sprintf("%d:%02d.%d", tenths/600, tenths/10%60, tenths%10)
}

// ---- Bottom row ----

// The bottom row's modes: choosing the export, an export running, a discard waiting for its undo.
const (
	modeChoose = iota
	modeExporting
	modeDiscarded
)

// bottom is the row under the timeline, which an export turns into its progress and a discard into its undo.
func (e *editState) bottom(cx *core.Scope) core.Node {
	mode := core.NewMemo(cx, func() int {
		switch {
		case e.c.Discarding():
			return modeDiscarded
		case e.c.State() == StateExporting:
			return modeExporting
		}
		return modeChoose
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		switch mode.Get() {
		case modeDiscarded:
			return e.discarded()
		case modeExporting:
			return e.exporting()
		}
		return e.choose()
	})
}

// row lays out the bottom row's children.
func row(children ...core.Node) core.Node {
	return core.View{Class: "flex-row items-center gap-3 h-8", Children: children}
}

// choose is the format, the GIF's frame rate and size, the export's size, then Copy and Save.
func (e *editState) choose() core.Node {
	gif := func() bool { return e.format.Get() == settings.FormatGIF }
	return row(
		ui.Tabs[settings.Format]{
			TestID: "format", Label: "Format", Size: ui.SizeSmall,
			Options: []ui.Option[settings.Format]{
				{Value: settings.FormatMP4, Label: "MP4", TestID: "format-mp4"},
				{Value: settings.FormatGIF, Label: "GIF", TestID: "format-gif"},
			},
			Value: e.format.Get, OnChange: e.format.Set,
		},
		core.Show{When: gif, Then: func(*core.Scope) core.Node {
			return core.View{Class: "flex-row items-center gap-2", Children: []core.Node{
				ui.Select[int]{TestID: "gif-fps", Label: "GIF frame rate", Options: choices(settings.GIFFPSs, "%d fps"),
					Value: e.gifFPS.Get, OnChange: e.gifFPS.Set, Style: core.Style{Width: core.Pt(88), Height: core.Pt(ui.SizeSmall.Height())}},
				ui.Select[int]{TestID: "gif-scale", Label: "GIF size", Options: choices(settings.GIFScales, "%d%%"),
					Value: e.scale.Get, OnChange: e.scale.Set, Style: core.Style{Width: core.Pt(80), Height: core.Pt(ui.SizeSmall.Height())}},
			}}
		}},
		core.Text{TestID: "size", Class: "text-xs text-neutral-500 dark:text-neutral-400", ContentFunc: e.sizeText},
		core.View{Class: "flex-1"},
		ui.Button{TestID: "copy", Text: "Copy", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: e.copy},
		ui.Button{TestID: "save", Text: "Save", Size: ui.SizeSmall, OnPress: e.save},
	)
}

// sizeText is the export's size: the file's once made ahead or copied, else for an MP4 an estimate from the recording's size in proportion to the range, and nothing for a GIF.
func (e *editState) sizeText() string {
	x := e.export()
	if f, ok := e.madeFile(x); ok {
		return bytesText(f.size)
	}
	if x.Format == settings.FormatGIF {
		return ""
	}
	total, size := e.info.Get().Duration, e.size.Get()
	if total <= 0 || size <= 0 {
		return ""
	}
	if x.Range.Whole(total) {
		return bytesText(size)
	}
	return "≈ " + bytesText(int64(float64(size)*float64(x.Range.Duration(total))/float64(total)))
}

// bytesText formats n bytes in decimal units, as Finder shows sizes.
func bytesText(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.0f KB", float64(n)/1e3)
	}
	return fmt.Sprintf("%d bytes", n)
}

// choices are values as options labelled by format.
func choices(values []int, format string) []ui.Option[int] {
	out := make([]ui.Option[int], len(values))
	for i, v := range values {
		out[i] = ui.Option[int]{Value: v, Label: fmt.Sprintf(format, v)}
	}
	return out
}

// exporting is an export's progress and its Cancel; a GIF reports how far it is, a trim does not.
func (e *editState) exporting() core.Node {
	return row(
		ui.Progress{TestID: "progress", Label: "Exporting", Style: core.Style{FlexGrow: 1},
			Value:         func() float32 { return float32(e.c.Progress() * 100) },
			Indeterminate: func() bool { return e.format.Get() != settings.FormatGIF }},
		ui.Button{TestID: "cancel-export", Text: "Cancel", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: e.c.CancelExport},
	)
}

// discarded tells the recording is going and offers Undo until UndoWindow passes.
func (e *editState) discarded() core.Node {
	return row(
		core.Text{Class: "text-sm text-neutral-700 dark:text-neutral-300", Content: "Recording discarded"},
		core.View{Class: "flex-1"},
		ui.Button{TestID: "undo", Text: "Undo", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: e.c.Undo},
	)
}
