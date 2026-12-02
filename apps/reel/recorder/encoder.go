package recorder

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// This file is the contract between a recorder that captures raw frames itself (Windows Graphics Capture, PipeWire, X11) and the encoder that writes them to an MP4. The encoder is registered with RegisterEncoder, which lets tests put one of their own in its place, and the platform recorders look it up when they start; on Windows and Linux, encoder_ffsink.go registers internal/ffsink. macOS records through SCRecordingOutput and never uses it.

// PixelFormat is the byte order of a raw frame's four bytes per pixel.
type PixelFormat int

const (
	// PixelBGRA is blue, green, red, alpha: DXGI_FORMAT_B8G8R8A8_UNORM, PipeWire's SPA_VIDEO_FORMAT_BGRA.
	PixelBGRA PixelFormat = iota
	// PixelBGRX is PixelBGRA whose fourth byte is undefined: SPA_VIDEO_FORMAT_BGRx, an X11 ZPixmap at depth 24.
	PixelBGRX
	// PixelRGBA is red, green, blue, alpha.
	PixelRGBA
	// PixelRGBX is PixelRGBA whose fourth byte is undefined.
	PixelRGBX
)

// String returns the format's name, as "BGRA".
func (f PixelFormat) String() string {
	switch f {
	case PixelBGRA:
		return "BGRA"
	case PixelBGRX:
		return "BGRX"
	case PixelRGBA:
		return "RGBA"
	case PixelRGBX:
		return "RGBX"
	}
	return fmt.Sprintf("PixelFormat(%d)", int(f))
}

// Frame is one captured picture handed to a FrameWriter. Pix is only valid during FrameWriter.Push, which copies what it keeps.
type Frame struct {
	// Pix holds H rows of W pixels each, Stride bytes apart.
	Pix    []byte
	W, H   int
	Stride int
	Format PixelFormat
	// T is when the picture was on screen, on the capture's monotonic clock; only differences between frames matter.
	T time.Duration
}

// EncoderConfig says what file a FrameWriter writes.
type EncoderConfig struct {
	// Path is the MP4 to write, Options.OutPath; it does not exist yet.
	Path string
	// Codec is Options.Codec, one the Encoder lists.
	Codec Codec
	// W and H are the movie's size in pixels, even and at least 2. A frame of another size is scaled to fit it, keeping its aspect, and centered on black.
	W, H int
	// FPS is the movie's constant frame rate, Options.FPS.
	FPS int
}

// FrameWriter encodes the frames of one recording. One goroutine calls its methods, one at a time.
type FrameWriter interface {
	// Push adds a frame. A writer of constant frame rate places it at the tick its T falls on, counted from the first frame's T, repeating the previous frame over ticks no frame reached and keeping the last of frames that share a tick. It returns an error once the writer cannot encode, as after a GPU reset or with the disk full, and the same error for every later frame, which it drops; the recorder then ends the recording instead of capturing on for nothing.
	Push(f Frame) error
	// Bytes is the size of what has been written so far, an estimate while recording.
	Bytes() int64
	// Close finishes the file at EncoderConfig.Path and reports any error since the first Push. After a Push error it still finishes the file with the frames written before it where the encoder can, returning that error all the same; the file exists exactly when it could.
	Close() error
	// Abort stops and deletes what was written.
	Abort() error
}

// Encoder opens FrameWriters.
type Encoder interface {
	// Codecs lists the codecs this machine can encode, CodecH264 first; Recorder.Codecs returns it.
	Codecs() []Codec
	// Open creates the file cfg names and returns its writer.
	Open(cfg EncoderConfig) (FrameWriter, error)
}

// ErrNoEncoder is returned, wrapped with errors.ErrUnsupported, by a recorder that captures raw frames when no Encoder was registered.
var ErrNoEncoder = errors.New("recorder: no video encoder is registered")

var encoders struct {
	mu sync.Mutex
	e  Encoder
}

// RegisterEncoder makes e the Encoder that recorders capturing raw frames write with; the last one registered wins.
func RegisterEncoder(e Encoder) {
	encoders.mu.Lock()
	encoders.e = e
	encoders.mu.Unlock()
}

// registeredEncoder returns the registered Encoder, or an error wrapping both ErrNoEncoder and errors.ErrUnsupported.
func registeredEncoder() (Encoder, error) {
	encoders.mu.Lock()
	defer encoders.mu.Unlock()
	if encoders.e == nil {
		return nil, fmt.Errorf("%w: %w", ErrNoEncoder, errors.ErrUnsupported)
	}
	return encoders.e, nil
}
