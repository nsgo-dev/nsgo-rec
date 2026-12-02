//go:build darwin

package recorder

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/objcx"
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

func TestRegionSource(t *testing.T) {
	display := geom.Rect{X: -221, Y: -1080, W: 1512, H: 982}
	local := geom.Rect{W: display.W, H: display.H}
	for _, tc := range []struct {
		name string
		in   geom.Rect
		want geom.Rect
	}{
		{"inside", geom.Rect{X: 10, Y: 20, W: 300, H: 200}, geom.Rect{X: 10, Y: 20, W: 300, H: 200}},
		{"past the bottom right", geom.Rect{X: 1400, Y: 900, W: 300, H: 200}, geom.Rect{X: 1400, Y: 900, W: 112, H: 82}},
		{"past the top left", geom.Rect{X: -50, Y: -40, W: 100, H: 100}, geom.Rect{X: 0, Y: 0, W: 50, H: 60}},
		{"whole display", local, local},
	} {
		got, err := regionSource(tc.in, display, 2)
		if err != nil || got != tc.want {
			t.Errorf("%s: regionSource(%+v) = %+v, %v; want %+v", tc.name, tc.in, got, err, tc.want)
		}
	}
	if _, err := regionSource(geom.Rect{X: 2000, Y: 10, W: 100, H: 100}, display, 2); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("a region off the display: error %v", err)
	}
	// 1511.5 points is 3023 pixels; snapping to even pixels would reach past the edge.
	odd := geom.Rect{W: 1511.5, H: 982}
	if got, err := regionSource(odd, odd, 2); err != nil || got.Intersect(odd) != got {
		t.Errorf("odd-pixel display: regionSource = %+v, %v; want a rect inside %+v", got, err, odd)
	}
}

// nsError returns scError of an SCStreamErrorDomain NSError with code.
func nsError(t *testing.T, code int) error {
	t.Helper()
	if err := load(); err != nil {
		t.Fatal(err)
	}
	var err error
	apple.WithAutoreleasePool(func() {
		e := objcx.Class("NSError").Send(objcx.Sel("errorWithDomain:code:userInfo:"), objcx.String(scErrorDomain), code, objc.ID(0))
		err = scError(e)
	})
	return err
}

func TestSCError(t *testing.T) {
	if scError(0) != nil {
		t.Fatal("scError(nil) is not nil")
	}
	declined := nsError(t, scUserDeclined)
	if !errors.Is(declined, ErrPermission) || scCode(declined) != scUserDeclined {
		t.Errorf("-3801: %v, code %d; want ErrPermission", declined, scCode(declined))
	}
	other := nsError(t, -3802)
	if other == nil || errors.Is(other, ErrPermission) || scCode(other) != -3802 {
		t.Errorf("-3802: %v, code %d", other, scCode(other))
	}
	if scCode(errors.New("x")) != 0 {
		t.Error("scCode of a plain error is not 0")
	}
}

// testSession returns a session with no stream, as one whose startCapture was never sent, writing to an existing file.
func testSession(t *testing.T, started bool) *session {
	t.Helper()
	if err := load(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "rec.mp4")
	if err := os.WriteFile(path, []byte("mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &session{
		path:     path,
		started:  make(chan struct{}),
		finished: make(chan struct{}),
		fail:     make(chan struct{}),
		done:     make(chan error, 1),
	}
	if started {
		close(s.started)
		close(s.finished)
	}
	return s
}

// doneValue returns Done's one value and checks that Done then closes.
func doneValue(t *testing.T, s *session) error {
	t.Helper()
	var err error
	select {
	case e, ok := <-s.Done():
		if !ok {
			t.Fatal("Done closed without a value")
		}
		err = e
	case <-time.After(5 * time.Second):
		t.Fatal("Done delivered nothing")
	}
	select {
	case _, ok := <-s.Done():
		if ok {
			t.Fatal("Done delivered a second value")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Done did not close")
	}
	return err
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestSessionFailure(t *testing.T) {
	s := testSession(t, true)
	boom := errors.New("boom")
	s.failed(boom)
	if err := doneValue(t, s); err != boom {
		t.Fatalf("Done = %v, want %v", err, boom)
	}
	if path, err := s.Stop(); path != s.path || !errors.Is(err, boom) {
		t.Fatalf("Stop = %q, %v; want the path and an error wrapping %v", path, err, boom)
	}
	if !exists(s.path) {
		t.Fatal("a failed session lost its file before Cancel")
	}
	if err := s.Cancel(); err != nil || exists(s.path) {
		t.Fatalf("Cancel = %v; file kept: %v", err, exists(s.path))
	}
}

func TestSessionStopThenFailure(t *testing.T) {
	s := testSession(t, true)
	if _, err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	s.failed(errors.New("late"))
	if err := doneValue(t, s); err != nil {
		t.Fatalf("Done = %v after Stop, want nil", err)
	}
}

func TestSessionFailureRacesStop(t *testing.T) {
	for range 50 {
		s := testSession(t, true)
		boom := errors.New("boom")
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); s.failed(boom) }()
		go func() { defer wg.Done(); s.Stop() }()
		wg.Wait()
		if err := doneValue(t, s); err != nil && err != boom {
			t.Fatalf("Done = %v", err)
		}
	}
}

func TestStreamStoppedByUser(t *testing.T) {
	for _, code := range []int{scUserStopped, scSystemStopped, scNoCaptureSource} {
		s := testSession(t, true)
		s.streamDidStop(nsError(t, code))
		if err := doneValue(t, s); !errors.Is(err, ErrStoppedBySystem) {
			t.Fatalf("code %d: Done = %v, want ErrStoppedBySystem", code, err)
		}
		if s.hasFailed() || !s.streamStopped.Load() {
			t.Fatalf("code %d: failed %v, stream stopped %v", code, s.hasFailed(), s.streamStopped.Load())
		}
		if path, err := s.Stop(); path != s.path || err != nil || !exists(path) {
			t.Fatalf("code %d: Stop = %q, %v; file kept: %v", code, path, err, exists(path))
		}
	}
}

func TestStreamStoppedByUserWhileStarting(t *testing.T) {
	s := testSession(t, false)
	s.streamDidStop(nsError(t, scUserStopped))
	if err := doneValue(t, s); err == nil || errors.Is(err, ErrStoppedBySystem) || !s.hasFailed() {
		t.Fatalf("Done = %v, failed %v; want a failure", err, s.hasFailed())
	}
}

func TestStreamStoppedByError(t *testing.T) {
	s := testSession(t, true)
	s.streamDidStop(nsError(t, -3802))
	err := doneValue(t, s)
	if err == nil || errors.Is(err, ErrStoppedBySystem) || scCode(err) != -3802 || !s.hasFailed() {
		t.Fatalf("Done = %v, failed %v; want the -3802 failure", err, s.hasFailed())
	}
}
