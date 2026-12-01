//go:build windows

package recorder

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// useEncoder registers e for the rest of the test and the one registered before it afterwards.
func useEncoder(t *testing.T, e Encoder) {
	t.Helper()
	encoders.mu.Lock()
	prev := encoders.e
	encoders.e = e
	encoders.mu.Unlock()
	t.Cleanup(func() { RegisterEncoder(prev) })
}

// The Windows recorder writes through ffsink without the app importing anything for it.
func TestFFsinkEncoderRegistered(t *testing.T) {
	enc, err := registeredEncoder()
	if err != nil {
		t.Fatalf("registeredEncoder: %v", err)
	}
	if _, ok := enc.(ffsinkEncoder); !ok {
		t.Fatalf("registered encoder is %T, want ffsinkEncoder", enc)
	}
}

// Without a registered encoder the Windows recorder still lists windows but cannot list codecs or start, and says why.
func TestWindowsWithoutEncoder(t *testing.T) {
	useEncoder(t, nil)
	r := New()
	ctx := context.Background()
	if _, err := r.Windows(ctx); err != nil {
		t.Errorf("Windows: %v", err)
	}
	if _, err := r.Codecs(ctx); !errors.Is(err, ErrNoEncoder) || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Codecs error = %v, want ErrNoEncoder and errors.ErrUnsupported", err)
	}
	o := Options{FPS: 30, Codec: CodecH264, OutPath: filepath.Join(t.TempDir(), "a.mp4")}
	if _, err := r.Start(ctx, Target{Kind: TargetDisplay, DisplayID: `\\.\DISPLAY1`}, o); !errors.Is(err, ErrNoEncoder) {
		t.Errorf("Start error = %v, want ErrNoEncoder", err)
	}
}

func TestValidateWin(t *testing.T) {
	h264 := []Codec{CodecH264}
	ok := Options{FPS: 30, Codec: CodecH264, OutPath: "a.mp4"}
	display := Target{Kind: TargetDisplay, DisplayID: `\\.\DISPLAY1`}
	cases := []struct {
		name string
		t    Target
		o    Options
		ok   bool
	}{
		{"display", display, ok, true},
		{"window", Target{Kind: TargetWindow, WindowID: 42}, ok, true},
		{"region", Target{Kind: TargetRegion, DisplayID: "d", Rect: geom.Rect{W: 10, H: 10}, Scale: 1.5}, ok, true},
		{"region without scale", Target{Kind: TargetRegion, DisplayID: "d", Rect: geom.Rect{W: 10, H: 10}}, ok, false},
		{"empty region", Target{Kind: TargetRegion, DisplayID: "d", Scale: 1}, ok, false},
		{"display without ID", Target{Kind: TargetDisplay}, ok, false},
		{"window without ID", Target{Kind: TargetWindow}, ok, false},
		{"HEVC not offered", display, Options{FPS: 30, Codec: CodecHEVC, OutPath: "a.mp4"}, false},
		{"frame rate 0", display, Options{Codec: CodecH264, OutPath: "a.mp4"}, false},
		{"frame rate 240", display, Options{FPS: 240, Codec: CodecH264, OutPath: "a.mp4"}, false},
		{"audio", display, Options{FPS: 30, Codec: CodecH264, OutPath: "a.mp4", Microphone: true}, false},
		{"no path", display, Options{FPS: 30, Codec: CodecH264}, false},
	}
	for _, c := range cases {
		if err := validateWin(c.t, c.o, h264); (err == nil) != c.ok {
			t.Errorf("%s: validateWin = %v, want ok %v", c.name, err, c.ok)
		}
	}
}
