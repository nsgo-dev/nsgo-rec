// Copyright 2013 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package enc writes animated GIFs one frame at a time.
//
// It is a fork of Go's image/gif writer.go. The standard library's EncodeAll needs every frame in memory at once; this Encoder takes frames as they are made, LZW-compresses up to Options.Workers of them in parallel, and writes them in the order they were given. Every frame uses the one global color table, and the output stays byte-for-byte what EncodeAll writes for the same frames.
package enc

import (
	"bufio"
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math/bits"
	"runtime"
)

// Block introducers, flags and graphic control extension fields, as in image/gif.
const (
	fColorTable      = 1 << 7
	sExtension       = 0x21
	sImageDescriptor = 0x2C
	sTrailer         = 0x3B
	gcLabel          = 0xF9
	gcBlockSize      = 0x04
)

// Disposal methods for Frame.Disposal, as in image/gif.
const (
	DisposalNone       = 0x01
	DisposalBackground = 0x02
	DisposalPrevious   = 0x03
)

// MaxDelay is the longest Frame.Delay a GIF can store, in hundredths of a second.
const MaxDelay = 1<<16 - 1

// Options describe the whole animation.
type Options struct {
	// Width and Height are the canvas size in pixels, each from 1 to 65535.
	Width, Height int
	// Palette is the global color table, from 1 to 256 colors. Its first fully transparent entry, if any, is the transparent index of every frame.
	Palette color.Palette
	// LoopCount is how many times the animation repeats after its first run; 0 loops forever and -1 plays it once.
	LoopCount int
	// BackgroundIndex is the palette index of the canvas background.
	BackgroundIndex uint8
	// Workers is how many frames are compressed at once; 0 means runtime.GOMAXPROCS(0) and 1 compresses each frame inside WriteFrame. The output does not depend on it.
	Workers int
}

// Frame is one image of the animation.
type Frame struct {
	// Image holds palette indices into Options.Palette, and its Bounds place the frame on the canvas; its own Palette is not used. The Encoder owns Image until Close returns, so the caller must not change it.
	Image *image.Paletted
	// Delay is how long the frame shows, in hundredths of a second, from 0 to MaxDelay.
	Delay int
	// Disposal says what happens to the frame's area before the next frame is drawn: 0 (unspecified) or one of the Disposal constants.
	Disposal byte
}

// Encoder writes one animated GIF. Its methods must be called from one goroutine.
type Encoder struct {
	w           *bufio.Writer
	err         error
	width       int
	height      int
	litWidth    int
	transparent int
	workers     int
	pending     []*job
	buf         [256]byte
}

// job is a frame being compressed; done closes when data is ready.
type job struct {
	header []byte
	data   []byte
	err    error
	done   chan struct{}
}

// Begin writes the GIF header, the global color table and the looping extension to w and returns the Encoder for the frames.
func Begin(w io.Writer, o Options) (*Encoder, error) {
	if o.Width < 1 || o.Width >= 1<<16 || o.Height < 1 || o.Height >= 1<<16 {
		return nil, fmt.Errorf("gif: canvas %dx%d is out of range", o.Width, o.Height)
	}
	if len(o.Palette) == 0 || len(o.Palette) > 256 {
		return nil, fmt.Errorf("gif: palette has %d colors, want 1 to 256", len(o.Palette))
	}
	workers := o.Workers
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	paddedSize := log2(len(o.Palette))
	e := &Encoder{
		w:           bufio.NewWriter(w),
		width:       o.Width,
		height:      o.Height,
		litWidth:    max(paddedSize+1, 2),
		transparent: -1,
		workers:     workers,
	}
	for i, c := range o.Palette {
		if c == nil {
			return nil, errors.New("gif: cannot encode color table with nil entries")
		}
		if _, _, _, a := c.RGBA(); a == 0 {
			e.transparent = i
			break
		}
	}

	e.write([]byte("GIF89a"))
	binary.LittleEndian.PutUint16(e.buf[0:2], uint16(o.Width))
	binary.LittleEndian.PutUint16(e.buf[2:4], uint16(o.Height))
	e.buf[4] = fColorTable | uint8(paddedSize)
	e.buf[5] = o.BackgroundIndex
	e.buf[6] = 0x00 // Pixel Aspect Ratio.
	e.write(e.buf[:7])
	var table [3 * 256]byte
	e.write(encodeColorTable(table[:], o.Palette, paddedSize))

	if o.LoopCount >= 0 {
		e.write([]byte{sExtension, 0xff, 0x0b}) // Application Extension, Block Size.
		e.write([]byte("NETSCAPE2.0"))
		e.buf[0] = 0x03 // Block Size.
		e.buf[1] = 0x01 // Sub-block Index.
		binary.LittleEndian.PutUint16(e.buf[2:4], uint16(o.LoopCount))
		e.buf[4] = 0x00 // Block Terminator.
		e.write(e.buf[:5])
	}
	if e.err != nil {
		return nil, e.err
	}
	return e, nil
}

// WriteFrame adds f to the animation. It returns once f is queued; the frame reaches the writer in order, at the latest when Close returns. After an error every later call returns it.
func (e *Encoder) WriteFrame(f Frame) error {
	if e.err != nil {
		return e.err
	}
	if f.Image == nil {
		return errors.New("gif: frame has no image")
	}
	b := f.Image.Bounds()
	if b.Empty() || !b.In(image.Rect(0, 0, e.width, e.height)) {
		return fmt.Errorf("gif: frame %v is outside the %dx%d canvas", b, e.width, e.height)
	}
	if f.Delay < 0 || f.Delay > MaxDelay {
		return fmt.Errorf("gif: frame delay %d is out of range", f.Delay)
	}
	if f.Disposal > DisposalPrevious {
		return fmt.Errorf("gif: unknown disposal %d", f.Disposal)
	}

	j := &job{header: e.frameHeader(b, f.Delay, f.Disposal), done: make(chan struct{})}
	if e.workers == 1 {
		j.data, j.err = compress(f.Image, e.litWidth)
		e.writeJob(j)
		return e.err
	}
	for len(e.pending) >= e.workers {
		e.drainOne()
	}
	e.pending = append(e.pending, j)
	go func() {
		j.data, j.err = compress(f.Image, e.litWidth)
		close(j.done)
	}()
	return e.err
}

// Close waits for the queued frames, writes them and the trailer, and flushes the writer. It does not close the underlying io.Writer.
func (e *Encoder) Close() error {
	for len(e.pending) > 0 {
		e.drainOne()
	}
	e.writeByte(sTrailer)
	if e.err == nil {
		e.err = e.w.Flush()
	}
	return e.err
}

// drainOne waits for the oldest queued frame and writes it.
func (e *Encoder) drainOne() {
	j := e.pending[0]
	e.pending[0] = nil
	e.pending = e.pending[1:]
	<-j.done
	e.writeJob(j)
}

// writeJob writes a compressed frame: its header, then its data split into sub-blocks of at most 255 bytes and a terminator.
func (e *Encoder) writeJob(j *job) {
	if e.err == nil && j.err != nil {
		e.err = j.err
	}
	e.write(j.header)
	for data := j.data; len(data) > 0; {
		n := min(len(data), 255)
		e.writeByte(byte(n))
		e.write(data[:n])
		data = data[n:]
	}
	e.writeByte(0)
}

// frameHeader returns the graphic control extension (when needed), the image descriptor and the LZW minimum code size of a frame.
func (e *Encoder) frameHeader(b image.Rectangle, delay int, disposal byte) []byte {
	h := make([]byte, 0, 8+10+1)
	if delay > 0 || disposal != 0 || e.transparent != -1 {
		flags := disposal << 2
		index := byte(0)
		if e.transparent != -1 {
			flags |= 0x01
			index = byte(e.transparent)
		}
		h = append(h, sExtension, gcLabel, gcBlockSize, flags)
		h = binary.LittleEndian.AppendUint16(h, uint16(delay)) // Delay Time (1/100ths of a second).
		h = append(h, index, 0x00)                             // Transparent color index, Block Terminator.
	}
	h = append(h, sImageDescriptor)
	h = binary.LittleEndian.AppendUint16(h, uint16(b.Min.X))
	h = binary.LittleEndian.AppendUint16(h, uint16(b.Min.Y))
	h = binary.LittleEndian.AppendUint16(h, uint16(b.Dx()))
	h = binary.LittleEndian.AppendUint16(h, uint16(b.Dy()))
	h = append(h, 0)                // No local color table: use the global one.
	h = append(h, byte(e.litWidth)) // LZW Minimum Code Size.
	return h
}

// compress returns the LZW code stream of pm's pixels, before it is split into sub-blocks. It fails when a pixel is too large an index for litWidth.
func compress(pm *image.Paletted, litWidth int) ([]byte, error) {
	b := pm.Bounds()
	var out bytes.Buffer
	zw := lzw.NewWriter(&out, lzw.LSB, litWidth)
	if dx := b.Dx(); dx == pm.Stride {
		if _, err := zw.Write(pm.Pix[:dx*b.Dy()]); err != nil {
			zw.Close()
			return nil, fmt.Errorf("gif: %w", err)
		}
	} else {
		for i, y := 0, b.Min.Y; y < b.Max.Y; i, y = i+pm.Stride, y+1 {
			if _, err := zw.Write(pm.Pix[i : i+dx]); err != nil {
				zw.Close()
				return nil, fmt.Errorf("gif: %w", err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("gif: %w", err)
	}
	return out.Bytes(), nil
}

func (e *Encoder) write(p []byte) {
	if e.err != nil {
		return
	}
	_, e.err = e.w.Write(p)
}

func (e *Encoder) writeByte(b byte) {
	if e.err != nil {
		return
	}
	e.err = e.w.WriteByte(b)
}

func log2(x int) int {
	if x < 2 {
		return 0
	}
	return bits.Len(uint(x-1)) - 1
}

// encodeColorTable writes p into dst as RGB triples, padded with black to 2^(size+1) entries, and returns that part of dst.
func encodeColorTable(dst []byte, p color.Palette, size int) []byte {
	for i, c := range p {
		var r, g, b uint8
		if rgba, ok := c.(color.RGBA); ok {
			r, g, b = rgba.R, rgba.G, rgba.B
		} else {
			rr, gg, bb, _ := c.RGBA()
			r, g, b = uint8(rr>>8), uint8(gg>>8), uint8(bb>>8)
		}
		dst[3*i+0] = r
		dst[3*i+1] = g
		dst[3*i+2] = b
	}
	n := 1 << (size + 1)
	clear(dst[3*len(p) : 3*n])
	return dst[:3*n]
}
