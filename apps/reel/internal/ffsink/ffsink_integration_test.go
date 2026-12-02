//go:build integration && (windows || linux)

package ffsink

import (
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-media/mediafile"
)

// These tests encode through the real FFmpeg libraries: NSGO_MEDIA_FFMPEG names the directory holding them, as CI sets it.

func TestCodecsFindH264(t *testing.T) {
	got := Codecs()
	if len(got) == 0 || got[0] != H264 {
		t.Fatalf("Codecs() = %v, want H.264 first", got)
	}
	t.Logf("codecs on this machine: %v", got)
}

func TestSinkWritesThreeSeconds(t *testing.T) {
	const fps, seconds = 30, 3
	path := filepath.Join(t.TempDir(), "rec.mp4")
	s, err := Open(Config{Path: path, W: 320, H: 240, FPS: fps})
	if err != nil {
		t.Fatal(err)
	}
	name, hw := s.Encoder()
	t.Logf("encoder %s, hardware %v", name, hw)

	// The recording ends three seconds after the first frame on the wall clock, however fast the frames were pushed.
	start := time.Now()
	oldNow := now
	now = func() time.Time { return start }
	t.Cleanup(func() { now = oldNow })

	// BGRx frames whose gray level is their index, a little smaller than the file, so they are letterboxed, with padded rows.
	const w, h, stride = 300, 240, 300*4 + 16
	px := make([]byte, stride*h)
	for i := range fps * seconds {
		for y := range h {
			for x := range w {
				o := y*stride + 4*x
				px[o], px[o+1], px[o+2] = byte(2*i), byte(2*i), byte(2*i)
			}
		}
		if err := s.Push(px, w, h, stride, BGRX, time.Duration(i)*time.Second/fps); err != nil {
			t.Fatal(err)
		}
		settle(t, s)
	}
	now = func() time.Time { return start.Add((seconds*fps - 1) * time.Second / fps) }
	st, err := s.Close()
	if err != nil {
		t.Fatal(err)
	}
	if st.Frames != fps*seconds || st.DroppedFrames != 0 {
		t.Errorf("stats %+v, want %d frames", st, fps*seconds)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Bytes() != fi.Size() {
		t.Errorf("Bytes %d after Close, file %d", s.Bytes(), fi.Size())
	}

	rd, err := mediafile.OpenVideo(path, mediafile.ReadConfig{})
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	info := rd.Info()
	if info.Width != 320 || info.Height != 240 {
		t.Errorf("size %d×%d", info.Width, info.Height)
	}
	if d := info.Duration - seconds*time.Second; d < -time.Second/fps || d > time.Second/fps {
		t.Errorf("duration %v, want %ds", info.Duration, seconds)
	}
	img, _, err := rd.Frame(1500 * time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	rgba := img.(*image.RGBA)
	center := rgba.Pix[rgba.PixOffset(160, 120):]
	if g := int(center[1]); g < 2*45-8 || g > 2*45+8 {
		t.Errorf("frame at 1.5 s has gray %d, want about %d", g, 2*45)
	}
	// The letterbox bars are black.
	if bar := rgba.Pix[rgba.PixOffset(2, 120):]; bar[0] > 24 || bar[1] > 24 || bar[2] > 24 {
		t.Errorf("letterbox pixel %v, want black", bar[:4])
	}
}

// failingWriter forwards to mediafile's writer and, at write n, hands it a frame of another size, which fails the writer as an encoder's own error does, such as after a graphics card reset.
type failingWriter struct {
	encoder
	n, written int
}

func (f *failingWriter) WriteVideo(img image.Image) error {
	if f.written == f.n {
		return f.encoder.WriteVideo(image.NewRGBA(image.Rect(0, 0, 16, 16)))
	}
	f.written++
	return f.encoder.WriteVideo(img)
}

func TestSinkKeepsTheFramesBeforeAnEncodeError(t *testing.T) {
	const fps, n = 30, 20
	oldOpen, oldNow := openEncoder, now
	t.Cleanup(func() { openEncoder, now = oldOpen, oldNow })
	openEncoder = func(path string, codec Codec, w, h, fps, quality int) (encoder, error) {
		enc, err := openPlatformEncoder(path, codec, w, h, fps, quality)
		if err != nil {
			return nil, err
		}
		return &failingWriter{encoder: enc, n: n}, nil
	}
	start := time.Now()
	now = func() time.Time { return start }

	dir := t.TempDir()
	path := filepath.Join(dir, "rec.mp4")
	s, err := Open(Config{Path: path, W: 320, H: 240, FPS: fps})
	if err != nil {
		t.Fatal(err)
	}
	const w, h = 320, 240
	px := make([]byte, 4*w*h)
	// Each frame is written when the next arrives, so frames 0 to n-1 are written and frame n fails.
	for i := range n + 2 {
		for o := 0; o < len(px); o += 4 {
			px[o], px[o+1], px[o+2] = byte(4*i), byte(4*i), byte(4*i)
		}
		if err := s.Push(px, w, h, 4*w, BGRX, time.Duration(i)*time.Second/fps); err != nil {
			t.Fatalf("Push %d: %v", i, err)
		}
		settle(t, s)
	}
	if s.failure() == nil {
		t.Fatal("the frame of another size did not fail the writer")
	}
	st, err := s.Close()
	if err == nil {
		t.Fatal("Close after the encode error gave no error")
	}
	t.Logf("Close: %v", err)
	if st.Frames != n {
		t.Errorf("stats %+v, want %d frames", st, n)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "rec.mp4" {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("the directory holds %v, want rec.mp4 alone", names)
	}

	rd, err := mediafile.OpenVideo(path, mediafile.ReadConfig{})
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	frames := 0
	for {
		_, _, err := rd.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("frame %d: %v", frames, err)
		}
		frames++
	}
	if frames != n {
		t.Errorf("the kept file holds %d frames, want %d", frames, n)
	}
}
