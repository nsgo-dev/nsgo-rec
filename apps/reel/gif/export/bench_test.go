package export

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
)

// uiMedia is a synthetic 30 second 1440x900 screen recording: a window with a sidebar and a page of text that scrolls every five seconds, a cursor that moves for the first eight seconds and again from 15 to 20, typing from 8 to 15, a playing video thumbnail from 20 to 26, and nothing but a scroll in the last four seconds. Like a ScreenCaptureKit recording it has a frame only when something changed, at most 30 a second. It renders frames at the width Frames asks for, as AVFoundation scales while decoding.
type uiMedia struct {
	w, h int
	d    time.Duration
}

func newUIMedia() *uiMedia { return &uiMedia{w: 1440, h: 900, d: 30 * time.Second} }

func (m *uiMedia) Probe(string) (media.Info, error) {
	return media.Info{Duration: m.d, Width: m.w, Height: m.h, FPS: 30}, nil
}

func (m *uiMedia) Trim(context.Context, string, string, media.Range) error {
	return errors.ErrUnsupported
}

func (m *uiMedia) Render(context.Context, string, string, media.Range, media.View, int, func(float64)) error {
	return errors.ErrUnsupported
}

// changes reports whether anything moves at time t.
func (m *uiMedia) changes(t time.Duration) bool {
	s := t.Seconds()
	scrolling := s >= 5 && int(s*10)%50 < 3 // a 300 ms scroll every five seconds
	return s < 26 || scrolling
}

func (m *uiMedia) Frames(ctx context.Context, _ string, r media.Range, maxW int, fn func(media.Frame) error) error {
	r = r.Clamp(m.d)
	w, h := m.w, m.h
	if maxW > 0 && maxW < w {
		h = max(h*maxW/w/2*2, 2)
		w = maxW
	}
	k := float64(w) / float64(m.w)
	sc := func(v float64) int { return int(v*k + 0.5) }
	stride := 4 * w
	chrome := make([]byte, stride*h)
	rect := func(buf []byte, x0, y0, x1, y1 int, c [3]byte) {
		for y := max(y0, 0); y < min(y1, h); y++ {
			row := buf[y*stride:]
			for x := max(x0, 0); x < min(x1, w); x++ {
				row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = c[2], c[1], c[0], 0xff
			}
		}
	}
	// Desktop, title bar, and a sidebar with a vertical gradient.
	rect(chrome, 0, 0, w, h, [3]byte{236, 236, 236})
	rect(chrome, 0, 0, w, sc(28), [3]byte{214, 214, 218})
	for y := sc(28); y < h; y++ {
		v := byte(240 - 30*y/h)
		rect(chrome, 0, y, sc(220), y+1, [3]byte{v, v, v + 8})
	}
	for i := range 12 {
		rect(chrome, sc(16), sc(48+float64(i)*28), sc(16+60+float64(i*7%50)), sc(58+float64(i)*28), [3]byte{90, 90, 100})
	}

	// The page of text, twice as tall as the content area, which scrolls through it.
	cx0, cy0, cx1, cy1 := sc(220), sc(28), w, sc(820)
	cw, ch := cx1-cx0, cy1-cy0
	page := make([]byte, 4*cw*2*ch)
	pageRect := func(x0, y0, x1, y1 int, c [3]byte) {
		for y := max(y0, 0); y < min(y1, 2*ch); y++ {
			row := page[y*4*cw:]
			for x := max(x0, 0); x < min(x1, cw); x++ {
				row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = c[2], c[1], c[0], 0xff
			}
		}
	}
	pageRect(0, 0, cw, 2*ch, [3]byte{255, 255, 255})
	seed := uint32(1)
	next := func() uint32 { seed = seed*1664525 + 1013904223; return seed >> 8 }
	for line := 0; float64(line)*22 < float64(2*ch)/k; line++ {
		x := 24.0
		for x < float64(cw)/k-120 {
			ww := 20 + float64(next()%70)
			c := [3]byte{40, 40, 46}
			if next()%9 == 0 {
				c = [3]byte{30, 90, 200} // a link
			}
			pageRect(sc(x), sc(float64(line)*22+8), sc(x+ww), sc(float64(line)*22+18), c)
			x += ww + 8
		}
	}

	buf := make([]byte, stride*h)
	for i := 0; ; i++ {
		t := time.Duration(i) * time.Second / 30
		if t >= r.End {
			return nil
		}
		if i > 0 && !m.changes(t) {
			continue
		}
		// The frame shows until the next one; skip those that end before the range.
		if t+time.Second/30 <= r.Start {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		s := t.Seconds()
		copy(buf, chrome)
		scroll := min(int(s/5), 5) * sc(120)
		if f := s - float64(int(s/5))*5; s >= 5 && f < 0.3 && int(s/5) <= 5 {
			scroll -= int(float64(sc(120)) * (1 - f/0.3))
		}
		scroll = max(scroll, 0) % ch
		for y := range ch {
			copy(buf[(cy0+y)*stride+4*cx0:(cy0+y)*stride+4*cx1], page[(y+scroll)*4*cw:(y+scroll+1)*4*cw])
		}
		// The text field and what has been typed into it.
		rect(buf, sc(240), sc(840), sc(1400), sc(880), [3]byte{255, 255, 255})
		typed := int(min(max(s-8, 0), 7) * 10)
		for c := range typed {
			if c%7 != 6 {
				rect(buf, sc(252+float64(c)*9), sc(852), sc(259+float64(c)*9), sc(866), [3]byte{30, 30, 30})
			}
		}
		// The video thumbnail: many colors, all changing.
		if s >= 20 && s < 26 {
			vx0, vy0, vx1, vy1 := sc(1150), sc(60), sc(1390), sc(195)
			for y := vy0; y < vy1; y++ {
				row := buf[y*stride:]
				for x := vx0; x < vx1; x++ {
					row[4*x] = byte(x*3 + i*5)
					row[4*x+1] = byte(y*2 + i*3)
					row[4*x+2] = byte((x + y + i*7) / 2)
				}
			}
		}
		// The cursor follows a Lissajous path while moving and rests otherwise.
		ms := min(s, 8)
		if s >= 15 {
			ms = 8 + min(s, 20) - 15
		}
		px := 720 + 500*sinApprox(ms*0.9)
		py := 450 + 300*sinApprox(ms*1.3+1)
		rect(buf, sc(px), sc(py), sc(px+12), sc(py+18), [3]byte{0, 0, 0})
		rect(buf, sc(px+2), sc(py+2), sc(px+9), sc(py+14), [3]byte{255, 255, 255})

		if err := fn(media.Frame{PTS: max(t-r.Start, 0), W: w, H: h, Stride: stride, BGRA: buf}); err != nil {
			return err
		}
	}
}

// sinApprox is a cheap periodic curve in [-1, 1], enough for a cursor path.
func sinApprox(x float64) float64 {
	p := x/2 - float64(int(x/2))
	if p < 0.5 {
		return 4*p - 1
	}
	return 3 - 4*p
}

type countWriter struct{ n int }

func (w *countWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	return len(p), nil
}

// BenchmarkExport exports the 30 second synthetic recording; its time includes rendering the frames, which stands in for decoding them. The size metric is the GIF's size in megabytes.
func BenchmarkExport(b *testing.B) {
	for _, scale := range []int{50, 100} {
		for _, fps := range []int{10, 15, 20} {
			b.Run(fmt.Sprintf("scale=%d/fps=%d", scale, fps), func(b *testing.B) {
				m := newUIMedia()
				var size int
				for b.Loop() {
					var w countWriter
					if err := Export(context.Background(), m, "", media.Range{}, Options{FPS: fps, Scale: scale}, &w, nil); err != nil {
						b.Fatal(err)
					}
					size = w.n
				}
				b.ReportMetric(float64(size)/1e6, "MB")
			})
		}
	}
}
