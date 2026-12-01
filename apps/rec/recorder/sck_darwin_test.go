//go:build darwin

package recorder

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/geom"
)

func TestListWindows(t *testing.T) {
	displays := []scDisplay{
		{id: 1, frame: geom.Rect{X: 0, Y: 0, W: 1512, H: 982}},
		{id: 2, frame: geom.Rect{X: -221, Y: -1080, W: 1920, H: 1080}},
	}
	const self = 100
	win := func(id uint32, pid int32, frame geom.Rect) scWindow {
		return scWindow{id: id, app: "App", title: "T", pid: pid, frame: frame, onScreen: true}
	}
	windows := []scWindow{
		win(1, 200, geom.Rect{X: 10, Y: 10, W: 400, H: 300}),
		win(2, self, geom.Rect{X: 10, Y: 10, W: 400, H: 300}),
		func() scWindow { w := win(3, 200, geom.Rect{X: 0, Y: 0, W: 1512, H: 24}); w.layer = 24; return w }(),
		func() scWindow {
			w := win(4, 200, geom.Rect{X: 10, Y: 10, W: 400, H: 300})
			w.onScreen = false
			return w
		}(),
		win(5, 200, geom.Rect{X: 10, Y: 10, W: 30, H: 300}),
		win(6, 200, geom.Rect{X: 5000, Y: 5000, W: 400, H: 300}),
		win(7, 0, geom.Rect{X: 10, Y: 10, W: 400, H: 300}),
		win(8, 300, geom.Rect{X: 0, Y: -700, W: 600, H: 800}),
	}
	got := listWindows(windows, displays, self)
	var ids []uint32
	for _, w := range got {
		ids = append(ids, w.ID)
	}
	if !slices.Equal(ids, []uint32{1, 8}) {
		t.Fatalf("listed windows %v, want [1 8]", ids)
	}
	if got[0].DisplayID != "1" || got[1].DisplayID != "2" {
		t.Errorf("displays %q, %q; want 1, 2", got[0].DisplayID, got[1].DisplayID)
	}
	if got[1].Frame != (geom.Rect{X: 0, Y: -700, W: 600, H: 800}) || got[0].App != "App" || got[0].Title != "T" {
		t.Errorf("window info %+v", got[1])
	}
}

func TestCodecsFrom(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		want []Codec
	}{
		{[]string{"hvc1", "avc1"}, []Codec{CodecH264, CodecHEVC}},
		{[]string{"avc1", "jpeg"}, []Codec{CodecH264}},
		{nil, nil},
	} {
		if got := codecsFrom(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("codecsFrom(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestValidate(t *testing.T) {
	ok := Options{FPS: 60, Codec: CodecH264, OutPath: "/x/a.mp4"}
	region := Target{Kind: TargetRegion, DisplayID: "1", Rect: geom.Rect{X: 10, Y: 10, W: 100, H: 100}, Scale: 2}
	for _, tc := range []struct {
		name string
		t    Target
		o    Options
		err  string
	}{
		{"region", region, ok, ""},
		{"display", Target{Kind: TargetDisplay, DisplayID: "69733378"}, ok, ""},
		{"window", Target{Kind: TargetWindow, WindowID: 42}, ok, ""},
		{"audio", region, func() Options { o := ok; o.SystemAudio = true; return o }(), "audio"},
		{"mic", region, func() Options { o := ok; o.Microphone = true; return o }(), "audio"},
		{"fps", region, func() Options { o := ok; o.FPS = 0; return o }(), "frame rate"},
		{"codec", region, func() Options { o := ok; o.Codec = "vp9"; return o }(), "codec"},
		{"path", region, func() Options { o := ok; o.OutPath = ""; return o }(), "output path"},
		{"empty region", Target{Kind: TargetRegion, DisplayID: "1", Scale: 2}, ok, "empty"},
		{"no scale", Target{Kind: TargetRegion, DisplayID: "1", Rect: region.Rect}, ok, "scale"},
		{"bad display", Target{Kind: TargetDisplay, DisplayID: "main"}, ok, "CGDirectDisplayID"},
		{"no window", Target{Kind: TargetWindow}, ok, "no window"},
		{"kind", Target{Kind: 9}, ok, "kind"},
	} {
		err := validate(tc.t, tc.o)
		switch {
		case tc.err == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)):
			t.Errorf("%s: error %v, want one mentioning %q", tc.name, err, tc.err)
		}
	}
}
