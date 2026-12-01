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
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"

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
)

var (
	loadOnce sync.Once
	loadErr  error
	sym      struct {
		mediaVideo, fileMP4, presetPassthrough, preciseTiming objc.ID
		pixelFormatKey, widthKey, heightKey                   objc.ID
	}
	cf struct {
		release func(uintptr)
	}
	cm struct {
		imageBuffer func(sb uintptr) uintptr
		pts         func(sb uintptr) objcx.CMTime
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

	if err := export(ctx, in, tmp, r); err != nil {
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

// export copies the part r of in to tmp with a passthrough AVAssetExportSession and waits for it, cancelling it when ctx is done. The cut is frame-exact through the edit list the session writes.
func export(ctx context.Context, in, tmp string, r Range) error {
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
		session = objcx.Class("AVAssetExportSession").Send(sel("alloc")).Send(sel("initWithAsset:presetName:"), src.asset, sym.presetPassthrough)
		if session == 0 {
			err = fmt.Errorf("media: %s cannot be exported without re-encoding", in)
			return
		}
		session.Send(sel("setOutputURL:"), objcx.FileURL(tmp))
		session.Send(sel("setOutputFileType:"), sym.fileMP4)
		session.Send(sel("setTimeRange:"), objcx.TimeRange(c.Start, c.End-c.Start))
		block := apple.NewBlock(func(objc.Block) { close(done) })
		session.Send(sel("exportAsynchronouslyWithCompletionHandler:"), block)
		block.Release()
	})
	if err != nil {
		return err
	}
	defer objcx.Release(session)

	select {
	case <-done:
	case <-ctx.Done():
		apple.WithAutoreleasePool(func() { session.Send(sel("cancelExport")) })
		<-done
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
