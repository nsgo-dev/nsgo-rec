package media

import (
	"testing"
	"time"
)

func TestRange(t *testing.T) {
	const d = 10 * time.Second
	for _, c := range []struct {
		r     Range
		whole bool
		clamp Range
	}{
		{Range{}, true, Range{0, d}},
		{Range{0, d}, true, Range{0, d}},
		{Range{0, 2 * d}, true, Range{0, d}},
		{Range{time.Second, 0}, false, Range{time.Second, d}},
		{Range{0, 4 * time.Second}, false, Range{0, 4 * time.Second}},
		{Range{-time.Second, 3 * time.Second}, false, Range{0, 3 * time.Second}},
		{Range{12 * time.Second, 0}, false, Range{d, d}},
	} {
		if got := c.r.Whole(d); got != c.whole {
			t.Errorf("%v.Whole = %v, want %v", c.r, got, c.whole)
		}
		if got := c.r.Clamp(d); got != c.clamp {
			t.Errorf("%v.Clamp = %v, want %v", c.r, got, c.clamp)
		}
		if got, want := c.r.Duration(d), c.clamp.End-c.clamp.Start; got != want {
			t.Errorf("%v.Duration = %v, want %v", c.r, got, want)
		}
	}
}
