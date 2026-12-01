//go:build windows || linux

package media

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-media/mediafile"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/zoom"
)

// New returns the Media of Windows and Linux, on NSGo Media's FFmpeg libraries (mediafile), which nsgo build ships beside the app.
//
// mediafile has no stream copy yet, so Trim re-encodes the kept range at the source's average frame rate, which is slower than a passthrough and loses some quality; the recordings ffsink writes are constant frame rate, so no frame is lost or duplicated.
func New() Media { return ffMedia{} }

type ffMedia struct{}

// renderQuality is the constant quality, on mediafile's 1 to 100 scale, that Render and Trim re-encode at.
const renderQuality = 85

func (ffMedia) Probe(path string) (Info, error) {
	rd, err := mediafile.OpenVideo(path, mediafile.ReadConfig{})
	if err != nil {
		return Info{}, fmt.Errorf("media: open %s: %w", path, err)
	}
	defer rd.Close()
	return infoOf(rd.Info()), nil
}

// infoOf converts mediafile's description of a video track.
func infoOf(v mediafile.VideoInfo) Info {
	info := Info{Duration: v.Duration, Width: v.Width, Height: v.Height}
	if v.RateNum > 0 && v.RateDen > 0 {
		info.FPS = float64(v.RateNum) / float64(v.RateDen)
	}
	return info
}

func (m ffMedia) Trim(ctx context.Context, in, out string, r Range) error {
	info, err := m.Probe(in)
	if err != nil {
		return err
	}
	return m.Render(ctx, in, out, r, nil, trimRate(info.FPS), nil)
}

func (ffMedia) Render(ctx context.Context, in, out string, r Range, view View, fps int, progress func(float64)) error {
	if fps <= 0 {
		return fmt.Errorf("media: frame rate %d is not positive", fps)
	}
	err := writeNew(ctx, out, func(tmp string) error { return render(ctx, in, tmp, r, view, fps, progress) })
	// 1 is kept for when out is in place, as the GIF writer does.
	if err == nil && progress != nil {
		progress(1)
	}
	return err
}

// render writes the frames of Render to tmp, which does not exist.
func render(ctx context.Context, in, tmp string, r Range, view View, fps int, progress func(float64)) error {
	rd, err := mediafile.OpenVideo(in, mediafile.ReadConfig{Hardware: true})
	if err != nil {
		return fmt.Errorf("media: open %s: %w", in, err)
	}
	defer rd.Close()
	info := rd.Info()
	if info.Duration <= 0 {
		return fmt.Errorf("media: %s gives no duration", in)
	}
	c := r.Clamp(info.Duration)
	n := frameCount(c.End-c.Start, fps)
	if n == 0 {
		return fmt.Errorf("media: the range %v to %v of %s holds no frame", c.Start, c.End, in)
	}
	w, h := info.Width&^1, info.Height&^1
	wr, err := createVideo(tmp, codecOf(info.Codec), w, h, fps)
	if err != nil {
		return err
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	whole := geom.Rect{W: 1, H: 1}
	step := 0.0
	for i := range n {
		if err := ctx.Err(); err != nil {
			wr.Abort()
			return err
		}
		t := c.Start + frameTime(i, fps)
		img, _, err := rd.Frame(t)
		if err != nil {
			wr.Abort()
			return fmt.Errorf("media: read %s at %v: %w", in, t, err)
		}
		v := whole
		if view != nil {
			v = view(t)
		}
		out := img
		if v != whole || !img.Bounds().Eq(dst.Rect) {
			cropParallel(dst, img, v)
			out = dst
		}
		if err := wr.WriteVideo(out); err != nil {
			wr.Abort()
			return fmt.Errorf("media: encode: %w", err)
		}
		// Progress stays below 1, which Render reports once the file is in place; it is reported in steps of a hundredth.
		if p := float64(i+1) / float64(n) * 0.99; progress != nil && p-step >= 0.01 {
			step = p
			progress(p)
		}
	}
	if err := wr.Close(); err != nil {
		return fmt.Errorf("media: encode: %w", err)
	}
	return nil
}

// cropParallel draws zoom.Crop(dst, src, v) in horizontal bands, one per processor, as the GIF export does.
func cropParallel(dst *image.RGBA, src image.Image, v geom.Rect) {
	h := dst.Rect.Dy()
	bands := min(runtime.GOMAXPROCS(0), h)
	var wg sync.WaitGroup
	for b := range bands {
		band := image.Rect(dst.Rect.Min.X, dst.Rect.Min.Y+h*b/bands, dst.Rect.Max.X, dst.Rect.Min.Y+h*(b+1)/bands)
		wg.Go(func() { zoom.CropBand(dst, band, src, v) })
	}
	wg.Wait()
}

// codecOf is the mediafile codec Render writes for a source in FFmpeg's codec name: the same where MP4 takes it, else H.264.
func codecOf(name string) string {
	if name == "hevc" {
		return mediafile.HEVC
	}
	return mediafile.H264
}

// createVideo starts an MP4 at path, falling back to H.264 when no HEVC encoder opens on this machine, as a recording made elsewhere may be HEVC.
func createVideo(path, codec string, w, h, fps int) (*mediafile.VideoWriter, error) {
	open := func(codec string) (*mediafile.VideoWriter, error) {
		return mediafile.CreateVideo(path, mediafile.VideoConfig{
			Container: mediafile.MP4,
			Video:     mediafile.VideoStream{Codec: codec, Width: w, Height: h, RateNum: fps, RateDen: 1, Quality: renderQuality},
		})
	}
	wr, err := open(codec)
	// mediafile has no sentinel for this, only the message newVideoTrack writes (mediafile/tracks.go).
	if err != nil && codec == mediafile.HEVC && strings.Contains(err.Error(), "no hevc encoder opened") {
		wr, err = open(mediafile.H264)
	}
	if err != nil {
		return nil, fmt.Errorf("media: encode: %w", err)
	}
	return wr, nil
}

func (ffMedia) Frames(ctx context.Context, path string, r Range, maxW int, fn func(Frame) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rd, err := mediafile.OpenVideo(path, mediafile.ReadConfig{Hardware: true})
	if err != nil {
		return fmt.Errorf("media: open %s: %w", path, err)
	}
	defer rd.Close()
	info := rd.Info()
	if info.Duration <= 0 {
		return fmt.Errorf("media: %s gives no duration", path)
	}
	c := r.Clamp(info.Duration)
	var conv converter
	return walk(ctx, rd, c, stepOf(infoOf(info).FPS), func(img image.Image, pts time.Duration) error {
		return fn(conv.frame(img, pts, maxW))
	})
}

// writeNew has write make a file at a temporary path beside out, then moves it to out, which must not exist; the temporary file never outlives the call. mediafile's writer would replace an existing file, so the move is a link, which fails when out appeared meanwhile.
func writeNew(ctx context.Context, out string, write func(tmp string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(out); err == nil {
		return fmt.Errorf("media: %s: %w", out, fs.ErrExist)
	}
	// Reserve a unique name beside out and free it for the writer, which creates its own hidden file and renames it to this name when done.
	f, err := os.CreateTemp(filepath.Dir(out), "."+filepath.Base(out)+".*.mp4")
	if err != nil {
		return fmt.Errorf("media: %w", err)
	}
	tmp := f.Name()
	f.Close()
	if err := os.Remove(tmp); err != nil {
		return fmt.Errorf("media: %w", err)
	}
	defer os.Remove(tmp)

	if err := write(tmp); err != nil {
		return err
	}
	err = os.Link(tmp, out)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("media: %w", err)
	}
	// Volumes without hard links (FAT, exFAT, some SMB shares) refuse Link, so fall back to Rename once out is confirmed absent; unlike Link, this does not guard against out being created between the check and the rename.
	if _, statErr := os.Lstat(out); statErr == nil {
		return fmt.Errorf("media: %s: %w", out, fs.ErrExist)
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return fmt.Errorf("media: %w", err)
	}
	if err := os.Rename(tmp, out); err != nil {
		return fmt.Errorf("media: %w", err)
	}
	return nil
}
