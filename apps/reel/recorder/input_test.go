package recorder_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/fakes/recorderfake"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
)

func TestCapsInput(t *testing.T) {
	if got, want := recorder.New().Caps().Input, input.Supported(); got != want {
		t.Errorf("the platform recorder reports Caps.Input %v, while input.Supported is %v", got, want)
	}
	r := &recorderfake.Recorder{}
	if r.Caps().Input {
		t.Error("a fake without Input reports pointer capture")
	}
	r.Input = &input.Track{}
	if !r.Caps().Input {
		t.Error("a fake with Input does not report pointer capture")
	}
	wayland := recorderfake.CapsWayland
	r.Capabilities = &wayland
	if c := r.Caps(); !c.Input || !c.PickWindow {
		t.Errorf("a fake with Input and Wayland's Capabilities reports %+v, want Wayland's with Input", c)
	}
}

func TestFakeSidecar(t *testing.T) {
	tr := input.Track{Platform: "test", Align: input.AlignFirstFrame, HostDuration: 3 * time.Second, Events: []input.Event{
		{T: time.Second, Kind: input.Down, P: geom.Point{X: 0.4, Y: 0.6}},
		{T: 2 * time.Second, Kind: input.Mark, P: geom.Point{X: 0.5, Y: 0.5}},
	}}
	r := &recorderfake.Recorder{Input: &tr}
	dir := t.TempDir()
	start := func(name string, withInput bool) (recorder.Session, string) {
		out := filepath.Join(dir, name)
		s, err := r.Start(context.Background(), recorder.Target{}, recorder.Options{OutPath: out, Input: withInput})
		if err != nil {
			t.Fatal(err)
		}
		return s, out
	}

	s, out := start("a.mp4", true)
	if _, err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	got, err := input.Load(input.Path(out))
	if err != nil {
		t.Fatal(err)
	}
	tr.Version = input.Version
	if !reflect.DeepEqual(got, tr) {
		t.Fatalf("sidecar = %+v, want %+v", got, tr)
	}

	s, out = start("b.mp4", false)
	if _, err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(input.Path(out)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a recording without Options.Input has a sidecar: %v", err)
	}

	s, out = start("c.mp4", true)
	if err := os.WriteFile(input.Path(out), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(input.Path(out)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Cancel left the sidecar: %v", err)
	}
}
