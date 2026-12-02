package ffsink

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestTickOf(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		fps  int
		want int64
	}{
		{-time.Second, 30, 0},
		{0, 30, 0},
		{33 * time.Millisecond, 30, 0},
		{34 * time.Millisecond, 30, 1},
		{time.Second, 30, 30},
		{time.Second, 60, 60},
		{2500 * time.Millisecond, 60, 150},
	} {
		if got := tickOf(c.d, c.fps); got != c.want {
			t.Errorf("tickOf(%v, %d) = %d, want %d", c.d, c.fps, got, c.want)
		}
	}
}

func TestPacer(t *testing.T) {
	for _, c := range []struct {
		name   string
		ticks  []int64
		end    int64
		writes []int64 // what add returns for each tick, then finish
	}{
		{"steady", []int64{0, 1, 2, 3}, 3, []int64{0, 1, 1, 1, 1}},
		// An idle screen sends no frames: the held frame covers the gap.
		{"idle", []int64{0, 1, 30}, 30, []int64{0, 1, 29, 1}},
		// A burst within one tick keeps only the last frame of it.
		{"burst", []int64{0, 0, 0, 1}, 1, []int64{0, 0, 0, 1, 1}},
		// Frames out of order do not go back in time.
		{"backwards", []int64{0, 5, 3, 6}, 6, []int64{0, 5, 0, 1, 1}},
		// The recording ends long after the last frame, which shows until then.
		{"trailing", []int64{0, 2}, 10, []int64{0, 2, 9}},
		// The end measured on the wall clock may fall before the last frame's tick; it is still written once.
		{"early end", []int64{0, 4}, 3, []int64{0, 4, 1}},
	} {
		var p pacer
		var got []int64
		for _, tk := range c.ticks {
			got = append(got, p.add(tk))
		}
		got = append(got, p.finish(c.end))
		if !slices.Equal(got, c.writes) {
			t.Errorf("%s: writes %v, want %v", c.name, got, c.writes)
		}
	}
	var p pacer
	if n := p.finish(10); n != 0 {
		t.Errorf("finish without frames = %d, want 0", n)
	}
}

func TestSwizzle(t *testing.T) {
	// Two pixels a row, two rows, with two padding bytes after each row.
	src := []byte{
		1, 2, 3, 4, 5, 6, 7, 8, 0xee, 0xee,
		9, 10, 11, 12, 13, 14, 15, 16, 0xee, 0xee,
	}
	for _, c := range []struct {
		format PixFmt
		want   []byte
	}{
		{BGRA, []byte{3, 2, 1, 4, 7, 6, 5, 8, 11, 10, 9, 12, 15, 14, 13, 16}},
		{BGRX, []byte{3, 2, 1, 255, 7, 6, 5, 255, 11, 10, 9, 255, 15, 14, 13, 255}},
		{RGBA, []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}},
		{RGBX, []byte{1, 2, 3, 255, 5, 6, 7, 255, 9, 10, 11, 255, 13, 14, 15, 255}},
	} {
		dst := make([]byte, 16)
		swizzle(dst, 8, src, 10, 2, 2, c.format)
		if !slices.Equal(dst, c.want) {
			t.Errorf("format %d: %v, want %v", c.format, dst, c.want)
		}
	}
}

func TestFit(t *testing.T) {
	for _, c := range []struct {
		w, h, dw, dh int
		want         image.Rectangle
	}{
		{1920, 1080, 1920, 1080, image.Rect(0, 0, 1920, 1080)},
		{960, 540, 1920, 1080, image.Rect(0, 0, 1920, 1080)},
		// Wider than the frame: bars above and below.
		{1920, 540, 1920, 1080, image.Rect(0, 270, 1920, 810)},
		// Taller than the frame: bars left and right.
		{540, 1080, 1920, 1080, image.Rect(690, 0, 1230, 1080)},
		{1, 1000, 100, 100, image.Rect(49, 0, 50, 100)},
	} {
		if got := fit(c.w, c.h, c.dw, c.dh); got != c.want {
			t.Errorf("fit(%d, %d, %d, %d) = %v, want %v", c.w, c.h, c.dw, c.dh, got, c.want)
		}
	}
}

func TestConvertLetterbox(t *testing.T) {
	// A 4×2 opaque red frame in a 4×4 file: a black row above and below the red band.
	src := make([]byte, 4*2*4)
	for i := 0; i < len(src); i += 4 {
		copy(src[i:], []byte{0, 0, 255, 0}) // BGRx red
	}
	dst := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range dst.Pix {
		dst.Pix[i] = 0x55 // what the buffer held from an earlier frame
	}
	scratch := convert(dst, nil, src, 4, 2, 16, BGRX)
	if scratch == nil || scratch.Rect != image.Rect(0, 0, 4, 2) {
		t.Fatalf("scratch %v", scratch)
	}
	for y := range 4 {
		want := [4]byte{}
		if y == 1 || y == 2 {
			want = [4]byte{255, 0, 0, 255}
		}
		for x := range 4 {
			if got := [4]byte(dst.Pix[dst.PixOffset(x, y):]); got != want {
				t.Errorf("pixel (%d, %d) = %v, want %v", x, y, got, want)
			}
		}
	}
	// The same size again reuses the scratch image.
	if again := convert(dst, scratch, src, 4, 2, 16, BGRX); again != scratch {
		t.Error("convert did not reuse its scratch image")
	}
}

func TestCheckFrame(t *testing.T) {
	if err := checkFrame(make([]byte, 4*4+2*4), 2, 2, 12, BGRA); err != nil {
		t.Errorf("a frame whose last row is not padded: %v", err)
	}
	for _, c := range []struct {
		n, w, h, stride int
		format          PixFmt
	}{
		{15, 2, 2, 8, BGRA},
		{16, 2, 2, 7, BGRA},
		{16, 0, 2, 8, BGRA},
		{16, 2, 2, 8, PixFmt(9)},
	} {
		if err := checkFrame(make([]byte, c.n), c.w, c.h, c.stride, c.format); err == nil {
			t.Errorf("checkFrame(%d bytes, %d×%d, stride %d, format %d) accepted", c.n, c.w, c.h, c.stride, c.format)
		}
	}
}

func TestOpenFallback(t *testing.T) {
	noEncoder := fmt.Errorf("%w: mediafile: no encoder opened for hevc: hevc_vaapi: no device", errNoEncoder)
	other := errors.New("mediafile: permission denied")
	for _, c := range []struct {
		name    string
		codec   Codec
		fail    map[Codec]error
		want    Codec
		wantErr bool
	}{
		{"hevc opens", HEVC, nil, HEVC, false},
		{"hevc falls back", HEVC, map[Codec]error{HEVC: noEncoder}, H264, false},
		{"other error does not fall back", HEVC, map[Codec]error{HEVC: other}, "", true},
		{"h264 has nothing to fall back to", H264, map[Codec]error{H264: noEncoder}, "", true},
		{"both fail", HEVC, map[Codec]error{HEVC: noEncoder, H264: noEncoder}, "", true},
	} {
		var tried []Codec
		_, got, err := openFallback(c.codec, func(cd Codec) (encoder, error) {
			tried = append(tried, cd)
			if e := c.fail[cd]; e != nil {
				return nil, e
			}
			return &fakeEncoder{}, nil
		})
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%s: codec %q, err %v (tried %v); want %q, error %v", c.name, got, err, tried, c.want, c.wantErr)
		}
	}
}

// fakeEncoder records the first pixel of every frame written; when gate is set, each write waits for a value from it after signalling started.
type fakeEncoder struct {
	mu       sync.Mutex
	writes   [][4]byte
	closed   bool
	partial  bool
	aborted  bool
	failAt   int
	gate     chan struct{}
	started  chan struct{}
	writeErr error
	// partialErr is what ClosePartial returns, as when the trailer cannot be written.
	partialErr error
}

func (f *fakeEncoder) WriteVideo(img image.Image) error {
	if f.gate != nil {
		f.started <- struct{}{}
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failAt > 0 && len(f.writes)+1 == f.failAt {
		return f.writeErr
	}
	f.writes = append(f.writes, [4]byte(img.(*image.RGBA).Pix))
	return nil
}
func (f *fakeEncoder) Close() error        { f.closed = true; return nil }
func (f *fakeEncoder) ClosePartial() error { f.closed, f.partial = true, true; return f.partialErr }
func (f *fakeEncoder) Abort() error        { f.aborted = true; return nil }
func (f *fakeEncoder) Encoder() string     { return "fake" }
func (f *fakeEncoder) Hardware() bool      { return false }

// useFake makes Open return enc and the wall clock read *clock, until the test ends.
func useFake(t *testing.T, enc *fakeEncoder, clock *time.Time) {
	t.Helper()
	oldOpen, oldNow := openEncoder, now
	openEncoder = func(string, Codec, int, int, int, int) (encoder, error) { return enc, nil }
	now = func() time.Time { return *clock }
	t.Cleanup(func() { openEncoder, now = oldOpen, oldNow })
}

// solid is a 2×2 BGRA frame of one gray level.
func solid(v byte) []byte {
	px := make([]byte, 16)
	for i := 0; i < 16; i += 4 {
		copy(px[i:], []byte{v, v, v, 255})
	}
	return px
}

// settle waits until the encoder goroutine has taken every queued frame and holds only the latest, as it does whenever the encoder keeps up, so that Push never finds the buffers in flight.
func settle(t *testing.T, s *Sink) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(s.queue) > 0 || len(s.free) < queueLen {
		if time.Now().After(deadline) {
			t.Fatal("the encoder goroutine did not catch up")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestSinkPaces(t *testing.T) {
	enc := &fakeEncoder{}
	clock := time.Unix(0, 0)
	useFake(t, enc, &clock)
	s, err := Open(Config{Path: filepath.Join(t.TempDir(), "a.mp4"), W: 2, H: 2, FPS: 10})
	if err != nil {
		t.Fatal(err)
	}
	base := 5 * time.Hour // the capture clock's epoch is arbitrary
	for _, f := range []struct {
		v  byte
		at time.Duration
	}{
		{1, 0},
		{2, 50 * time.Millisecond}, // same tick as 1, which it replaces
		{3, 300 * time.Millisecond},
		{4, 400 * time.Millisecond},
	} {
		if err := s.Push(solid(f.v), 2, 2, 8, BGRA, base+f.at); err != nil {
			t.Fatal(err)
		}
		settle(t, s)
	}
	clock = clock.Add(650 * time.Millisecond) // the recording stops in tick 6
	st, err := s.Close()
	if err != nil {
		t.Fatal(err)
	}
	var got []byte
	for _, w := range enc.writes {
		got = append(got, w[0])
	}
	if want := []byte{2, 2, 2, 3, 4, 4, 4}; !slices.Equal(got, want) {
		t.Errorf("frames %v, want %v", got, want)
	}
	if st.Frames != 7 || st.Repeated != 4 || st.DroppedFrames != 0 || st.Duration != 700*time.Millisecond {
		t.Errorf("stats %+v", st)
	}
	if !enc.closed || enc.aborted {
		t.Errorf("closed %v, aborted %v", enc.closed, enc.aborted)
	}
	if _, err := s.Close(); !errors.Is(err, ErrClosed) {
		t.Errorf("second Close: %v", err)
	}
	if err := s.Push(solid(1), 2, 2, 8, BGRA, base); !errors.Is(err, ErrClosed) {
		t.Errorf("Push after Close: %v", err)
	}
}

func TestSinkDropsWhenBehind(t *testing.T) {
	enc := &fakeEncoder{gate: make(chan struct{}), started: make(chan struct{})}
	clock := time.Unix(0, 0)
	useFake(t, enc, &clock)
	s, err := Open(Config{Path: filepath.Join(t.TempDir(), "a.mp4"), W: 2, H: 2, FPS: 10})
	if err != nil {
		t.Fatal(err)
	}
	push := func(v byte, tick int) {
		t.Helper()
		if err := s.Push(solid(v), 2, 2, 8, BGRA, time.Duration(tick)*100*time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	push(1, 0)
	push(2, 1)
	<-enc.started // frame 1 is being written and frame 2 is held
	push(3, 2)    // takes the last free buffer
	push(4, 3)    // finds none and replaces frame 3, which still waits
	if d := s.Stats().DroppedFrames; d != 1 {
		t.Errorf("dropped %d, want 1", d)
	}
	go func() {
		for range enc.started {
		}
	}()
	close(enc.gate)
	clock = clock.Add(350 * time.Millisecond)
	st, err := s.Close()
	close(enc.started)
	if err != nil {
		t.Fatal(err)
	}
	var got []byte
	for _, w := range enc.writes {
		got = append(got, w[0])
	}
	// Frame 2 covers the tick of the dropped frame 3, and the newest frame, 4, ends the file.
	if want := []byte{1, 2, 2, 4}; !slices.Equal(got, want) {
		t.Errorf("frames %v, want %v", got, want)
	}
	if st.DroppedFrames != 1 {
		t.Errorf("stats %+v", st)
	}
}

// An encoder that fails before writing a frame leaves nothing worth keeping.
func TestSinkEncodeError(t *testing.T) {
	enc := &fakeEncoder{failAt: 1, writeErr: errors.New("device lost")}
	clock := time.Unix(0, 0)
	useFake(t, enc, &clock)
	s, err := Open(Config{Path: filepath.Join(t.TempDir(), "a.mp4"), W: 2, H: 2, FPS: 10})
	if err != nil {
		t.Fatal(err)
	}
	s.Push(solid(1), 2, 2, 8, BGRA, 0)
	s.Push(solid(2), 2, 2, 8, BGRA, 100*time.Millisecond)
	// The error reaches Push once the encoder goroutine has hit it.
	deadline := time.Now().Add(5 * time.Second)
	for s.failure() == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if err := s.Push(solid(3), 2, 2, 8, BGRA, 200*time.Millisecond); err == nil {
		t.Error("Push after an encode error succeeded")
	}
	if _, err := s.Close(); err == nil {
		t.Error("Close after an encode error succeeded")
	}
	if !enc.aborted || enc.closed {
		t.Errorf("closed %v, aborted %v; want the file aborted", enc.closed, enc.aborted)
	}
}

// An encoder that fails after writing frames, as after a GPU reset, still gets to finish the file with them, and Close reports the failure.
func TestSinkEncodeErrorKeepsWrittenFrames(t *testing.T) {
	boom := errors.New("device lost")
	enc := &fakeEncoder{failAt: 2, writeErr: boom}
	clock := time.Unix(0, 0)
	useFake(t, enc, &clock)
	s, err := Open(Config{Path: filepath.Join(t.TempDir(), "a.mp4"), W: 2, H: 2, FPS: 10})
	if err != nil {
		t.Fatal(err)
	}
	// Each frame is written when the next arrives: frame 1 is, frame 2 fails.
	for i, v := range []byte{1, 2, 3} {
		if err := s.Push(solid(v), 2, 2, 8, BGRA, time.Duration(i)*100*time.Millisecond); err != nil {
			t.Fatalf("Push %d: %v", v, err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for s.failure() == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if err := s.Push(solid(4), 2, 2, 8, BGRA, 300*time.Millisecond); !errors.Is(err, boom) {
		t.Fatalf("Push after the encode error = %v, want %v", err, boom)
	}
	st, err := s.Close()
	if !errors.Is(err, boom) {
		t.Fatalf("Close = %v, want the encode error", err)
	}
	if !enc.partial || enc.aborted {
		t.Fatalf("closed partially %v, aborted %v; want the file finished with what was written", enc.partial, enc.aborted)
	}
	if len(enc.writes) != 1 || enc.writes[0][0] != 1 || st.Frames != 1 {
		t.Fatalf("wrote %v (stats %+v), want frame 1 alone", enc.writes, st)
	}
}

func TestSinkEncodeErrorReportsAFileItCannotFinish(t *testing.T) {
	boom, full := errors.New("device lost"), errors.New("disk full")
	enc := &fakeEncoder{failAt: 2, writeErr: boom, partialErr: full}
	clock := time.Unix(0, 0)
	useFake(t, enc, &clock)
	s, err := Open(Config{Path: filepath.Join(t.TempDir(), "a.mp4"), W: 2, H: 2, FPS: 10})
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range []byte{1, 2, 3} {
		if err := s.Push(solid(v), 2, 2, 8, BGRA, time.Duration(i)*100*time.Millisecond); err != nil {
			t.Fatalf("Push %d: %v", v, err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for s.failure() == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if _, err := s.Close(); !errors.Is(err, boom) || !errors.Is(err, full) {
		t.Fatalf("Close = %v, want both the encode error and why the file could not be finished", err)
	}
	if !enc.partial || enc.aborted {
		t.Fatalf("closed partially %v, aborted %v", enc.partial, enc.aborted)
	}
}

func TestSinkWithoutFrames(t *testing.T) {
	enc := &fakeEncoder{}
	clock := time.Unix(0, 0)
	useFake(t, enc, &clock)
	s, err := Open(Config{Path: filepath.Join(t.TempDir(), "a.mp4"), W: 2, H: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Close(); err == nil {
		t.Error("Close without frames succeeded")
	}
	if !enc.aborted {
		t.Error("the empty file was not aborted")
	}
}

func TestSinkAbort(t *testing.T) {
	enc := &fakeEncoder{}
	clock := time.Unix(0, 0)
	useFake(t, enc, &clock)
	s, err := Open(Config{Path: filepath.Join(t.TempDir(), "a.mp4"), W: 2, H: 2})
	if err != nil {
		t.Fatal(err)
	}
	s.Push(solid(1), 2, 2, 8, BGRA, 0)
	if err := s.Abort(); err != nil {
		t.Fatal(err)
	}
	if !enc.aborted || enc.closed {
		t.Errorf("closed %v, aborted %v", enc.closed, enc.aborted)
	}
	if err := s.Abort(); !errors.Is(err, ErrClosed) {
		t.Errorf("second Abort: %v", err)
	}
}

func TestOpenChecks(t *testing.T) {
	enc := &fakeEncoder{}
	clock := time.Unix(0, 0)
	useFake(t, enc, &clock)
	dir := t.TempDir()
	existing := filepath.Join(dir, "taken.mp4")
	if err := os.WriteFile(existing, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []Config{
		{Path: existing, W: 2, H: 2},
		{Path: filepath.Join(dir, "a.mp4"), W: 1, H: 2},
		{Path: filepath.Join(dir, "a.mp4"), W: 2, H: 2, FPS: -1},
		{Path: filepath.Join(dir, "a.mp4"), W: 2, H: 2, Quality: 101},
	} {
		if _, err := Open(cfg); err == nil {
			t.Errorf("Open(%+v) succeeded", cfg)
		}
	}
	s, err := Open(Config{Path: filepath.Join(dir, "odd.mp4"), W: 641, H: 361})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Abort()
	if w, h := s.Size(); w != 640 || h != 360 {
		t.Errorf("size %d×%d, want 640×360", w, h)
	}
	if s.Codec() != H264 || s.FellBack() {
		t.Errorf("codec %q, fell back %v", s.Codec(), s.FellBack())
	}
}

func TestWrittenBytes(t *testing.T) {
	dir := t.TempDir()
	// Brackets are special in a glob and valid in a file name everywhere.
	path := filepath.Join(dir, "rec [1].mp4")
	if n := writtenBytes(path); n != 0 {
		t.Errorf("nothing written: %d", n)
	}
	// What mediafile writes while the file is open, and a neighbour's that must not count.
	for name, n := range map[string]int{".rec [1].mp4.123.part": 7, ".rec 1.mp4.9.part": 100} {
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if n := writtenBytes(path); n != 7 {
		t.Errorf("while writing: %d, want 7", n)
	}
	if err := os.WriteFile(path, make([]byte, 11), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := writtenBytes(path); n != 11 {
		t.Errorf("once in place: %d, want 11", n)
	}
}

func TestProbe(t *testing.T) {
	enc := &fakeEncoder{}
	clock := time.Unix(0, 0)
	useFake(t, enc, &clock)
	openEncoder = func(_ string, c Codec, _, _, _, _ int) (encoder, error) {
		if c == HEVC {
			return nil, errNoEncoder
		}
		return enc, nil
	}
	if got := probe(t.TempDir()); !slices.Equal(got, []Codec{H264}) {
		t.Errorf("probe = %v, want [h264]", got)
	}
	if !enc.aborted {
		t.Error("the probe's encoder was not aborted")
	}
}
