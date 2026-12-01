//go:build darwin

// Package av is the M0 spike's AVFoundation binding: a synthetic writer, passthrough export with a time range, and BGRA frame reading.
package av

import (
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/objcx"
)

var (
	once sync.Once
	sym  struct {
		mediaVideo, fileMP4, codecH264, codecKey, widthKey, heightKey, compressionKey, keyIntervalKey, pixelFormatKey, notSync, presetPassthrough objc.ID
	}
	cm struct {
		imageBuffer func(uintptr) uintptr
		pts         func(uintptr) objcx.CMTime
		duration    func(uintptr) objcx.CMTime
		attachments func(uintptr, bool) uintptr
		release     func(uintptr)
		lock        func(uintptr, uint64) int32
		unlock      func(uintptr, uint64) int32
		base        func(uintptr) unsafe.Pointer
		bytesPerRow func(uintptr) uintptr
		width       func(uintptr) uintptr
		height      func(uintptr) uintptr
		pixFormat   func(uintptr) uint32
		create      func(alloc uintptr, w, h uintptr, format uint32, attrs uintptr, out *uintptr) int32
	}
)

// Logf receives callback thread reports.
var Logf = func(string, ...any) {}

func setup() {
	objcx.Framework("Foundation")
	core := objcx.Framework("CoreMedia")
	cv := objcx.Framework("CoreVideo")
	cf := objcx.Framework("CoreFoundation")
	a := objcx.Framework("AVFoundation")
	sym.mediaVideo = objcx.Symbol(a, "AVMediaTypeVideo")
	sym.fileMP4 = objcx.Symbol(a, "AVFileTypeMPEG4")
	sym.codecH264 = objcx.Symbol(a, "AVVideoCodecTypeH264")
	sym.codecKey = objcx.Symbol(a, "AVVideoCodecKey")
	sym.widthKey = objcx.Symbol(a, "AVVideoWidthKey")
	sym.heightKey = objcx.Symbol(a, "AVVideoHeightKey")
	sym.compressionKey = objcx.Symbol(a, "AVVideoCompressionPropertiesKey")
	sym.keyIntervalKey = objcx.Symbol(a, "AVVideoMaxKeyFrameIntervalKey")
	sym.presetPassthrough = objcx.Symbol(a, "AVAssetExportPresetPassthrough")
	sym.pixelFormatKey = objcx.Symbol(cv, "kCVPixelBufferPixelFormatTypeKey")
	sym.notSync = objcx.Symbol(core, "kCMSampleAttachmentKey_NotSync")
	purego.RegisterLibFunc(&cm.imageBuffer, core, "CMSampleBufferGetImageBuffer")
	purego.RegisterLibFunc(&cm.pts, core, "CMSampleBufferGetPresentationTimeStamp")
	purego.RegisterLibFunc(&cm.duration, core, "CMSampleBufferGetDuration")
	purego.RegisterLibFunc(&cm.attachments, core, "CMSampleBufferGetSampleAttachmentsArray")
	purego.RegisterLibFunc(&cm.release, cf, "CFRelease")
	purego.RegisterLibFunc(&cm.lock, cv, "CVPixelBufferLockBaseAddress")
	purego.RegisterLibFunc(&cm.unlock, cv, "CVPixelBufferUnlockBaseAddress")
	purego.RegisterLibFunc(&cm.base, cv, "CVPixelBufferGetBaseAddress")
	purego.RegisterLibFunc(&cm.bytesPerRow, cv, "CVPixelBufferGetBytesPerRow")
	purego.RegisterLibFunc(&cm.width, cv, "CVPixelBufferGetWidth")
	purego.RegisterLibFunc(&cm.height, cv, "CVPixelBufferGetHeight")
	purego.RegisterLibFunc(&cm.pixFormat, cv, "CVPixelBufferGetPixelFormatType")
	purego.RegisterLibFunc(&cm.create, cv, "CVPixelBufferCreate")
}

func sel(s string) objc.SEL { return objcx.Sel(s) }

func number(n int) objc.ID {
	return objcx.Class("NSNumber").Send(sel("numberWithLongLong:"), int64(n))
}

func dict(kv ...objc.ID) objc.ID {
	d := objcx.Class("NSMutableDictionary").Send(sel("dictionary"))
	for i := 0; i+1 < len(kv); i += 2 {
		d.Send(sel("setObject:forKey:"), kv[i+1], kv[i])
	}
	return d
}

func asset(path string) objc.ID {
	return objcx.Class("AVURLAsset").Send(sel("URLAssetWithURL:options:"), objcx.FileURL(path), objc.ID(0))
}

// Info is what Probe reads.
type Info struct {
	Duration      float64
	Width, Height int
	FPS           float32
	Samples       int
	Keyframes     []float64 // PTS of sync samples, seconds
	FirstPTS      float64
	LastPTS       float64
	TrackStart    float64
	TrackDuration float64
	Segments      int
}

// Probe reads an MP4's duration, video size, nominal rate, and every compressed sample's PTS and sync flag.
func Probe(path string) (Info, error) {
	once.Do(setup)
	var info Info
	var err error
	objcx.Pool(func() {
		as := asset(path)
		info.Duration = objc.Send[objcx.CMTime](as, sel("duration")).Seconds()
		tracks := objcx.Items(as.Send(sel("tracksWithMediaType:"), sym.mediaVideo))
		if len(tracks) == 0 {
			err = errors.New("no video track")
			return
		}
		t := tracks[0]
		size := objc.Send[struct{ W, H float64 }](t, sel("naturalSize"))
		info.Width, info.Height = int(size.W), int(size.H)
		info.FPS = objc.Send[float32](t, sel("nominalFrameRate"))
		tr := objc.Send[objcx.CMTimeRange](t, sel("timeRange"))
		info.TrackStart, info.TrackDuration = tr.Start.Seconds(), tr.Duration.Seconds()
		info.Segments = len(objcx.Items(t.Send(sel("segments"))))
		var nsErr objc.ID
		reader := objcx.Class("AVAssetReader").Send(sel("assetReaderWithAsset:error:"), as, &nsErr)
		if reader == 0 {
			err = objcx.Error(nsErr)
			return
		}
		out := objcx.Class("AVAssetReaderTrackOutput").Send(sel("assetReaderTrackOutputWithTrack:outputSettings:"), t, objc.ID(0))
		reader.Send(sel("addOutput:"), out)
		if !objc.Send[bool](reader, sel("startReading")) {
			err = objcx.Error(reader.Send(sel("error")))
			return
		}
		info.FirstPTS = -1
		for {
			sb := uintptr(out.Send(sel("copyNextSampleBuffer")))
			if sb == 0 {
				break
			}
			pts := cm.pts(sb).Seconds()
			if pts < 0 { // a marker buffer without media
				cm.release(sb)
				continue
			}
			if info.FirstPTS < 0 {
				info.FirstPTS = pts
			}
			info.LastPTS = pts
			info.Samples++
			sync := true
			if arr := cm.attachments(sb, false); arr != 0 {
				for _, d := range objcx.Items(objc.ID(arr)) {
					if v := d.Send(sel("objectForKey:"), sym.notSync); v != 0 && objc.Send[bool](v, sel("boolValue")) {
						sync = false
					}
				}
			}
			if sync {
				info.Keyframes = append(info.Keyframes, pts)
			}
			cm.release(sb)
		}
	})
	return info, err
}

// Export runs AVAssetExportSession with presetName over [start, start+dur) and waits for its completion handler.
func Export(in, out, preset string, start, dur objcx.CMTime) error {
	once.Do(setup)
	done := make(chan struct{})
	var session objc.ID
	objcx.Pool(func() {
		p := sym.presetPassthrough
		if preset != "" {
			p = objcx.String(preset)
		}
		session = objcx.Class("AVAssetExportSession").Send(sel("alloc")).Send(sel("initWithAsset:presetName:"), asset(in), p)
		session.Send(sel("setOutputURL:"), objcx.FileURL(out))
		session.Send(sel("setOutputFileType:"), sym.fileMP4)
		session.Send(sel("setTimeRange:"), objcx.CMTimeRange{Start: start, Duration: dur})
		block := objcx.New(func(objc.Block) {
			Logf("callback %-40s %s", "exportAsynchronously completion", objcx.Thread())
			close(done)
		})
		session.Send(sel("exportAsynchronouslyWithCompletionHandler:"), block)
		block.Release()
	})
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		return errors.New("export timed out")
	}
	var err error
	objcx.Pool(func() {
		if status := objc.Send[int](session, sel("status")); status != 3 { // AVAssetExportSessionStatusCompleted
			err = fmt.Errorf("export status %d: %w", status, objcx.Error(session.Send(sel("error"))))
		}
		session.Send(sel("release"))
	})
	return err
}

// Frame is one decoded BGRA frame; BGRA is valid only during the callback.
type Frame struct {
	PTS          float64
	W, H, Stride int
	PixelFormat  uint32
	BGRA         []byte
}

// Frames decodes path's video to kCVPixelFormatType_32BGRA and calls fn for each frame.
func Frames(path string, fn func(Frame) error) error {
	once.Do(setup)
	var err error
	objcx.Pool(func() {
		as := asset(path)
		tracks := objcx.Items(as.Send(sel("tracksWithMediaType:"), sym.mediaVideo))
		if len(tracks) == 0 {
			err = errors.New("no video track")
			return
		}
		var nsErr objc.ID
		reader := objcx.Class("AVAssetReader").Send(sel("assetReaderWithAsset:error:"), as, &nsErr)
		if reader == 0 {
			err = objcx.Error(nsErr)
			return
		}
		settings := dict(sym.pixelFormatKey, number(0x42475241))
		out := objcx.Class("AVAssetReaderTrackOutput").Send(sel("assetReaderTrackOutputWithTrack:outputSettings:"), tracks[0], settings)
		out.Send(sel("setAlwaysCopiesSampleData:"), false)
		reader.Send(sel("addOutput:"), out)
		if !objc.Send[bool](reader, sel("startReading")) {
			err = objcx.Error(reader.Send(sel("error")))
			return
		}
		for err == nil {
			sb := uintptr(out.Send(sel("copyNextSampleBuffer")))
			if sb == 0 {
				break
			}
			pb := cm.imageBuffer(sb)
			if pb != 0 {
				cm.lock(pb, 1)
				h := int(cm.height(pb))
				stride := int(cm.bytesPerRow(pb))
				f := Frame{PTS: cm.pts(sb).Seconds(), W: int(cm.width(pb)), H: h, Stride: stride, PixelFormat: cm.pixFormat(pb),
					BGRA: unsafe.Slice((*byte)(cm.base(pb)), stride*h)}
				err = fn(f)
				cm.unlock(pb, 1)
			}
			cm.release(sb)
		}
		if status := objc.Send[int](reader, sel("status")); err == nil && status == 3 { // AVAssetReaderStatusFailed
			err = objcx.Error(reader.Send(sel("error")))
		}
	})
	return err
}

// WriteSynthetic writes an H.264 MP4 of n frames at fps whose top row of 16 blocks encodes the frame index in binary, with a keyframe at most every keyInterval frames.
func WriteSynthetic(path string, w, h, fps, n, keyInterval int) error {
	once.Do(setup)
	done := make(chan struct{})
	var writer objc.ID
	var err error
	objcx.Pool(func() {
		var nsErr objc.ID
		writer = objcx.Class("AVAssetWriter").Send(sel("alloc")).Send(sel("initWithURL:fileType:error:"), objcx.FileURL(path), sym.fileMP4, &nsErr)
		if writer == 0 {
			err = objcx.Error(nsErr)
			return
		}
		settings := dict(sym.codecKey, sym.codecH264, sym.widthKey, number(w), sym.heightKey, number(h),
			sym.compressionKey, dict(sym.keyIntervalKey, number(keyInterval)))
		input := objcx.Class("AVAssetWriterInput").Send(sel("assetWriterInputWithMediaType:outputSettings:"), sym.mediaVideo, settings)
		input.Send(sel("setExpectsMediaDataInRealTime:"), false)
		adaptor := objcx.Class("AVAssetWriterInputPixelBufferAdaptor").Send(sel("assetWriterInputPixelBufferAdaptorWithAssetWriterInput:sourcePixelBufferAttributes:"),
			input, dict(sym.pixelFormatKey, number(0x42475241)))
		writer.Send(sel("addInput:"), input)
		if !objc.Send[bool](writer, sel("startWriting")) {
			err = objcx.Error(writer.Send(sel("error")))
			return
		}
		writer.Send(sel("startSessionAtSourceTime:"), objcx.Time(0, int32(fps)))
		for i := range n {
			for !objc.Send[bool](input, sel("isReadyForMoreMediaData")) {
				time.Sleep(2 * time.Millisecond)
			}
			var pb uintptr
			if rc := cm.create(0, uintptr(w), uintptr(h), 0x42475241, 0, &pb); rc != 0 {
				err = fmt.Errorf("CVPixelBufferCreate: %d", rc)
				return
			}
			cm.lock(pb, 0)
			stride := int(cm.bytesPerRow(pb))
			buf := unsafe.Slice((*byte)(cm.base(pb)), stride*h)
			paintIndex(buf, w, h, stride, i)
			cm.unlock(pb, 0)
			if !objc.Send[bool](adaptor, sel("appendPixelBuffer:withPresentationTime:"), pb, objcx.Time(int64(i), int32(fps))) {
				err = fmt.Errorf("append frame %d: %w", i, objcx.Error(writer.Send(sel("error"))))
				cm.release(pb)
				return
			}
			cm.release(pb)
		}
		input.Send(sel("markAsFinished"))
		block := objcx.New(func(objc.Block) {
			Logf("callback %-40s %s", "finishWriting completion", objcx.Thread())
			close(done)
		})
		writer.Send(sel("finishWritingWithCompletionHandler:"), block)
		block.Release()
	})
	if err != nil {
		return err
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		return errors.New("finishWriting timed out")
	}
	objcx.Pool(func() {
		if status := objc.Send[int](writer, sel("status")); status != 2 { // AVAssetWriterStatusCompleted
			err = fmt.Errorf("writer status %d: %w", status, objcx.Error(writer.Send(sel("error"))))
		}
		writer.Send(sel("release"))
	})
	return err
}

const blocks = 16

// paintIndex fills a mid-gray frame and draws the index's 16 bits as black/white blocks across the top band.
func paintIndex(buf []byte, w, h, stride, index int) {
	bw := w / blocks
	band := h / 4
	for y := range h {
		row := buf[y*stride:]
		for x := range w {
			v := byte(128)
			if y < band {
				bit := x / bw
				if bit < blocks && index&(1<<(blocks-1-bit)) != 0 {
					v = 255
				} else {
					v = 0
				}
			}
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = v, v, v, 255
		}
	}
}

// ReadIndex decodes the index paintIndex drew.
func ReadIndex(f Frame) int {
	bw := f.W / blocks
	y := f.H / 8
	n := 0
	for bit := range blocks {
		x := bit*bw + bw/2
		g := f.BGRA[y*f.Stride+x*4+1]
		n <<= 1
		if g > 128 {
			n |= 1
		}
	}
	return n
}
