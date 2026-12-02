//go:build linux && integration

package recorder

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/x11"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/media"
)

// These tests read a real X server (Xvfb in CI) and a real PipeWire daemon. CI runs them as:
//
//	dbus-run-session -- xvfb-run go test -tags integration ./recorder/ ./input/
//
// with pipewire, wireplumber and a GStreamer pipewiresink test source running, and NSGO_MEDIA_FFMPEG naming NSGo Media's FFmpeg libraries; see .github/workflows/ci.yml. Most of them register an Encoder that only counts frames, so they check capture, not encoding; TestLinuxCodecs and TestX11RecordsProbedMP4 use the real FFmpeg encoder.

// countSink is a FrameWriter that records what a recording pushes.
type countSink struct {
	mu     sync.Mutex
	frames int
	w, h   int
	closed bool
}

func (s *countSink) Push(f Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frames++
	s.w, s.h = f.W, f.H
	return nil
}

func (s *countSink) Close() error { s.closed = true; return nil }
func (s *countSink) Abort() error { return nil }
func (s *countSink) Bytes() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(s.frames)
}

// countEncoder is an Encoder whose every FrameWriter is its one countSink.
type countEncoder struct{ sink *countSink }

func (e countEncoder) Codecs() []Codec                         { return []Codec{CodecH264} }
func (e countEncoder) Open(EncoderConfig) (FrameWriter, error) { return e.sink, nil }

// withCountSink registers a countEncoder for the test.
func withCountSink(t *testing.T) *countSink {
	t.Helper()
	sink := &countSink{}
	useEncoder(t, countEncoder{sink: sink})
	return sink
}

func requireX11(t *testing.T) x11.Monitor {
	t.Helper()
	if !x11Session() {
		t.Skip("not an X11 session")
	}
	if err := x11Usable(); err != nil {
		t.Skip(err)
	}
	d, err := x11.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	mons := d.Monitors()
	if len(mons) == 0 {
		t.Fatal("the X server reports no monitor")
	}
	return mons[0]
}

func recordX11(t *testing.T, target Target) *countSink {
	t.Helper()
	sink := withCountSink(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := x11Recorder{}.Start(ctx, target, Options{FPS: 30, Codec: CodecH264, ShowCursor: true, OutPath: filepath.Join(t.TempDir(), "x.mp4")})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if st := s.Stats(); st.Duration <= 0 || st.Bytes <= 0 {
		t.Errorf("Stats = %+v after a second", st)
	}
	if _, err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := <-s.Done(); err != nil {
		t.Fatalf("Done = %v after Stop", err)
	}
	if sink.frames < 15 || !sink.closed {
		t.Fatalf("a second at 30 fps pushed %d frames (closed %v)", sink.frames, sink.closed)
	}
	return sink
}

func TestX11RecordDisplay(t *testing.T) {
	m := requireX11(t)
	sink := recordX11(t, Target{Kind: TargetDisplay, DisplayID: m.Name, Scale: 1})
	if sink.w != m.Rect.Dx() || sink.h != m.Rect.Dy() {
		t.Fatalf("frames are %dx%d, want the monitor's %v", sink.w, sink.h, m.Rect.Size())
	}
}

func TestX11RecordRegion(t *testing.T) {
	m := requireX11(t)
	sink := recordX11(t, Target{Kind: TargetRegion, DisplayID: m.Name, Rect: geom.Rect{X: 10, Y: 20, W: 100, H: 50}, Scale: 1})
	if sink.w != 100 || sink.h != 50 {
		t.Fatalf("frames are %dx%d, want 100x50", sink.w, sink.h)
	}
}

// TestLinuxCodecs asks the Recorder the app gets for its codecs, through the encoder linked into the build rather than a test's: with NSGo Media's FFmpeg it must offer H.264, or no recording could start.
func TestLinuxCodecs(t *testing.T) {
	r := New()
	if _, ok := r.(unsupported); ok {
		if x11Session() {
			t.Fatal("New() found no capture backend on an X11 session")
		}
		t.Skip("no capture backend on this machine")
	}
	got, err := r.Codecs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0] != CodecH264 {
		t.Fatalf("New().Codecs() = %v, want H.264 first", got)
	}
	t.Logf("codecs: %v", got)
}

// TestX11RecordsProbedMP4 records a second of the screen with the X11 backend and the FFmpeg encoder the build links in, and reads the file back.
func TestX11RecordsProbedMP4(t *testing.T) {
	m := requireX11(t)
	path := filepath.Join(t.TempDir(), "x11.mp4")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := x11Recorder{}.Start(ctx, Target{Kind: TargetDisplay, DisplayID: m.Name, Scale: 1}, Options{FPS: 30, Codec: CodecH264, ShowCursor: true, OutPath: path})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if st := s.Stats(); st.Duration <= 0 {
		t.Errorf("Stats = %+v after a second", st)
	}
	got, err := s.Stop()
	if err != nil {
		t.Fatal(err)
	}
	if got != path {
		t.Fatalf("Stop = %q, want %q", got, path)
	}
	info, err := media.New().Probe(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("probed %+v", info)
	if info.Width != m.Rect.Dx()&^1 || info.Height != m.Rect.Dy()&^1 {
		t.Errorf("the file is %dx%d, want the monitor's %v", info.Width, info.Height, m.Rect.Size())
	}
	if info.Duration < 500*time.Millisecond || info.Duration > 3*time.Second {
		t.Errorf("a recording of about a second lasts %v", info.Duration)
	}
}

func TestX11Windows(t *testing.T) {
	requireX11(t)
	ws, err := x11Recorder{}.Windows(context.Background())
	if err != nil && strings.Contains(err.Error(), "EWMH") {
		t.Skip("no EWMH window manager runs on this X server")
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) == 0 {
		t.Skip("no window is open")
	}
	w := ws[0]
	if w.ID == 0 || w.Frame.Empty() || w.App == "" {
		t.Fatalf("front window %+v lacks an id, a frame or an application", w)
	}
	for _, o := range ws {
		if strings.Contains(o.App, "recorder.test") {
			t.Errorf("Windows lists this process's window %+v", o)
		}
	}
	// The window target follows the window's own size, from its redirected pixmap.
	sink := recordX11(t, Target{Kind: TargetWindow, WindowID: w.ID, DisplayID: w.DisplayID, Scale: 1})
	if sink.w != int(w.Frame.W) || sink.h != int(w.Frame.H) {
		t.Fatalf("window frames are %dx%d, want the window's %vx%v", sink.w, sink.h, w.Frame.W, w.Frame.H)
	}
}

// pipeWireSource finds the node id of the test source, the first Video/Source node pw-dump lists.
func pipeWireSource(t *testing.T) uint32 {
	t.Helper()
	if _, err := exec.LookPath("pw-dump"); err != nil {
		t.Skip("pw-dump is not installed")
	}
	out, err := exec.Command("pw-dump").Output()
	if err != nil {
		t.Skipf("pw-dump: %v", err)
	}
	var objects []struct {
		ID   uint32 `json:"id"`
		Type string `json:"type"`
		Info struct {
			Props map[string]any `json:"props"`
		} `json:"info"`
	}
	if err := json.Unmarshal(out, &objects); err != nil {
		t.Fatal(err)
	}
	for _, o := range objects {
		if o.Type == "PipeWire:Interface:Node" && o.Info.Props["media.class"] == "Video/Source" {
			return o.ID
		}
	}
	t.Skip("no Video/Source node is running")
	return 0
}

// pipeWireFd connects to the PipeWire daemon the way the portal's OpenPipeWireRemote hands Reel a connection: as a socket file descriptor.
func pipeWireFd(t *testing.T) int {
	t.Helper()
	name := os.Getenv("PIPEWIRE_REMOTE")
	if name == "" {
		name = "pipewire-0"
	}
	path := name
	if !filepath.IsAbs(path) {
		path = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), name)
	}
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Skipf("no PipeWire daemon: %v", err)
	}
	f, err := conn.File()
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	// libpipewire takes the descriptor over and closes it; f must not close it a second time.
	fd, err := unix.Dup(int(f.Fd()))
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	return fd
}

func TestPipeWireStream(t *testing.T) {
	node := pipeWireSource(t)
	for _, tc := range []struct {
		name   string
		target Target
		w, h   int
	}{
		{"display", Target{Kind: TargetDisplay}, 320, 240},
		{"region", Target{Kind: TargetRegion, Rect: geom.Rect{X: 40, Y: 30, W: 160, H: 120}, Scale: 1}, 160, 120},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := make(chan frame, 1)
			var once sync.Once
			s, err := startPipeWire(pipeWireFd(t), node, 0, tc.target, 30, func(w, h int, f pixFormat, fill func([]byte)) {
				once.Do(func() {
					px := make([]byte, 4*w*h)
					fill(px)
					got <- frame{px: px, stride: 4 * w, w: w, h: h, format: f}
				})
			})
			if err != nil {
				t.Fatal(err)
			}
			defer s.stop()
			select {
			case f := <-got:
				if f.w != tc.w || f.h != tc.h {
					t.Fatalf("frame is %dx%d, want %dx%d", f.w, f.h, tc.w, tc.h)
				}
				if f.format != pixBGRx {
					t.Errorf("format %d, want BGRx as the test source sends it", f.format)
				}
				img := toRGBA(f)
				if img.Bounds().Dx() != tc.w {
					t.Fatalf("toRGBA width %d", img.Bounds().Dx())
				}
			case err := <-s.failed:
				t.Fatal(err)
			case <-time.After(10 * time.Second):
				t.Fatal("no frame within 10 s")
			}
			// Reel ending the stream itself is not the system ending the cast.
			s.stop()
			select {
			case err := <-s.failed:
				t.Fatalf("stop reported %v", err)
			default:
			}
		})
	}
}
