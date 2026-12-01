//go:build darwin

package input

import (
	"testing"
)

// TestMonitorMarks checks what a test can drive without a run loop: the global monitor itself is installed on the main thread, which only runs in the app or an -target test, but marks, the clock and Stop do not need it.
func TestMonitorMarks(t *testing.T) {
	if !Supported() {
		t.Fatal("macOS has a monitor")
	}
	m, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	before := m.Now()
	m.Mark()
	after := m.Now()
	if before <= 0 || after < before {
		t.Fatalf("clock read %v then %v", before, after)
	}
	got := m.Stop()
	if len(got) != 1 || got[0].Kind != Mark || got[0].Host < before || got[0].Host > after {
		t.Fatalf("Stop = %+v, want one mark between %v and %v", got, before, after)
	}
	m.Mark()
	// A mark after Stop is ignored and Stop returns the same events; P is compared by Host alone, as an unread position is NaN.
	if again := m.Stop(); len(again) != 1 || again[0].Host != got[0].Host || again[0].Kind != Mark {
		t.Fatalf("a second Stop returned %+v, want %+v", again, got)
	}
}

func TestButton(t *testing.T) {
	for n, want := range map[int]uint8{0: Primary, 1: Secondary, 2: Other, 5: Other} {
		if got := button(n); got != want {
			t.Errorf("button(%d) = %d, want %d", n, got, want)
		}
	}
}
