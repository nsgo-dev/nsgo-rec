//go:build darwin

// Command avprobe answers M0 questions e and f: passthrough export with a time range, and AVAssetReader BGRA output. With -in it cuts an existing recording instead of a synthetic one.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/av"
	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/objcx"
)

func main() {
	out := flag.String("out", "spike/out", "output directory")
	in := flag.String("in", "", "existing MP4 to cut instead of a synthetic one")
	start := flag.Float64("start", 1.5, "cut start, seconds")
	dur := flag.Float64("dur", 1.7, "cut duration, seconds")
	w := flag.Int("w", 650, "synthetic width (650*4 is not a multiple of 64, to show row padding)")
	flag.Parse()
	log.SetFlags(log.Lmicroseconds)
	av.Logf = log.Printf
	log.Printf("main thread check: %s", objcx.Thread())

	src := *in
	const fps, n, key = 30, 120, 30
	if src == "" {
		src = filepath.Join(*out, "synth.mp4")
		os.Remove(src)
		if err := av.WriteSynthetic(src, *w, 360, fps, n, key); err != nil {
			log.Fatalf("WriteSynthetic: %v", err)
		}
		log.Printf("wrote synthetic %s: %d frames at %d fps, max keyframe interval %d", src, n, fps, key)
	}
	info, err := av.Probe(src)
	if err != nil {
		log.Fatalf("Probe: %v", err)
	}
	report("source", src, info)

	// f: BGRA decode, stride, frame indices.
	frames, first, last := 0, -1, -1
	err = av.Frames(src, func(f av.Frame) error {
		if frames == 0 {
			log.Printf("f) first decoded frame: %dx%d stride=%d (w*4=%d, padding=%d bytes/row) pixelFormat=%#x (BGRA=0x42475241)",
				f.W, f.H, f.Stride, f.W*4, f.Stride-f.W*4, f.PixelFormat)
		}
		if *in == "" {
			idx := av.ReadIndex(f)
			if first < 0 {
				first = idx
			}
			last = idx
		}
		frames++
		return nil
	})
	if err != nil {
		log.Fatalf("Frames: %v", err)
	}
	log.Printf("f) decoded %d BGRA frames from source (indices %d..%d)", frames, first, last)

	// e: passthrough cut.
	cut := filepath.Join(*out, "cut-"+filepath.Base(src))
	os.Remove(cut)
	ts := int32(600)
	if err := av.Export(src, cut, "", objcx.Time(int64(*start*float64(ts)), ts), objcx.Time(int64(*dur*float64(ts)), ts)); err != nil {
		log.Fatalf("Export: %v", err)
	}
	ci, err := av.Probe(cut)
	if err != nil {
		log.Fatalf("Probe cut: %v", err)
	}
	report("passthrough cut", cut, ci)
	log.Printf("e) requested [%.3f, %.3f) dur %.3f; got asset duration %.4f (delta %+.4f s = %+.1f frames at %d fps)",
		*start, *start+*dur, *dur, ci.Duration, ci.Duration-*dur, (ci.Duration-*dur)*fps, fps)
	frames, first, last = 0, -1, -1
	var firstPTS, lastPTS float64
	err = av.Frames(cut, func(f av.Frame) error {
		if *in == "" {
			idx := av.ReadIndex(f)
			if first < 0 {
				first, firstPTS = idx, f.PTS
			}
			last, lastPTS = idx, f.PTS
		}
		frames++
		return nil
	})
	if err != nil {
		log.Fatalf("Frames cut: %v", err)
	}
	if *in == "" {
		wantFirst, wantLast := int(*start*fps+0.5), int((*start+*dur)*fps+0.5)-1
		log.Printf("e) decoded %d frames from the cut; source frame indices %d..%d (PTS %.4f..%.4f); frame-exact cut would be %d..%d (%d frames)",
			frames, first, last, firstPTS, lastPTS, wantFirst, wantLast, wantLast-wantFirst+1)
	} else {
		log.Printf("e) decoded %d frames from the cut", frames)
	}

	// Re-encode for comparison.
	re := filepath.Join(*out, "cut-hq-"+filepath.Base(src))
	os.Remove(re)
	if err := av.Export(src, re, "AVAssetExportPresetHighestQuality", objcx.Time(int64(*start*float64(ts)), ts), objcx.Time(int64(*dur*float64(ts)), ts)); err != nil {
		log.Printf("Export HighestQuality: %v", err)
		return
	}
	ri, _ := av.Probe(re)
	report("highest-quality cut", re, ri)
	frames, first, last = 0, -1, -1
	_ = av.Frames(re, func(f av.Frame) error {
		if *in == "" {
			idx := av.ReadIndex(f)
			if first < 0 {
				first = idx
			}
			last = idx
		}
		frames++
		return nil
	})
	log.Printf("e) re-encoded cut: %d frames, source indices %d..%d", frames, first, last)
}

func report(what, path string, i av.Info) {
	st, _ := os.Stat(path)
	var size int64
	if st != nil {
		size = st.Size()
	}
	kf := i.Keyframes
	if len(kf) > 12 {
		kf = kf[:12]
	}
	log.Printf("%s: %s size=%d duration=%.4f %dx%d nominalFPS=%.2f samples=%d keyframes(first 12)=%v samplePTS %.4f..%.4f trackRange start=%.4f dur=%.4f editSegments=%d",
		what, filepath.Base(path), size, i.Duration, i.Width, i.Height, i.FPS, i.Samples, fmtSecs(kf), i.FirstPTS, i.LastPTS, i.TrackStart, i.TrackDuration, i.Segments)
}

func fmtSecs(v []float64) string {
	s := "["
	for i, x := range v {
		if i > 0 {
			s += " "
		}
		s += fmt.Sprintf("%.3f", x)
	}
	return s + "]"
}
