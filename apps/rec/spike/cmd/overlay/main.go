//go:build darwin

// Command overlay answers M0 questions a, b (listing), h and showMouseClicks inside a real NSGo accessory app: one transparent panel per display placed with SetWindowFrame, recorded by SCK with and without excluding this app. It quits by itself after a few seconds.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/av"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/objcx"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/sck"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

var outDir = func() string {
	if d := os.Getenv("SPIKE_OUT"); d != "" {
		return d
	}
	return "spike/out"
}()

// order is "show-then-frame" (Show, then SetWindowFrame in the same Post) or "frame-then-show".
var order = func() string {
	if o := os.Getenv("SPIKE_ORDER"); o != "" {
		return o
	}
	return "show-then-frame"
}()

func main() {
	log.SetFlags(log.Lmicroseconds)
	sck.Logf = log.Printf
	nsgo.Run(App, nsgo.HideDock())
}

const band = 24 // points of opaque magenta along each edge

type panel struct {
	display core.DisplayInfo
	win     *desktop.Window
	mu      sync.Mutex
	cx      *core.Scope
}

// App opens one hidden transparent panel per display and starts the probe.
func App(app *core.Scope) {
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
	displays := desktop.Monitors(app)
	log.Printf("NSGo displays: %d", len(displays))
	var panels []*panel
	for _, d := range displays {
		log.Printf("display id=%s frame=%+v visible=%+v scale=%.1f main=%v", d.ID, d.Frame, d.VisibleFrame, d.Scale, d.Main)
		p := &panel{display: d}
		p.win = desktop.OpenPanel(app, desktop.PanelOptions{Width: d.Frame.Size.Width, Height: d.Frame.Size.Height, Transparent: true},
			func(cx *core.Scope) core.Node {
				p.mu.Lock()
				p.cx = cx
				p.mu.Unlock()
				return core.View{Style: core.Style{FlexGrow: 1, Background: core.RGBA(0xff00ff, 0.5), BorderWidth: band, BorderColor: core.RGB(0xff00ff)}}
			})
		panels = append(panels, p)
	}
	if os.Getenv("SPIKE_FULLSCREEN") != "" {
		desktop.OpenWindow(app, desktop.WindowOptions{Title: "Full screen probe", Width: 480, Height: 320}, func(cx *core.Scope) core.Node {
			fsMu.Lock()
			fsScope = cx
			fsMu.Unlock()
			return core.View{Style: core.Style{FlexGrow: 1, Background: core.RGB(0x00c000)}}
		})
	}
	go probe(app, panels)
}

var (
	fsMu    sync.Mutex
	fsScope *core.Scope
)

func fullScreen(app *core.Scope, on bool) {
	fsMu.Lock()
	cx := fsScope
	fsMu.Unlock()
	if cx == nil {
		log.Printf("a) full-screen window scope missing")
		return
	}
	if on {
		// An accessory app's window gets no full-screen behavior by default; give our own probe window fullScreenPrimary on the main thread.
		onMain(func() {
			for _, w := range objcx.Items(objcx.Class("NSApplication").Send(objcx.Sel("sharedApplication")).Send(objcx.Sel("windows"))) {
				if objcx.GoString(w.Send(objcx.Sel("className"))) == "NsgoWindow" {
					w.Send(objcx.Sel("setCollectionBehavior:"), uint(0x80))
				}
			}
		})
	}
	post(app, func() { desktop.SetFullScreen(cx, on) })
	log.Printf("a) SetFullScreen(%v) requested", on)
}

func post(app *core.Scope, fn func()) {
	done := make(chan struct{})
	app.Post(func() { fn(); close(done) })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		log.Printf("Post timed out")
	}
}

func probe(app *core.Scope, panels []*panel) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("PANIC: %v", r)
		}
		post(app, func() { app.Quit() })
	}()
	post(app, func() { log.Printf("Post runs on: %s", objcx.Thread()) })

	content, err := sck.ShareableContent()
	if err != nil {
		log.Printf("FAIL getShareableContent: %v", err)
		return
	}
	self, listed := content.Self()
	log.Printf("b) before panels show: applications=%d; this accessory app (pid %d) listed=%v %+v", len(content.Apps), os.Getpid(), listed, self)
	mainDisp := content.Displays[0]
	for _, d := range content.Displays {
		if d.Frame.X == 0 && d.Frame.Y == 0 {
			mainDisp = d
		}
	}
	scale := 2.0
	for _, p := range panels {
		if p.display.Main {
			scale = float64(p.display.Scale)
		}
	}
	var exclude []sck.App
	if listed {
		exclude = []sck.App{self}
	}
	type rec struct {
		name string
		s    *sck.Session
		path string
	}
	var recs []rec
	start := func(name string, o sck.Options) {
		o.Display, o.Scale, o.FPS, o.ShowCursor = mainDisp, scale, 60, true
		o.OutPath = filepath.Join(outDir, "overlay-"+name+".mp4")
		os.Remove(o.OutPath)
		s, err := sck.Start(content, o)
		if err != nil {
			log.Printf("FAIL start %s: %v", name, err)
			return
		}
		recs = append(recs, rec{name, s, o.OutPath})
	}
	if os.Getenv("SPIKE_FULLSCREEN") != "" {
		fullScreen(app, true)
		time.Sleep(2 * time.Second)
	}
	start("full", sck.Options{ShowClicks: true})
	if listed {
		start("excluded", sck.Options{Exclude: exclude, ShowClicks: true})
		start("excluded-noclicks", sck.Options{Exclude: exclude, ShowClicks: false})
	}
	t0 := time.Now()
	since := func() float64 { return time.Since(t0).Seconds() }
	time.Sleep(500 * time.Millisecond)

	// a: show each panel and place it on its display's whole frame from the panel's own scope.
	showAt := since()
	post(app, func() {
		for _, p := range panels {
			p.mu.Lock()
			cx := p.cx
			p.mu.Unlock()
			f := desktop.WindowFrame{X: p.display.Frame.Origin.X, Y: p.display.Frame.Origin.Y, Move: true, Width: p.display.Frame.Size.Width, Height: p.display.Frame.Size.Height}
			if order == "frame-then-show" {
				if cx != nil {
					desktop.SetWindowFrame(cx, f)
				}
				p.win.Show()
			} else {
				p.win.Show()
				if cx != nil {
					desktop.SetWindowFrame(cx, f)
				}
			}
			log.Printf("a) display %s: panel scope captured before Show=%v", p.display.ID, cx != nil)
		}
	})
	// Panels whose content builds only on first Show get their frame now.
	post(app, func() {
		for _, p := range panels {
			p.mu.Lock()
			cx := p.cx
			p.mu.Unlock()
			if cx != nil {
				desktop.SetWindowFrame(cx, desktop.WindowFrame{X: p.display.Frame.Origin.X, Y: p.display.Frame.Origin.Y, Move: true, Width: p.display.Frame.Size.Width, Height: p.display.Frame.Size.Height})
			}
		}
	})
	log.Printf("a) panels shown at t=%.3f s (order %s)", showAt, order)
	time.Sleep(600 * time.Millisecond)

	post(app, func() { nativeWindows() })
	if c2, err := sck.ShareableContent(); err == nil {
		self2, listed2 := c2.Self()
		log.Printf("b) while panels show: this app listed=%v %+v", listed2, self2)
		for _, w := range c2.Windows {
			if w.OwnerPID == int32(os.Getpid()) || (w.OnScreen && w.Layer >= 20 && w.Layer < 1000) {
				log.Printf("a) SCWindow pid=%d app=%q title=%q layer=%d onScreen=%v frame=%+v", w.OwnerPID, w.AppName, w.Title, w.Layer, w.OnScreen, w.Frame)
			}
		}
	}

	// showMouseClicks: click on our own panel at the main display's center, then put the pointer back.
	clickAt := -1.0
	if trusted() {
		clickAt = since()
		click(float64(mainDisp.Width)/2, float64(mainDisp.Height)/2)
		log.Printf("b) posted a left click at the main display's center at t=%.3f s", clickAt)
	} else {
		log.Printf("b) AXIsProcessTrusted=false: no synthetic click, showMouseClicks not checked visually")
	}
	if os.Getenv("SPIKE_DOCK") != "" && trusted() {
		dockAt := since()
		revealDock(float64(mainDisp.Width)/2, float64(mainDisp.Height)-1)
		log.Printf("a) pointer held at the bottom edge from t=%.3f s to reveal the auto-hidden Dock", dockAt)
	} else {
		time.Sleep(900 * time.Millisecond)
	}

	hideAt := since()
	post(app, func() {
		for _, p := range panels {
			p.win.Hide()
		}
	})
	log.Printf("a) panels hidden at t=%.3f s", hideAt)
	time.Sleep(400 * time.Millisecond)
	for _, r := range recs {
		if err := r.s.Stop(); err != nil {
			log.Printf("FAIL stop %s: %v", r.name, err)
		}
	}
	if os.Getenv("SPIKE_FULLSCREEN") != "" {
		fullScreen(app, false)
		time.Sleep(1500 * time.Millisecond)
	}
	for _, r := range recs {
		analyze(r.name, r.path, scale, showAt, hideAt, clickAt, float64(mainDisp.Width), float64(mainDisp.Height))
	}
	if !listed {
		log.Printf("h) not tested by application: this app is not in SCShareableContent.applications")
	}
}

// nativeWindows logs every NSWindow of the app as AppKit sees it, from the main thread.
func nativeWindows() {
	objcx.Framework("AppKit")
	objcx.Pool(func() {
		app := objcx.Class("NSApplication").Send(objcx.Sel("sharedApplication"))
		log.Printf("a) NSApp activationPolicy=%d (1 = accessory) on %s", objc.Send[int](app, objcx.Sel("activationPolicy")), objcx.Thread())
		for _, s := range objcx.Items(objcx.Class("NSScreen").Send(objcx.Sel("screens"))) {
			log.Printf("a) NSScreen frame=%+v visibleFrame=%+v", objc.Send[objcx.CGRect](s, objcx.Sel("frame")), objc.Send[objcx.CGRect](s, objcx.Sel("visibleFrame")))
		}
		for _, w := range objcx.Items(app.Send(objcx.Sel("windows"))) {
			if !objc.Send[bool](w, objcx.Sel("isVisible")) {
				continue
			}
			log.Printf("a) NSWindow %s #%d level=%d collectionBehavior=%#x frame=%+v",
				objcx.GoString(w.Send(objcx.Sel("className"))), objc.Send[int](w, objcx.Sel("windowNumber")), objc.Send[int](w, objcx.Sel("level")),
				objc.Send[uint](w, objcx.Sel("collectionBehavior")), objc.Send[objcx.CGRect](w, objcx.Sel("frame")))
		}
	})
}

type cgPoint struct{ X, Y float64 }

var (
	evOnce    sync.Once
	axTrusted func() bool
	evCreate  func(src uintptr, typ uint32, at cgPoint, button uint32) uintptr
	evPost    func(tap uint32, ev uintptr)
	evNew     func(src uintptr) uintptr
	evLoc     func(ev uintptr) cgPoint
	warp      func(cgPoint) int32
	cfRelease func(uintptr)
)

func loadEvents() {
	cg := objcx.Framework("CoreGraphics")
	as := objcx.Framework("ApplicationServices")
	cf := objcx.Framework("CoreFoundation")
	purego.RegisterLibFunc(&axTrusted, as, "AXIsProcessTrusted")
	purego.RegisterLibFunc(&evCreate, cg, "CGEventCreateMouseEvent")
	purego.RegisterLibFunc(&evPost, cg, "CGEventPost")
	purego.RegisterLibFunc(&evNew, cg, "CGEventCreate")
	purego.RegisterLibFunc(&evLoc, cg, "CGEventGetLocation")
	purego.RegisterLibFunc(&warp, cg, "CGWarpMouseCursorPosition")
	purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
}

func trusted() bool {
	evOnce.Do(loadEvents)
	return axTrusted()
}

func click(x, y float64) {
	evOnce.Do(loadEvents)
	cur := evNew(0)
	back := evLoc(cur)
	cfRelease(cur)
	at := cgPoint{x, y}
	for _, typ := range []uint32{5, 1, 2} { // mouseMoved, leftMouseDown, leftMouseUp
		e := evCreate(0, typ, at, 0)
		evPost(0, e)
		cfRelease(e)
		time.Sleep(60 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	warp(back)
}

// onMain runs fn on the main thread through the main dispatch queue and waits for it.
func onMain(fn func()) {
	var dispatchAsync func(uintptr, objc.Block)
	purego.RegisterLibFunc(&dispatchAsync, purego.RTLD_DEFAULT, "dispatch_async")
	q, err := purego.Dlsym(purego.RTLD_DEFAULT, "_dispatch_main_q")
	if err != nil {
		panic(err)
	}
	done := make(chan struct{})
	b := objcx.New(func(objc.Block) {
		log.Printf("onMain block runs on %s", objcx.Thread())
		objcx.Pool(fn)
		close(done)
	})
	dispatchAsync(q, b)
	b.Release()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		log.Printf("onMain timed out")
	}
}

func revealDock(x, y float64) {
	evOnce.Do(loadEvents)
	cur := evNew(0)
	back := evLoc(cur)
	cfRelease(cur)
	for i := range 10 {
		e := evCreate(0, 5, cgPoint{x, y - float64(10-i)}, 0)
		evPost(0, e)
		cfRelease(e)
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(1500 * time.Millisecond)
	warp(back)
	e := evCreate(0, 5, back, 0)
	evPost(0, e)
	cfRelease(e)
}

func magenta(p []byte) bool {
	b, g, r := int(p[0]), int(p[1]), int(p[2])
	return r >= 110 && b >= 110 && r-g >= 60 && b-g >= 60
}

type frameStat struct {
	pts                           float64
	top, bottom, left, right, all float64
}

func analyze(name, path string, scale, showAt, hideAt, clickAt, dispW, dispH float64) {
	info, err := av.Probe(path)
	st, _ := os.Stat(path)
	if err != nil || st == nil {
		log.Printf("FAIL probe %s: %v", name, err)
		return
	}
	log.Printf("b) %s: %s size=%d duration=%.3f %dx%d samples=%d", name, filepath.Base(path), st.Size(), info.Duration, info.Width, info.Height, info.Samples)
	var stats []frameStat
	var steady, before, after *image.RGBA
	var clickBox, clickBefore []float64
	bandPx := int(band*scale) - 4
	err = av.Frames(path, func(f av.Frame) error {
		frac := func(x0, y0, x1, y1, step int) float64 {
			n, m := 0, 0
			for y := y0; y < y1; y += step {
				for x := x0; x < x1; x += step {
					n++
					if magenta(f.BGRA[y*f.Stride+x*4:]) {
						m++
					}
				}
			}
			return float64(m) / float64(max(n, 1))
		}
		s := frameStat{pts: f.PTS,
			top:    frac(0, 2, f.W, bandPx, 7),
			bottom: frac(0, f.H-bandPx, f.W, f.H-2, 7),
			left:   frac(2, 0, bandPx, f.H, 7),
			right:  frac(f.W-bandPx, 0, f.W-2, f.H, 7),
			all:    frac(0, 0, f.W, f.H, 13)}
		stats = append(stats, s)
		if steady == nil && f.PTS > showAt+0.4 {
			steady = snapshot(f)
		}
		if clickAt > 0 {
			cx, cy := int(dispW/2*scale), int(dispH/2*scale)
			r := int(60 * scale)
			mean := func() float64 {
				var sum float64
				n := 0
				for y := cy - r; y < cy+r; y += 2 {
					for x := cx - r; x < cx+r; x += 2 {
						p := f.BGRA[y*f.Stride+x*4:]
						sum += float64(p[0]) + float64(p[1]) + float64(p[2])
						n++
					}
				}
				return sum / float64(n)
			}
			if f.PTS < clickAt+0.05 {
				clickBefore = append(clickBefore, mean())
				before = snapshotBox(f, cx, cy, r)
			} else if f.PTS < clickAt+0.6 {
				clickBox = append(clickBox, mean())
				if after == nil && f.PTS > clickAt+0.15 {
					after = snapshotBox(f, cx, cy, r)
				}
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("FAIL frames %s: %v", name, err)
		return
	}
	csv, _ := os.Create(filepath.Join(outDir, "overlay-"+name+".csv"))
	fmt.Fprintln(csv, "pts,top,bottom,left,right,all")
	partial := 0
	var steadyStat frameStat
	for _, s := range stats {
		fmt.Fprintf(csv, "%.4f,%.3f,%.3f,%.3f,%.3f,%.3f\n", s.pts, s.top, s.bottom, s.left, s.right, s.all)
		if s.pts > showAt && s.pts < hideAt+0.2 && s.all > 0.02 && s.all < 0.85 {
			partial++
		}
		if s.pts > showAt+0.4 && s.pts < hideAt && steadyStat.pts == 0 {
			steadyStat = s
		}
	}
	csv.Close()
	log.Printf("a/h) %s: %d frames; steady frame at %.3f s: magenta top band %.2f bottom %.2f left %.2f right %.2f whole %.2f; frames with partial coverage during show/hide: %d",
		name, len(stats), steadyStat.pts, steadyStat.top, steadyStat.bottom, steadyStat.left, steadyStat.right, steadyStat.all, partial)
	// Frames around the show and hide edges.
	for _, s := range stats {
		if (s.pts > showAt-0.05 && s.pts < showAt+0.4) || (s.pts > hideAt && s.pts < hideAt+0.45) {
			log.Printf("a) %s edge frame pts=%.4f top=%.2f bottom=%.2f left=%.2f right=%.2f whole=%.2f", name, s.pts, s.top, s.bottom, s.left, s.right, s.all)
		}
	}
	if steady != nil {
		writePNG(filepath.Join(outDir, "overlay-"+name+"-steady.png"), steady)
	}
	if clickAt > 0 && len(clickBefore) > 0 && len(clickBox) > 0 {
		base := clickBefore[len(clickBefore)-1]
		var maxDelta float64
		for _, v := range clickBox {
			maxDelta = max(maxDelta, abs(v-base))
		}
		log.Printf("b) %s: click box mean brightness before=%.1f, max change in the 0.6 s after the click=%.1f over %d frames", name, base, maxDelta, len(clickBox))
		if before != nil {
			writePNG(filepath.Join(outDir, "overlay-"+name+"-click-before.png"), before)
		}
		if after != nil {
			writePNG(filepath.Join(outDir, "overlay-"+name+"-click-after.png"), after)
		}
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// snapshot copies a frame at a quarter size.
func snapshot(f av.Frame) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, f.W/4, f.H/4))
	for y := range f.H / 4 {
		for x := range f.W / 4 {
			p := f.BGRA[(y*4)*f.Stride+(x*4)*4:]
			img.Set(x, y, color.RGBA{p[2], p[1], p[0], 255})
		}
	}
	return img
}

func snapshotBox(f av.Frame, cx, cy, r int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 2*r, 2*r))
	for y := range 2 * r {
		for x := range 2 * r {
			p := f.BGRA[(cy-r+y)*f.Stride+(cx-r+x)*4:]
			img.Set(x, y, color.RGBA{p[2], p[1], p[0], 255})
		}
	}
	return img
}

func writePNG(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		log.Printf("png: %v", err)
		return
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Printf("png: %v", err)
	}
	log.Printf("wrote %s", path)
}
