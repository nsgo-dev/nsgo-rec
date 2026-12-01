//go:build darwin && integration

package recorder

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/objcx"
)

// These tests record the real screen, so they need a display and the Screen Recording permission for the process that runs them (the terminal, for go test). Run them with: go test -tags integration ./recorder/
//
// An unbundled test binary is not among ScreenCaptureKit's applications, so they cannot check that this app's own windows are left out of a recording; that needs the app bundle.

// mainDisplay returns the display at the global origin.
func mainDisplay(t *testing.T) scDisplay {
	t.Helper()
	if err := load(); err != nil {
		t.Fatal(err)
	}
	c, err := fetchContent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer c.release()
	if _, ok := c.app(int32(os.Getpid())); !ok {
		t.Log("this process is not among SCK's applications (unbundled), so self-exclusion is not checked")
	}
	for _, d := range c.displays {
		if d.frame.X == 0 && d.frame.Y == 0 {
			return scDisplay{id: d.id, frame: d.frame}
		}
	}
	t.Fatal("no display at the origin")
	return scDisplay{}
}

// record records t for about d and returns the finished file's path.
func record(t *testing.T, tg Target, d time.Duration) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "rec.mp4")
	s, err := New().Start(context.Background(), tg, Options{FPS: 60, Codec: CodecH264, ShowCursor: true, OutPath: out})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(d)
	st := s.Stats()
	if st.Duration <= 0 && st.Bytes <= 0 {
		t.Errorf("stats after %v: %+v, want progress", d, st)
	}
	path, err := s.Stop()
	if err != nil {
		t.Fatal(err)
	}
	if path != out {
		t.Errorf("Stop returned %q, want %q", path, out)
	}
	select {
	case err, ok := <-s.Done():
		if err != nil || !ok {
			t.Errorf("Done delivered %v, %v; want nil, true", err, ok)
		}
	case <-time.After(time.Second):
		t.Error("Done delivered nothing after Stop")
	}
	if _, ok := <-s.Done(); ok {
		t.Error("Done is not closed after its value")
	}
	return path
}

// probe reads the duration and video size of the movie at path with AVURLAsset.
func probe(t *testing.T, path string) (time.Duration, geom.PixelSize) {
	t.Helper()
	av, err := objcx.Framework("AVFoundation")
	if err != nil {
		t.Fatal(err)
	}
	video, err := objcx.Symbol(av, "AVMediaTypeVideo")
	if err != nil {
		t.Fatal(err)
	}
	var dur time.Duration
	var size geom.PixelSize
	apple.WithAutoreleasePool(func() {
		asset := objcx.Class("AVURLAsset").Send(objcx.Sel("URLAssetWithURL:options:"), objcx.FileURL(path), objc.ID(0))
		dur, _ = objc.Send[objcx.CMTime](asset, objcx.Sel("duration")).Duration()
		tracks := objcx.Items(asset.Send(objcx.Sel("tracksWithMediaType:"), video))
		if len(tracks) != 1 {
			t.Errorf("%d video tracks, want 1", len(tracks))
			return
		}
		s := objc.Send[objcx.CGSize](tracks[0], objcx.Sel("naturalSize"))
		size = geom.PixelSize{W: int(s.W), H: int(s.H)}
	})
	return dur, size
}

func checkDuration(t *testing.T, got, want time.Duration) {
	t.Helper()
	if got < want-500*time.Millisecond || got > want+time.Second {
		t.Errorf("duration %v, want about %v", got, want)
	}
}

func TestRecordDisplay(t *testing.T) {
	d := mainDisplay(t)
	tg := Target{Kind: TargetDisplay, DisplayID: strconv.FormatUint(uint64(d.id), 10)}
	dur, size := probe(t, record(t, tg, 2*time.Second))
	checkDuration(t, dur, 2*time.Second)
	if size.W%2 != 0 || size.H%2 != 0 || size.W < int(d.frame.W) || size.H < int(d.frame.H) {
		t.Errorf("size %+v for a %vx%v pt display", size, d.frame.W, d.frame.H)
	}
	t.Logf("display %d: %v, %dx%d px", d.id, dur, size.W, size.H)
}

func TestRecordRegion(t *testing.T) {
	d := mainDisplay(t)
	const scale = 2
	r := geom.Rect{X: 200.3, Y: 120, W: 480, H: 270.2}.Snap(scale)
	tg := Target{Kind: TargetRegion, DisplayID: strconv.FormatUint(uint64(d.id), 10), Rect: r, Scale: scale}
	dur, size := probe(t, record(t, tg, 2*time.Second))
	checkDuration(t, dur, 2*time.Second)
	if want := r.Pixels(scale); size != want {
		t.Errorf("size %+v, want %+v", size, want)
	}
}

func TestRecordWindow(t *testing.T) {
	wins, err := New().Windows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(wins) == 0 {
		t.Skip("no window on screen to record")
	}
	for _, w := range wins {
		if w.ID == 0 || w.DisplayID == "" || w.Frame.Empty() {
			t.Errorf("window %+v", w)
		}
	}
	w := wins[0]
	t.Logf("recording the front window: %s (%v)", w.App, w.Frame)
	dur, size := probe(t, record(t, Target{Kind: TargetWindow, WindowID: w.ID}, time.Second))
	t.Logf("window: %v, %dx%d px", dur, size.W, size.H)
	if size.W <= 0 || size.H <= 0 || size.W%2 != 0 || size.H%2 != 0 {
		t.Errorf("size %+v", size)
	}
}

func TestCodecs(t *testing.T) {
	cs, err := New().Codecs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) == 0 || cs[0] != CodecH264 {
		t.Fatalf("codecs %v, want H.264 first", cs)
	}
	t.Logf("codecs %v", cs)
}

func TestCancelRemovesFile(t *testing.T) {
	d := mainDisplay(t)
	out := filepath.Join(t.TempDir(), "rec.mp4")
	tg := Target{Kind: TargetDisplay, DisplayID: strconv.FormatUint(uint64(d.id), 10)}
	s, err := New().Start(context.Background(), tg, Options{FPS: 30, Codec: CodecH264, OutPath: out})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := s.Cancel(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("file after Cancel: %v", err)
	}
	if err := <-s.Done(); err != nil {
		t.Errorf("Done after Cancel: %v", err)
	}
}

func TestStartRefusesExistingFile(t *testing.T) {
	d := mainDisplay(t)
	out := filepath.Join(t.TempDir(), "rec.mp4")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	tg := Target{Kind: TargetDisplay, DisplayID: strconv.FormatUint(uint64(d.id), 10)}
	if _, err := New().Start(context.Background(), tg, Options{FPS: 30, Codec: CodecH264, OutPath: out}); err == nil {
		t.Fatal("Start overwrote an existing file")
	}
	if b, _ := os.ReadFile(out); string(b) != "keep" {
		t.Error("the existing file changed")
	}
}

// TestPointerSidecar records the main display with Options.Input and a zoom mark, and checks the sidecar Stop writes and Cancel deletes. The global monitor is installed on the main thread, which a plain go test does not run, so only the mark is certain to be in the track; clicks need the app or an -target run.
func TestPointerSidecar(t *testing.T) {
	d := mainDisplay(t)
	tg := Target{Kind: TargetDisplay, DisplayID: strconv.FormatUint(uint64(d.id), 10), Scale: 1}
	start := func(name string) (Session, string) {
		out := filepath.Join(t.TempDir(), name)
		s, err := New().Start(context.Background(), tg, Options{FPS: 30, Codec: CodecH264, OutPath: out, Input: true})
		if err != nil {
			t.Fatal(err)
		}
		return s, out
	}

	s, out := start("marked.mp4")
	time.Sleep(500 * time.Millisecond)
	s.Mark()
	time.Sleep(500 * time.Millisecond)
	if _, err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	tr, err := input.Load(input.Path(out))
	if err != nil {
		t.Fatal(err)
	}
	if tr.Align != input.AlignStartCallback || tr.HostDuration < 900*time.Millisecond || tr.HostDuration > 3*time.Second {
		t.Errorf("track align %q, host duration %v", tr.Align, tr.HostDuration)
	}
	marks := tr.Marks()
	if len(marks) != 1 || marks[0].T < 300*time.Millisecond || marks[0].T > tr.HostDuration {
		t.Errorf("marks = %+v, want one about 0.5 s in", marks)
	}

	s, out = start("cancelled.mp4")
	time.Sleep(300 * time.Millisecond)
	if err := s.Cancel(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{out, input.Path(out)} {
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Cancel left %s: %v", p, err)
		}
	}
}
