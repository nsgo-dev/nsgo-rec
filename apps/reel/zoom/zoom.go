// Package zoom plans and plays back the zoom a recording gets where the user clicked: Plan turns clicks and zoom marks into segments, and a Camera turns segments and pointer moves into the viewport to show at each moment.
//
// Everything here is a pure function of its arguments: times are whole nanoseconds from the recording file's t=0, independent of any trim, and positions are normalized to the frame (0..1 on both axes, origin at its top-left corner). The preview and every export sample the same Camera.At, so they agree exactly within one binary.
package zoom

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
)

// Settings tune how clicks become segments and how the camera moves.
type Settings struct {
	// Scale is the zoom factor of a fully zoomed segment, 2 for twice the size.
	Scale float64
	// LeadIn is how long before a cluster's first click, or a mark, the zoom starts.
	LeadIn time.Duration
	// In and Out are the zoom-in and zoom-out ramps.
	In, Out time.Duration
	// Hold is how long the zoom stays full after a cluster's last click.
	Hold time.Duration
	// MinFull is the shortest fully zoomed span a cluster gets.
	MinFull time.Duration
	// MinRest is the shortest unzoomed gap between two segments; clusters closer than that merge.
	MinRest time.Duration
	// MarkSpan is the length of the segment a zoom mark makes, ramps included.
	MarkSpan time.Duration
	// DeadZone is the part of the view, centered, in which the pointer moves without moving the camera: 0.5 is its middle half.
	DeadZone float64
	// Omega is the stiffness of the critically damped spring the camera follows the pointer with, in radians per second.
	Omega float64
}

// Default returns the settings Reel starts with.
func Default() Settings {
	return Settings{
		Scale:    2,
		LeadIn:   600 * time.Millisecond,
		In:       600 * time.Millisecond,
		Out:      800 * time.Millisecond,
		Hold:     1500 * time.Millisecond,
		MinFull:  1000 * time.Millisecond,
		MinRest:  1000 * time.Millisecond,
		MarkSpan: 2500 * time.Millisecond,
		DeadZone: 0.5,
		Omega:    8,
	}
}

// Segment is one zoom over [Start, End): it ramps in over [Start, Start+In), stays full, and ramps out over [End-Out, End). When the segment is shorter than In+Out both ramps shrink in proportion.
type Segment struct {
	Start, End time.Duration
	// Scale is the zoom factor when full.
	Scale float64
	// Anchor is where the camera starts: the cluster's first click, the mark's pointer, or the point the user chose.
	Anchor geom.Point
	// Follow has the camera follow the pointer moves while fully zoomed; without it the camera stays on Anchor.
	Follow bool
	// Auto marks a segment Plan made from clicks; editing it in the editor clears Auto so that replanning keeps it.
	Auto bool
}

// overlaps reports whether s and o share any time.
func (s Segment) overlaps(o Segment) bool { return s.Start < o.End && o.Start < s.End }

// Click is a press of the primary button.
type Click struct {
	T time.Duration
	P geom.Point
}

// Move is a pointer position.
type Move struct {
	T time.Duration
	P geom.Point
}

// Mark is a press of the zoom-marker shortcut, with the pointer's position then.
type Mark struct {
	T time.Duration
	P geom.Point
}

// FromTrack returns a sidecar's primary clicks, its pointer positions (every move, drag, press and release) and its zoom marks, each in time order.
func FromTrack(t input.Track) (clicks []Click, moves []Move, marks []Mark) {
	for _, e := range t.Events {
		switch e.Kind {
		case input.Down:
			if e.Button == input.Primary {
				clicks = append(clicks, Click{e.T, e.P})
			}
			moves = append(moves, Move{e.T, e.P})
		case input.Move, input.Drag, input.Up:
			moves = append(moves, Move{e.T, e.P})
		case input.Mark:
			marks = append(marks, Mark{e.T, e.P})
		}
	}
	return clicks, moves, marks
}

// Plan returns the segments of a recording of duration d, sorted by Start and never overlapping.
//
// Each mark becomes a segment that is not Auto, starting LeadIn before it and MarkSpan long, anchored on its pointer, or on the frame's center when that lies outside the frame. Clicks cluster into Auto segments: each starts LeadIn before its first click and stays full for Hold after its last and for at least MinFull; segments less than MinRest apart merge, keeping the first click as Anchor. An Auto segment overlapping a mark's is dropped, as Merge drops it. Clicks and marks outside [0, d), and clicks outside the frame, are ignored; segments are clipped to [0, d]. The result does not depend on the order of clicks or marks.
func Plan(clicks []Click, marks []Mark, d time.Duration, s Settings) []Segment {
	if d <= 0 {
		return nil
	}
	var cs []Click
	for _, c := range clicks {
		if c.T >= 0 && c.T < d && inFrame(c.P) {
			cs = append(cs, c)
		}
	}
	slices.SortFunc(cs, func(a, b Click) int { return comparePoint(a.T, a.P, b.T, b.P) })
	var auto []Segment
	for _, c := range cs {
		start := c.T - s.LeadIn
		if n := len(auto); n > 0 && start-auto[n-1].End < s.MinRest {
			last := &auto[n-1]
			last.End = max(last.End, c.T+s.Hold+s.Out)
			continue
		}
		// A new cluster stays full for at least MinFull, counted from its unclipped start.
		end := max(c.T+s.Hold, start+s.In+s.MinFull) + s.Out
		auto = append(auto, Segment{Start: start, End: end, Scale: s.Scale, Anchor: c.P, Follow: true, Auto: true})
	}

	var ms []Mark
	for _, m := range marks {
		if m.T >= 0 && m.T < d {
			if !inFrame(m.P) {
				m.P = geom.Point{X: 0.5, Y: 0.5}
			}
			ms = append(ms, m)
		}
	}
	slices.SortFunc(ms, func(a, b Mark) int { return comparePoint(a.T, a.P, b.T, b.P) })
	var manual []Segment
	for _, m := range ms {
		start := m.T - s.LeadIn
		end := start + s.MarkSpan
		if n := len(manual); n > 0 && start-manual[n-1].End < s.MinRest {
			last := &manual[n-1]
			last.End = max(last.End, end)
			continue
		}
		manual = append(manual, Segment{Start: start, End: end, Scale: s.Scale, Anchor: m.P, Follow: true})
	}
	return Merge(clipAll(manual, d), clipAll(auto, d))
}

// Merge returns cur with its Auto segments replaced by those of planned that overlap none of cur's other segments, sorted by Start. Segments of planned that are not Auto are ignored: cur already holds them, or the user removed them. The editor calls it when auto-zoom is turned on, so that segments the user made or edited stay.
func Merge(cur, planned []Segment) []Segment {
	var out []Segment
	for _, s := range cur {
		if !s.Auto {
			out = append(out, s)
		}
	}
	kept := len(out)
	for _, p := range planned {
		if !p.Auto {
			continue
		}
		if !slices.ContainsFunc(out[:kept], p.overlaps) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b Segment) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End))
	})
	return out
}

// clipAll limits each segment to [0, d] and drops those left empty, as a mark segment ending before t=0 is when MarkSpan is shorter than LeadIn.
func clipAll(segs []Segment, d time.Duration) []Segment {
	out := segs[:0]
	for _, s := range segs {
		s.Start = max(s.Start, 0)
		s.End = min(s.End, d)
		if s.Start < s.End {
			out = append(out, s)
		}
	}
	return out
}

// inFrame reports whether p lies in the frame, edges included.
func inFrame(p geom.Point) bool {
	return p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1
}

// comparePoint orders by time, then position, so that sorting is total and Plan does not depend on input order.
func comparePoint(at time.Duration, ap geom.Point, bt time.Duration, bp geom.Point) int {
	return cmp.Or(cmp.Compare(at, bt), cmp.Compare(ap.X, bp.X), cmp.Compare(ap.Y, bp.Y))
}

// clampScale returns s limited to [1, maxScale], and 1 for NaN.
func clampScale(s float64) float64 {
	if !(s >= 1) {
		return 1
	}
	return math.Min(s, maxScale)
}

// maxScale is the largest zoom factor a Camera shows.
const maxScale = 16
