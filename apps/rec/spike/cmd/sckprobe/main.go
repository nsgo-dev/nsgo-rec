//go:build darwin

// Command sckprobe answers M0 questions b, c and d from a plain process: an SCStream with only SCRecordingOutput, the sourceRect coordinate space, callback threads, and a block-bridge stress run.
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/av"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/objcx"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/sck"
)

func init() { runtime.LockOSThread() }

var (
	outDir  = flag.String("out", "spike/out", "output directory")
	stress  = flag.Int("stress", 300, "getShareableContent calls in the stress run")
	seconds = flag.Float64("seconds", 3, "recording length")
	list    = flag.Bool("list", false, "only list large on-screen windows")
)

func main() {
	flag.Parse()
	log.SetFlags(log.Lmicroseconds)
	sck.Logf = log.Printf
	av.Logf = log.Printf
	cf := objcx.Framework("CoreFoundation")
	var runLoopRun func()
	var runLoopStop func(uintptr)
	var mainLoop func() uintptr
	purego.RegisterLibFunc(&runLoopRun, cf, "CFRunLoopRun")
	purego.RegisterLibFunc(&runLoopStop, cf, "CFRunLoopStop")
	purego.RegisterLibFunc(&mainLoop, cf, "CFRunLoopGetMain")
	log.Printf("main: %s", objcx.Thread())
	code := 0
	go func() {
		if err := run(); err != nil {
			log.Printf("FAIL: %v", err)
			code = 1
		}
		runLoopStop(mainLoop())
	}()
	runLoopRun() // drains the main queue in case a callback targets it
	os.Exit(code)
}

func run() error {
	content, err := sck.ShareableContent()
	if err != nil {
		return fmt.Errorf("getShareableContent: %w", err)
	}
	for _, d := range content.Displays {
		log.Printf("display id=%d size=%dx%d pt frame=%+v", d.ID, d.Width, d.Height, d.Frame)
	}
	if *list {
		for _, w := range content.Windows {
			if w.OnScreen && w.Layer == 0 && w.Frame.W >= 1000 {
				log.Printf("window app=%q layer=%d frame=%+v", w.AppName, w.Layer, w.Frame)
			}
		}
		return nil
	}
	self, listed := content.Self()
	log.Printf("b) applications=%d windows=%d; this CLI process (pid %d) listed: %v %+v", len(content.Apps), len(content.Windows), os.Getpid(), listed, self)

	main := content.Displays[0]
	scale := mainScale()
	log.Printf("main display backing scale %.1f", scale)

	// b + c: a full-display recording and a sourceRect recording at the same time.
	full := filepath.Join(*outDir, "sck-full.mp4")
	region := filepath.Join(*outDir, "sck-region.mp4")
	os.Remove(full)
	os.Remove(region)
	rect := objcx.CGRect{X: 200, Y: 120, W: 480, H: 270}
	a, err := sck.Start(content, sck.Options{Display: main, Scale: scale, FPS: 60, ShowCursor: true, ShowClicks: true, OutPath: full})
	if err != nil {
		return fmt.Errorf("start full: %w", err)
	}
	log.Printf("b) full stream started; minimumFrameInterval read back %.5f s; showMouseClicks read back %v; codecs %v; file types %v",
		a.AppliedFrameMinSec, a.ClicksApplied, a.CodecTypes, a.FileTypes)
	b, err := sck.Start(content, sck.Options{Display: main, Scale: scale, FPS: 60, SourceRect: &rect, OutPath: region})
	if err != nil {
		a.Stop()
		return fmt.Errorf("start region: %w", err)
	}
	deadline := time.Now().Add(time.Duration(*seconds * float64(time.Second)))
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		d, n := a.Stats()
		log.Printf("b) full recordedDuration=%.3f recordedFileSize=%d", d, n)
	}
	errA, errB := a.Stop(), b.Stop()
	if errA != nil || errB != nil {
		return fmt.Errorf("stop: %v / %v", errA, errB)
	}
	for _, p := range []string{full, region} {
		info, err := av.Probe(p)
		st, _ := os.Stat(p)
		if err != nil || st == nil {
			return fmt.Errorf("probe %s: %v", p, err)
		}
		log.Printf("b) %s: size=%d bytes duration=%.3f s %dx%d nominalFPS=%.1f samples=%d keyframes=%d (first %v)",
			filepath.Base(p), st.Size(), info.Duration, info.Width, info.Height, info.FPS, info.Samples, len(info.Keyframes), head(info.Keyframes, 6))
	}
	if err := compareRegion(full, region, rect, scale, float64(main.Height)); err != nil {
		return err
	}

	// d: block bridge stress across SCK's queues and GCD.
	return stressBlocks(*stress)
}

func head(v []float64, n int) []float64 {
	if len(v) > n {
		return v[:n]
	}
	return v
}

func mainScale() float64 {
	objcx.Framework("AppKit")
	var s float64
	objcx.Pool(func() {
		screen := objcx.Class("NSScreen").Send(objcx.Sel("mainScreen"))
		s = objc.Send[float64](screen, objcx.Sel("backingScaleFactor"))
	})
	return s
}

// lastFrame returns a copy of the frame nearest the middle of path.
func middleFrame(path string) (av.Frame, error) {
	var frames []av.Frame
	err := av.Frames(path, func(f av.Frame) error {
		c := f
		c.BGRA = append([]byte(nil), f.BGRA...)
		frames = append(frames, c)
		if len(frames) > 400 {
			frames = frames[1:]
		}
		return nil
	})
	if err != nil || len(frames) == 0 {
		return av.Frame{}, fmt.Errorf("decode %s: %v (%d frames)", path, err, len(frames))
	}
	return frames[len(frames)/2], nil
}

// compareRegion tests four hypotheses for sourceRect: origin top-left or bottom-left, units points or pixels.
func compareRegion(full, region string, rect objcx.CGRect, scale, displayH float64) error {
	f, err := middleFrame(full)
	if err != nil {
		return err
	}
	r, err := middleFrame(region)
	if err != nil {
		return err
	}
	log.Printf("c) full frame %dx%d (stride %d), region frame %dx%d (stride %d)", f.W, f.H, f.Stride, r.W, r.H, r.Stride)
	type hyp struct {
		name   string
		x, y   float64 // in full-frame pixels
		factor float64 // full pixels per region pixel
	}
	hyps := []hyp{
		{"top-left origin, points", rect.X * scale, rect.Y * scale, 1},
		{"bottom-left origin, points", rect.X * scale, (displayH - rect.Y - rect.H) * scale, 1},
		{"top-left origin, pixels", rect.X, rect.Y, 1 / scale},
		{"bottom-left origin, pixels", rect.X, displayH*scale - rect.Y - rect.H, 1 / scale},
	}
	var variance float64
	best, bestErr := "", math.MaxFloat64
	for _, h := range hyps {
		var sum, sum2 float64
		n := 0
		for y := 0; y < r.H; y += 3 {
			for x := 0; x < r.W; x += 3 {
				fx, fy := int(h.x+float64(x)*h.factor), int(h.y+float64(y)*h.factor)
				if fx < 0 || fy < 0 || fx >= f.W || fy >= f.H {
					sum += 255
					n++
					continue
				}
				a := lum(r.BGRA[y*r.Stride+x*4:])
				b := lum(f.BGRA[fy*f.Stride+fx*4:])
				sum += math.Abs(a - b)
				sum2 += a * a
				n++
			}
		}
		mae := sum / float64(n)
		variance = sum2 / float64(n)
		log.Printf("c) hypothesis %-28s mean |Δluma| = %.2f", h.name, mae)
		if mae < bestErr {
			best, bestErr = h.name, mae
		}
	}
	// Region content contrast, so a low error is meaningful.
	var mn, mx float64 = 255, 0
	for y := 0; y < r.H; y += 4 {
		for x := 0; x < r.W; x += 4 {
			v := lum(r.BGRA[y*r.Stride+x*4:])
			mn, mx = min(mn, v), max(mx, v)
		}
	}
	log.Printf("c) best: %s (region luma range %.0f..%.0f, mean square %.0f)", best, mn, mx, variance)
	return nil
}

func lum(p []byte) float64 { return 0.114*float64(p[0]) + 0.587*float64(p[1]) + 0.299*float64(p[2]) }

func stressBlocks(n int) error {
	stop := make(chan struct{})
	var wg sync.WaitGroup
	// Churn: allocation and deep stacks so the GC runs and goroutine stacks move while native code holds blocks.
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				_ = deep(200)
				_ = make([]byte, 64<<10)
			}
		}()
	}
	threads := map[string]int{}
	var mu sync.Mutex
	before := objcx.LiveBlocks()
	start := time.Now()
	sck.Logf = func(format string, args ...any) {
		th := fmt.Sprint(args[len(args)-1])
		mu.Lock()
		threads[queueOf(th)]++
		mu.Unlock()
	}
	for i := range n {
		if _, err := sck.ShareableContent(); err != nil {
			close(stop)
			return fmt.Errorf("stress call %d: %w", i, err)
		}
		if i%50 == 0 {
			runtime.GC()
		}
	}
	scDur := time.Since(start)

	// Many blocks in flight on GCD at once.
	sys := objcx.Framework("Foundation")
	_ = sys
	var dispatchAsync func(uintptr, objc.Block)
	purego.RegisterLibFunc(&dispatchAsync, purego.RTLD_DEFAULT, "dispatch_async")
	var getGlobal func(int, uintptr) uintptr
	purego.RegisterLibFunc(&getGlobal, purego.RTLD_DEFAULT, "dispatch_get_global_queue")
	serial := objcx.NewQueue("dev.nsgo.rec.spike.serial")
	global := getGlobal(0, 0)
	const async = 5000
	var done sync.WaitGroup
	done.Add(async)
	var sum int64
	var sumMu sync.Mutex
	for i := range async {
		q := serial
		if i%2 == 1 {
			q = global
		}
		captured := int64(i)
		payload := make([]byte, 1024) // closure captures heap memory the GC may move or free if unreferenced
		payload[0] = byte(i)
		blk := objcx.New(func(objc.Block) {
			sumMu.Lock()
			sum += captured + int64(payload[0]) - int64(byte(captured))
			sumMu.Unlock()
			done.Done()
		})
		dispatchAsync(q, blk)
		blk.Release()
		if i%500 == 0 {
			runtime.GC()
		}
	}
	waitCh := make(chan struct{})
	go func() { done.Wait(); close(waitCh) }()
	select {
	case <-waitCh:
	case <-time.After(30 * time.Second):
		close(stop)
		return fmt.Errorf("dispatch stress timed out")
	}
	close(stop)
	wg.Wait()
	runtime.GC()
	time.Sleep(200 * time.Millisecond)
	want := int64(async-1) * async / 2
	log.Printf("d) stress: %d getShareableContent round trips in %v; completion threads by queue: %v", n, scDur.Round(time.Millisecond), threads)
	log.Printf("d) stress: %d dispatch_async blocks (half serial, half global) under GC churn: checksum %d want %d; live blocks before=%d after=%d",
		async, sum, want, before, objcx.LiveBlocks())
	if sum != want {
		return fmt.Errorf("checksum mismatch")
	}
	return nil
}

func queueOf(thread string) string {
	for i := len(thread) - 1; i >= 0; i-- {
		if thread[i] == '=' {
			return thread[i+1:]
		}
	}
	return thread
}

//go:noinline
func deep(n int) int {
	var pad [64]byte
	pad[n%64] = byte(n)
	if n == 0 {
		return int(pad[0])
	}
	return deep(n-1) + int(pad[n%64])
}
