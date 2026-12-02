// Package recorderfake is a deterministic recorder.Recorder for tests: it records what it is asked to start, writes a small placeholder file on Stop, with a fixed pointer sidecar when asked, and lets the test drive stats and system failures.
package recorderfake

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"sync"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
)

// Content is what a fake session writes to its OutPath on Stop.
var Content = []byte("recorderfake mp4\n")

// The Caps presets are what each platform's recorder reports, so UI tests can drive every flow from one machine.
var (
	// CapsMac is macOS's ScreenCaptureKit recorder, and what a Recorder with nil Capabilities reports.
	CapsMac = recorder.Caps{ListWindows: true, ShowClicks: true, ExcludesSelf: true, VFR: true}
	// CapsWindows is the Windows.Graphics.Capture recorder: windows are listed, rings are drawn into the frames, Reel's windows are excluded from capture, and the encoder writes constant frame rate.
	CapsWindows = recorder.Caps{ListWindows: true, ShowClicks: true, ExcludesSelf: true}
	// CapsX11 is the X11 recorder used where no ScreenCast portal exists: windows are listed and rings drawn, but Reel's own windows are captured.
	CapsX11 = recorder.Caps{ListWindows: true, ShowClicks: true}
	// CapsWayland is the ScreenCast portal recorder: the portal picks displays and windows, a region is selected on a Still, and nothing else is available.
	CapsWayland = recorder.Caps{PickWindow: true, PickDisplay: true, Still: true}
)

// Recorder is a fake recorder.Recorder. Its fields may be set before use; its methods are safe from any goroutine.
type Recorder struct {
	mu sync.Mutex
	// WindowList is what Windows returns.
	WindowList []recorder.WindowInfo
	// CodecList is what Codecs returns; nil means H.264 and HEVC.
	CodecList []recorder.Codec
	// Capabilities is what Caps returns; nil means CapsMac.
	Capabilities *recorder.Caps
	// StillImage is what Still returns when Caps().Still is true.
	StillImage *image.RGBA
	// StillPick, when set, stands for the system picker Still opens: it is given Still's hint and displays and returns the display Still reports, "" for one it cannot tell. When nil Still reports the hint.
	StillPick func(displayID string, displays []recorder.Display) string
	// Err, when set, fails Windows, Codecs, Still and Start.
	Err error
	// StartErr, when set, fails the next Start only.
	StartErr error
	// Started lists every session Start returned, in order.
	Started []*Session
	// Input, when set, makes Caps report Input, and a session started with Options.Input writes it to input.Path(OutPath) on Stop.
	Input *input.Track

	codecsCalls int
}

var (
	_ recorder.Recorder     = (*Recorder)(nil)
	_ recorder.StillGrabber = (*Recorder)(nil)
)

// Caps returns Capabilities, or CapsMac when it is nil, with Input set when Input is.
func (r *Recorder) Caps() recorder.Caps {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := CapsMac
	if r.Capabilities != nil {
		c = *r.Capabilities
	}
	c.Input = r.Input != nil
	return c
}

// Still returns a copy of StillImage and the display StillPick chooses, or the hint without one; or errors.ErrUnsupported when Caps().Still is false. The fake always has the method, unlike a real recorder without the capability, so a UI that asserts StillGrabber without checking Caps.Still fails here instead of passing.
func (r *Recorder) Still(ctx context.Context, displayID string, displays []recorder.Display) (*image.RGBA, string, error) {
	if !r.Caps().Still {
		return nil, "", errors.ErrUnsupported
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if r.Err != nil {
		return nil, "", r.Err
	}
	if r.StillImage == nil {
		return nil, "", fmt.Errorf("recorderfake: no StillImage for display %q", displayID)
	}
	img := *r.StillImage
	img.Pix = append([]uint8(nil), r.StillImage.Pix...)
	picked := displayID
	if r.StillPick != nil {
		picked = r.StillPick(displayID, append([]recorder.Display(nil), displays...))
	}
	return &img, picked, nil
}

// Windows returns WindowList.
func (r *Recorder) Windows(ctx context.Context) ([]recorder.WindowInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	return append([]recorder.WindowInfo(nil), r.WindowList...), ctx.Err()
}

// Codecs returns CodecList, or Err.
func (r *Recorder) Codecs(ctx context.Context) ([]recorder.Codec, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.codecsCalls++
	if r.Err != nil {
		return nil, r.Err
	}
	if r.CodecList == nil {
		return []recorder.Codec{recorder.CodecH264, recorder.CodecHEVC}, ctx.Err()
	}
	return append([]recorder.Codec(nil), r.CodecList...), ctx.Err()
}

// Start returns a new running Session for t and o, or Err, StartErr or ctx's error.
func (r *Recorder) Start(ctx context.Context, t recorder.Target, o recorder.Options) (recorder.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.Err != nil {
		return nil, r.Err
	}
	if err := r.StartErr; err != nil {
		r.StartErr = nil
		return nil, err
	}
	if o.SystemAudio || o.Microphone {
		return nil, errors.New("recorderfake: audio is not recorded in v1")
	}
	s := &Session{Target: t, Options: o, done: make(chan error, 1)}
	if o.Input && r.Input != nil {
		tr := *r.Input
		tr.Events = append([]input.Event(nil), tr.Events...)
		s.input = &tr
	}
	r.Started = append(r.Started, s)
	return s, nil
}

// Last returns the session Start returned last, or nil.
func (r *Recorder) Last() *Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.Started) == 0 {
		return nil
	}
	return r.Started[len(r.Started)-1]
}

// CodecsCalls returns how many times Codecs was called.
func (r *Recorder) CodecsCalls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.codecsCalls
}

// Count returns how many sessions Start returned.
func (r *Recorder) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.Started)
}

// State is where a fake session is.
type State int

const (
	// Running is a session not yet ended.
	Running State = iota
	// Stopped is a session Stop ended.
	Stopped
	// Canceled is a session Cancel ended.
	Canceled
	// Failed is a session Fail ended, whose Stop still writes the file, as a real recorder finishes what was written.
	Failed
)

// Session is a fake recorder.Session.
type Session struct {
	// Target and Options are what Start was given.
	Target  recorder.Target
	Options recorder.Options

	mu      sync.Mutex
	stats   recorder.Stats
	state   State
	stopErr error
	failErr error
	done    chan error
	ended   bool
	input   *input.Track
	marks   int
}

var _ recorder.Session = (*Session)(nil)

// SetStats sets what Stats returns.
func (s *Session) SetStats(st recorder.Stats) {
	s.mu.Lock()
	s.stats = st
	s.mu.Unlock()
}

// FailStop makes the next Stop end the session and write the file, then return its path with err, as a recorder that could not finish cleanly does; whether the file plays is up to the test's media fake.
func (s *Session) FailStop(err error) {
	s.mu.Lock()
	s.stopErr = err
	s.mu.Unlock()
}

// Fail ends the session as a failure of the capture or the encoder would, delivering err on Done; Stop then writes the file and returns its path with err.
func (s *Session) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == Running {
		s.state = Failed
		s.failErr = err
		s.end(err)
	}
}

// StopOutside ends the session as a stop from the system's screen recording indicator would, delivering an error wrapping recorder.ErrStoppedBySystem on Done; Stop still writes the file and returns its path.
func (s *Session) StopOutside() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == Running {
		s.end(fmt.Errorf("%w: stopped from the menu bar", recorder.ErrStoppedBySystem))
	}
}

// State returns where the session is.
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Stats returns what SetStats set.
func (s *Session) Stats() recorder.Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats
}

// Stop ends the session and writes Content to Options.OutPath, and the Recorder's Input to its sidecar when the session records input. After Fail or FailStop it returns the path with that error.
func (s *Session) Stop() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != Running && s.state != Failed {
		return "", errors.New("recorderfake: session already ended")
	}
	s.state = Stopped
	s.end(nil)
	if err := os.WriteFile(s.Options.OutPath, Content, 0o644); err != nil {
		return "", err
	}
	if s.input != nil {
		if err := input.Save(input.Path(s.Options.OutPath), *s.input); err != nil {
			return "", err
		}
	}
	if s.failErr != nil {
		return s.Options.OutPath, s.failErr
	}
	return s.Options.OutPath, s.stopErr
}

// Cancel ends the session and removes Options.OutPath, and its sidecar when the session records input, if they exist.
func (s *Session) Cancel() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == Running {
		s.end(nil)
	}
	s.state = Canceled
	paths := []string{s.Options.OutPath}
	if s.input != nil {
		paths = append(paths, input.Path(s.Options.OutPath))
	}
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Mark counts a zoom mark and, when the session records input, adds one to its sidecar at the time Stats reports, on the frame's center.
func (s *Session) Mark() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != Running {
		return
	}
	s.marks++
	if s.input != nil {
		s.input.Events = append(s.input.Events, input.Event{T: s.stats.Duration, Kind: input.Mark, P: geom.Point{X: 0.5, Y: 0.5}})
	}
}

// Marks returns how many times Mark was called while the session ran.
func (s *Session) Marks() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.marks
}

// Done delivers how the session ended.
func (s *Session) Done() <-chan error { return s.done }

// end delivers err on Done once; s.mu is held.
func (s *Session) end(err error) {
	if !s.ended {
		s.ended = true
		s.done <- err
		close(s.done)
	}
}
