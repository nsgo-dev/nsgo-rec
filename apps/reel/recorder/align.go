package recorder

import (
	"cmp"
	"errors"
	"math"
	"runtime"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
)

// This file holds the platform-neutral geometry of a capture: the source a region records, and the turning of what an input.Monitor saw during a recording into the sidecar's Track, with times from the movie's t=0 and positions normalized to its frame. It is pure Go so that every platform's recorder shares it and its tests run everywhere.

// regionSource returns the part of rect, a region in points local to a display of size display, that the capture records: clipped to the display and aligned to its pixel grid at scale. It fails when nothing of rect is on the display.
func regionSource(rect geom.Rect, display geom.Rect, scale float64) (geom.Rect, error) {
	local := geom.Rect{W: display.W, H: display.H}
	r := rect.Intersect(local)
	if r.Empty() {
		return geom.Rect{}, errors.New("recorder: the region is outside its display")
	}
	// Snap rounds the size to even pixels, which can reach one pixel past the edge; Clamp moves it back inside.
	return r.Snap(scale).Clamp(local), nil
}

// frameMap says where a recording's frame lies on the desktop, in the coordinates input.Raw uses.
type frameMap struct {
	// Source is the part of the desktop a region or display target captures.
	Source geom.Rect
	// Output is the frame's size in points for a window target, fixed when the recording starts; Windows samples the window's frame while it records. A window target has at least one sample; the other targets have none.
	Output  geom.Size
	Windows []windowSample
}

// windowSample is a window's frame from Host on, on the monitor's clock.
type windowSample struct {
	Host  time.Duration
	Frame geom.Rect
}

// unknownPoint is where an event whose position the system could not read is placed: outside the frame, where zoom.Plan anchors a mark on the frame's center.
var unknownPoint = geom.Point{X: -1, Y: -1}

// point normalizes p, seen at host, to the frame: 0..1 on both axes from its top-left corner, outside that range when p is outside the frame.
func (m frameMap) point(host time.Duration, p geom.Point) geom.Point {
	if math.IsNaN(p.X) || math.IsNaN(p.Y) {
		return unknownPoint
	}
	if len(m.Windows) == 0 {
		if m.Source.Empty() {
			return unknownPoint
		}
		return geom.Point{X: (p.X - m.Source.X) / m.Source.W, Y: (p.Y - m.Source.Y) / m.Source.H}
	}
	// The latest sample at or before host; an event before the first sample uses the first.
	i, found := slices.BinarySearchFunc(m.Windows, host, func(s windowSample, h time.Duration) int { return cmp.Compare(s.Host, h) })
	if !found && i > 0 {
		i--
	}
	f, o := m.Windows[i].Frame, m.Output
	if f.Empty() || o.W <= 0 || o.H <= 0 {
		return unknownPoint
	}
	// A window whose size changed is scaled to fit the frame, keeping its aspect, and centered in it.
	k := min(o.W/f.W, o.H/f.H)
	offX, offY := (o.W-f.W*k)/2, (o.H-f.H*k)/2
	return geom.Point{X: ((p.X-f.X)*k + offX) / o.W, Y: ((p.Y-f.Y)*k + offY) / o.H}
}

// normalize returns the events of raw that fall between t0 and t1 on the monitor's clock, in order, with T from t0 and P normalized by m. Moves, and drags with the same button, that fall in one frame at fps are coalesced into the last of them; any other event between them keeps both. Events outside the frame are kept, as the pointer leaving the frame is part of the track.
func normalize(raw []input.Raw, t0, t1 time.Duration, fps int, m frameMap) []input.Event {
	raw = slices.Clone(raw)
	slices.SortStableFunc(raw, func(a, b input.Raw) int { return cmp.Compare(a.Host, b.Host) })
	frame := func(t time.Duration) int64 { return int64(t) * int64(max(fps, 1)) / int64(time.Second) }
	var out []input.Event
	for _, r := range raw {
		if r.Host < t0 || r.Host > t1 {
			continue
		}
		e := input.Event{T: r.Host - t0, Kind: r.Kind, Button: r.Button, Count: r.Count, P: m.point(r.Host, r.P)}
		if e.Kind == input.Move {
			e.Button = 0
		}
		if e.Kind != input.Down {
			e.Count = 0
		}
		if n := len(out); n > 0 && (e.Kind == input.Move || e.Kind == input.Drag) {
			if last := out[n-1]; last.Kind == e.Kind && last.Button == e.Button && frame(last.T) == frame(e.T) {
				out[n-1] = e
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// track returns the sidecar of a recording from t0 to t1, where align says how t0 was taken (input.AlignStartCallback or input.AlignFirstFrame).
func track(raw []input.Raw, t0, t1 time.Duration, fps int, m frameMap, align string) input.Track {
	return input.Track{
		Version:      input.Version,
		Platform:     runtime.GOOS,
		Align:        align,
		HostDuration: t1 - t0,
		Events:       normalize(raw, t0, t1, fps, m),
	}
}
