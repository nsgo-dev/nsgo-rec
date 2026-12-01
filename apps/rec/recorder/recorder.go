// Package recorder captures the screen to an MP4 file: a region of a display, a whole display, or one window.
//
// The interfaces here are platform-neutral; each platform provides New in a file built for it (recorder_darwin.go uses ScreenCaptureKit's SCRecordingOutput on macOS 15 and later), and other platforms get a Recorder whose methods return errors.ErrUnsupported. The UI depends only on these interfaces, so tests use fakes/recorderfake.
//
// Every method may block and may be called from any goroutine; none of them may be called on the main thread's run loop. Callbacks from the system arrive on its own queues and reach the UI through core.Scope.Post.
package recorder

import (
	"context"
	"errors"
	"time"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/geom"
)

// ErrPermission is returned, wrapped, by Start and Windows when the system refuses screen capture because the user has not granted Screen Recording to the app; the UI answers it with the permission window.
var ErrPermission = errors.New("recorder: screen recording is not permitted")

// ErrStoppedBySystem is what Session.Done delivers, wrapped, when the user or the system ended the recording outside the app, as from the menu bar's screen recording indicator. The file is complete: the UI keeps it by calling Stop, which returns its path.
var ErrStoppedBySystem = errors.New("recorder: the recording was stopped outside the app")

// TargetKind is what a recording captures.
type TargetKind int

const (
	// TargetRegion is a rectangle of one display.
	TargetRegion TargetKind = iota
	// TargetDisplay is a whole display.
	TargetDisplay
	// TargetWindow is one window, wherever it moves, without what covers it.
	TargetWindow
)

// String returns "region", "display" or "window".
func (k TargetKind) String() string {
	switch k {
	case TargetRegion:
		return "region"
	case TargetDisplay:
		return "display"
	case TargetWindow:
		return "window"
	}
	return "unknown"
}

// Target is what to record.
type Target struct {
	Kind TargetKind
	// DisplayID is the display's core.DisplayInfo.ID (the CGDirectDisplayID in decimal on macOS). Region and Display targets need it; a Window target names the display the window is on, for its scale.
	DisplayID string
	// WindowID is the platform's window number (SCWindow.windowID, the CGWindowID, on macOS), for a Window target.
	WindowID uint32
	// Rect is the region in points local to the display, origin at its top-left corner, for a Region target; geom.Rect.ToLocal converts a global selection. Snap it with geom.Rect.Snap(Scale) first so that it covers whole pixels. Display and Window targets leave it zero.
	Rect geom.Rect
	// Scale is the display's backing scale factor (core.DisplayInfo.Scale); the output is Rect.Pixels(Scale), or the display's or window's size in points times Scale, in pixels.
	Scale float64
}

// Codec is the video codec a recording writes.
type Codec string

const (
	// CodecH264 is H.264, which every Mac encodes in hardware and every player plays.
	CodecH264 Codec = "h264"
	// CodecHEVC is HEVC (H.265), smaller at the same quality, where the system offers it.
	CodecHEVC Codec = "hevc"
)

// Options say how to record.
type Options struct {
	// FPS caps the frame rate (30 or 60). Recordings are variable frame rate: only frames that changed are written.
	FPS int
	// Codec is the video codec; one Recorder.Codecs does not list fails Start.
	Codec Codec
	// ShowCursor draws the pointer into the recording.
	ShowCursor bool
	// ShowClicks draws a ring where the user clicks.
	ShowClicks bool
	// SystemAudio and Microphone record audio; v1 leaves them false and Start rejects true.
	SystemAudio, Microphone bool
	// OutPath is the MP4 file to write. Its directory must exist; the file must not.
	OutPath string
}

// WindowInfo describes a window a Window target can record.
type WindowInfo struct {
	// ID is the platform's window number, Target.WindowID.
	ID uint32
	// App is the owning application's name; Title is the window's, which may be empty.
	App, Title string
	// Frame is the window's frame in global points, NSGo's desktop coordinates.
	Frame geom.Rect
	// DisplayID is the display holding the largest part of the window.
	DisplayID string
}

// Stats is a running recording's progress.
type Stats struct {
	// Duration is how long has been recorded; on macOS it advances in whole seconds.
	Duration time.Duration
	// Bytes is the size of what has been written so far.
	Bytes int64
}

// Recorder starts recordings.
type Recorder interface {
	// Windows lists the on-screen windows that can be recorded, front to back, leaving out this app's own windows and the system's chrome (menu bar, Dock, desktop).
	Windows(ctx context.Context) ([]WindowInfo, error)
	// Codecs lists the codecs Options.Codec may name, CodecH264 first.
	Codecs(ctx context.Context) ([]Codec, error)
	// Start starts recording t to o.OutPath and returns once frames are being written. This app's own windows (overlays, borders, the editor) never appear in the recording. ctx bounds only the start.
	Start(ctx context.Context, t Target, o Options) (Session, error)
}

// Session is one running recording.
type Session interface {
	// Stats returns the progress so far; it does not block.
	Stats() Stats
	// Stop ends the recording and blocks until the file is complete, returning its path, Options.OutPath.
	Stop() (path string, err error)
	// Cancel ends the recording and deletes its file.
	Cancel() error
	// Done delivers one value and then closes: nil after Stop or Cancel has ended the recording; an error wrapping ErrStoppedBySystem when the recording was stopped outside the app and its file is complete; or the error that ended it when it failed, as when the permission is revoked or the display is unplugged, whose file is incomplete and which Cancel removes.
	Done() <-chan error
}
