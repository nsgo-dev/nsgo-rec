//go:build windows || linux

package recorder

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/ffsink"
)

// The Windows and Linux recorders write their MP4 through ffsink, FFmpeg by way of nsgo-media. ffsink does not import this package, so the recorder registers it here itself and the app needs no extra import; tests register their own Encoder over it.
func init() { RegisterEncoder(ffsinkEncoder{}) }

// ffsinkEncoder is the Encoder on ffsink.
type ffsinkEncoder struct{}

// Codecs lists what ffsink.Codecs found: the first call probes the encoders and blocks while it does.
func (ffsinkEncoder) Codecs() []Codec {
	var out []Codec
	for _, c := range ffsink.Codecs() {
		out = append(out, Codec(c))
	}
	return out
}

func (ffsinkEncoder) Open(cfg EncoderConfig) (FrameWriter, error) {
	s, err := ffsink.Open(ffsink.Config{Path: cfg.Path, Codec: ffsink.Codec(cfg.Codec), W: cfg.W, H: cfg.H, FPS: cfg.FPS})
	if err != nil {
		return nil, fmt.Errorf("recorder: %w", err)
	}
	return &ffsinkWriter{s: s}, nil
}

// ffsinkWriter is a FrameWriter on one ffsink.Sink. It keeps the first error Push met and returns it for every later frame, which it drops; Close still finishes the file with the frames written before it, which ffsink does where the encoder can.
type ffsinkWriter struct {
	s   *ffsink.Sink
	err error
}

func (w *ffsinkWriter) Push(f Frame) error {
	if w.err != nil {
		return w.err
	}
	var format ffsink.PixFmt
	switch f.Format {
	case PixelBGRA:
		format = ffsink.BGRA
	case PixelBGRX:
		format = ffsink.BGRX
	case PixelRGBA:
		format = ffsink.RGBA
	case PixelRGBX:
		format = ffsink.RGBX
	default:
		w.err = fmt.Errorf("recorder: the encoder takes no %v frames", f.Format)
		return w.err
	}
	if err := w.s.Push(f.Pix, f.W, f.H, f.Stride, format, f.T); err != nil {
		w.err = fmt.Errorf("recorder: %w", err)
	}
	return w.err
}

func (w *ffsinkWriter) Bytes() int64 { return w.s.Bytes() }

func (w *ffsinkWriter) Close() error {
	_, err := w.s.Close()
	if err != nil {
		err = fmt.Errorf("recorder: %w", err)
	}
	if w.err != nil {
		return errors.Join(w.err, err)
	}
	return err
}

func (w *ffsinkWriter) Abort() error { return w.s.Abort() }
