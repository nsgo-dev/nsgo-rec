package input

import (
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// Raw is an event as the system reports it: Host on the platform's clock, Monitor.Now's, and P in global desktop coordinates (points on macOS, physical pixels on Windows, root window pixels on X11). The recorder turns Raw events into a Track, as only it knows when the movie's t=0 was and what part of the desktop was captured.
type Raw struct {
	Host   time.Duration
	Kind   Kind
	Button uint8
	Count  uint8
	P      geom.Point
}

// Monitor watches the pointer system-wide from Start until Stop.
type Monitor interface {
	// Now returns the time on the clock Raw.Host uses.
	Now() time.Duration
	// Mark records a zoom mark, a Raw of Kind Mark, at the pointer's position and the time now. A position the system cannot read is NaN on both axes, which the recorder places outside the frame. It does not block, and does nothing after Stop.
	Mark()
	// Stop ends the watch and returns every event seen since Start, marks included, sorted by Host. Calling it again returns the same events.
	Stop() []Raw
}
