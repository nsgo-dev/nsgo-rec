//go:build linux && integration

package input

import (
	"testing"
	"time"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/x11"
)

// TestMonitorX11 drives the pointer of a real X server (Xvfb in CI, see .github/workflows/ci.yml) with XTest and checks that the monitor sees the move and the click where they happened, and that a zoom mark lands where the pointer is.
func TestMonitorX11(t *testing.T) {
	if !Supported() {
		t.Skip("not an X11 session with XInput 2")
	}
	h, err := purego.Dlopen("libXtst.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Skip("libXtst.so.6 is not installed")
	}
	var motion func(d uintptr, screen, x, y int32, delay uint64) int32
	var button func(d uintptr, button uint32, press int32, delay uint64) int32
	purego.RegisterLibFunc(&motion, h, "XTestFakeMotionEvent")
	purego.RegisterLibFunc(&button, h, "XTestFakeButtonEvent")
	d, err := x11.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	m, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	before := m.Now()
	motion(d.D, -1, 50, 60, 0)
	d.Err()
	time.Sleep(50 * time.Millisecond)
	motion(d.D, -1, 100, 120, 0)
	button(d.D, 1, 1, 0)
	button(d.D, 1, 0, 0)
	d.Err()
	time.Sleep(200 * time.Millisecond)
	m.Mark()
	events := m.Stop()
	m.Mark()
	if again := m.Stop(); len(again) != len(events) {
		t.Fatalf("a second Stop, after a Mark, returned %d events, the first %d", len(again), len(events))
	}

	var down, up, move, mark bool
	for i, e := range events {
		if e.Host < before || e.Host > m.Now() {
			t.Errorf("event %+v is outside the watch, which ran from %v", e, before)
		}
		if i > 0 && e.Host < events[i-1].Host {
			t.Errorf("event %d %+v is earlier than the one before it", i, e)
		}
		switch {
		case e.Kind == Move && e.P.X == 100 && e.P.Y == 120:
			move = true
		case e.Kind == Down && e.Button == Primary && e.Count == 1 && e.P.X == 100 && e.P.Y == 120:
			down = true
		case e.Kind == Up && e.Button == Primary:
			up = true
		case e.Kind == Mark && e.P.X == 100 && e.P.Y == 120:
			mark = true
		}
	}
	if !move || !down || !up || !mark {
		t.Fatalf("events %+v: move %v, down %v, up %v, mark %v", events, move, down, up, mark)
	}
}
