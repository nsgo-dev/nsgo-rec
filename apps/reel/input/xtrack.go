package input

import (
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/x11"
)

// The X11 monitor's event logic, pure Go so that it is tested on every platform; monitor_linux.go feeds it.

// doubleClick is how close in time and pixels a press must follow the previous one of the same button to count as its next click.
const (
	doubleClickTime = 500 * time.Millisecond
	doubleClickDist = 4
)

// tracker turns raw XInput events into Raw ones: buttons 1, 3 and 2 are Primary, Secondary and Other, the wheel's 4 to 7 are not clicks, motion is Drag while a button is held and Move otherwise, and a press close enough to the previous one of its button counts as its next click.
type tracker struct {
	events []Raw
	held   [3]bool
	last   [3]Raw
}

func xButton(detail int32) (uint8, bool) {
	switch detail {
	case 1:
		return Primary, true
	case 3:
		return Secondary, true
	case 2, 8, 9:
		return Other, true
	}
	return 0, false
}

func (t *tracker) add(at time.Duration, kind, detail int32, p geom.Point) {
	switch kind {
	case x11.XIRawMotion:
		e := Raw{Host: at, Kind: Move, P: p}
		for b, h := range t.held {
			if h {
				e.Kind, e.Button = Drag, uint8(b)
				break
			}
		}
		if n := len(t.events); n > 0 && t.events[n-1].P == p && (t.events[n-1].Kind == Move || t.events[n-1].Kind == Drag) {
			return
		}
		t.events = append(t.events, e)
	case x11.XIRawButtonPress:
		b, ok := xButton(detail)
		if !ok {
			return
		}
		e := Raw{Host: at, Kind: Down, Button: b, Count: 1, P: p}
		if prev := t.last[b]; prev.Count > 0 && at-prev.Host <= doubleClickTime && abs(p.X-prev.P.X) <= doubleClickDist && abs(p.Y-prev.P.Y) <= doubleClickDist {
			e.Count = prev.Count + 1
		}
		t.held[b], t.last[b] = true, e
		t.events = append(t.events, e)
	case x11.XIRawButtonRelease:
		b, ok := xButton(detail)
		if !ok || !t.held[b] {
			return
		}
		t.held[b] = false
		t.events = append(t.events, Raw{Host: at, Kind: Up, Button: b, P: p})
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
