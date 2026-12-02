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
			img, picked, err := tc.r.Still(tc.ctx, "1", nil)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Still error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if picked != "1" {
				t.Fatalf("Still picked %q without StillPick, want the hint", picked)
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

func TestStillPick(t *testing.T) {
	displays := []recorder.Display{{ID: "1"}, {ID: "2"}}
	var gotHint string
	var gotDisplays []recorder.Display
	r := &Recorder{Capabilities: &CapsWayland, StillImage: image.NewRGBA(image.Rect(0, 0, 1, 1)), StillPick: func(hint string, d []recorder.Display) string {
		gotHint, gotDisplays = hint, d
		return "2"
	}}
	_, picked, err := r.Still(context.Background(), "1", displays)
	if err != nil || picked != "2" {
		t.Fatalf("Still = %q, %v; want the display StillPick chose", picked, err)
	}
	if gotHint != "1" || len(gotDisplays) != 2 || gotDisplays[1].ID != "2" {
		t.Fatalf("StillPick was given %q and %+v", gotHint, gotDisplays)
	}
}
