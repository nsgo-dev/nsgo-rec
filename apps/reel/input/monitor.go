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
	// Stop ends the watch and returns every event seen since Start, in order. Calling it again returns the same events.
	Stop() []Raw
}
