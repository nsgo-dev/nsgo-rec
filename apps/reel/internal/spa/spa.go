// Package spa writes and reads the SPA pods PipeWire negotiates formats with, and mirrors the C structures a stream hands its buffers in, so that the Linux recorder can talk to libpipewire through purego without C.
//
// libspa builds pods with static inline functions that no shared library exports, so this package encodes them itself, byte for byte as spa_pod_builder does (spa/pod/builder.h of PipeWire 0.3 and 1.x): every pod is a header of its body size and type followed by the body, padded to 8 bytes; an object's body is its type and id followed by properties, each a key, flags and a pod; a choice's body is its kind, flags and a child header followed by the packed values. Everything is little-endian, as on every target Reel builds for.
package spa

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Pod types (enum spa_type in spa/utils/type.h).
const (
	TypeNone      = 1
	TypeBool      = 2
	TypeID        = 3
	TypeInt       = 4
	TypeLong      = 5
	TypeFloat     = 6
	TypeDouble    = 7
	TypeString    = 8
	TypeBytes     = 9
	TypeRectangle = 10
	TypeFraction  = 11
	TypeBitmap    = 12
	TypeArray     = 13
	TypeStruct    = 14
	TypeObject    = 15
	TypeSequence  = 16
	TypePointer   = 17
	TypeFd        = 18
	TypeChoice    = 19
	TypePod       = 20

	// TypeObjectFormat and TypeObjectParamBuffers are the object types of a format and of a buffers parameter.
	TypeObjectFormat       = 0x40003
	TypeObjectParamBuffers = 0x40004
)

// Parameter ids (enum spa_param_type in spa/param/param.h).
const (
	ParamEnumFormat = 3
	ParamFormat     = 4
	ParamBuffers    = 5
)

// Format keys (enum spa_format in spa/param/format.h).
const (
	FormatMediaType         = 1
	FormatMediaSubtype      = 2
	FormatVideoFormat       = 0x20001
	FormatVideoModifier     = 0x20002
	FormatVideoSize         = 0x20003
	FormatVideoFramerate    = 0x20004
	FormatVideoMaxFramerate = 0x20005

	MediaTypeVideo  = 2
	MediaSubtypeRaw = 1

	// ParamBuffersDataType is the key of the buffer memory types a Buffers parameter accepts, as a bit mask of Data types.
	ParamBuffersDataType = 6
)

// Buffer memory types (enum spa_data_type in spa/buffer/buffer.h).
const (
	DataMemPtr = 1
	DataMemFd  = 2
	DataDmaBuf = 3
)

// Choice kinds (enum spa_choice_type) and encoding sizes.
const (
	choiceRange    = 1
	choiceEnum     = 3
	choiceFlags    = 4
	propHeaderSize = 8
	podAlign       = 8
)

// Video formats (enum spa_video_format in spa/param/video/raw.h); these are the packed 32-bit ones Reel accepts.
const (
	VideoRGBx = 7
	VideoBGRx = 8
	VideoRGBA = 11
	VideoBGRA = 12
)

// ChunkCorrupted is the spa_chunk flag of a buffer whose data must not be used.
const ChunkCorrupted = 1

// Rectangle is struct spa_rectangle.
type Rectangle struct{ Width, Height uint32 }

// Fraction is struct spa_fraction.
type Fraction struct{ Num, Denom uint32 }

// Builder appends pods to a byte slice.
type Builder struct {
	b      []byte
	frames []int
}

// Bytes returns what has been built.
func (b *Builder) Bytes() []byte { return b.b }

func (b *Builder) u32(v uint32) { b.b = binary.LittleEndian.AppendUint32(b.b, v) }

func (b *Builder) pad() {
	for len(b.b)%podAlign != 0 {
		b.b = append(b.b, 0)
	}
}

// pod writes a header and body and pads it.
func (b *Builder) pod(typ uint32, body ...uint32) {
	b.u32(uint32(4 * len(body)))
	b.u32(typ)
	for _, v := range body {
		b.u32(v)
	}
	b.pad()
}

// ID writes an Id pod.
func (b *Builder) ID(v uint32) { b.pod(TypeID, v) }

// Int writes an Int pod.
func (b *Builder) Int(v int32) { b.pod(TypeInt, uint32(v)) }

// Rectangle writes a Rectangle pod.
func (b *Builder) Rectangle(r Rectangle) { b.pod(TypeRectangle, r.Width, r.Height) }

// Fraction writes a Fraction pod.
func (b *Builder) Fraction(f Fraction) { b.pod(TypeFraction, f.Num, f.Denom) }

// choice writes a Choice pod of kind over values of childType, each n words long.
func (b *Builder) choice(kind, childType uint32, n int, values ...uint32) {
	b.u32(uint32(16 + 4*len(values)))
	b.u32(TypeChoice)
	b.u32(kind)
	b.u32(0)
	b.u32(uint32(4 * n))
	b.u32(childType)
	for _, v := range values {
		b.u32(v)
	}
	b.pad()
}

// IDEnum writes an enumeration of ids whose default is def.
func (b *Builder) IDEnum(def uint32, alternatives ...uint32) {
	b.choice(choiceEnum, TypeID, 1, append([]uint32{def}, alternatives...)...)
}

// IntFlags writes a flags choice of an Int.
func (b *Builder) IntFlags(flags int32) { b.choice(choiceFlags, TypeInt, 1, uint32(flags)) }

// RectangleRange writes a range of rectangles.
func (b *Builder) RectangleRange(def, lo, hi Rectangle) {
	b.choice(choiceRange, TypeRectangle, 2, def.Width, def.Height, lo.Width, lo.Height, hi.Width, hi.Height)
}

// FractionRange writes a range of fractions.
func (b *Builder) FractionRange(def, lo, hi Fraction) {
	b.choice(choiceRange, TypeFraction, 2, def.Num, def.Denom, lo.Num, lo.Denom, hi.Num, hi.Denom)
}

// PushObject opens an object of typ and id; properties follow as Prop and a value, and PopObject closes it.
func (b *Builder) PushObject(typ, id uint32) {
	b.frames = append(b.frames, len(b.b))
	b.u32(0)
	b.u32(TypeObject)
	b.u32(typ)
	b.u32(id)
}

// Prop writes the key of the next property of the open object, with no flags; its value is the pod written next.
func (b *Builder) Prop(key uint32) {
	b.u32(key)
	b.u32(0)
}

// PopObject closes the object PushObject opened, writing its size.
func (b *Builder) PopObject() {
	start := b.frames[len(b.frames)-1]
	b.frames = b.frames[:len(b.frames)-1]
	binary.LittleEndian.PutUint32(b.b[start:], uint32(len(b.b)-start-8))
	b.pad()
}

// EnumFormat builds the EnumFormat parameter of a video capture stream: raw video in one of the packed 32-bit formats, BGRx first as GNOME and KDE produce it, of any size up to 16384 pixels square, at any frame rate from 0/1 to 360/1 preferring fps: a range that holds both the 0/1 (variable rate) that GNOME and KDE screen casts announce and a fixed rate such as a test source's. It carries no modifier, so the producer offers shared-memory buffers, not DMA-BUFs.
func EnumFormat(def Rectangle, fps uint32) []byte {
	var b Builder
	b.PushObject(TypeObjectFormat, ParamEnumFormat)
	b.Prop(FormatMediaType)
	b.ID(MediaTypeVideo)
	b.Prop(FormatMediaSubtype)
	b.ID(MediaSubtypeRaw)
	b.Prop(FormatVideoFormat)
	b.IDEnum(VideoBGRx, VideoBGRx, VideoBGRA, VideoRGBx, VideoRGBA)
	b.Prop(FormatVideoSize)
	b.RectangleRange(def, Rectangle{1, 1}, Rectangle{16384, 16384})
	b.Prop(FormatVideoFramerate)
	b.FractionRange(Fraction{fps, 1}, Fraction{0, 1}, Fraction{360, 1})
	b.PopObject()
	return b.Bytes()
}

// Buffers builds the Buffers parameter that asks for memory the stream can map: plain pointers or memfds, never DMA-BUFs.
func Buffers() []byte {
	var b Builder
	b.PushObject(TypeObjectParamBuffers, ParamBuffers)
	b.Prop(ParamBuffersDataType)
	b.IntFlags(1<<DataMemPtr | 1<<DataMemFd)
	b.PopObject()
	return b.Bytes()
}

// VideoFormat is what a negotiated raw video Format says.
type VideoFormat struct {
	// Format is one of the Video constants, or another spa_video_format.
	Format uint32
	Size   Rectangle
	// Modifier reports that the format carries a DRM modifier, so its buffers are DMA-BUFs.
	Modifier bool
}

// ErrNotVideo is returned by ParseVideoFormat for a pod that is not a raw video Format.
var ErrNotVideo = errors.New("spa: not a raw video format")

// ParseVideoFormat reads a fixed Format object, as a stream's param_changed reports it. A property given as a choice takes its default, the first value.
func ParseVideoFormat(pod []byte) (VideoFormat, error) {
	typ, body, _, err := next(pod)
	if err != nil {
		return VideoFormat{}, err
	}
	if typ != TypeObject || len(body) < 8 || le(body) != TypeObjectFormat {
		return VideoFormat{}, ErrNotVideo
	}
	var f VideoFormat
	var media, sub uint32
	props := body[8:]
	for len(props) > 0 {
		if len(props) < propHeaderSize {
			return VideoFormat{}, errTruncated
		}
		key := le(props)
		typ, val, rest, err := next(props[propHeaderSize:])
		if err != nil {
			return VideoFormat{}, err
		}
		props = rest
		if typ == TypeChoice {
			if typ, val, err = choiceDefault(val); err != nil {
				return VideoFormat{}, err
			}
		}
		switch key {
		case FormatMediaType:
			media, err = word(typ, TypeID, val, 0)
		case FormatMediaSubtype:
			sub, err = word(typ, TypeID, val, 0)
		case FormatVideoFormat:
			f.Format, err = word(typ, TypeID, val, 0)
		case FormatVideoSize:
			if f.Size.Width, err = word(typ, TypeRectangle, val, 0); err == nil {
				f.Size.Height, err = word(typ, TypeRectangle, val, 1)
			}
		case FormatVideoModifier:
			f.Modifier = true
		}
		if err != nil {
			return VideoFormat{}, fmt.Errorf("spa: format key %#x: %w", key, err)
		}
	}
	if media != MediaTypeVideo || sub != MediaSubtypeRaw {
		return VideoFormat{}, ErrNotVideo
	}
	return f, nil
}

// PodSize returns the size of the pod at the start of p, header included and padding excluded, as SPA_POD_SIZE does; libpipewire hands pods by pointer, and this says how many bytes to read.
func PodSize(header []byte) int { return 8 + int(le(header)) }

var errTruncated = errors.New("spa: truncated pod")

func le(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }

// next splits the pod at the start of p into its type and body, and returns what follows its padding.
func next(p []byte) (typ uint32, body, rest []byte, err error) {
	if len(p) < 8 {
		return 0, nil, nil, errTruncated
	}
	size := int(le(p))
	if size < 0 || 8+size > len(p) {
		return 0, nil, nil, errTruncated
	}
	body = p[8 : 8+size]
	end := min(len(p), (8+size+podAlign-1)/podAlign*podAlign)
	return le(p[4:]), body, p[end:], nil
}

// choiceDefault returns the type and body of a choice's first value.
func choiceDefault(body []byte) (uint32, []byte, error) {
	if len(body) < 16 {
		return 0, nil, errTruncated
	}
	n, typ := int(le(body[8:])), le(body[12:])
	if n <= 0 || len(body) < 16+n {
		return 0, nil, errTruncated
	}
	return typ, body[16 : 16+n], nil
}

// word returns the i-th 32-bit word of a body of type want.
func word(typ, want uint32, body []byte, i int) (uint32, error) {
	if typ != want {
		return 0, fmt.Errorf("type %d, want %d", typ, want)
	}
	if len(body) < 4*(i+1) {
		return 0, errTruncated
	}
	return le(body[4*i:]), nil
}
