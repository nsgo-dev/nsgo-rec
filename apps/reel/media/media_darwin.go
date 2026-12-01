//go:build darwin

package media

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"structs"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/objcx"
)

// New returns the macOS Media, built on AVFoundation.
func New() Media { return avMedia{} }

type avMedia struct{}

// Constants from AVFoundation and CoreVideo headers.
const (
	pixelFormatBGRA = 0x42475241 // kCVPixelFormatType_32BGRA

	exportCompleted = 3 // AVAssetExportSessionStatusCompleted
	exportCancelled = 5 // AVAssetExportSessionStatusCancelled

	readerFailed = 3 // AVAssetReaderStatusFailed

	lockReadOnly = 1 // kCVPixelBufferLock_ReadOnly

	codecHVC1 = 0x68766331 // 'hvc1', kCMVideoCodecType_HEVC
	codecHEV1 = 0x68657631 // 'hev1'
)

var (
	loadOnce sync.Once
	loadErr  error
	sym      struct {
		mediaVideo, fileMP4, presetPassthrough, preciseTiming objc.ID
		presetHighest, presetHEVCHighest                      objc.ID
		pixelFormatKey, widthKey, heightKey                   objc.ID
	}
	cf struct {
		release func(uintptr)
	}
	cm struct {
		imageBuffer func(sb uintptr) uintptr
		pts         func(sb uintptr) objcx.CMTime
		subType     func(desc uintptr) uint32
	}
	cv struct {
		lock        func(pb uintptr, flags uint64) int32
		unlock      func(pb uintptr, flags uint64) int32
		base        func(pb uintptr) unsafe.Pointer
		bytesPerRow func(pb uintptr) uintptr
		width       func(pb uintptr) uintptr
		height      func(pb uintptr) uintptr
	}
)

// load loads the frameworks and symbols Media uses, once per process.
func load() error {
	loadOnce.Do(func() { loadErr = loadFrameworks() })
	return loadErr
}

func loadFrameworks() error {
	handles := map[string]uintptr{}
	for _, name := range []string{"Foundation", "CoreFoundation", "CoreMedia", "CoreVideo", "AVFoundation"} {
		h, err := objcx.Framework(name)
		if err != nil {
			return err
		}
		handles[name] = h
	}
	for _, s := range []struct {
		dst  *objc.ID
		lib  string
		name string
	}{
		{&sym.mediaVideo, "AVFoundation", "AVMediaTypeVideo"},
		{&sym.fileMP4, "AVFoundation", "AVFileTypeMPEG4"},
		{&sym.presetPassthrough, "AVFoundation", "AVAssetExportPresetPassthrough"},
		{&sym.presetHighest, "AVFoundation", "AVAssetExportPresetHighestQuality"},
		{&sym.presetHEVCHighest, "AVFoundation", "AVAssetExportPresetHEVCHighestQuality"},
		{&sym.preciseTiming, "AVFoundation", "AVURLAssetPreferPreciseDurationAndTimingKey"},
		{&sym.pixelFormatKey, "CoreVideo", "kCVPixelBufferPixelFormatTypeKey"},
		{&sym.widthKey, "CoreVideo", "kCVPixelBufferWidthKey"},
		{&sym.heightKey, "CoreVideo", "kCVPixelBufferHeightKey"},
	} {
		v, err := objcx.Symbol(handles[s.lib], s.name)
		if err != nil {
			return err
		}
		*s.dst = v
	}
	purego.RegisterLibFunc(&cf.release, handles["CoreFoundation"], "CFRelease")
	purego.RegisterLibFunc(&cm.imageBuffer, handles["CoreMedia"], "CMSampleBufferGetImageBuffer")
	purego.RegisterLibFunc(&cm.pts, handles["CoreMedia"], "CMSampleBufferGetPresentationTimeStamp")
	purego.RegisterLibFunc(&cm.subType, handles["CoreMedia"], "CMFormatDescriptionGetMediaSubType")
	purego.RegisterLibFunc(&cv.lock, handles["CoreVideo"], "CVPixelBufferLockBaseAddress")
	purego.RegisterLibFunc(&cv.unlock, handles["CoreVideo"], "CVPixelBufferUnlockBaseAddress")
	purego.RegisterLibFunc(&cv.base, handles["CoreVideo"], "CVPixelBufferGetBaseAddress")
	purego.RegisterLibFunc(&cv.bytesPerRow, handles["CoreVideo"], "CVPixelBufferGetBytesPerRow")
	purego.RegisterLibFunc(&cv.width, handles["CoreVideo"], "CVPixelBufferGetWidth")
	purego.RegisterLibFunc(&cv.height, handles["CoreVideo"], "CVPixelBufferGetHeight")
	return nil
}

func sel(name string) objc.SEL { return objcx.Sel(name) }

// dict returns an autoreleased NSMutableDictionary holding the key, value pairs kv.
func dict(kv ...objc.ID) objc.ID {
	d := objcx.Class("NSMutableDictionary").Send(sel("dictionary"))
	for i := 0; i+1 < len(kv); i += 2 {
		d.Send(sel("setObject:forKey:"), kv[i+1], kv[i])
	}
	return d
}

// source is an opened file: its asset, its first video track and its duration, all owned by the enclosing autorelease pool.
type source struct {
	asset, track objc.ID
	duration     time.Duration
}

// open opens path as an AVURLAsset with precise timing. Call it inside an autorelease pool, which owns what it returns.
func open(path string) (source, error) {
	if _, err := os.Stat(path); err != nil {
		return source{}, fmt.Errorf("media: %w", err)
	}
	opts := dict(sym.preciseTiming, objcx.Class("NSNumber").Send(sel("numberWithBool:"), true))
	asset := objcx.Class("AVURLAsset").Send(sel("URLAssetWithURL:options:"), objcx.FileURL(path), opts)
	if asset == 0 {
		return source{}, fmt.Errorf("media: %s cannot be opened", path)
	}
	d, ok := objc.Send[objcx.CMTime](asset, sel("duration")).Duration()
	if !ok {
		return source{}, fmt.Errorf("media: %s has no readable duration", path)
	}
	tracks := objcx.Items(asset.Send(sel("tracksWithMediaType:"), sym.mediaVideo))
	if len(tracks) == 0 {
		return source{}, fmt.Errorf("media: %s has no video track", path)
	}
	return source{asset: asset, track: tracks[0], duration: d}, nil
}

func (avMedia) Probe(path string) (Info, error) {
	if err := load(); err != nil {
		return Info{}, err
	}
	var info Info
	var err error
	apple.WithAutoreleasePool(func() {
		var src source
		if src, err = open(path); err != nil {
			return
		}
		// The stored size, ignoring preferredTransform, so it matches the frames Frames delivers; ScreenCaptureKit recordings always carry the identity transform.
		size := objc.Send[objcx.CGSize](src.track, sel("naturalSize"))
		info = Info{
			Duration: src.duration,
			Width:    int(math.Round(size.W)),
			Height:   int(math.Round(size.H)),
			FPS:      float64(objc.Send[float32](src.track, sel("nominalFrameRate"))),
		}
	})
	return info, err
}

func (avMedia) Trim(ctx context.Context, in, out string, r Range) error {
	return writeNew(ctx, out, func(tmp string) error { return export(ctx, in, tmp, r, nil, nil) })
}

func (avMedia) Render(ctx context.Context, in, out string, r Range, view View, fps int, progress func(float64)) error {
	if fps <= 0 {
		return fmt.Errorf("media: frame rate %d is not positive", fps)
	}
	if view == nil {
		view = func(time.Duration) geom.Rect { return geom.Rect{W: 1, H: 1} }
	}
	err := writeNew(ctx, out, func(tmp string) error {
		return export(ctx, in, tmp, r, &rendering{view: view, fps: fps}, progress)
	})
	// 1 is kept for when out is in place, as the GIF writer does.
	if err == nil && progress != nil {
		progress(1)
	}
	return err
}

// writeNew has write make a file at a temporary path beside out, then moves it to out, which must not exist; the temporary file never outlives the call.
func writeNew(ctx context.Context, out string, write func(tmp string) error) error {
	if err := load(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(out); err == nil {
		return fmt.Errorf("media: %s: %w", out, fs.ErrExist)
	}
	// AVAssetExportSession refuses an existing output file, so reserve a unique name beside out and free it for the export; the export then lands at out in one step.
	f, err := os.CreateTemp(filepath.Dir(out), "."+filepath.Base(out)+".*.mp4")
	if err != nil {
		return fmt.Errorf("media: %w", err)
	}
	tmp := f.Name()
	f.Close()
	if err := os.Remove(tmp); err != nil {
		return fmt.Errorf("media: %w", err)
	}
	defer os.Remove(tmp)

	if err := write(tmp); err != nil {
		return err
	}
	// Link fails when out appeared meanwhile, where Rename would replace it.
	err = os.Link(tmp, out)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("media: %w", err)
	}
	// Volumes without hard links (FAT, exFAT, some SMB shares) refuse Link, so fall back to Rename once out is confirmed absent; unlike Link, this does not guard against out being created between the check and the rename.
	if _, statErr := os.Lstat(out); statErr == nil {
		return fmt.Errorf("media: %s: %w", out, fs.ErrExist)
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return fmt.Errorf("media: %w", err)
	}
	if err := os.Rename(tmp, out); err != nil {
		return fmt.Errorf("media: %w", err)
	}
	return nil
}

// rendering is how Render re-encodes: the viewport over time and the output frame rate.
type rendering struct {
	view View
	fps  int
}

// export copies the part r of in to tmp with an AVAssetExportSession and waits for it, cancelling it when ctx is done. Without z it is a passthrough copy, frame-exact through the edit list the session writes; with z it re-encodes through a video composition that applies z's viewport, at z's frame rate, and reports the session's progress to progress, when not nil, ten times a second, below 1.
func export(ctx context.Context, in, tmp string, r Range, z *rendering, progress func(float64)) error {
	var session objc.ID
	var err error
	done := make(chan struct{})
	apple.WithAutoreleasePool(func() {
		var src source
		if src, err = open(in); err != nil {
			return
		}
		c := r.Clamp(src.duration)
		if c.End <= c.Start {
			err = fmt.Errorf("media: trim range %v-%v is empty in %s of %v", r.Start, r.End, in, src.duration)
			return
		}
		preset := sym.presetPassthrough
		if z != nil {
			preset = encodePreset(src.track)
		}
		session = objcx.Class("AVAssetExportSession").Send(sel("alloc")).Send(sel("initWithAsset:presetName:"), src.asset, preset)
		if session == 0 {
			if z != nil {
				err = fmt.Errorf("media: %s cannot be re-encoded", in)
			} else {
				err = fmt.Errorf("media: %s cannot be exported without re-encoding", in)
			}
			return
		}
		session.Send(sel("setOutputURL:"), objcx.FileURL(tmp))
		session.Send(sel("setOutputFileType:"), sym.fileMP4)
		session.Send(sel("setTimeRange:"), objcx.TimeRange(c.Start, c.End-c.Start))
		if z != nil {
			// The session cuts the composed asset as it cuts the asset, so trim and zoom happen in one pass.
			session.Send(sel("setVideoComposition:"), composition(src, c, z))
		}
		block := apple.NewBlock(func(objc.Block) { close(done) })
		session.Send(sel("exportAsynchronouslyWithCompletionHandler:"), block)
		block.Release()
	})
	if err != nil {
		return err
	}
	defer objcx.Release(session)

	var tick <-chan time.Time
	if z != nil && progress != nil {
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		tick = t.C
	}
	last := float32(0)
wait:
	for {
		select {
		case <-done:
			break wait
		case <-ctx.Done():
			apple.WithAutoreleasePool(func() { session.Send(sel("cancelExport")) })
			<-done
			break wait
		case <-tick:
			var p float32
			apple.WithAutoreleasePool(func() { p = objc.Send[float32](session, sel("progress")) })
			// 1 is kept for when the file is complete.
			if p > last && p < 1 {
				last = p
				progress(float64(p))
			}
		}
	}
	apple.WithAutoreleasePool(func() {
		switch status := objc.Send[int](session, sel("status")); status {
		case exportCompleted:
			if ctx.Err() != nil {
				err = ctx.Err()
			}
		case exportCancelled:
			err = ctx.Err()
			if err == nil {
				err = fmt.Errorf("media: export of %s was cancelled", in)
			}
		default:
			if e := objcx.Error(session.Send(sel("error"))); e != nil {
				err = fmt.Errorf("media: export %s: %w", in, e)
			} else {
				err = fmt.Errorf("media: export %s ended with status %d", in, status)
			}
		}
	})
	return err
}

// encodePreset returns the export preset that re-encodes track in its own codec family: HEVC for an HEVC recording, H.264 otherwise.
func encodePreset(track objc.ID) objc.ID {
	if descs := objcx.Items(track.Send(sel("formatDescriptions"))); len(descs) > 0 {
		switch cm.subType(uintptr(descs[0])) {
		case codecHVC1, codecHEV1:
			return sym.presetHEVCHighest
		}
	}
	return sym.presetHighest
}

// cgAffineTransform is CoreGraphics' CGAffineTransform on 64-bit Apple platforms: a point (x, y) maps to (A*x + C*y + TX, B*x + D*y + TY).
type cgAffineTransform struct {
	_                  structs.HostLayout
	A, B, C, D, TX, TY float64
}

// rampStep is how often composition samples the viewport; the compositor interpolates the transform linearly in between.
const rampStep = time.Second / 30

// rampScale is the timescale of the times composition sets, which TimeOf uses too; ramps are placed on whole ticks of it so that rounding cannot make two of them overlap.
const rampScale = 600

// composition returns an autoreleased AVMutableVideoComposition of src at z's frame rate and src's size whose single layer shows, at each time of the range c, the viewport z.view gives scaled to fill the frame. The viewport is sampled every rampStep: a change between two samples becomes a linear transform ramp, and a span where it does not change needs nothing, as a transform holds until the next.
func composition(src source, c Range, z *rendering) objc.ID {
	size := objc.Send[objcx.CGSize](src.track, sel("naturalSize"))
	// Video composition coordinates have their origin at the top-left corner, as the viewport does: the viewport's corner moves to the origin and its side to the frame's.
	transform := func(v geom.Rect) cgAffineTransform {
		if v.Empty() {
			v = geom.Rect{W: 1, H: 1}
		}
		sx, sy := 1/v.W, 1/v.H
		return cgAffineTransform{A: sx, D: sy, TX: -v.X * size.W * sx, TY: -v.Y * size.H * sy}
	}
	ticks := func(t time.Duration) int64 {
		return int64(math.Round(t.Seconds() * rampScale))
	}

	layer := objcx.Class("AVMutableVideoCompositionLayerInstruction").Send(sel("videoCompositionLayerInstructionWithAssetTrack:"), src.track)
	prev, prevT := z.view(c.Start), c.Start
	layer.Send(sel("setTransform:atTime:"), transform(prev), objcx.Time(0, rampScale))
	for t := c.Start; t < c.End; {
		t = min(t+rampStep, c.End)
		v := z.view(t)
		if from, to := ticks(prevT), ticks(t); v != prev && to > from {
			layer.Send(sel("setTransformRampFromStartTransform:toEndTransform:timeRange:"), transform(prev), transform(v),
				objcx.CMTimeRange{Start: objcx.Time(from, rampScale), Duration: objcx.Time(to-from, rampScale)})
		}
		prev, prevT = v, t
	}

	// The instruction covers the whole asset, as a composition must; the session's time range then cuts it.
	instruction := objcx.Class("AVMutableVideoCompositionInstruction").Send(sel("videoCompositionInstruction"))
	d := objc.Send[objcx.CMTime](src.asset, sel("duration"))
	instruction.Send(sel("setTimeRange:"), objcx.CMTimeRange{Start: objcx.Time(0, d.Timescale), Duration: d})
	instruction.Send(sel("setLayerInstructions:"), objcx.Class("NSArray").Send(sel("arrayWithObject:"), layer))

	comp := objcx.Class("AVMutableVideoComposition").Send(sel("videoComposition"))
	comp.Send(sel("setRenderSize:"), size)
	comp.Send(sel("setFrameDuration:"), objcx.Time(1, int32(z.fps)))
	comp.Send(sel("setInstructions:"), objcx.Class("NSArray").Send(sel("arrayWithObject:"), instruction))
	return comp
}

func (avMedia) Frames(ctx context.Context, path string, r Range, maxW int, fn func(Frame) error) error {
	if err := load(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var err error
	apple.WithAutoreleasePool(func() { err = frames(ctx, path, r, maxW, fn) })
	return err
}

// frames runs Frames inside the caller's autorelease pool.
func frames(ctx context.Context, path string, r Range, maxW int, fn func(Frame) error) error {
	src, err := open(path)
	if err != nil {
		return err
	}
	c := r.Clamp(src.duration)
	if c.End <= c.Start {
		return nil
	}

	settings := dict(sym.pixelFormatKey, objcx.Number(pixelFormatBGRA))
	size := objc.Send[objcx.CGSize](src.track, sel("naturalSize"))
	if maxW > 0 && float64(maxW) < size.W {
		h := max(1, int(math.Round(size.H*float64(maxW)/size.W)))
		settings.Send(sel("setObject:forKey:"), objcx.Number(int64(maxW)), sym.widthKey)
		settings.Send(sel("setObject:forKey:"), objcx.Number(int64(h)), sym.heightKey)
	}

	var nsErr objc.ID
	reader := objcx.Class("AVAssetReader").Send(sel("assetReaderWithAsset:error:"), src.asset, &nsErr)
	if reader == 0 {
		return fmt.Errorf("media: read %s: %w", path, objcx.Error(nsErr))
	}
	output := objcx.Class("AVAssetReaderTrackOutput").Send(sel("assetReaderTrackOutputWithTrack:outputSettings:"), src.track, settings)
	output.Send(sel("setAlwaysCopiesSampleData:"), false)
	reader.Send(sel("addOutput:"), output)
	reader.Send(sel("setTimeRange:"), objcx.TimeRange(c.Start, c.End-c.Start))
	if !objc.Send[bool](reader, sel("startReading")) {
		return fmt.Errorf("media: read %s: %w", path, readerError(reader))
	}

	// held is a sample that showed at or before c.Start: it is delivered with PTS 0 once the next sample proves it was the one showing at c.Start, and dropped when a later one also starts at or before c.Start.
	var held uintptr
	defer func() {
		if held != 0 {
			cf.release(held)
		}
	}()
	stop := func(e error) error {
		reader.Send(sel("cancelReading"))
		return e
	}
	for {
		if err := ctx.Err(); err != nil {
			return stop(err)
		}
		var sb uintptr
		apple.WithAutoreleasePool(func() { sb = uintptr(output.Send(sel("copyNextSampleBuffer"))) })
		if sb == 0 {
			break
		}
		pts, ok := cm.pts(sb).Duration()
		if !ok || cm.imageBuffer(sb) == 0 {
			// A marker sample without a picture.
			cf.release(sb)
			continue
		}
		if pts >= c.End {
			// Stop decoding past the range; a cancelled reader reports Cancelled, not Failed, so the status check below still passes.
			cf.release(sb)
			reader.Send(sel("cancelReading"))
			break
		}
		if pts <= c.Start {
			if held != 0 {
				cf.release(held)
			}
			held = sb
			continue
		}
		if held != 0 {
			err := deliver(held, 0, fn)
			cf.release(held)
			held = 0
			if err != nil {
				cf.release(sb)
				return stop(err)
			}
		}
		err := deliver(sb, pts-c.Start, fn)
		cf.release(sb)
		if err != nil {
			return stop(err)
		}
	}
	if objc.Send[int](reader, sel("status")) == readerFailed {
		return fmt.Errorf("media: read %s: %w", path, readerError(reader))
	}
	if held != 0 {
		err := deliver(held, 0, fn)
		cf.release(held)
		held = 0
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}

// deliver calls fn with the BGRA picture of the sample sb, shown pts after the range's start. The frame points into the locked pixel buffer, rows padded to its bytesPerRow, so it is valid only during fn.
func deliver(sb uintptr, pts time.Duration, fn func(Frame) error) error {
	pb := cm.imageBuffer(sb)
	if rc := cv.lock(pb, lockReadOnly); rc != 0 {
		return fmt.Errorf("media: lock pixel buffer: CoreVideo error %d", rc)
	}
	defer cv.unlock(pb, lockReadOnly)
	w, h, stride := int(cv.width(pb)), int(cv.height(pb)), int(cv.bytesPerRow(pb))
	base := cv.base(pb)
	if base == nil || stride < 4*w {
		return errors.New("media: decoded frame is not 32-bit BGRA")
	}
	return fn(Frame{PTS: pts, W: w, H: h, Stride: stride, BGRA: unsafe.Slice((*byte)(base), stride*h)})
}

// readerError returns the reader's NSError, or a generic error when it has none.
func readerError(reader objc.ID) error {
	if e := objcx.Error(reader.Send(sel("error"))); e != nil {
		return e
	}
	return fmt.Errorf("AVAssetReader status %d", objc.Send[int](reader, sel("status")))
}
