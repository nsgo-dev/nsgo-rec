package recorder

import (
	"math"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
)

const ms = time.Millisecond

func pt(x, y float64) geom.Point { return geom.Point{X: x, Y: y} }

func TestNormalize(t *testing.T) {
	// A region at fractional points on a 2x display right of the main one: the capture snaps it to the pixel grid, and the track must use the snapped source, not the selection.
	right := geom.Rect{X: 1440, Y: 0, W: 1440, H: 900}
	snapped, err := regionSource(geom.Rect{X: 10.3, Y: 20.2, W: 100.1, H: 50.1}, right, 2)
	if err != nil {
		t.Fatal(err)
	}
	region := frameMap{Source: snapped.ToGlobal(right)}
	// A display left of and above the main one has negative global coordinates.
	left := frameMap{Source: geom.Rect{X: -1920, Y: -200, W: 1920, H: 1080}}
	// A window recorded at 800x600 points that moves at 2 s and is resized wider at 4 s.
	window := frameMap{Output: geom.Size{W: 800, H: 600}, Windows: []windowSample{
		{Host: 0, Frame: geom.Rect{X: 100, Y: 100, W: 800, H: 600}},
		{Host: 2 * time.Second, Frame: geom.Rect{X: 300, Y: 150, W: 800, H: 600}},
		{Host: 4 * time.Second, Frame: geom.Rect{X: 0, Y: 0, W: 1600, H: 600}},
	}}
	unit := frameMap{Source: geom.Rect{W: 100, H: 100}}

	for _, tc := range []struct {
		name   string
		raw    []input.Raw
		t0, t1 time.Duration
		fps    int
		m      frameMap
		want   []input.Event
	}{
		{
			name: "region uses the snapped source",
			raw: []input.Raw{
				{Host: time.Second, Kind: input.Down, Count: 1, P: snapped.ToGlobal(right).Origin()},
				{Host: time.Second + 100*ms, Kind: input.Up, P: snapped.ToGlobal(right).Center()},
			},
			t1: 10 * time.Second, fps: 60, m: region,
			want: []input.Event{
				{T: time.Second, Kind: input.Down, Count: 1, P: pt(0, 0)},
				{T: time.Second + 100*ms, Kind: input.Up, P: pt(0.5, 0.5)},
			},
		},
		{
			name: "display with negative coordinates",
			raw: []input.Raw{
				{Host: time.Second, Kind: input.Down, Count: 1, P: pt(-960, 340)},
				{Host: 2 * time.Second, Kind: input.Down, Button: input.Secondary, Count: 1, P: pt(-1920, -200)},
			},
			t1: 10 * time.Second, fps: 30, m: left,
			want: []input.Event{
				{T: time.Second, Kind: input.Down, Count: 1, P: pt(0.5, 0.5)},
				{T: 2 * time.Second, Kind: input.Down, Button: input.Secondary, Count: 1, P: pt(0, 0)},
			},
		},
		{
			name: "window follows its frame",
			raw: []input.Raw{
				{Host: time.Second, Kind: input.Down, Count: 1, P: pt(500, 400)},
				{Host: 3 * time.Second, Kind: input.Down, Count: 1, P: pt(700, 450)},
				{Host: 5 * time.Second, Kind: input.Down, Count: 1, P: pt(800, 300)},
				{Host: 5*time.Second + 100*ms, Kind: input.Down, Count: 1, P: pt(0, 0)},
			},
			t1: 10 * time.Second, fps: 60, m: window,
			want: []input.Event{
				{T: time.Second, Kind: input.Down, Count: 1, P: pt(0.5, 0.5)},
				{T: 3 * time.Second, Kind: input.Down, Count: 1, P: pt(0.5, 0.5)},
				// Twice as wide, the window is scaled by half and centered with 150 points above and below.
				{T: 5 * time.Second, Kind: input.Down, Count: 1, P: pt(0.5, 0.5)},
				{T: 5*time.Second + 100*ms, Kind: input.Down, Count: 1, P: pt(0, 0.25)},
			},
		},
		{
			name: "window event before the first sample uses it",
			raw:  []input.Raw{{Host: 2 * time.Second, Kind: input.Down, Count: 1, P: pt(100, 100)}},
			t0:   time.Second, t1: 10 * time.Second, fps: 60,
			m:    frameMap{Output: geom.Size{W: 100, H: 100}, Windows: []windowSample{{Host: 5 * time.Second, Frame: geom.Rect{X: 100, Y: 100, W: 100, H: 100}}}},
			want: []input.Event{{T: time.Second, Kind: input.Down, Count: 1, P: pt(0, 0)}},
		},
		{
			name: "out of frame is kept",
			raw: []input.Raw{
				{Host: time.Second, Kind: input.Move, P: pt(150, -25)},
				{Host: 2 * time.Second, Kind: input.Down, Count: 1, P: pt(-10, 50)},
			},
			t1: 10 * time.Second, fps: 60, m: unit,
			want: []input.Event{
				{T: time.Second, Kind: input.Move, P: pt(1.5, -0.25)},
				{T: 2 * time.Second, Kind: input.Down, Count: 1, P: pt(-0.1, 0.5)},
			},
		},
		{
			name: "before t0 and after t1 are dropped",
			raw: []input.Raw{
				{Host: 4 * time.Second, Kind: input.Down, Count: 1, P: pt(10, 10)},
				{Host: 5*time.Second - 1, Kind: input.Up, P: pt(10, 10)},
				{Host: 5 * time.Second, Kind: input.Move, P: pt(20, 20)},
				{Host: 8 * time.Second, Kind: input.Mark, P: pt(50, 50)},
				{Host: 8*time.Second + 1, Kind: input.Down, Count: 1, P: pt(30, 30)},
			},
			t0: 5 * time.Second, t1: 8 * time.Second, fps: 60, m: unit,
			want: []input.Event{
				{T: 0, Kind: input.Move, P: pt(0.2, 0.2)},
				{T: 3 * time.Second, Kind: input.Mark, P: pt(0.5, 0.5)},
			},
		},
		{
			name: "moves coalesce per frame",
			raw: []input.Raw{
				{Host: 1 * ms, Kind: input.Move, P: pt(1, 1)},
				{Host: 5 * ms, Kind: input.Move, P: pt(2, 2)},
				{Host: 10 * ms, Kind: input.Move, P: pt(3, 3)},
				{Host: 17 * ms, Kind: input.Move, P: pt(4, 4)},
				{Host: 20 * ms, Kind: input.Down, Count: 1, P: pt(4, 4)},
				{Host: 21 * ms, Kind: input.Drag, P: pt(5, 5)},
				{Host: 22 * ms, Kind: input.Drag, P: pt(6, 6)},
				{Host: 23 * ms, Kind: input.Drag, Button: input.Secondary, P: pt(7, 7)},
				{Host: 24 * ms, Kind: input.Up, P: pt(7, 7)},
				{Host: 25 * ms, Kind: input.Move, P: pt(8, 8)},
				{Host: 26 * ms, Kind: input.Move, P: pt(9, 9)},
			},
			t1: time.Second, fps: 60, m: unit,
			want: []input.Event{
				{T: 10 * ms, Kind: input.Move, P: pt(0.03, 0.03)},
				{T: 17 * ms, Kind: input.Move, P: pt(0.04, 0.04)},
				{T: 20 * ms, Kind: input.Down, Count: 1, P: pt(0.04, 0.04)},
				{T: 22 * ms, Kind: input.Drag, P: pt(0.06, 0.06)},
				{T: 23 * ms, Kind: input.Drag, Button: input.Secondary, P: pt(0.07, 0.07)},
				{T: 24 * ms, Kind: input.Up, P: pt(0.07, 0.07)},
				{T: 26 * ms, Kind: input.Move, P: pt(0.09, 0.09)},
			},
		},
		{
			name: "unsorted input and stray fields",
			raw: []input.Raw{
				{Host: 2 * time.Second, Kind: input.Up, Count: 2, P: pt(50, 50)},
				{Host: time.Second, Kind: input.Move, Button: input.Other, Count: 1, P: pt(50, 50)},
			},
			t1: 10 * time.Second, fps: 60, m: unit,
			want: []input.Event{
				{T: time.Second, Kind: input.Move, P: pt(0.5, 0.5)},
				{T: 2 * time.Second, Kind: input.Up, P: pt(0.5, 0.5)},
			},
		},
		{
			name: "unknown position lies outside the frame",
			raw:  []input.Raw{{Host: time.Second, Kind: input.Mark, P: pt(math.NaN(), math.NaN())}},
			t1:   10 * time.Second, fps: 60, m: unit,
			want: []input.Event{{T: time.Second, Kind: input.Mark, P: unknownPoint}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := normalize(tc.raw, tc.t0, tc.t1, tc.fps, tc.m)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d events %+v, want %+v", len(got), got, tc.want)
			}
			for i := range got {
				g, w := got[i], tc.want[i]
				if g.T != w.T || g.Kind != w.Kind || g.Button != w.Button || g.Count != w.Count ||
					math.Abs(g.P.X-w.P.X) > 1e-9 || math.Abs(g.P.Y-w.P.Y) > 1e-9 {
					t.Errorf("event %d = %+v, want %+v", i, g, w)
				}
			}
		})
	}
}

func TestNormalizeKeepsItsInput(t *testing.T) {
	raw := []input.Raw{{Host: 2 * time.Second, Kind: input.Up}, {Host: time.Second, Kind: input.Down}}
	keep := append([]input.Raw(nil), raw...)
	normalize(raw, 0, 10*time.Second, 60, frameMap{Source: geom.Rect{W: 1, H: 1}})
	if !reflect.DeepEqual(raw, keep) {
		t.Fatalf("normalize reordered its input: %+v", raw)
	}
}

func TestTrack(t *testing.T) {
	raw := []input.Raw{{Host: 3 * time.Second, Kind: input.Down, Count: 1, P: pt(50, 50)}}
	got := track(raw, 2*time.Second, 7*time.Second, 60, frameMap{Source: geom.Rect{W: 100, H: 100}}, input.AlignStartCallback)
	want := input.Track{
		Version:      input.Version,
		Platform:     runtime.GOOS,
		Align:        input.AlignStartCallback,
		HostDuration: 5 * time.Second,
		Events:       []input.Event{{T: time.Second, Kind: input.Down, Count: 1, P: pt(0.5, 0.5)}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("track = %+v, want %+v", got, want)
	}
}
