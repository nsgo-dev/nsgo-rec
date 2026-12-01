package recorderfake

import (
	"context"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
)

func TestCaps(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  *recorder.Caps
		want recorder.Caps
	}{
		{"default is macOS", nil, recorder.Caps{ListWindows: true, ShowClicks: true, ExcludesSelf: true, VFR: true}},
		{"macOS", &CapsMac, CapsMac},
		{"Windows", &CapsWindows, recorder.Caps{ListWindows: true, ShowClicks: true, ExcludesSelf: true}},
		{"X11", &CapsX11, recorder.Caps{ListWindows: true, ShowClicks: true}},
		{"Wayland", &CapsWayland, recorder.Caps{PickWindow: true, PickDisplay: true, Still: true}},
		{"nothing", &recorder.Caps{}, recorder.Caps{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &Recorder{Capabilities: tc.set}
			if got := r.Caps(); got != tc.want {
				t.Fatalf("Caps() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestStill(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src.SetRGBA(1, 0, color.RGBA{R: 255, A: 255})
	ctx := context.Background()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	boom := errors.New("boom")

	for _, tc := range []struct {
		name    string
		r       *Recorder
		ctx     context.Context
		wantErr error
	}{
		{"without the capability", &Recorder{StillImage: src}, ctx, errors.ErrUnsupported},
		{"with the capability", &Recorder{Capabilities: &CapsWayland, StillImage: src}, ctx, nil},
		{"failing", &Recorder{Capabilities: &CapsWayland, StillImage: src, Err: boom}, ctx, boom},
		{"canceled", &Recorder{Capabilities: &CapsWayland, StillImage: src}, canceled, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := tc.r.Still(tc.ctx, "1")
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Still error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if img.Bounds() != src.Bounds() || img.RGBAAt(1, 0) != src.RGBAAt(1, 0) {
				t.Fatalf("Still returned %v %v, want a copy of StillImage", img.Bounds(), img.RGBAAt(1, 0))
			}
			img.Pix[0] = 9
			if src.Pix[0] == 9 {
				t.Fatal("Still shares StillImage's pixels")
			}
		})
	}
}
