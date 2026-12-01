// Package recorderfake is a deterministic recorder.Recorder for tests: it records what it is asked to start, writes a small placeholder file on Stop, and lets the test drive stats and system failures.
package recorderfake

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
)

// Content is what a fake session writes to its OutPath on Stop.
var Content = []byte("recorderfake mp4\n")

// Recorder is a fake recorder.Recorder. Its fields may be set before use; its methods are safe from any goroutine.
type Recorder struct {
	mu sync.Mutex
	// WindowList is what Windows returns.
	WindowList []recorder.WindowInfo
	// CodecList is what Codecs returns; nil means H.264 and HEVC.
	CodecList []recorder.Codec
	// Err, when set, fails Windows, Codecs and Start.
	Err error
	// StartErr, when set, fails the next Start only.
	StartErr error
	// Started lists every session Start returned, in order.
	Started []*Session
}

var _ recorder.Recorder = (*Recorder)(nil)

// Windows returns WindowList.
func (r *Recorder) Windows(ctx context.Context) ([]recorder.WindowInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	return append([]recorder.WindowInfo(nil), r.WindowList...), ctx.Err()
}

// Codecs returns CodecList.
func (r *Recorder) Codecs(ctx context.Context) ([]recorder.Codec, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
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
	// Failed is a session Fail ended.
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
	done    chan error
	ended   bool
}

var _ recorder.Session = (*Session)(nil)

// SetStats sets what Stats returns.
func (s *Session) SetStats(st recorder.Stats) {
	s.mu.Lock()
	s.stats = st
	s.mu.Unlock()
}

// FailStop makes the next Stop return err after ending the session, without writing a file.
func (s *Session) FailStop(err error) {
	s.mu.Lock()
	s.stopErr = err
	s.mu.Unlock()
}

// Fail ends the session as the system would, delivering err on Done.
func (s *Session) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == Running {
		s.state = Failed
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

// Stop ends the session and writes Content to Options.OutPath.
func (s *Session) Stop() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != Running {
		return "", errors.New("recorderfake: session already ended")
	}
	s.state = Stopped
	s.end(nil)
	if s.stopErr != nil {
		return "", s.stopErr
	}
	if err := os.WriteFile(s.Options.OutPath, Content, 0o644); err != nil {
		return "", err
	}
	return s.Options.OutPath, nil
}

// Cancel ends the session and removes Options.OutPath if it exists.
func (s *Session) Cancel() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == Running {
		s.end(nil)
	}
	s.state = Canceled
	if err := os.Remove(s.Options.OutPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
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
