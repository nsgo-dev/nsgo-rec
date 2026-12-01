package input

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

func TestClickCounter(t *testing.T) {
	ms := time.Millisecond
	type press struct {
		t    time.Duration
		b    uint8
		p    geom.Point
		want uint8
	}
	cases := []struct {
		name    string
		presses []press
	}{
		{"single", []press{{0, Primary, geom.Point{}, 1}}},
		{"double and triple", []press{{0, Primary, geom.Point{X: 10, Y: 10}, 1}, {300 * ms, Primary, geom.Point{X: 12, Y: 9}, 2}, {600 * ms, Primary, geom.Point{X: 10, Y: 10}, 3}}},
		{"exactly at the interval", []press{{0, Primary, geom.Point{}, 1}, {500 * ms, Primary, geom.Point{}, 2}}},
		{"too slow", []press{{0, Primary, geom.Point{}, 1}, {501 * ms, Primary, geom.Point{}, 1}}},
		{"too far", []press{{0, Primary, geom.Point{}, 1}, {100 * ms, Primary, geom.Point{X: 3}, 1}}},
		{"another button", []press{{0, Primary, geom.Point{}, 1}, {100 * ms, Secondary, geom.Point{}, 1}, {200 * ms, Secondary, geom.Point{}, 2}}},
		{"time going back", []press{{time.Second, Primary, geom.Point{}, 1}, {0, Primary, geom.Point{}, 1}}},
	}
	for _, c := range cases {
		cc := clickCounter{interval: 500 * ms, slopX: 2, slopY: 2}
		for i, p := range c.presses {
			if got := cc.press(p.t, p.b, p.p); got != p.want {
				t.Errorf("%s: press %d count = %d, want %d", c.name, i, got, p.want)
			}
		}
	}
	var zero clickCounter
	zero.press(0, Primary, geom.Point{})
	if got := zero.press(0, Primary, geom.Point{}); got != 2 {
		// The zero value's interval and slop are 0, so only a press at the same time and place continues.
		t.Errorf("zero value second press at the same instant = %d, want 2", got)
	}
}
