//go:build darwin && integration

package recorder

import (
	"context"
	"image/gif"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/gif/export"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
)

// TestPipeline runs what the app does with a recording, on the real screen: it records 3 s of a region, trims the middle second with AVFoundation and exports that second as a GIF at 15 fps and half size, logging the files' sizes and the export's time.
func TestPipeline(t *testing.T) {
	d := mainDisplay(t)
	const scale = 2
	r := geom.Rect{X: 100, Y: 100, W: 640, H: 360}
	tg := Target{Kind: TargetRegion, DisplayID: strconv.FormatUint(uint64(d.id), 10), Rect: r, Scale: scale}
	master := record(t, tg, 3*time.Second)
	m := media.New()
	info, err := m.Probe(master)
	if err != nil {
		t.Fatal(err)
	}
	checkDuration(t, info.Duration, 3*time.Second)
	if info.Width != 1280 || info.Height != 720 {
		t.Errorf("recording is %dx%d, want 1280x720", info.Width, info.Height)
	}

	dir := t.TempDir()
	trimmed := filepath.Join(dir, "trimmed.mp4")
	if err := m.Trim(context.Background(), master, trimmed, media.Range{Start: time.Second, End: 2 * time.Second}); err != nil {
		t.Fatal(err)
	}
	ti, err := m.Probe(trimmed)
	if err != nil {
		t.Fatal(err)
	}
	if ti.Duration < 950*time.Millisecond || ti.Duration > 1050*time.Millisecond {
		t.Errorf("trimmed recording lasts %v, want 1 s", ti.Duration)
	}

	out := filepath.Join(dir, "trimmed.gif")
	began := time.Now()
	if err := export.WriteFile(context.Background(), m, trimmed, media.Range{}, export.Options{FPS: 15, Scale: 50}, out, nil); err != nil {
		t.Fatal(err)
	}
	took := time.Since(began)
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatalf("the GIF does not decode: %v", err)
	}
	if g.Config.Width != 640 || g.Config.Height != 360 {
		t.Errorf("GIF is %dx%d, want 640x360", g.Config.Width, g.Config.Height)
	}
	total := 0
	for _, d := range g.Delay {
		total += d
	}
	if total < 93 || total > 107 {
		t.Errorf("GIF lasts %d hundredths of a second, want 1 s", total)
	}
	t.Logf("recording %v, %d bytes; trimmed %v, %d bytes; GIF %d frames, %d hundredths, %d bytes, exported in %v",
		info.Duration, size(t, master), ti.Duration, size(t, trimmed), len(g.Image), total, size(t, out), took.Round(time.Millisecond))
}

func size(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}
