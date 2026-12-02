// Package ffsink encodes captured screen frames to an MP4 file through NSGo Media's FFmpeg libraries, for the recorders of Windows and Linux, whose capture APIs hand over raw pixels.
//
// Captures deliver frames only when the screen changes, each with its own timestamp, while mediafile writes a constant frame rate. A Sink paces them: frame i of the file shows what was on screen at i/FPS after the first frame, so an idle screen repeats the last frame and frames that arrive within one tick replace each other. Push converts the pixels on the caller's goroutine and hands them to an encoder goroutine; when the encoder falls behind, the new frame replaces the oldest one still waiting, which is counted in Stats.DroppedFrames and whose time the frame before it covers. The newest frame is never the one dropped: these captures deliver a frame only when the screen changes, so a dropped last change would leave the file showing a stale screen until the next one.
//
// The pure parts (pacing, pixel conversion, letterboxing, the HEVC fallback) build and test on every platform; only the FFmpeg encoder, in ffsink_ffmpeg.go, is Windows and Linux only, and elsewhere Open and Codecs report errors.ErrUnsupported.
package ffsink

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/image/draw"
)

// Codec is the video codec a Sink writes, spelled as recorder.Codec spells it so the recorders convert between the two directly; ffsink cannot import recorder, which imports it.
type Codec string

const (
	// H264 is H.264, which every platform's encoders write.
	H264 Codec = "h264"
	// HEVC is HEVC (H.265), which needs a hardware encoder on Windows and Linux.
	HEVC Codec = "hevc"
)

// PixFmt is the layout of the 32-bit pixels Push takes.
type PixFmt int

const (
	// BGRA is blue, green, red and premultiplied alpha, as Windows.Graphics.Capture delivers.
	BGRA PixFmt = iota
	// BGRX is blue, green, red and an unused byte, as PipeWire's BGRx and X11's ZPixmap deliver; the frame is opaque.
	BGRX
	// RGBA is red, green, blue and premultiplied alpha.
	RGBA
	// RGBX is red, green, blue and an unused byte, as PipeWire's RGBx delivers; the frame is opaque.
	RGBX
)

// ErrClosed is what Push, Close and Abort return once the Sink was closed or aborted.
var ErrClosed = errors.New("ffsink: the sink is closed")

// errNoEncoder is wrapped by openEncoder when no encoder of the codec opened on this machine, which is when Open falls back from HEVC to H.264.
var errNoEncoder = errors.New("ffsink: no encoder opened")

// Config is what Open writes.
type Config struct {
	// Path is the MP4 file to write. Its directory must exist and the file must not; the file appears there only when Close succeeds.
	Path string
	// Codec is the codec to try first; HEVC falls back to H.264 when no HEVC encoder opens, which Sink.Codec and Sink.FellBack report. Empty is H264.
	Codec Codec
	// W and H are the file's size in pixels, rounded down to even numbers. Frames of another size are scaled to fit inside, centered on black.
	W, H int
	// FPS is the file's constant frame rate; 0 is 30.
	FPS int
	// Quality is a constant quality from 1 (smallest) to 100 (best); 0 is mediafile's default.
	Quality int
}

// Stats is what a Sink has done.
type Stats struct {
	// Frames is the number of frames written to the file, repeats included.
	Frames int64
	// Repeated is how many of those repeated the frame before because the screen did not change within a tick.
	Repeated int64
	// DroppedFrames counts frames Push received but did not encode because the encoder was still busy and a newer frame replaced them while they waited.
	DroppedFrames int64
	// Duration is the length of what was written, Frames over FPS.
	Duration time.Duration
}

// encoder is the part of mediafile.VideoWriter a Sink uses, so that tests drive a Sink without FFmpeg.
type encoder interface {
	WriteVideo(image.Image) error
	Close() error
	// ClosePartial finishes the file with the frames written before a failed write and returns nil when it kept them, or removes the file and returns why; with no failed write it is Close.
	ClosePartial() error
	Abort() error
	Encoder() string
	Hardware() bool
}

// openEncoder starts an MP4 encoder at path; ffsink_ffmpeg.go and ffsink_other.go provide it, and tests replace it. It wraps errNoEncoder when no encoder of codec opened.
var openEncoder = openPlatformEncoder

// queueLen is how many converted frames may wait for the encoder; beyond it a new frame replaces the oldest waiting one.
const queueLen = 2

// now is the wall clock, which tests replace.
var now = time.Now

// Sink writes one MP4 file from pushed frames. Push may be called from any goroutine, one call at a time; Stats, Bytes and Encoder from any goroutine at any time.
type Sink struct {
	path     string
	w, h     int
	fps      int
	enc      encoder
	codec    Codec
	fellBack bool

	// mu orders Push against Close and Abort, and guards what Push owns.
	mu      sync.Mutex
	closed  bool
	started bool
	t0      time.Duration // the first frame's timestamp
	wall0   time.Time     // when the first frame was pushed
	scratch *image.RGBA   // a frame of another size, before it is scaled

	// queue has room for every buffer, so Push never blocks on it; free holds the buffers not in use. The encoder goroutine holds at most two buffers, so of the queueLen+1 there is always one in free or in queue, and when free is empty Push takes back the oldest queued frame's buffer.
	queue chan job
	free  chan *image.RGBA
	done  chan struct{}
	// endTick is the tick the last frame shows until, set by Close before the queue closes; aborting is set by Abort to skip the remaining writes.
	endTick  int64
	aborting atomic.Bool

	frames, repeated, dropped atomic.Int64
	errMu                     sync.Mutex
	err                       error // the encoder goroutine's first error
}

// job is a converted frame and the tick it was captured in.
type job struct {
	img  *image.RGBA
	tick int64
}

// Open starts writing the file cfg describes.
func Open(cfg Config) (*Sink, error) {
	w, h := cfg.W&^1, cfg.H&^1
	if w < 2 || h < 2 {
		return nil, fmt.Errorf("ffsink: size %dx%d is too small", cfg.W, cfg.H)
	}
	fps := cfg.FPS
	if fps == 0 {
		fps = 30
	}
	if fps < 0 || fps > 240 {
		return nil, fmt.Errorf("ffsink: frame rate %d is not 1 to 240", cfg.FPS)
	}
	if cfg.Quality < 0 || cfg.Quality > 100 {
		return nil, fmt.Errorf("ffsink: quality %d is not 0 to 100", cfg.Quality)
	}
	if _, err := os.Lstat(cfg.Path); err == nil {
		return nil, fmt.Errorf("ffsink: %s: %w", cfg.Path, fs.ErrExist)
	}
	codec := cfg.Codec
	if codec == "" {
		codec = H264
	}
	enc, used, err := openFallback(codec, func(c Codec) (encoder, error) {
		return openEncoder(cfg.Path, c, w, h, fps, cfg.Quality)
	})
	if err != nil {
		return nil, err
	}
	s := &Sink{
		path: cfg.Path, w: w, h: h, fps: fps,
		enc: enc, codec: used, fellBack: used != codec,
		queue: make(chan job, queueLen+1),
		free:  make(chan *image.RGBA, queueLen+1),
		done:  make(chan struct{}),
	}
	// One buffer more than the queue holds, for the frame the encoder keeps to repeat.
	for range queueLen + 1 {
		s.free <- image.NewRGBA(image.Rect(0, 0, w, h))
	}
	go s.run()
	return s, nil
}

// openFallback opens codec, and H.264 instead when codec is HEVC and no HEVC encoder opened; it returns the codec it opened.
func openFallback(codec Codec, open func(Codec) (encoder, error)) (encoder, Codec, error) {
	enc, err := open(codec)
	if err == nil {
		return enc, codec, nil
	}
	if codec != HEVC || !errors.Is(err, errNoEncoder) {
		return nil, "", err
	}
	enc, err2 := open(H264)
	if err2 != nil {
		return nil, "", fmt.Errorf("%w; falling back to h264: %w", err, err2)
	}
	return enc, H264, nil
}

// Encoder returns the FFmpeg encoder's name, such as "h264_nvenc", and whether it runs on hardware.
func (s *Sink) Encoder() (name string, hw bool) { return s.enc.Encoder(), s.enc.Hardware() }

// Codec returns the codec the file is written in, which differs from Config.Codec when FellBack.
func (s *Sink) Codec() Codec { return s.codec }

// FellBack reports that Config.Codec was HEVC, no HEVC encoder opened, and the file is H.264.
func (s *Sink) FellBack() bool { return s.fellBack }

// Size returns the file's size in pixels.
func (s *Sink) Size() (w, h int) { return s.w, s.h }

// Push queues one captured frame: h rows of stride bytes holding w pixels of format, captured at t on any clock that only moves forward, the same for every frame of the Sink. It returns at once, after copying the pixels, so the caller may reuse px; it returns the encoder's error once encoding failed, after which it takes no more frames and the caller should end the recording: Close finishes the file with the frames written before the failure where the encoder can, and Abort removes it.
func (s *Sink) Push(px []byte, w, h, stride int, format PixFmt, t time.Duration) error {
	if err := checkFrame(px, w, h, stride, format); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	if err := s.failure(); err != nil {
		return err
	}
	if !s.started {
		s.started, s.t0, s.wall0 = true, t, now()
	}
	var dst *image.RGBA
	select {
	case dst = <-s.free:
	default:
		// The encoder is behind: drop the oldest frame still waiting, not this one. One of the two channels always holds a buffer, so this select does not wait.
		select {
		case dst = <-s.free:
		case j := <-s.queue:
			dst = j.img
			s.dropped.Add(1)
		}
	}
	s.scratch = convert(dst, s.scratch, px, w, h, stride, format)
	s.queue <- job{img: dst, tick: tickOf(t-s.t0, s.fps)}
	return nil
}

// checkFrame rejects a frame whose buffer is too short for its size.
func checkFrame(px []byte, w, h, stride int, format PixFmt) error {
	if format < BGRA || format > RGBX {
		return fmt.Errorf("ffsink: unknown pixel format %d", format)
	}
	if w <= 0 || h <= 0 || stride < 4*w {
		return fmt.Errorf("ffsink: frame %dx%d with stride %d", w, h, stride)
	}
	if len(px) < stride*(h-1)+4*w {
		return fmt.Errorf("ffsink: frame %dx%d with stride %d needs %d bytes, got %d", w, h, stride, stride*(h-1)+4*w, len(px))
	}
	return nil
}

// Stats returns what the Sink has done so far.
func (s *Sink) Stats() Stats {
	n := s.frames.Load()
	return Stats{
		Frames:        n,
		Repeated:      s.repeated.Load(),
		DroppedFrames: s.dropped.Load(),
		Duration:      time.Duration(n) * time.Second / time.Duration(s.fps),
	}
}

// Bytes returns the size of what has been written so far: the hidden file mediafile writes beside Path while the Sink is open, and the file at Path once Close has moved it there. It returns 0 when neither is found.
func (s *Sink) Bytes() int64 { return writtenBytes(s.path) }

// writtenBytes is the size of path, or while it does not exist yet, of the temporary file mediafile writes beside it, named ".<base>.*.part" (mediafile/video.go createTemp).
func writtenBytes(path string) int64 {
	if fi, err := os.Stat(path); err == nil {
		return fi.Size()
	}
	parts, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "."+globEscape(filepath.Base(path))+".*.part"))
	var n int64
	for _, p := range parts {
		if fi, err := os.Stat(p); err == nil {
			n += fi.Size()
		}
	}
	return n
}

// globEscape escapes the characters filepath.Match treats specially outside a class, so a file name matches only itself.
func globEscape(name string) string {
	out := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c != '*' && c != '?' && c != '[' && c != '\\':
			out = append(out, c)
		case filepath.Separator == '\\':
			// Windows patterns have no escape character, and '\\' is never in a base name there, so a special character becomes a class of itself.
			out = append(out, '[', c, ']')
		default:
			out = append(out, '\\', c)
		}
	}
	return string(out)
}

// Close writes the frames still queued, shows the last one until now, finishes the file and moves it to Path. It fails, leaving no file, when no frame was pushed or none was written before encoding failed. When encoding failed after frames were written, it finishes the file with them and returns the failure all the same; the file is at Path unless the encoder could not finish it, which the error then includes.
func (s *Sink) Close() (Stats, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return s.Stats(), ErrClosed
	}
	s.closed = true
	started := s.started
	if started {
		// The capture clock and the wall clock advance together, so the time since the first frame was pushed is how long after it the recording ends.
		s.endTick = tickOf(now().Sub(s.wall0), s.fps)
	}
	close(s.queue)
	s.mu.Unlock()
	<-s.done
	if !started {
		s.enc.Abort()
		return s.Stats(), errors.New("ffsink: no frame was captured")
	}
	if err := s.failure(); err != nil {
		if s.frames.Load() == 0 {
			s.enc.Abort()
			return s.Stats(), err
		}
		// What was written before the failure is worth keeping, as after a GPU reset: ClosePartial drains the encoder, writes the trailer and keeps the file, and removes it only when no frame reached it or the trailer cannot be written, which it reports.
		if cerr := s.enc.ClosePartial(); cerr != nil {
			return s.Stats(), errors.Join(err, cerr)
		}
		return s.Stats(), err
	}
	return s.Stats(), s.enc.Close()
}

// Abort stops writing and removes the unfinished file.
func (s *Sink) Abort() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrClosed
	}
	s.closed = true
	s.aborting.Store(true)
	close(s.queue)
	s.mu.Unlock()
	<-s.done
	return s.enc.Abort()
}

func (s *Sink) failure() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.err
}

func (s *Sink) fail(err error) {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if s.err == nil {
		s.err = fmt.Errorf("ffsink: encode: %w", err)
	}
}

// run is the encoder goroutine: it holds the latest frame until the next one shows when it ends, then writes it once for each tick it covered.
func (s *Sink) run() {
	defer close(s.done)
	var p pacer
	var held *image.RGBA
	for j := range s.queue {
		n := p.add(j.tick)
		if held != nil {
			s.write(held, n)
			s.free <- held
		}
		held = j.img
	}
	if held != nil {
		s.write(held, p.finish(s.endTick))
		s.free <- held
	}
}

// write encodes img n times, unless the Sink is aborting or encoding already failed.
func (s *Sink) write(img *image.RGBA, n int64) {
	for i := range n {
		if s.aborting.Load() || s.failure() != nil {
			return
		}
		if err := s.enc.WriteVideo(img); err != nil {
			s.fail(err)
			return
		}
		s.frames.Add(1)
		if i > 0 {
			s.repeated.Add(1)
		}
	}
}

// tickOf is the index of the frame interval d after the first frame falls in, at fps frames a second.
func tickOf(d time.Duration, fps int) int64 {
	if d <= 0 {
		return 0
	}
	return int64(d / (time.Second / time.Duration(fps)))
}

// pacer turns the ticks frames were captured in into how many times each is written. The frame held since tick k shows until the next frame's tick, so it is written once per tick in between; a frame in the same tick as the one held replaces it.
type pacer struct {
	held bool
	tick int64 // the held frame's tick
}

// add takes the next frame's tick and returns how many times to write the frame held before it, which it replaces: 0 when the two share a tick, so the earlier is dropped, and otherwise the ticks between them.
func (p *pacer) add(tick int64) int64 {
	if !p.held {
		p.held, p.tick = true, tick
		return 0
	}
	if tick <= p.tick {
		// Captures that arrive out of order or within one tick: the newer frame stands for the tick.
		return 0
	}
	n := tick - p.tick
	p.tick = tick
	return n
}

// finish returns how many times to write the last frame when the recording ends in tick end: through end, and at least once.
func (p *pacer) finish(end int64) int64 {
	if !p.held {
		return 0
	}
	return max(end-p.tick+1, 1)
}

// convert writes a frame of w×h pixels into dst as RGBA: directly when the sizes match, and otherwise scaled to fit inside dst, centered on black, through scratch, which it returns for the next call.
func convert(dst, scratch *image.RGBA, px []byte, w, h, stride int, format PixFmt) *image.RGBA {
	db := dst.Bounds()
	if w == db.Dx() && h == db.Dy() {
		swizzle(dst.Pix, dst.Stride, px, stride, w, h, format)
		return scratch
	}
	if scratch == nil || scratch.Rect.Dx() != w || scratch.Rect.Dy() != h {
		scratch = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	swizzle(scratch.Pix, scratch.Stride, px, stride, w, h, format)
	clear(dst.Pix)
	draw.ApproxBiLinear.Scale(dst, fit(w, h, db.Dx(), db.Dy()), scratch, scratch.Bounds(), draw.Src, nil)
	return scratch
}

// swizzle copies h rows of w pixels from src, in format, to dst as RGBA.
func swizzle(dst []byte, dstStride int, src []byte, srcStride, w, h int, format PixFmt) {
	for y := range h {
		d := dst[y*dstStride : y*dstStride+4*w]
		s := src[y*srcStride : y*srcStride+4*w]
		switch format {
		case RGBA:
			copy(d, s)
		case RGBX:
			for i := 0; i < len(d); i += 4 {
				d[i], d[i+1], d[i+2], d[i+3] = s[i], s[i+1], s[i+2], 0xff
			}
		case BGRA, BGRX:
			var alpha uint32
			if format == BGRX {
				alpha = 0xff000000
			}
			for i := 0; i < len(d); i += 4 {
				v := binary.LittleEndian.Uint32(s[i:])
				// Swap the first and third bytes: B,G,R,A in memory is A<<24|R<<16|G<<8|B as a little-endian word.
				v = v&0xff00ff00 | v>>16&0xff | v&0xff<<16 | alpha
				binary.LittleEndian.PutUint32(d[i:], v)
			}
		}
	}
}

// fit is the largest rectangle with the aspect ratio of w×h that fits inside dw×dh, centered.
func fit(w, h, dw, dh int) image.Rectangle {
	// Compare w/h with dw/dh without dividing.
	fw, fh := dw, dh
	if w*dh > dw*h {
		fh = max(1, (dw*h+w/2)/w)
	} else {
		fw = max(1, (dh*w+h/2)/h)
	}
	x, y := (dw-fw)/2, (dh-fh)/2
	return image.Rect(x, y, x+fw, y+fh)
}

var codecs struct {
	once sync.Once
	list []Codec
}

// Codecs lists the codecs an encoder opens for on this machine, H264 first; the first call probes them by opening each at 640×360 in the temporary directory and blocks while it does, later calls return the same answer.
func Codecs() []Codec {
	codecs.once.Do(func() { codecs.list = probe(os.TempDir()) })
	return codecs.list
}

// probe opens each codec's encoder for a file in dir and aborts it.
func probe(dir string) []Codec {
	var out []Codec
	for _, c := range []Codec{H264, HEVC} {
		enc, err := openEncoder(filepath.Join(dir, fmt.Sprintf("reel-probe-%d-%s.mp4", os.Getpid(), c)), c, 640, 360, 30, 0)
		if err != nil {
			continue
		}
		enc.Abort()
		out = append(out, c)
	}
	return out
}
