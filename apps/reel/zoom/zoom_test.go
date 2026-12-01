package zoom

import (
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
)

const (
	ms = time.Millisecond
	s  = time.Second
	d  = 20 * s
)

var center = geom.Point{X: 0.5, Y: 0.5}

func clicksAt(ts ...time.Duration) []Click {
	out := make([]Click, len(ts))
	for i, t := range ts {
		out[i] = Click{T: t, P: center}
	}
	return out
}

func TestPlanNoClicks(t *testing.T) {
	if got := Plan(nil, nil, d, Default()); got != nil {
		t.Fatalf("Plan with no clicks = %+v, want nil", got)
	}
	if got := Plan(clicksAt(5*s), nil, 0, Default()); got != nil {
		t.Fatalf("Plan of an empty recording = %+v, want nil", got)
	}
}

func TestPlanSingleClick(t *testing.T) {
	p := geom.Point{X: 0.3, Y: 0.7}
	segs := Plan([]Click{{T: 5 * s, P: p}}, nil, d, Default())
	want := []Segment{{Start: 4400 * ms, End: 7300 * ms, Scale: 2, Anchor: p, Follow: true, Auto: true}}
	if !reflect.DeepEqual(segs, want) {
		t.Fatalf("Plan = %+v, want %+v", segs, want)
	}
	cam := NewCamera(segs, nil, Default())
	tr := cam.segs[0]
	if tr.level(5*s) != 1 || tr.level(5*s-ms) >= 1 {
		t.Fatalf("full zoom should start at 5.0s: level(5s) = %v, level(4.999s) = %v", tr.level(5*s), tr.level(5*s-ms))
	}
}

func TestPlanMerge(t *testing.T) {
	if got := Plan(clicksAt(5*s, 8*s), nil, d, Default()); len(got) != 1 {
		t.Errorf("clicks at 5s and 8s make %d segments, want 1", len(got))
	} else if got[0].Start != 4400*ms || got[0].End != 10300*ms {
		t.Errorf("merged segment = %+v, want [4.4s, 10.3s)", got[0])
	}
	if got := Plan(clicksAt(5*s, 10*s), nil, d, Default()); len(got) != 2 {
		t.Errorf("clicks at 5s and 10s make %d segments, want 2", len(got))
	}
	// The first segment ends at 7.3s; a click at 8.9s starts its own at 8.3s, exactly MinRest later.
	if got := Plan(clicksAt(5*s, 8900*ms), nil, d, Default()); len(got) != 2 {
		t.Errorf("a gap of exactly MinRest makes %d segments, want 2", len(got))
	}
	if got := Plan(clicksAt(5*s, 8900*ms-1), nil, d, Default()); len(got) != 1 {
		t.Errorf("a gap 1ns short of MinRest makes %d segments, want 1", len(got))
	}
}

func TestPlanClip(t *testing.T) {
	segs := Plan(clicksAt(200*ms), nil, d, Default())
	if len(segs) != 1 || segs[0].Start != 0 {
		t.Fatalf("a click at 0.2s = %+v, want a segment starting at 0", segs)
	}
	segs = Plan(clicksAt(5*s), nil, 6*s, Default())
	if len(segs) != 1 || segs[0].End != 6*s {
		t.Fatalf("a click at 5s of 6s = %+v, want a segment ending at 6s", segs)
	}
	tr := NewCamera(segs, nil, Default()).segs[0]
	if got := tr.level(6 * s); got != 0 {
		t.Errorf("level at the end = %v, want 0", got)
	}
	if got := tr.level(6*s - ms); got <= 0 || got > 0.001 {
		t.Errorf("level 1ms before the end = %v, want just above 0", got)
	}
}

func TestPlanDropsAndOrder(t *testing.T) {
	clicks := []Click{
		{T: -1, P: center},
		{T: d, P: center},
		{T: 3 * s, P: geom.Point{X: 1.01, Y: 0.5}},
		{T: 3 * s, P: geom.Point{X: 0.5, Y: -0.01}},
		{T: 3 * s, P: geom.Point{X: math.NaN(), Y: 0.5}},
	}
	if got := Plan(clicks, nil, d, Default()); got != nil {
		t.Fatalf("Plan of dropped clicks = %+v, want nil", got)
	}

	r := rand.New(rand.NewPCG(1, 2))
	var many []Click
	for range 40 {
		many = append(many, Click{T: time.Duration(r.Int64N(int64(d))), P: geom.Point{X: r.Float64(), Y: r.Float64()}})
	}
	many = append(many, Click{T: many[0].T, P: geom.Point{X: 0.9, Y: 0.1}})
	want := Plan(many, nil, d, Default())
	for range 10 {
		r.Shuffle(len(many), func(i, j int) { many[i], many[j] = many[j], many[i] })
		if got := Plan(many, nil, d, Default()); !reflect.DeepEqual(got, want) {
			t.Fatalf("Plan depends on the order of clicks:\n%+v\n%+v", got, want)
		}
	}
}

func TestPlanMarks(t *testing.T) {
	st := Default()
	p := geom.Point{X: 0.2, Y: 0.3}
	segs := Plan(clicksAt(10*s), []Mark{{T: 3 * s, P: p}, {T: 10200 * ms, P: geom.Point{X: 2, Y: 0.5}}}, d, st)
	want := []Segment{
		{Start: 2400 * ms, End: 4900 * ms, Scale: 2, Anchor: p, Follow: true},
		{Start: 9600 * ms, End: 12100 * ms, Scale: 2, Anchor: center, Follow: true},
	}
	if !reflect.DeepEqual(segs, want) {
		t.Fatalf("Plan with marks = %+v, want %+v (the click overlapping a mark dropped, the mark off-frame centered)", segs, want)
	}
	// Close marks merge into one segment, anchored on the first.
	segs = Plan(nil, []Mark{{T: 4 * s, P: center}, {T: 3 * s, P: p}}, d, st)
	if len(segs) != 1 || segs[0].Anchor != p || segs[0].Start != 2400*ms || segs[0].End != 5900*ms {
		t.Fatalf("close marks = %+v, want one [2.4s, 5.9s) anchored on the first", segs)
	}
	if got := Plan(nil, []Mark{{T: d, P: center}, {T: -s, P: center}}, d, st); got != nil {
		t.Fatalf("marks outside the recording = %+v, want nil", got)
	}
	// A mark segment that ends before t=0 once clipped is dropped, not kept empty.
	short := st
	short.MarkSpan = 200 * ms
	if got := Plan(nil, []Mark{{T: 300 * ms, P: center}}, d, short); got != nil {
		t.Fatalf("mark segment ending before 0 = %+v, want nil", got)
	}
}

func TestMerge(t *testing.T) {
	manual := Segment{Start: 5 * s, End: 8 * s, Scale: 1.5}
	edited := Segment{Start: 14 * s, End: 16 * s, Scale: 2}
	oldAuto := Segment{Start: 1 * s, End: 3 * s, Scale: 2, Auto: true}
	planned := []Segment{
		{Start: 0, End: 2 * s, Scale: 2, Auto: true},
		{Start: 7 * s, End: 9 * s, Scale: 2, Auto: true},
		{Start: 10 * s, End: 12 * s, Scale: 2, Auto: true},
		{Start: 18 * s, End: 19 * s, Scale: 2},
	}
	got := Merge([]Segment{edited, oldAuto, manual}, planned)
	want := []Segment{planned[0], manual, planned[2], edited}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Merge = %+v, want %+v", got, want)
	}
	if got := Merge([]Segment{oldAuto, manual}, nil); !reflect.DeepEqual(got, []Segment{manual}) {
		t.Fatalf("Merge with nothing planned = %+v, want only the manual segment", got)
	}
}

func TestFromTrack(t *testing.T) {
	tr := input.Track{Events: []input.Event{
		{T: 1, Kind: input.Move, P: geom.Point{X: 0.1}},
		{T: 2, Kind: input.Down, P: geom.Point{X: 0.2}},
		{T: 3, Kind: input.Drag, P: geom.Point{X: 0.3}},
		{T: 4, Kind: input.Up, P: geom.Point{X: 0.4}},
		{T: 5, Kind: input.Down, Button: input.Secondary, P: geom.Point{X: 0.5}},
		{T: 6, Kind: input.Mark, P: geom.Point{X: 0.6}},
	}}
	clicks, moves, marks := FromTrack(tr)
	if !reflect.DeepEqual(clicks, []Click{{2, geom.Point{X: 0.2}}}) {
		t.Errorf("clicks = %+v", clicks)
	}
	if len(moves) != 5 || moves[4].T != 5 {
		t.Errorf("moves = %+v, want every move, drag, press and release", moves)
	}
	if !reflect.DeepEqual(marks, []Mark{{6, geom.Point{X: 0.6}}}) {
		t.Errorf("marks = %+v", marks)
	}
}

func TestLevel(t *testing.T) {
	tr := NewCamera([]Segment{{Start: s, End: 5 * s, Scale: 2}}, nil, Default()).segs[0]
	if got := tr.level(1300 * ms); got != 0.5 {
		t.Errorf("level at the middle of the zoom-in = %v, want 0.5", got)
	}
	if got := tr.level(4600 * ms); got != 0.5 {
		t.Errorf("level at the middle of the zoom-out = %v, want 0.5", got)
	}
	prev := 0.0
	for x := s; x < 1600*ms; x += ms {
		l := tr.level(x)
		if l < prev {
			t.Fatalf("zoom-in decreases at %v: %v < %v", x, l, prev)
		}
		prev = l
	}
	prev = 1
	for x := 4200 * ms; x < 5*s; x += ms {
		l := tr.level(x)
		if l > prev {
			t.Fatalf("zoom-out increases at %v: %v > %v", x, l, prev)
		}
		prev = l
	}
}

func TestAtRects(t *testing.T) {
	segs := []Segment{
		{Start: s, End: 5 * s, Scale: 2, Anchor: center},
		{Start: 10 * s, End: 15 * s, Scale: 2, Anchor: geom.Point{X: 0.98, Y: 0.02}},
	}
	cam := NewCamera(segs, nil, Default())
	whole := geom.Rect{W: 1, H: 1}
	for _, x := range []time.Duration{-s, 0, s - 1, 5 * s, 7 * s, 20 * s} {
		if got := cam.At(x); got != whole {
			t.Errorf("At(%v) outside the segments = %+v, want the whole frame", x, got)
		}
	}
	if got, want := cam.At(3*s), (geom.Rect{X: 0.25, Y: 0.25, W: 0.5, H: 0.5}); got != want {
		t.Errorf("At full zoom on the center = %+v, want %+v", got, want)
	}
	if got, want := cam.At(12*s), (geom.Rect{X: 0.5, Y: 0, W: 0.5, H: 0.5}); got != want {
		t.Errorf("At full zoom near a corner = %+v, want %+v", got, want)
	}
}

func TestDeadZone(t *testing.T) {
	seg := Segment{Start: 0, End: 10 * s, Scale: 2, Anchor: center, Follow: true}
	var moves []Move
	r := rand.New(rand.NewPCG(3, 4))
	for x := 100 * ms; x < 3*s; x += 16 * ms {
		moves = append(moves, Move{T: x, P: geom.Point{X: 0.5 + (r.Float64()*2-1)*0.125, Y: 0.5 + (r.Float64()*2-1)*0.125}})
	}
	jump := 3 * s
	moves = append(moves, Move{T: jump, P: geom.Point{X: 0.8, Y: 0.5}})
	cam := NewCamera([]Segment{seg}, moves, Default())
	still := NewCamera([]Segment{seg}, nil, Default())

	for x := time.Duration(0); x < jump; x += ms {
		if got, want := cam.At(x), still.At(x); got != want {
			t.Fatalf("camera moved inside the dead zone at %v: %+v, want %+v", x, got, want)
		}
	}
	prev := 0.5
	for x := jump; x < 8*s; x += ms {
		c := cam.At(x).Center()
		if c.X < prev-1e-15 {
			t.Fatalf("center x decreases at %v: %v < %v", x, c.X, prev)
		}
		if c.X > 0.675+1e-12 {
			t.Fatalf("center x overshoots at %v: %v", x, c.X)
		}
		if c.Y != 0.5 {
			t.Fatalf("center y moved at %v: %v", x, c.Y)
		}
		prev = c.X
	}
	if c := cam.At(jump + 1500*ms).Center(); math.Abs(c.X-0.675) >= 1e-4 {
		t.Fatalf("center x 1.5s after the jump = %v, want within 1e-4 of 0.675", c.X)
	}
}

func TestZoomOutFreezes(t *testing.T) {
	seg := Segment{Start: 0, End: 4 * s, Scale: 2, Anchor: center, Follow: true}
	moves := []Move{{T: 3500 * ms, P: geom.Point{X: 0.95, Y: 0.95}}}
	cam := NewCamera([]Segment{seg}, moves, Default())
	still := NewCamera([]Segment{seg}, nil, Default())
	for x := time.Duration(0); x < 4*s; x += ms {
		if got, want := cam.At(x), still.At(x); got != want {
			t.Fatalf("camera followed the pointer while zooming out, at %v: %+v, want %+v", x, got, want)
		}
	}
	short := NewCamera([]Segment{{Start: s, End: 1700 * ms, Scale: 2, Anchor: center}}, nil, Default()).segs[0]
	if math.Abs(short.in-300e6) > 1 || math.Abs(short.out-400e6) > 1 {
		t.Fatalf("ramps of a 0.7s segment = %v, %v ns, want 300ms and 400ms", short.in, short.out)
	}
	if got := short.level(1300 * ms); got != 1 {
		t.Fatalf("level where the shrunk ramps meet = %v, want 1", got)
	}
}

func TestFollowStartsWhenFull(t *testing.T) {
	// The pointer heads for the click from the far corner during the zoom-in and is on it when the full phase starts at 600ms.
	seg := Segment{Start: 0, End: 4 * s, Scale: 2, Anchor: center, Follow: true}
	moves := []Move{
		{T: 0, P: geom.Point{X: 0.95, Y: 0.95}},
		{T: 300 * ms, P: geom.Point{X: 0.7, Y: 0.7}},
		{T: 590 * ms, P: center},
	}
	cam := NewCamera([]Segment{seg}, moves, Default())
	still := NewCamera([]Segment{seg}, nil, Default())
	for x := time.Duration(0); x < 4*s; x += ms {
		if got, want := cam.At(x), still.At(x); got != want {
			t.Fatalf("camera followed the pointer while zooming in, at %v: %+v, want %+v", x, got, want)
		}
	}
	// A position reached during the zoom-in is followed from the first fully zoomed moment.
	cam = NewCamera([]Segment{seg}, []Move{{T: 100 * ms, P: geom.Point{X: 0.9, Y: 0.5}}}, Default())
	if got, want := cam.At(600*ms), still.At(600*ms); got != want {
		t.Fatalf("camera moved before the full phase: %+v, want %+v", got, want)
	}
	if c := cam.At(2 * s).Center(); !(c.X > 0.7) {
		t.Fatalf("center x 1.4s into the full phase = %v, want past 0.7 on its way to 0.75", c.X)
	}
}

func scene() ([]Segment, []Move) {
	r := rand.New(rand.NewPCG(5, 6))
	var clicks []Click
	var moves []Move
	for x := time.Duration(0); x < d; x += 16 * ms {
		p := geom.Point{X: r.Float64(), Y: r.Float64()}
		moves = append(moves, Move{T: x, P: p})
		if r.IntN(60) == 0 {
			clicks = append(clicks, Click{T: x, P: p})
		}
	}
	segs := Plan(clicks, []Mark{{T: 1700 * ms, P: center}}, d, Default())
	segs = append(segs, Segment{Start: 19 * s, End: 19*s + 500*ms, Scale: 1.5, Anchor: center})
	return segs, moves
}

func TestContinuity(t *testing.T) {
	segs, moves := scene()
	cam := NewCamera(segs, moves, Default())
	prev := cam.At(-ms)
	for x := time.Duration(0); x <= d+ms; x += ms {
		r := cam.At(x)
		if math.Abs(r.X-prev.X) >= 0.01 || math.Abs(r.Y-prev.Y) >= 0.01 || math.Abs(r.W-prev.W) >= 0.01 {
			t.Fatalf("viewport jumps at %v: %+v after %+v", x, r, prev)
		}
		prev = r
	}
}

func TestDeterminism(t *testing.T) {
	segs, moves := scene()
	a := NewCamera(segs, moves, Default())
	shuffled := slices.Clone(moves)
	rand.New(rand.NewPCG(7, 8)).Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	b := NewCamera(segs, shuffled, Default())
	r := rand.New(rand.NewPCG(9, 10))
	ts := make([]time.Duration, 10000)
	for i := range ts {
		ts[i] = time.Duration(r.Int64N(int64(d)))
	}
	want := make([]geom.Rect, len(ts))
	for i, x := range ts {
		want[i] = a.At(x)
	}
	for i := len(ts) - 1; i >= 0; i-- {
		if got := b.At(ts[i]); got != want[i] {
			t.Fatalf("At(%v) = %+v from a second camera queried backwards, want %+v", ts[i], got, want[i])
		}
	}
}

func TestActive(t *testing.T) {
	cam := NewCamera([]Segment{{Start: 2 * s, End: 4 * s, Scale: 2}}, nil, Default())
	for _, c := range []struct {
		from, to time.Duration
		want     bool
	}{
		{0, 2 * s, false},
		{0, 2*s + 1, true},
		{3 * s, 3*s + 1, true},
		{4*s - 1, 10 * s, true},
		{4 * s, 10 * s, false},
	} {
		if got := cam.Active(c.from, c.to); got != c.want {
			t.Errorf("Active(%v, %v) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
	if NewCamera(nil, nil, Default()).Active(0, d) {
		t.Error("a camera without segments is active")
	}
}

func TestNewCameraOverlap(t *testing.T) {
	cam := NewCamera([]Segment{
		{Start: 3 * s, End: 6 * s, Scale: 2, Anchor: center},
		{Start: 2 * s, End: 4 * s, Scale: 2, Anchor: center},
		{Start: 5 * s, End: 5 * s, Scale: 2},
	}, nil, Default())
	if len(cam.segs) != 2 || cam.segs[0].End != 4*s || cam.segs[1].Start != 4*s || cam.segs[1].End != 6*s {
		t.Fatalf("segments = %+v, want [2s,4s) then [4s,6s)", cam.segs)
	}
}

// checkRect asserts the viewport invariants.
func checkRect(t *testing.T, r geom.Rect, scale float64) {
	t.Helper()
	const eps = 1e-12
	if r.W != r.H {
		t.Fatalf("viewport %+v is not square", r)
	}
	if !(r.W >= 1/clampScale(scale)-eps && r.W <= 1) {
		t.Fatalf("viewport %+v is outside [1/%v, 1]", r, scale)
	}
	if !(r.X >= 0 && r.Y >= 0 && r.X+r.W <= 1+eps && r.Y+r.H <= 1+eps) {
		t.Fatalf("viewport %+v leaves the frame", r)
	}
}

func FuzzPlan(f *testing.F) {
	f.Add(int64(20e9), []byte{10, 20, 30, 200, 201})
	f.Add(int64(1e9), []byte{0, 255})
	f.Add(int64(0), []byte{1})
	f.Fuzz(func(t *testing.T, dur int64, data []byte) {
		d := time.Duration(dur % int64(time.Hour))
		var clicks []Click
		var marks []Mark
		for i := 0; i+2 < len(data); i += 3 {
			c := Click{T: time.Duration(data[i]) * 100 * ms, P: geom.Point{X: float64(data[i+1])/200 - 0.1, Y: float64(data[i+2])/200 - 0.1}}
			if data[i]%7 == 0 {
				marks = append(marks, Mark(c))
			} else {
				clicks = append(clicks, c)
			}
		}
		segs := Plan(clicks, marks, d, Default())
		for i, sg := range segs {
			if sg.Start < 0 || sg.End > d || sg.Start >= sg.End {
				t.Fatalf("segment %d %+v is outside [0, %v] or empty", i, sg, d)
			}
			if i > 0 && sg.Start < segs[i-1].End {
				t.Fatalf("segments %d and %d overlap: %+v", i-1, i, segs)
			}
			if !inFrame(sg.Anchor) {
				t.Fatalf("segment %d anchor %+v is outside the frame", i, sg.Anchor)
			}
		}
		if d > 0 && len(clicks)+len(marks) > 0 {
			rev := slices.Clone(clicks)
			slices.Reverse(rev)
			if got := Plan(rev, marks, d, Default()); !reflect.DeepEqual(got, segs) {
				t.Fatalf("Plan depends on the order of clicks")
			}
		}
	})
}

func FuzzAt(f *testing.F) {
	f.Add(int64(1e9), int64(3e9), 2.0, 0.5, 0.5, int64(2e9), 0.9, 0.1, int64(25e8))
	f.Add(int64(0), int64(1), 1.25, 0.0, 1.0, int64(0), -5.0, 7.0, int64(0))
	f.Add(int64(5e9), int64(5e9+7e8), 16.0, 1.0, 0.0, int64(5e9), 0.5, 0.5, int64(5e9+699e6))
	f.Fuzz(func(t *testing.T, start, length int64, scale, ax, ay float64, mt int64, mx, my float64, at int64) {
		const span = int64(60 * time.Second)
		start = start % span
		length = length % span
		seg := Segment{Start: time.Duration(start), End: time.Duration(start + length), Scale: scale, Anchor: geom.Point{X: ax, Y: ay}, Follow: true}
		moves := []Move{{T: time.Duration(mt % span), P: geom.Point{X: mx, Y: my}}}
		cam := NewCamera([]Segment{seg}, moves, Default())
		for _, x := range []time.Duration{time.Duration(at % span), seg.Start, seg.End - 1, seg.End} {
			checkRect(t, cam.At(x), scale)
		}
	})
}
