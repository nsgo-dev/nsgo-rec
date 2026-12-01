package zoom

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// The camera's simulation step and the spacing of the centers it keeps; At interpolates between kept centers.
const (
	simStep    = 2 * time.Millisecond
	sampleStep = 10 * time.Millisecond
	perSample  = int(sampleStep / simStep)
)

// Camera is the viewport over time for a set of segments. It is immutable once made, so At may be called from any goroutine and in any order.
type Camera struct {
	segs []track
}

// track is one segment with its ramps and the camera centers precomputed every sampleStep from Start.
type track struct {
	Segment
	in, out float64 // ramp lengths in nanoseconds, shrunk to fit
	scale   float64
	centers []geom.Point
}

// NewCamera precomputes the camera for segs over the pointer moves. Segments are taken in Start order; an empty one is dropped, and one starting inside the one before starts where that ends. Moves need not be sorted; ones with a position that is not a finite number are ignored.
func NewCamera(segs []Segment, moves []Move, s Settings) *Camera {
	sorted := slices.Clone(segs)
	slices.SortStableFunc(sorted, func(a, b Segment) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End))
	})
	ms := make([]Move, 0, len(moves))
	for _, m := range moves {
		if finite(m.P.X) && finite(m.P.Y) {
			ms = append(ms, m)
		}
	}
	slices.SortStableFunc(ms, func(a, b Move) int { return cmp.Compare(a.T, b.T) })

	c := &Camera{}
	var prevEnd time.Duration
	for i, seg := range sorted {
		if i > 0 && seg.Start < prevEnd {
			seg.Start = prevEnd
		}
		if seg.End <= seg.Start {
			continue
		}
		prevEnd = seg.End
		c.segs = append(c.segs, newTrack(seg, ms, s))
	}
	return c
}

func newTrack(seg Segment, moves []Move, s Settings) track {
	tr := track{Segment: seg, scale: clampScale(seg.Scale)}
	length := float64(seg.End - seg.Start)
	tr.in, tr.out = float64(max(s.In, 0)), float64(max(s.Out, 0))
	if sum := tr.in + tr.out; sum > length {
		f := length / sum
		tr.in, tr.out = tr.in*f, tr.out*f
	}

	// The target stays where the full view can reach: its half-width from each edge.
	half := 0.5 / tr.scale
	dead := 0.0
	if s.DeadZone > 0 {
		dead = math.Min(s.DeadZone, 1) * half
	}
	clampT := func(p geom.Point) geom.Point {
		return geom.Point{X: clampF(p.X, half, 1-half), Y: clampF(p.Y, half, 1-half)}
	}
	anchor := seg.Anchor
	if !finite(anchor.X) || !finite(anchor.Y) {
		anchor = geom.Point{X: 0.5, Y: 0.5}
	}
	target := clampT(anchor)
	pos, vel := target, geom.Point{}

	omega := s.Omega
	if !(omega > 0) {
		omega = Default().Omega
	}
	dt := simStep.Seconds()
	a := math.Exp(-omega * dt)
	step := func(x, v, to float64) (float64, float64) {
		// Exact solution of a critically damped spring over dt.
		d := x - to
		tmp := (v + omega*d) * dt
		return to + (d+tmp)*a, (v - omega*tmp) * a
	}

	// Moves before the segment do not count: the camera starts on Anchor. The target follows the pointer only while fully zoomed, over [full, freeze): during the zoom-in the pointer is still on its way to the click, and during the zoom-out the camera settles where it is.
	mi, _ := slices.BinarySearchFunc(moves, seg.Start, func(m Move, t time.Duration) int { return cmp.Compare(m.T, t) })
	full := seg.Start + time.Duration(tr.in)
	freeze := seg.End - time.Duration(tr.out)
	var ptr geom.Point
	seen := false
	n := int((seg.End-seg.Start+sampleStep-1)/sampleStep) + 1
	tr.centers = make([]geom.Point, 0, n)
	for i := 0; len(tr.centers) < n; i++ {
		t := seg.Start + time.Duration(i)*simStep
		for ; mi < len(moves) && moves[mi].T <= t; mi++ {
			ptr, seen = moves[mi].P, true
		}
		// Applying the latest position again changes nothing once the target has caught up with it, so the position the pointer reached during the zoom-in counts from the first fully zoomed step.
		if seg.Follow && seen && t >= full && t < freeze {
			p := ptr
			if p.X > target.X+dead {
				target.X = p.X - dead
			} else if p.X < target.X-dead {
				target.X = p.X + dead
			}
			if p.Y > target.Y+dead {
				target.Y = p.Y - dead
			} else if p.Y < target.Y-dead {
				target.Y = p.Y + dead
			}
			target = clampT(target)
		}
		if i%perSample == 0 {
			tr.centers = append(tr.centers, pos)
		}
		pos.X, vel.X = step(pos.X, vel.X, target.X)
		pos.Y, vel.Y = step(pos.Y, vel.Y, target.Y)
	}
	return tr
}

// At returns the viewport at file time t, normalized to the frame: a square in normalized units, so the frame's aspect is kept, inside the unit square, with a side between 1/Scale and 1. Outside every segment it is the whole frame, {0, 0, 1, 1}.
func (c *Camera) At(t time.Duration) geom.Rect {
	i, found := slices.BinarySearchFunc(c.segs, t, func(s track, t time.Duration) int {
		switch {
		case t < s.Start:
			return 1
		case t >= s.End:
			return -1
		}
		return 0
	})
	if !found {
		return geom.Rect{W: 1, H: 1}
	}
	return c.segs[i].at(t)
}

func (tr *track) at(t time.Duration) geom.Rect {
	w := 1 - (1-1/tr.scale)*tr.level(t)
	k := int((t - tr.Start) / sampleStep)
	f := float64((t-tr.Start)%sampleStep) / float64(sampleStep)
	c0 := tr.centers[k]
	c1 := tr.centers[min(k+1, len(tr.centers)-1)]
	cx := c0.X + (c1.X-c0.X)*f
	cy := c0.Y + (c1.Y-c0.Y)*f
	return geom.Rect{X: clampF(cx-w/2, 0, 1-w), Y: clampF(cy-w/2, 0, 1-w), W: w, H: w}
}

// level is how far the zoom is in at t, from 0 (none) to 1 (full), along a smootherstep on each ramp.
func (tr *track) level(t time.Duration) float64 {
	if t < tr.Start || t >= tr.End {
		return 0
	}
	from, to := float64(t-tr.Start), float64(tr.End-t)
	switch {
	case from < tr.in:
		return smootherstep(from / tr.in)
	case to <= tr.out:
		return smootherstep(to / tr.out)
	}
	return 1
}

// Active reports whether any segment shares time with [from, to); when none does, the frames there are shown whole and an export may copy them unchanged.
func (c *Camera) Active(from, to time.Duration) bool {
	for _, s := range c.segs {
		if s.Start < to && from < s.End {
			return true
		}
	}
	return false
}

func smootherstep(x float64) float64 {
	x = clampF(x, 0, 1)
	return x * x * x * (x*(x*6-15) + 10)
}

func clampF(x, lo, hi float64) float64 { return math.Max(lo, math.Min(x, hi)) }

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
