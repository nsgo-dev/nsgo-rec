// Package mediafake is a deterministic media.Media for tests: it reports a configured Info, copies files for Trim and Render, and synthesizes variable frame rate BGRA frames whose pixels encode their index.
package mediafake

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
)

// Media is a fake media.Media. Set its fields before use; its methods are safe from any goroutine.
type Media struct {
	// Info is what Probe reports for every path, and the size and length of the frames Frames makes.
	Info media.Info
	// PTS lists the presentation times of the file's frames from its start, ascending; nil means one frame every 1/Info.FPS.
	PTS []time.Duration
	// Stride pads each frame row to this many bytes when larger than 4*width, as AVAssetReader can.
	Stride int
	// Err, when set, fails every method.
	Err error

	mu      sync.Mutex
	trims   []Trim
	renders []Render
	corrupt map[string]bool
}

// Trim is one call of Media.Trim.
type Trim struct {
	In, Out string
	Range   media.Range
}

// Render is one call of Media.Render.
type Render struct {
	In, Out string
	Range   media.Range
	View    media.View
	FPS     int
}

var _ media.Media = (*Media)(nil)

// New returns a fake whose file is w×h pixels, lasts d and has frames at fps.
func New(w, h int, d time.Duration, fps float64) *Media {
	return &Media{Info: media.Info{Duration: d, Width: w, Height: h, FPS: fps}}
}

// Probe returns Info if path exists and was not made Corrupt.
func (m *Media) Probe(path string) (media.Info, error) {
	if m.Err != nil {
		return media.Info{}, m.Err
	}
	if _, err := os.Stat(path); err != nil {
		return media.Info{}, err
	}
	m.mu.Lock()
	bad := m.corrupt[path]
	m.mu.Unlock()
	if bad {
		return media.Info{}, errors.New("mediafake: " + path + " is not a movie")
	}
	return m.Info, nil
}

// Corrupt makes Probe fail for the file at path from now on, as for a recording whose writer could not finish it.
func (m *Media) Corrupt(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.corrupt == nil {
		m.corrupt = map[string]bool{}
	}
	m.corrupt[path] = true
}

// Trim copies in to out and records the call.
func (m *Media) Trim(ctx context.Context, in, out string, r media.Range) error {
	if err := m.copyFile(ctx, in, out); err != nil {
		return err
	}
	m.mu.Lock()
	m.trims = append(m.trims, Trim{In: in, Out: out, Range: r})
	m.mu.Unlock()
	return nil
}

// Render copies in to out, reporting progress 0.5 and then 1, and records the call.
func (m *Media) Render(ctx context.Context, in, out string, r media.Range, view media.View, fps int, progress func(float64)) error {
	if progress != nil {
		progress(0.5)
	}
	if err := m.copyFile(ctx, in, out); err != nil {
		return err
	}
	m.mu.Lock()
	m.renders = append(m.renders, Render{In: in, Out: out, Range: r, View: view, FPS: fps})
	m.mu.Unlock()
	if progress != nil {
		progress(1)
	}
	return nil
}

// copyFile copies in to out, which must not exist.
func (m *Media) copyFile(ctx context.Context, in, out string) error {
	if m.Err != nil {
		return m.Err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	if _, err := os.Stat(out); err == nil {
		return errors.New("mediafake: " + out + " exists")
	}
	return os.WriteFile(out, data, 0o644)
}

// Trims returns the calls of Trim so far.
func (m *Media) Trims() []Trim {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Trim(nil), m.trims...)
}

// Renders returns the calls of Render so far.
func (m *Media) Renders() []Render {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Render(nil), m.renders...)
}

// Times returns the presentation times of the file's frames.
func (m *Media) Times() []time.Duration {
	if m.PTS != nil {
		return m.PTS
	}
	if m.Info.FPS <= 0 {
		return []time.Duration{0}
	}
	step := time.Duration(float64(time.Second) / m.Info.FPS)
	var out []time.Duration
	for t := time.Duration(0); t < m.Info.Duration; t += step {
		out = append(out, t)
	}
	return out
}

// Frames delivers the frames showing within r. Frame i of the file (its index in Times) has every pixel set to Pixel(i).
func (m *Media) Frames(ctx context.Context, path string, r media.Range, maxW int, fn func(media.Frame) error) error {
	if m.Err != nil {
		return m.Err
	}
	r = r.Clamp(m.Info.Duration)
	w, h := m.Info.Width, m.Info.Height
	if maxW > 0 && w > maxW {
		h = max(h*maxW/w/2*2, 2)
		w = maxW
	}
	stride := max(m.Stride, 4*w)
	buf := make([]byte, stride*h)
	times := m.Times()
	for i, t := range times {
		next := r.End
		if i+1 < len(times) {
			next = times[i+1]
		}
		if t >= r.End || next <= r.Start {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		px := Pixel(i)
		for y := range h {
			row := buf[y*stride:]
			for x := range w {
				copy(row[4*x:4*x+4], px[:])
			}
		}
		if err := fn(media.Frame{PTS: max(t-r.Start, 0), W: w, H: h, Stride: stride, BGRA: buf}); err != nil {
			return err
		}
	}
	return nil
}

// Pixel returns the BGRA value of every pixel of frame i.
func Pixel(i int) [4]byte {
	return [4]byte{byte(i), byte(i >> 8), byte(i * 37), 0xff}
}
