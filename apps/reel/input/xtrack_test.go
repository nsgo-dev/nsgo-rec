package input

import (
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/x11"
)

func TestTracker(t *testing.T) {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	p := func(x, y float64) geom.Point { return geom.Point{X: x, Y: y} }
	var tr tracker
	tr.add(ms(0), x11.XIRawMotion, 0, p(10, 10))
	tr.add(ms(1), x11.XIRawMotion, 0, p(10, 10)) // no movement: dropped
	tr.add(ms(5), x11.XIRawButtonPress, 1, p(10, 10))
	tr.add(ms(9), x11.XIRawMotion, 0, p(12, 10))
	tr.add(ms(20), x11.XIRawButtonRelease, 1, p(12, 10))
	tr.add(ms(300), x11.XIRawButtonPress, 1, p(13, 11)) // second click of a double click
	tr.add(ms(310), x11.XIRawButtonRelease, 1, p(13, 11))
	tr.add(ms(400), x11.XIRawButtonPress, 4, p(13, 11)) // wheel: not a click
	tr.add(ms(401), x11.XIRawButtonRelease, 4, p(13, 11))
	tr.add(ms(500), x11.XIRawButtonPress, 3, p(13, 11))
	tr.add(ms(510), x11.XIRawButtonRelease, 3, p(13, 11))
	tr.add(ms(1000), x11.XIRawButtonPress, 1, p(13, 11))   // too late for a double click
	tr.add(ms(1100), x11.XIRawButtonRelease, 2, p(13, 11)) // release of a button never pressed
	want := []Raw{
		{Host: ms(0), Kind: Move, P: p(10, 10)},
		{Host: ms(5), Kind: Down, Button: Primary, Count: 1, P: p(10, 10)},
		{Host: ms(9), Kind: Drag, Button: Primary, P: p(12, 10)},
		{Host: ms(20), Kind: Up, Button: Primary, P: p(12, 10)},
		{Host: ms(300), Kind: Down, Button: Primary, Count: 2, P: p(13, 11)},
		{Host: ms(310), Kind: Up, Button: Primary, P: p(13, 11)},
		{Host: ms(500), Kind: Down, Button: Secondary, Count: 1, P: p(13, 11)},
		{Host: ms(510), Kind: Up, Button: Secondary, P: p(13, 11)},
		{Host: ms(1000), Kind: Down, Button: Primary, Count: 1, P: p(13, 11)},
	}
	if !reflect.DeepEqual(tr.events, want) {
		t.Fatalf("events =\n%+v\nwant\n%+v", tr.events, want)
	}
}

func TestTrackerDoubleClickDistance(t *testing.T) {
	var tr tracker
	tr.add(0, x11.XIRawButtonPress, 1, geom.Point{X: 0, Y: 0})
	tr.add(time.Millisecond, x11.XIRawButtonRelease, 1, geom.Point{X: 0, Y: 0})
	tr.add(100*time.Millisecond, x11.XIRawButtonPress, 1, geom.Point{X: 5, Y: 0})
	if got := tr.events[2].Count; got != 1 {
		t.Fatalf("a press 5 pixels away counts as click %d, want 1", got)
	}
}
