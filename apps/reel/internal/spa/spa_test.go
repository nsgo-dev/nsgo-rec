package spa

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
	"unsafe"
)

// The golden pods were built by libspa's own spa_pod_builder_add_object from the PipeWire 1.0.5 headers, compiled for x86_64, with the same arguments EnumFormat and Buffers take: they pin this package's encoding to the C builder's, byte for byte.
const (
	goldenEnumFormat = "f80000000f0000000300040003000000010000000000000004000000030000000200000000000000020000000000000004000000030000000100000000000000010002000000000024000000130000000300000000000000040000000300000008000000080000000c000000070000000b00000000000000030002000000000028000000130000000100000000000000080000000a0000008007000038040000010000000100000000400000004000000400020000000000080000000b0000000000000001000000050002000000000028000000130000000100000000000000080000000b0000001e0000000100000000000000010000006801000001000000"
	goldenBuffers    = "300000000f000000040004000500000006000000000000001400000013000000040000000000000004000000040000000600000000000000"
	// goldenFormat is a fixed BGRx 2560x1440 format with a 0/1 frame rate and a 60/1 maximum, as GNOME's screen cast negotiates it.
	goldenFormat = "980000000f00000003000400040000000100000000000000040000000300000002000000000000000200000000000000040000000300000001000000000000000100020000000000040000000300000008000000000000000300020000000000080000000a000000000a0000a00500000400020000000000080000000b00000000000000010000000500020000000000080000000b0000003c00000001000000"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEnumFormatMatchesLibspa(t *testing.T) {
	if got, want := EnumFormat(Rectangle{1920, 1080}, 30), unhex(t, goldenEnumFormat); !bytes.Equal(got, want) {
		t.Fatalf("EnumFormat =\n%x\nwant\n%x", got, want)
	}
}

func TestBuffersMatchesLibspa(t *testing.T) {
	if got, want := Buffers(), unhex(t, goldenBuffers); !bytes.Equal(got, want) {
		t.Fatalf("Buffers =\n%x\nwant\n%x", got, want)
	}
}

func TestParseVideoFormat(t *testing.T) {
	for _, tc := range []struct {
		name string
		pod  []byte
		want VideoFormat
	}{
		{"fixed", unhex(t, goldenFormat), VideoFormat{Format: VideoBGRx, Size: Rectangle{2560, 1440}}},
		{"choices take their default", EnumFormat(Rectangle{1280, 720}, 60), VideoFormat{Format: VideoBGRx, Size: Rectangle{1280, 720}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseVideoFormat(tc.pod)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("ParseVideoFormat = %+v, want %+v", got, tc.want)
			}
			if n := PodSize(tc.pod); n != len(tc.pod) {
				t.Fatalf("PodSize = %d, want %d", n, len(tc.pod))
			}
		})
	}
}

func TestParseVideoFormatModifier(t *testing.T) {
	var b Builder
	b.PushObject(TypeObjectFormat, ParamFormat)
	b.Prop(FormatMediaType)
	b.ID(MediaTypeVideo)
	b.Prop(FormatMediaSubtype)
	b.ID(MediaSubtypeRaw)
	b.Prop(FormatVideoFormat)
	b.ID(VideoRGBA)
	b.Prop(FormatVideoModifier)
	b.pod(TypeLong, 0, 0)
	b.Prop(FormatVideoSize)
	b.Rectangle(Rectangle{640, 480})
	b.PopObject()
	got, err := ParseVideoFormat(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if want := (VideoFormat{Format: VideoRGBA, Size: Rectangle{640, 480}, Modifier: true}); got != want {
		t.Fatalf("ParseVideoFormat = %+v, want %+v", got, want)
	}
}

func TestParseVideoFormatRejects(t *testing.T) {
	fixed := unhex(t, goldenFormat)
	if _, err := ParseVideoFormat(Buffers()); !errors.Is(err, ErrNotVideo) {
		t.Errorf("a Buffers object: error %v, want ErrNotVideo", err)
	}
	for _, n := range []int{0, 7, 16, 40, len(fixed) - 1} {
		if _, err := ParseVideoFormat(fixed[:n]); err == nil {
			t.Errorf("%d of %d bytes parsed without an error", n, len(fixed))
		}
	}
	var b Builder
	b.PushObject(TypeObjectFormat, ParamFormat)
	b.Prop(FormatMediaType)
	b.ID(1)
	b.Prop(FormatMediaSubtype)
	b.ID(MediaSubtypeRaw)
	b.PopObject()
	if _, err := ParseVideoFormat(b.Bytes()); !errors.Is(err, ErrNotVideo) {
		t.Errorf("an audio format: error %v, want ErrNotVideo", err)
	}
}

// TestLayout pins the Go mirrors to the C layouts that offsetof gives for the PipeWire 1.0.5 headers on x86_64 Linux's LP64 ABI, which arm64 shares.
func TestLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("the mirrors describe 64-bit targets")
	}
	var d Data
	var c Chunk
	var b Buffer
	var e StreamEvents
	for _, tc := range []struct {
		name      string
		got, want uintptr
	}{
		{"sizeof(spa_buffer)", unsafe.Sizeof(b), 24},
		{"spa_buffer.n_datas", unsafe.Offsetof(b.NDatas), 4},
		{"spa_buffer.datas", unsafe.Offsetof(b.Datas), 16},
		{"sizeof(spa_data)", unsafe.Sizeof(d), 40},
		{"spa_data.fd", unsafe.Offsetof(d.Fd), 8},
		{"spa_data.mapoffset", unsafe.Offsetof(d.MapOffset), 16},
		{"spa_data.maxsize", unsafe.Offsetof(d.MaxSize), 20},
		{"spa_data.data", unsafe.Offsetof(d.Data), 24},
		{"spa_data.chunk", unsafe.Offsetof(d.Chunk), 32},
		{"sizeof(spa_chunk)", unsafe.Sizeof(c), 16},
		{"spa_chunk.size", unsafe.Offsetof(c.Size), 4},
		{"spa_chunk.stride", unsafe.Offsetof(c.Stride), 8},
		{"spa_chunk.flags", unsafe.Offsetof(c.Flags), 12},
		{"sizeof(spa_hook)", unsafe.Sizeof(Hook{}), 48},
		{"sizeof(pw_buffer)", unsafe.Sizeof(PWBuffer{}), 40},
		{"sizeof(pw_stream_events)", unsafe.Sizeof(e), 96},
		{"pw_stream_events.state_changed", unsafe.Offsetof(e.StateChanged), 16},
		{"pw_stream_events.param_changed", unsafe.Offsetof(e.ParamChanged), 40},
		{"pw_stream_events.process", unsafe.Offsetof(e.Process), 64},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}
