package input

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

func TestAppendMoveCoalescesWithinABucket(t *testing.T) {
	var events []Raw
	// A 1000 Hz mouse moving for one second.
	for i := range 1000 {
		events = appendMove(events, Raw{Host: time.Duration(i) * time.Millisecond, Kind: Move, P: geom.Point{X: float64(i)}})
	}
	if n, most := len(events), int(time.Second/moveBucket)+1; n > most {
		t.Fatalf("%d moves kept from 1000 in a second, want at most %d", n, most)
	}
	// Each bucket keeps its last move, so the newest position is never lost.
	if last := events[len(events)-1]; last.P.X != 999 {
		t.Fatalf("last move at %v, want the newest, 999", last.P.X)
	}
	for i := 1; i < len(events); i++ {
		if events[i].Host/moveBucket == events[i-1].Host/moveBucket {
			t.Fatalf("moves %d and %d share a bucket: %v and %v", i-1, i, events[i-1].Host, events[i].Host)
		}
	}
}

func TestAppendMoveKeepsEveryOtherEvent(t *testing.T) {
	ms := time.Millisecond
	in := []Raw{
		{Host: 0, Kind: Move},
		{Host: 1 * ms, Kind: Down, Button: Primary, Count: 1},
		{Host: 2 * ms, Kind: Drag, Button: Primary, P: geom.Point{X: 1}},
		{Host: 3 * ms, Kind: Drag, Button: Primary, P: geom.Point{X: 2}},
		{Host: 4 * ms, Kind: Drag, Button: Secondary, P: geom.Point{X: 3}},
		{Host: 5 * ms, Kind: Up, Button: Primary},
		{Host: 5 * ms, Kind: Mark},
		{Host: 6 * ms, Kind: Move, P: geom.Point{X: 4}},
		{Host: 7 * ms, Kind: Move, P: geom.Point{X: 5}},
	}
	var got []Raw
	for _, r := range in {
		got = appendMove(got, r)
	}
	// The two primary drags merge into the later one, as do the two moves after the mark; downs, ups, marks and a drag of another button stay.
	want := []Raw{in[0], in[1], in[3], in[4], in[5], in[6], in[8]}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
