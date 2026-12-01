package input

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// clickCounter numbers presses the way a system's double-click setting does, for a platform whose events carry no click count: a press of the same button within interval of the previous press, and within slop of where it was on each axis, continues its count; any other starts again at 1. Its zero value continues a count only for a press at the same instant and place.
type clickCounter struct {
	interval     time.Duration
	slopX, slopY float64

	last    time.Duration
	lastP   geom.Point
	lastB   uint8
	n       uint8
	pressed bool
}

// press returns the click count of a press of button b at p at time t.
func (c *clickCounter) press(t time.Duration, b uint8, p geom.Point) uint8 {
	if c.pressed && b == c.lastB && t >= c.last && t-c.last <= c.interval &&
		math.Abs(p.X-c.lastP.X) <= c.slopX && math.Abs(p.Y-c.lastP.Y) <= c.slopY && c.n < math.MaxUint8 {
		c.n++
	} else {
		c.n = 1
	}
	c.last, c.lastP, c.lastB, c.pressed = t, p, b, true
	return c.n
}
