package ui

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/locales"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/output"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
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

// headerHeight is the editor's header, which stands in the window's hidden title bar.
const headerHeight core.Points = 52

// Open shows the recording at path in the editor. An editor still open on that recording comes to the front as it is, keeping its title, trim, format and any export running; one open on another recording is closed first. Closing the window tells the Controller (EditorClosed).
func (e *EditorWindow) Open(path string) {
	if !e.w.Closed() && e.path == path {
		e.w.Focus()
		return
	}
	e.Close()
	// Run makes the app's scope the owner of the window's closing hook: Window.OnClosing ties a hook to the owner running when it is added, and Open may be called from a view's handler, such as the tray's, whose owner goes as that view rebuilds.
	e.cx.Run(func() {
		w := desktop.OpenWindow(e.cx, desktop.WindowOptions{
			Title: locales.AppName(e.cx), Width: 880, Height: 688,
			Constraints: core.WindowConstraints{MinWidth: 640, MinHeight: 520},
			// The editor is not part of what a later recording of the screen should show; the capture filter leaves out the whole app, this also keeps it out of other apps' captures and screenshots.
			ExcludeFromCapture: excludeFromCapture,
		}, func(cx *core.Scope) core.Node {
			// The header with the title takes the title bar's place, the window controls centred in its height.
			desktop.SetTitleBar(cx, desktop.TitleBarHidden, headerHeight)
			return editor(cx, e.c, path)
		})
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

// sameExported reports whether a and b are equal field by field; Export holds a slice, so the signals holding an exported compare with it.
func sameExported(a, b exported) bool {
	x, y := a.export, b.export
	return a.path == b.path && a.size == b.size && x.Format == y.Format && x.Range == y.Range && x.GIFFPS == y.GIFFPS &&
		x.GIFScale == y.GIFScale && x.Name == y.Name && slices.Equal(x.Zooms, y.Zooms)
}

// editState is one editor's: the recording, its title, its trim and the export chosen.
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
	// title names the files saved, copied and dragged out; titled reports that the user edited it, so that loading the recording no longer sets the default.
	title  *core.Signal[string]
	titled bool
	// toast is the in-window toast's text, "" while none shows; toastGen numbers the toasts shown, so that an older one's timer leaves a newer one.
	toast    *core.Signal[string]
	toastGen int
	// ready is the export made ahead under a readable name for a drag, and the size text; empty until made.
	ready *core.Signal[exported]
	// link is a hard link to the recording under a readable name, which a drag carries out while the export is the recording itself; "" until made.
	link *core.Signal[string]
	// made is the recording's time, its modification time, which the default title and the drag names are made of; zero until loaded.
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
	// toastAction labels the toast's button, "" for none, and onToast runs when it is pressed.
	toastAction string
	onToast     func()

	// z is the recording's zoom (editor_zoom.go).
	z zoomState
}

// editor is the editor's content for the recording at path: a header with the title, the preview, the timeline with its trim handles, the format, then Discard, Save As, Copy and Save.
func editor(cx *core.Scope, c *Controller, path string) core.Node {
	// Reel's windows show the light palette in both appearances; the theme gives NSGo's own controls in the editor (the GIF choices, the progress bar) Reel's accent.
	cx.SetSubtreeAppearance(core.AppearanceLight)
	cx.SetTheme(editorTheme(cx.Theme()))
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
		copied: core.NewSignalFunc(cx, exported{}, sameExported),
		title:  core.NewSignal(cx, ""),
		toast:  core.NewSignal(cx, ""),
		ready:  core.NewSignalFunc(cx, exported{}, sameExported),
		link:   core.NewSignal(cx, ""),
		z:      newZoomState(cx, prefs),
	}
	e.startZoom(cx)
	e.load(cx)
	e.keys(cx)
	e.watchCopy(cx)
	e.watchNotices(cx)
	e.prepare(cx)
	e.rename(cx)
	cx.Cleanup(func() {
		if l := e.link.GetUntracked(); l != "" {
			os.Remove(l)
		}
		e.dropReady()
	})
	// The recording's state lives in the editor's scope; only its view builds again in a new language.
	return localized(e.view)
}

// view is the editor's view in the language the app shows.
func (e *editState) view(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	return core.View{TestID: "editor",
		Style: core.Style{FlexGrow: 1, Background: card, Color: ink, FontFamily: sans},
		Children: []core.Node{
			e.header(cx, tr),
			core.View{Style: core.Style{FlexGrow: 1, Padding: core.Symmetric(20, 24), Gap: 16}, Children: []core.Node{
				e.preview(tr),
				e.timeline(cx, tr),
				e.zoomBar(tr),
				e.options(tr),
				core.View{Style: core.Style{FlexGrow: 1}},
				e.footer(cx, tr),
			}},
			e.toastView(),
		}}
}

// editorTheme is base with Reel's accent in its light palette, the one the editor shows in either appearance.
func editorTheme(base *core.Theme) *core.Theme {
	t := *base
	p := t.Light
	p.Accent, p.AccentHover, p.AccentPressed, p.Focus = accent, accentHover, accentPressed, accent
	p.Colors = make(map[string]core.Color, len(base.Light.Colors)+2)
	for k, v := range base.Light.Colors {
		p.Colors[k] = v
	}
	p.Colors["accentFill"], p.Colors["inset"] = accent, track
	t.Light, t.Dark = p, p
	return &t
}

// load reads the recording's properties, size and pointer sidecar on a goroutine, and for a window's recording the app the window belongs to, then plans the zoom, and sets the trim to the whole recording and the default title. The drag link follows (rename) on the graph goroutine, which no longer runs once the editor has closed, so that a closed editor leaves no link behind.
func (e *editState) load(cx *core.Scope) {
	m, path, rec := e.c.deps.Media, e.path, e.c.deps.Recorder
	target := e.c.MasterTarget()
	kind := target.Kind
	ctx := cx.Context()
	go func() {
		info, err := m.Probe(path)
		var st os.FileInfo
		if err == nil {
			st, err = os.Stat(path)
		}
		app := ""
		if err == nil && kind == recorder.TargetWindow && rec != nil {
			app = windowApp(ctx, rec, target.WindowID)
		}
		// A recording without a sidecar, or with one that cannot be read, zooms only where the user adds a segment.
		track, terr := input.Load(input.Path(path))
		cx.Post(func() {
			if err != nil {
				e.c.ShowError(e.c.failed(locales.ErrorOpen, err))
				return
			}
			e.loadZoom(track, terr == nil, info.Duration)
			e.made = st.ModTime()
			if !e.titled {
				e.title.Set(defaultTitle(locales.For(cx), kind, app, e.made))
			}
			e.size.Set(st.Size())
			e.rng.Set(media.Range{End: info.Duration})
			e.info.Set(info)
		})
	}()
}

// windowApp is the name of the app owning window id, "" when the window is gone or the windows cannot be listed.
func windowApp(ctx context.Context, rec recorder.Recorder, id uint32) string {
	windows, err := rec.Windows(ctx)
	if err != nil {
		return ""
	}
	for _, w := range windows {
		if w.ID == id {
			return w.App
		}
	}
	return ""
}

// defaultTitle is a recording's title until the user changes it, in tr's language: what it captured and the time it was made, "Region Recording 17:32". The time is written with 24 hours and a colon whatever the user's clock, as file names need no "PM" and fileTitle turns the colon into a dot.
func defaultTitle(tr locales.Messages, kind recorder.TargetKind, app string, made time.Time) string {
	at := made.Format("15:04")
	switch kind {
	case recorder.TargetDisplay:
		return tr.TitleScreen(at)
	case recorder.TargetWindow:
		if app != "" {
			return tr.TitleApp(app, at)
		}
		return tr.TitleWindow(at)
	}
	return tr.TitleRegion(at)
}

// fileTitle is title as Export.Name. output.CleanName drops ":", which macOS reserves in file names, so a colon becomes a dot first, as the default file names write times ("10.39.27"), rather than running the time's digits together.
func fileTitle(title string) string { return strings.ReplaceAll(title, ":", ".") }

// rename keeps the drag link and the file made ahead named for the title: the recording's link is made once the recording is loaded and again as the title changes, and the file made ahead is renamed.
func (e *editState) rename(cx *core.Scope) {
	cx.Effect(func() {
		name := fileTitle(e.title.Get())
		if e.info.Get().Duration <= 0 {
			return
		}
		if l := e.link.GetUntracked(); l != "" {
			os.Remove(l)
		}
		e.link.Set(dragLink(e.path, name, e.made))
		if r := e.ready.GetUntracked(); r.path != "" && r.export.Name != name {
			dst := filepath.Join(filepath.Dir(r.path), output.FileName(name, e.made, filepath.Ext(r.path)))
			if os.Rename(r.path, dst) != nil {
				e.dropReady()
				return
			}
			r.export.Name, r.path = name, dst
			e.ready.Set(r)
		}
	})
}

// dragLink hard-links the recording at path into the drag directory beside it under the name Save gives it (FileName of name and made, the recording's modification time), and returns the link, or "" when the file system cannot link.
func dragLink(path, name string, made time.Time) string {
	dir := filepath.Join(filepath.Dir(path), output.DragDir)
	if os.MkdirAll(dir, 0o755) != nil {
		return ""
	}
	link := filepath.Join(dir, output.FileName(name, made, filepath.Ext(path)))
	os.Remove(link)
	if os.Link(path, link) != nil {
		return ""
	}
	return link
}

// export is what Save, Save As and Copy make now: the chosen format of the trimmed range with the zoom segments that show in it, named by the title.
func (e *editState) export() Export {
	x := e.render()
	x.Name = fileTitle(e.title.Get())
	return x
}

// render is export without the name: what the file holds, which a rename does not change.
func (e *editState) render() Export {
	r := e.rng.Get()
	return Export{Format: e.format.Get(), Range: r, GIFFPS: e.gifFPS.Get(), GIFScale: e.scale.Get(), Zooms: e.exportZooms(r, false)}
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
	r := e.rng.GetUntracked()
	return Export{Format: e.format.GetUntracked(), Range: r, GIFFPS: e.gifFPS.GetUntracked(), GIFScale: e.scale.GetUntracked(), Name: fileTitle(e.title.GetUntracked()),
		Zooms: e.exportZooms(r, true)}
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

// watchNotices shows a Copy's success, and the codec fallback the recording that opened the editor made, in the window for noticeTime in place of the Controller's notice, which the HUD does not show over the editor; it dismisses that notice so that it does not show again once the editor closes.
func (e *editState) watchNotices(cx *core.Scope) {
	cx.Effect(func() {
		n, ok := e.c.Notice()
		if !ok {
			return
		}
		var text string
		switch n.Text {
		case locales.NoticeCopied(e.c.cx):
			text = locales.EditorCopied(cx)
		case locales.NoticeCodecFallback(e.c.cx):
			text = n.Text
		default:
			return
		}
		// The editor's scope owns the toast's timer: the dismissal below runs this effect again, which would stop a timer the run owned.
		e.showToast(text, "", nil, noticeTime)
		e.c.DismissNotice()
	})
}

// keys binds the editor's shortcuts: Return and Command-S save, Command-Shift-S saves as, Command-C copies, Escape cancels an export, else unselects a zoom segment, else discards, Command-Z undoes a zoom segment's removal or a discard, and Space plays and pauses. Z selects the zoom segment under the playhead or adds one there, Delete removes the selected one and 1, 2 and 3 set its level. Letters, digits and Delete are a focused text field's own keys, so typing in the title does none of these.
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
		// Escape lets go of what the user is working on before it throws the recording away.
		if e.z.sel.GetUntracked() >= 0 {
			e.z.sel.Set(-1)
			return
		}
		e.c.Discard()
	})
	cx.OnKey("mod+z", func() {
		if !e.c.Discarding() && e.undoDeleteZoom() {
			return
		}
		e.c.Undo()
	})
	cx.OnKey("space", func() { e.paused.Set(!e.paused.GetUntracked()) })
	cx.OnKey("z", e.zoomAtPlayhead)
	cx.OnKey("delete", e.deleteZoom)
	cx.OnKey("backspace", e.deleteZoom)
	for i, f := range zoomChoices {
		cx.OnKey(strconv.Itoa(i+1), func() {
			if e.z.sel.GetUntracked() >= 0 && e.editable() {
				e.setZoomScale(f)
			}
		})
	}
}

// prepare makes the export's file ahead of time once the export has stayed the same for prepareDelay (zoomPrepareDelay while it zooms) while the editor waits for the user, so that a drag can carry a trimmed or zoomed MP4 or a GIF out: it renders into the cache, then moves the file into the drag directory's ReadyDir under the name Save gives it. A change of the export cancels the render and deletes the file made for the previous one; a change of the title only renames that file (rename). The whole recording as MP4 without zoom needs no file; the drag link is it.
func (e *editState) prepare(cx *core.Scope) {
	cx.Effect(func() {
		x, total := e.render(), e.info.Get().Duration
		if r := e.ready.GetUntracked(); r.path != "" && !sameRender(r.export, x) {
			e.dropReady()
		}
		if total <= 0 || e.c.State() != StateEditing || e.c.Discarding() || wholeMP4(x, total) {
			return
		}
		if e.ready.GetUntracked().path != "" {
			return
		}
		// The timer and ctx belong to this run of the effect: a new run, or the editor closing, stops the timer and cancels the render.
		ctx := cx.Context()
		delay := prepareDelay
		if len(x.Zooms) > 0 {
			delay = zoomPrepareDelay
		}
		cx.AfterFunc(delay, func() {
			c, master, made, fps := e.c, e.path, e.made, e.c.masterFPS
			go func() {
				tmp, err := c.render(ctx, master, x, fps, func(float64) {})
				if err != nil {
					return
				}
				cx.Post(func() { e.placeReady(ctx, x, tmp, made) })
			}()
		})
	})
}

// placeReady moves tmp, the file rendered for x, to the drag directory under the readable name of the title and made, and makes it the ready file, unless ctx ended meanwhile; it runs on the graph goroutine, so a render cancelled late cannot replace a newer one's file.
func (e *editState) placeReady(ctx context.Context, x Export, tmp string, made time.Time) {
	if ctx.Err() != nil {
		os.Remove(tmp)
		return
	}
	x.Name = fileTitle(e.title.GetUntracked())
	dir := filepath.Join(filepath.Dir(e.path), output.DragDir, output.ReadyDir)
	dst := filepath.Join(dir, output.FileName(x.Name, made, filepath.Ext(tmp)))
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

// ---- Header ----

// header is the title bar's row: the title, which names the files, and the recording's size and frame rate. It moves the window as a title bar does, leaving room for the window controls.
func (e *editState) header(cx *core.Scope, tr locales.Messages) core.Node {
	return core.View{
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		StyleFunc: func() core.Style {
			tb := desktop.TitleBar(cx)
			return core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16, Height: core.Pt(headerHeight), FlexShrink: core.NoShrink,
				Padding: core.Edges{Left: max(tb.Left, 16), Right: max(tb.Right, 16)}, Borders: core.Edges{Bottom: 1}, BorderColor: track}
		},
		Children: []core.Node{
			core.Input{
				TestID: "title", Label: tr.EditorTitleLabel(), Value: e.title.Get,
				OnChange: func(s string) {
					e.titled = true
					e.title.Set(s)
				},
				MaxLength:     output.MaxNameBytes,
				NoAutoCorrect: true,
				Style: core.Style{FlexGrow: 1, Height: core.Pt(34), Padding: core.Symmetric(0, 10), CornerRadius: radiusM,
					BorderWidth: 1, BorderColor: line, Background: surface, Color: ink, FontFamily: sans, FontSize: 15, FontWeight: core.FontWeightSemibold,
					SelectionColor: accent, FocusVisible: &core.Style{BorderColor: accent}},
			},
			core.Text{TestID: "meta", ContentFunc: func() string { return e.metaText(tr) }, Style: core.Style{FlexShrink: core.NoShrink, Color: muted, FontFamily: mono, FontSize: 12}},
		},
	}
}

// metaText is the recording's size in pixels and its frame rate in tr's language, "1440×810 · 60fps", empty until loaded.
func (e *editState) metaText(tr locales.Messages) string {
	i := e.info.Get()
	if i.Width <= 0 || i.Height <= 0 {
		return ""
	}
	fps := i.FPS
	if fps <= 0 {
		fps = e.fps
	}
	return tr.EditorMeta(i.Width, i.Height, int(math.Round(fps)))
}

// ---- Preview ----

// previewError is err, the preview's failure on os, in tr's language, with what to install on Linux, where core.Video plays through GStreamer, which decodes H.264 only with a plugin a distribution may leave out.
func previewError(tr locales.Messages, os core.OS, err error) error {
	msg := tr.ErrorPreview(err.Error())
	if os == core.OSLinux {
		msg += "\n\n" + tr.ErrorPreviewGStreamer()
	}
	return &userError{msg: msg, err: err}
}

// videoShade is the dark glass behind the play button and the time badge.
var videoShade = core.RGBA(0x0A2832, 0.72)

// preview plays the trimmed range over and over, zoomed as the export will be; a press pauses and plays it, and a drag carries the export's file out once there is one.
//
// The zoom is a transform of the video, set from the camera at each position the video reports, every ProgressInterval while it plays: NSGo has no animation driven by a video's clock that could move it between reports.
func (e *editState) preview(tr locales.Messages) core.Node {
	return core.View{
		TestID: "preview", Label: tr.EditorPreview(),
		Style: core.Style{Height: core.Pt(300), FlexShrink: core.Shrink(1), MinHeight: core.Pt(120), CornerRadius: radiusL, Overflow: core.Hidden,
			Background: track, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		OnPress:  func(core.PressEvent) { e.paused.Set(!e.paused.GetUntracked()) },
		OnLayout: func(b core.Bounds) { e.z.box.Set(b.Size) },
		Desktop:  core.DesktopViewProps{DragFiles: e.dragFiles},
		Children: []core.Node{
			core.View{TestID: "preview-frame", StyleFunc: e.previewFrame, Children: []core.Node{
				core.View{TestID: "preview-zoom", StyleFunc: e.previewZoom, Children: []core.Node{
					core.Video{
						Source: e.path, Muted: true, ResizeMode: core.Contain,
						Style:            fill(),
						PausedFunc:       e.paused.Get,
						Ref:              e.ref,
						ProgressInterval: 30 * time.Millisecond,
						OnProgress:       e.progress,
						OnEnd:            func() { e.ref.Seek(e.rng.GetUntracked().Start) },
						OnError:          func(err error) { e.c.ShowError(previewError(tr, core.Untracked(e.cx, e.cx.Env().OS), err)) },
					},
				}},
			}},
			e.playButton(),
			core.View{PointerEvents: core.PointerEventsNone,
				Style: core.Style{Position: core.Absolute, Left: core.Pt(12), Bottom: core.Pt(12), Padding: core.Symmetric(3, 8), CornerRadius: radiusXS, Background: videoShade},
				Children: []core.Node{core.Text{TestID: "position", ContentFunc: e.positionText,
					Style: core.Style{Color: card, FontFamily: mono, FontSize: 12, FontWeight: core.FontWeightMedium}}}},
		},
	}
}

// fill places a view over the whole of its parent.
func fill() core.Style {
	return core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0)}
}

// playButton shows whether the preview plays: Play while paused, a faint Pause while playing. The preview takes the press.
func (e *editState) playButton() core.Node {
	icon := func(svg *core.SVG) core.Node {
		return core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}}
	}
	return core.View{PointerEvents: core.PointerEventsNone,
		StyleFunc: func() core.Style {
			s := core.Style{Width: core.Pt(64), Height: core.Pt(64), CornerRadius: 32, Background: videoShade, Color: card,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
			if !e.paused.Get() {
				s.Opacity = core.Alpha(0.35)
			}
			return s
		},
		Children: []core.Node{core.Show{When: e.paused.Get,
			Then: func(*core.Scope) core.Node { return icon(playGlyph()) },
			Else: func(*core.Scope) core.Node { return icon(pauseGlyph()) }}},
	}
}

// positionText is where the preview is in the part kept, and that part's length: "00:34 / 01:22".
func (e *editState) positionText() string {
	r := e.rng.Get().Clamp(e.info.Get().Duration)
	at := min(max(e.pos.Get()-r.Start, 0), r.End-r.Start)
	return Clock(at) + " / " + Clock(r.End-r.Start)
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

// dragFiles is what a drag on the preview carries out: the recording itself under a readable name while the export is the whole MP4 without zoom, else the file made ahead or the clipboard's copy of the same export under the same name, else nothing, until prepare has made it.
func (e *editState) dragFiles() []string {
	x := e.export()
	if wholeMP4(x, e.info.Get().Duration) {
		if l := e.link.Get(); l != "" {
			return []string{l}
		}
		return nil
	}
	if f, ok := e.madeFile(x, sameExport); ok {
		return []string{f.path}
	}
	return nil
}

// madeFile returns a file already made that same reports holds x: the one made ahead, else the clipboard's copy.
func (e *editState) madeFile(x Export, same func(a, b Export) bool) (exported, bool) {
	for _, f := range []exported{e.ready.Get(), e.copied.Get()} {
		if f.path != "" && same(f.export, x) {
			return f, true
		}
	}
	return exported{}, false
}

// wholeMP4 reports whether x is the recording of duration total as it is: an MP4 of the whole range without zoom, which is the recording's file itself.
func wholeMP4(x Export, total time.Duration) bool {
	return x.Format == settings.FormatMP4 && x.Range.Whole(total) && len(x.Zooms) == 0
}

// sameExport reports whether a and b make the same file under the same name.
func sameExport(a, b Export) bool { return a.Name == b.Name && sameRender(a, b) }

// sameRender reports whether a and b make the same content, whatever their names; GIF settings do not change an MP4.
func sameRender(a, b Export) bool {
	if a.Format != b.Format || a.Range != b.Range || !slices.Equal(a.Zooms, b.Zooms) {
		return false
	}
	return a.Format == settings.FormatMP4 || a.GIFFPS == b.GIFFPS && a.GIFScale == b.GIFScale
}

// ---- Timeline ----

// The timeline's sizes in points: the track's height, a trim handle's width, and how far the playhead reaches past the track.
const (
	trackHeight core.Points = 48
	handleWidth core.Points = 16
	playheadOut core.Points = 6
)

// timelineCells is how many alternating cells stand in for the recording's thumbnails.
const timelineCells = 12

// trimMask whitens the parts of the track the trim leaves out.
var trimMask = core.RGBA(0xFFFFFF, 0.78)

// timeline is the recording's length as a track, the trimmed range framed between two handles, with the playhead; a press on it seeks within the range. Under it, the zoom lane, then how to use them and the range's times.
func (e *editState) timeline(cx *core.Scope, tr locales.Messages) core.Node {
	frac := func(d time.Duration) float32 {
		total := e.info.Get().Duration
		if total <= 0 {
			return 0
		}
		return float32(float64(d) / float64(total) * 100)
	}
	cells := make([]core.Node, timelineCells)
	for i := range cells {
		bg := toggleOff
		if i%2 == 1 {
			bg = border
		}
		cells[i] = core.View{Style: core.Style{FlexGrow: 1, Background: bg, Opacity: core.Alpha(0.55)}}
	}
	band := func(s core.Style) core.Style {
		s.Position, s.Top, s.Bottom = core.Absolute, core.Pt(0), core.Pt(0)
		return s
	}
	return core.View{Style: core.Style{Gap: 8, FlexShrink: core.NoShrink}, Children: []core.Node{
		core.View{
			TestID: "timeline", Label: tr.EditorTimeline(),
			Style:    core.Style{Height: core.Pt(trackHeight)},
			OnLayout: func(b core.Bounds) { e.width = float64(b.Size.Width) },
			OnPress:  e.seek,
			Children: []core.Node{
				// The track and the masks over the parts trimmed off, clipped to its rounded corners.
				core.View{PointerEvents: core.PointerEventsNone,
					Style: func() core.Style {
						s := fill()
						s.CornerRadius, s.Background, s.Overflow, s.Padding = radiusM, track, core.Hidden, core.All(4)
						return s
					}(),
					Children: []core.Node{
						core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row, CornerRadius: radiusM - 4, Overflow: core.Hidden}, Children: cells},
						core.View{StyleFunc: func() core.Style {
							return band(core.Style{Left: core.Pt(0), Width: core.Pct(frac(e.rng.Get().Start)), Background: trimMask})
						}},
						core.View{StyleFunc: func() core.Style {
							return band(core.Style{Right: core.Pt(0), Width: core.Pct(100 - frac(e.rng.Get().End)), Background: trimMask})
						}},
					}},
				core.View{PointerEvents: core.PointerEventsNone, StyleFunc: func() core.Style {
					r := e.rng.Get()
					return band(core.Style{Left: core.Pct(frac(r.Start)), Width: core.Pct(frac(r.End) - frac(r.Start)), BorderWidth: 2, BorderColor: accent, CornerRadius: radiusXS})
				}},
				core.View{PointerEvents: core.PointerEventsNone, StyleFunc: func() core.Style {
					return core.Style{Position: core.Absolute, Top: core.Pt(-playheadOut), Bottom: core.Pt(-playheadOut), Width: core.Pt(2), Left: core.Pct(frac(e.pos.Get())),
						Margin: core.Edges{Left: -1}, CornerRadius: 1, Background: card, Shadows: shadowKnob()}
				}},
				e.handle("trim-start", tr.EditorTrimStart(), true, frac),
				e.handle("trim-end", tr.EditorTrimEnd(), false, frac),
			},
		},
		e.zoomLane(cx, tr, frac),
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Color: muted, FontSize: 12}, Children: []core.Node{
			core.Text{Content: tr.EditorTrimHint(), Style: core.Style{FlexShrink: core.Shrink(1)}},
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(12)}},
			core.Text{TestID: "range", Style: core.Style{FontFamily: mono, FlexShrink: core.NoShrink}, ContentFunc: func() string {
				r := e.rng.Get().Clamp(e.info.Get().Duration)
				return Clock(r.Start) + " – " + Clock(r.End)
			}},
			core.Text{TestID: "kept", Style: core.Style{FontFamily: mono, FlexShrink: core.NoShrink}, ContentFunc: func() string {
				return " · " + tr.EditorKeep(Clock(e.rng.Get().Clamp(e.info.Get().Duration).Duration(e.info.Get().Duration)))
			}},
		}},
	}}
}

// seek moves the preview to where the timeline was pressed, kept within the trimmed range.
func (e *editState) seek(ev core.PressEvent) {
	total := e.info.GetUntracked().Duration
	if total <= 0 || e.width <= 0 {
		return
	}
	r := e.rng.GetUntracked().Clamp(total)
	t := min(max(time.Duration(float64(ev.Position.X)/e.width*float64(total)), r.Start), r.End)
	e.pos.Set(t)
	e.ref.Seek(t)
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
		Focusable: func() bool { return true },
		HitSlop:   core.Edges{Left: 6, Right: 6},
		StyleFunc: func() core.Style {
			r := e.rng.Get()
			t := r.End
			if start {
				t = r.Start
			}
			return core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(handleWidth), Left: core.Pct(frac(t)), Margin: core.Edges{Left: -handleWidth / 2},
				CornerRadius: 5, Background: accent, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Cursor: core.CursorColResize, FocusVisible: focusRing()}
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
				e.pos.Set(e.rng.GetUntracked().Start)
				if e.resume {
					e.paused.Set(false)
				}
			}
		},
		Children: []core.Node{core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{Width: core.Pt(2), Height: core.Pt(16), CornerRadius: 1, Background: card}}},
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
	at := r.End
	if start {
		at = r.Start
	}
	e.pos.Set(at)
	e.ref.Seek(at)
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

// ---- Options ----

// options is the export's size, then for a GIF its frame rate and size, and the format.
func (e *editState) options(tr locales.Messages) core.Node {
	gif := func() bool { return e.format.Get() == settings.FormatGIF }
	pill := func(w core.Points) core.Style {
		return core.Style{Width: core.Pt(w), Height: core.Pt(34), CornerRadius: 17, Background: track, BorderWidth: 0, Color: text2,
			FontFamily: sans, FontSize: 13, FontWeight: core.FontWeightSemibold}
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Height: core.Pt(minHit), FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Text{TestID: "size", ContentFunc: func() string { return e.sizeText(tr) }, Style: core.Style{Color: muted, FontFamily: mono, FontSize: 12}},
		core.View{Style: core.Style{FlexGrow: 1}},
		core.Show{When: gif, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				ui.Select[int]{TestID: "gif-fps", Label: tr.SettingsGIFFPS(), Options: choices(settings.GIFFPSs, tr.SettingsFPS),
					Value: e.gifFPS.Get, OnChange: e.gifFPS.Set, Style: pill(92)},
				ui.Select[int]{TestID: "gif-scale", Label: tr.SettingsGIFSize(), Options: choices(settings.GIFScales, func(v int) string { return tr.GifScale(float64(v) / 100) }),
					Value: e.scale.Get, OnChange: e.scale.Set, Style: pill(84)},
			}}
		}},
		Segmented("format", tr.EditorFormat(), []Option[settings.Format]{
			{Value: settings.FormatMP4, Label: "MP4", TestID: "format-mp4"},
			{Value: settings.FormatGIF, Label: "GIF", TestID: "format-gif"},
		}, e.format.Get, e.format.Set),
	}}
}

// sizeText is the export's size in tr's language: the file's once made ahead or copied, else for an MP4 without zoom an estimate from the recording's size in proportion to the range, and nothing for a GIF or a zoomed MP4, which is encoded anew.
func (e *editState) sizeText(tr locales.Messages) string {
	x := e.render()
	if f, ok := e.madeFile(x, sameRender); ok {
		return bytesText(tr, f.size)
	}
	if x.Format == settings.FormatGIF || len(x.Zooms) > 0 {
		return ""
	}
	total, size := e.info.Get().Duration, e.size.Get()
	if total <= 0 || size <= 0 {
		return ""
	}
	if x.Range.Whole(total) {
		return bytesText(tr, size)
	}
	return tr.SizeApprox(bytesText(tr, int64(float64(size)*float64(x.Range.Duration(total))/float64(total))))
}

// bytesText formats n bytes in decimal units, as Finder shows sizes, in tr's language.
func bytesText(tr locales.Messages, n int64) string {
	switch {
	case n >= 1e9:
		return tr.SizeGB(float64(n) / 1e9)
	case n >= 1e6:
		return tr.SizeMB(float64(n) / 1e6)
	case n >= 1e3:
		return tr.SizeKB(int(math.Round(float64(n) / 1e3)))
	}
	return tr.SizeBytes(int(n))
}

// choices are values as options labelled by label.
func choices(values []int, label func(int) string) []ui.Option[int] {
	out := make([]ui.Option[int], len(values))
	for i, v := range values {
		out[i] = ui.Option[int]{Value: v, Label: label(v)}
	}
	return out
}

// ---- Footer ----

// The footer's modes: the actions, an export running, a discard waiting for its undo.
const (
	modeChoose = iota
	modeExporting
	modeDiscarded
)

// footer is the row of actions under a line, which an export turns into its progress and a discard into its undo.
func (e *editState) footer(cx *core.Scope, tr locales.Messages) core.Node {
	mode := core.NewMemo(cx, func() int {
		switch {
		case e.c.Discarding():
			return modeDiscarded
		case e.c.State() == StateExporting:
			return modeExporting
		}
		return modeChoose
	})
	return core.View{Style: core.Style{Borders: core.Edges{Top: 1}, BorderColor: track, Padding: core.Edges{Top: 14}, FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			switch mode.Get() {
			case modeDiscarded:
				return e.discarded(tr)
			case modeExporting:
				return e.exporting(tr)
			}
			return e.actions(tr)
		}),
	}}
}

// row lays out the footer's children.
func row(children ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(minHit)}, Children: children}
}

// actions are Discard, then Save As, Copy and Save.
func (e *editState) actions(tr locales.Messages) core.Node {
	return row(
		Button(BtnSpec{TestID: "discard", Text: tr.EditorDiscard(), Icon: lucide.Trash(), Kind: btnSecondary, OnPress: e.c.Discard}),
		core.View{Style: core.Style{FlexGrow: 1}},
		Button(BtnSpec{TestID: "save-as", Text: tr.EditorSaveAs(), Kind: btnSecondary, OnPress: e.saveAs}),
		Button(BtnSpec{TestID: "copy", Text: tr.EditorCopy(), Kind: btnSecondary, Chip: ShortcutText(e.cx, "mod+c"), OnPress: e.copy}),
		// The wrapper stretches Save to the design's 120 points at least.
		core.View{Style: core.Style{MinWidth: core.Pt(120)}, Children: []core.Node{
			Button(BtnSpec{TestID: "save", Text: tr.EditorSave(), Kind: btnInk, Chip: ShortcutText(e.cx, "enter"), OnPress: e.save}),
		}},
	)
}

// exporting is an export's progress and its Cancel; a GIF or a zoomed MP4 reports how far it is, a trim does not.
func (e *editState) exporting(tr locales.Messages) core.Node {
	return row(
		ui.Progress{TestID: "progress", Label: tr.EditorExporting(), Style: core.Style{FlexGrow: 1},
			Value:         func() float32 { return float32(e.c.Progress() * 100) },
			Indeterminate: func() bool { return !e.c.ProgressMeasured() }},
		Button(BtnSpec{TestID: "cancel-export", Text: tr.Cancel(), Kind: btnSecondary, OnPress: e.c.CancelExport}),
	)
}

// discarded tells the recording is going and offers Undo until UndoWindow passes.
func (e *editState) discarded(tr locales.Messages) core.Node {
	return row(
		core.Text{Content: tr.EditorDiscarded(), Style: core.Style{Color: text2, FontSize: 14, FontWeight: core.FontWeightMedium}},
		core.View{Style: core.Style{FlexGrow: 1}},
		Button(BtnSpec{TestID: "undo", Text: tr.NoticeUndo(), Kind: btnSecondary, OnPress: e.c.Undo}),
	)
}

// showToast shows text in the in-window toast for d, with a button labelled action that runs onAction unless action is "". The editor's scope owns the timer, so that the owner of the handler calling it going does not stop it.
func (e *editState) showToast(text, action string, onAction func(), d time.Duration) {
	e.toastGen++
	gen := e.toastGen
	e.toastAction, e.onToast = action, onAction
	e.toast.Set(text)
	e.cx.Run(func() {
		e.cx.AfterFunc(d, func() {
			if e.toastGen == gen {
				e.toast.Set("")
			}
		})
	})
}

// toastView is the in-window toast, centred 20 points above the window's bottom while it has text.
func (e *editState) toastView() core.Node {
	return core.Show{When: func() bool { return e.toast.Get() != "" }, Then: func(*core.Scope) core.Node {
		return core.View{PointerEvents: core.PointerEventsBoxNone,
			Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(20), AlignItems: core.AlignCenter},
			Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
				return Toast(e.toast.Get(), e.toastAction, e.onToast)
			})}}
	}}
}
