//go:build windows && integration

package input

import (
	"testing"
	"time"
)

// TestMonitorMark installs the real mouse hook on an interactive desktop: Stop returns a Mark taken between Start and Stop, sorted and stamped on Now's clock, and returns the same events when called again.
func TestMonitorMark(t *testing.T) {
	m, err := Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	before := m.Now()
	time.Sleep(50 * time.Millisecond)
	m.(interface{ Mark() }).Mark()
	after := m.Now()
	events := m.Stop()
	var marks int
	for i, e := range events {
		if i > 0 && e.Host < events[i-1].Host {
			t.Fatalf("events out of order: %+v", events)
		}
		if e.Kind == Mark {
			marks++
			if e.Host < before || e.Host > after {
				t.Errorf("mark at %v, outside %v..%v", e.Host, before, after)
			}
		}
	}
	if marks != 1 {
		t.Fatalf("got %d marks in %+v", marks, events)
	}
	if again := m.Stop(); len(again) != len(events) {
		t.Fatalf("second Stop returned %d events, first %d", len(again), len(events))
	}
}
