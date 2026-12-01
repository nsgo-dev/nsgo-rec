// Package media reads, cuts and renders the MP4 files the recorder writes: their properties, a trimmed copy, a zoomed copy, and their decoded frames for the GIF encoder.
//
// The interface is platform-neutral; each platform provides New in a file built for it (media_darwin.go uses AVFoundation, media_ffmpeg.go uses NSGo Media's FFmpeg libraries on Windows and Linux), and a platform without a backend gets a Media whose methods return errors.ErrUnsupported. Every method may block and may be called from any goroutine.
package media

import (
	"context"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// Range is a span of a recording, from Start to End, both measured from the start of the file. The zero Range, and any Range whose End is 0, runs to the end of the file.
type Range struct{ Start, End time.Duration }

// Whole reports whether r runs from the start to the end of a file of duration d, so that cutting it changes nothing.
func (r Range) Whole(d time.Duration) bool {
	return r.Start <= 0 && (r.End <= 0 || r.End >= d)
}

// Clamp returns r resolved against a file of duration d: End 0 becomes d, and both ends lie within [0, d] with Start <= End.
func (r Range) Clamp(d time.Duration) Range {
	if r.End <= 0 || r.End > d {
		r.End = d
	}
	r.Start = min(max(r.Start, 0), r.End)
	return r
}

// Duration returns the length of r resolved against a file of duration d.
func (r Range) Duration(d time.Duration) time.Duration {
	c := r.Clamp(d)
	return c.End - c.Start
}

// Info describes a video file.
type Info struct {
	// Duration is the presentation length.
	Duration time.Duration
	// Width and Height are the video track's natural size in pixels.
	Width, Height int
	// FPS is the track's nominal frame rate, the average of a variable frame rate recording.
	FPS float64
}

// Frame is one decoded video frame.
type Frame struct {
	// PTS is the frame's presentation time measured from the Range's Start. Recordings are variable frame rate, so frames are irregularly spaced; a frame shows until the next one's PTS, the last until the Range's end.
	PTS time.Duration
	// W and H are the frame's size in pixels; Stride is the bytes per row of BGRA, at least 4*W.
	W, H, Stride int
	// BGRA holds H rows of Stride bytes, blue, green, red and alpha per pixel. It is valid only until the callback returns.
	BGRA []byte
}

// View maps a time from the start of the file to the part of the frame to show then, normalized to the frame (0..1 on both axes, origin at its top-left corner): {0, 0, 1, 1} is the whole frame. zoom.Camera.At is one. A nil View shows the whole frame throughout.
type View func(t time.Duration) geom.Rect

// Media reads and cuts video files.
type Media interface {
	// Probe returns path's properties.
	Probe(path string) (Info, error)
	// Trim writes the part r of in to out as an MP4 without re-encoding. The cut is frame-exact through the MP4 edit list (verified in M0); out may carry up to one extra group of pictures before r.Start that players honouring edit lists do not show. out must not exist. On Windows and Linux, until mediafile can copy streams, Trim re-encodes at the source's average frame rate instead, which is slower and loses some quality.
	Trim(ctx context.Context, in, out string, r Range) error
	// Render writes the part r of in to out as a constant frame rate MP4 at fps frames a second, re-encoded in in's codec at its size: each output frame shows view at its time in in, r.Start plus its index over fps, scaled up to fill the frame. It reports increasing progress from 0 to 1 when progress is not nil, giving 1 only once out is in place, and stops with ctx's error when ctx is done, leaving no file. out must not exist. It is slower than Trim and loses some quality, so it is meant for a range that view zooms in.
	Render(ctx context.Context, in, out string, r Range, view View, fps int, progress func(float64)) error
	// Frames decodes the frames of path that show within r, in presentation order, and calls fn with each. A frame that starts before r.Start but still shows at r.Start is delivered with PTS 0. When maxW is positive and the video is wider, frames are scaled down to maxW pixels wide, keeping the aspect ratio. Frames stops at the first error fn returns, or when ctx is done, and returns that error.
	Frames(ctx context.Context, path string, r Range, maxW int, fn func(Frame) error) error
}
