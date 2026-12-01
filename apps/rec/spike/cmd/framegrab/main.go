//go:build darwin

// Command framegrab writes the decoded frame nearest a time as a half-size PNG.
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/spike/av"
)

func main() {
	at := flag.Float64("t", 1, "seconds")
	div := flag.Int("div", 2, "downscale factor")
	flag.Parse()
	in, out := flag.Arg(0), flag.Arg(1)
	var best *image.RGBA
	bestD, bestPTS := math.MaxFloat64, 0.0
	err := av.Frames(in, func(f av.Frame) error {
		if d := math.Abs(f.PTS - *at); d < bestD {
			bestD, bestPTS = d, f.PTS
			img := image.NewRGBA(image.Rect(0, 0, f.W / *div, f.H / *div))
			for y := range f.H / *div {
				for x := range f.W / *div {
					p := f.BGRA[(y**div)*f.Stride+(x**div)*4:]
					img.Set(x, y, color.RGBA{p[2], p[1], p[0], 255})
				}
			}
			best = img
		}
		return nil
	})
	if err != nil || best == nil {
		log.Fatalf("frames: %v", err)
	}
	fh, err := os.Create(out)
	if err != nil {
		log.Fatal(err)
	}
	defer fh.Close()
	if err := png.Encode(fh, best); err != nil {
		log.Fatal(err)
	}
	log.Printf("frame at %.4f -> %s", bestPTS, out)
}
