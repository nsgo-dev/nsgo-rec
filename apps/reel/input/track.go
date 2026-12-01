// Package input records where the pointer was and where the user clicked during a recording, in a sidecar file next to the movie, for the editor to zoom in on.
//
// The sidecar format and its loading are pure Go. Capture is platform code behind Monitor: each platform provides Start and Supported in a file built for it, and the others report errors.ErrUnsupported.
package input

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// Version is the sidecar format Save writes and Load reads.
const Version = 1

// ErrVersion is returned, wrapped, by Load for a sidecar of a format this build does not read.
var ErrVersion = errors.New("input: unsupported track version")

// Kind is what an Event records.
type Kind uint8

const (
	// Move is the pointer moving with no button held.
	Move Kind = iota + 1
	// Down is a button pressed.
	Down
	// Up is a button released.
	Up
	// Drag is the pointer moving with a button held.
	Drag
	// Mark is the zoom-marker shortcut pressed while recording: the user asked for a zoom on the pointer at that moment.
	Mark
)

// Buttons an Event names.
const (
	// Primary is the left button, or the only one.
	Primary uint8 = 0
	// Secondary is the right button.
	Secondary uint8 = 1
	// Other is any further button.
	Other uint8 = 2
)

// Event is one pointer event. T is time from the movie's t=0; P is normalized to the captured frame (0..1 on both axes, origin at its top-left corner) and may lie outside it.
type Event struct {
	T    time.Duration `json:"t"`
	Kind Kind          `json:"k"`
	// Button is Primary, Secondary or Other, for Down, Up and Drag.
	Button uint8 `json:"b,omitempty"`
	// Count is the click count, for Down: 2 for the second press of a double click.
	Count uint8      `json:"n,omitempty"`
	P     geom.Point `json:"p"`
}

// Align values: how a Track's t=0 was matched to the movie's.
const (
	// AlignStartCallback took t=0 from the capture's did-start-recording callback, which may lag the first frame by a frame or two.
	AlignStartCallback = "record-start-callback"
	// AlignFirstFrame took t=0 from the first frame's timestamp, on the same clock as the events.
	AlignFirstFrame = "first-frame"
)

// Track is the sidecar the recorder writes next to the movie.
type Track struct {
	// Version is the format, Version.
	Version int `json:"version"`
	// Platform is the runtime.GOOS that recorded it.
	Platform string `json:"platform"`
	// Align is AlignStartCallback or AlignFirstFrame.
	Align string `json:"align"`
	// HostDuration is how long the recording ran on the events' clock, to check against the movie's duration.
	HostDuration time.Duration `json:"hostDuration"`
	// Events are sorted by T, with moves coalesced to at most one per frame.
	Events []Event `json:"events"`
}

// Path returns the sidecar path of the movie at video: rec-<ns>.mp4 has rec-<ns>.input.json.
func Path(video string) string {
	return strings.TrimSuffix(video, filepath.Ext(video)) + ".input.json"
}

// Load reads the sidecar at path, with its events sorted by T. It returns an error wrapping os.ErrNotExist when there is none, as for a recording made without pointer capture, and one wrapping ErrVersion for a format it does not read.
func Load(path string) (Track, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Track{}, err
	}
	var t Track
	if err := json.Unmarshal(b, &t); err != nil {
		return Track{}, fmt.Errorf("input: %s: %w", path, err)
	}
	if t.Version != Version {
		return Track{}, fmt.Errorf("%w %d in %s", ErrVersion, t.Version, path)
	}
	slices.SortStableFunc(t.Events, func(a, b Event) int { return cmp.Compare(a.T, b.T) })
	return t, nil
}

// Save writes t to path, replacing what is there only once the new file is complete. A zero t.Version is written as Version.
func Save(path string, t Track) error {
	if t.Version == 0 {
		t.Version = Version
	}
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Clicks returns the presses of the primary button, in order.
func (t Track) Clicks() []Event {
	var out []Event
	for _, e := range t.Events {
		if e.Kind == Down && e.Button == Primary {
			out = append(out, e)
		}
	}
	return out
}

// Marks returns the zoom marks, in order.
func (t Track) Marks() []Event {
	var out []Event
	for _, e := range t.Events {
		if e.Kind == Mark {
			out = append(out, e)
		}
	}
	return out
}
