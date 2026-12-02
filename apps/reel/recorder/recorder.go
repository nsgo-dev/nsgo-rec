// Package recorder captures the screen to an MP4 file: a region of a display, a whole display, or one window.
//
// The interfaces here are platform-neutral; each platform provides New in a file built for it (recorder_darwin.go uses ScreenCaptureKit's SCRecordingOutput on macOS 15 and later), and a platform without a recorder yet gets one whose methods return errors.ErrUnsupported and whose Caps are all false. What a platform can do differs (Wayland has no window list, Windows and X11 draw clicks themselves), so the UI asks Recorder.Caps instead of checking GOOS. The UI depends only on these interfaces, so tests use fakes/recorderfake.
//
// Every method may block and may be called from any goroutine; none of them may be called on the main thread's run loop. Callbacks from the system arrive on its own queues and reach the UI through core.Scope.Post.
package recorder

import (
	"context"
	"errors"
	"image"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

// ErrPermission is returned, wrapped, by Start and Windows when the system refuses screen capture because the user has not granted Screen Recording to the app; the UI answers it with the permission window.
var ErrPermission = errors.New("recorder: screen recording is not permitted")

// ErrStoppedBySystem is what Session.Done delivers, wrapped, when the user or the system ended the recording outside the app, as from the menu bar's screen recording indicator. The file is complete: the UI keeps it by calling Stop, which returns its path.
var ErrStoppedBySystem = errors.New("recorder: the recording was stopped outside the app")

// ErrPickerCancelled is returned, wrapped, by Start when the target is chosen by a system picker (Caps.PickDisplay or Caps.PickWindow, the ScreenCast portal on Wayland) and the user dismissed it. The UI returns to idle without a message or the permission window.
var ErrPickerCancelled = errors.New("recorder: the user cancelled the system's capture picker")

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
	// DisplayID is the display's core.DisplayInfo.ID, passed through unchanged: the CGDirectDisplayID in decimal on macOS, the GDI device name such as \\.\DISPLAY1 on Windows, the connector name such as DP-1 on Linux. Region and Display targets need it; a Window target names the display the window is on, for its scale.
	DisplayID string
	// WindowID is the platform's window handle, for a Window target: the CGWindowID (SCWindow.windowID) on macOS, the HWND on Windows, whose significant bits fit in 32 even in a 64-bit process, and the XID on X11. A target chosen by a system picker (Caps.PickWindow) leaves it zero.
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
	// FPS caps the frame rate (30 or 60). A VFR recorder (Caps.VFR) writes only frames that changed; any other writes exactly FPS frames a second.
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
	// Displays are the displays the UI knows, for a recorder whose system picker chooses the display (Caps.PickDisplay): it tells by them which one the user picked, and remembers the choice under that display's ID rather than Target.DisplayID's. Others ignore it.
	Displays []Display
	// Input records the pointer's moves and clicks, where Caps.Input reports that the Recorder can, to the sidecar at input.Path(OutPath), which Stop completes and Cancel deletes; Session.Mark adds zoom marks to it. Failing to record them is logged and never fails the recording.
	Input bool
}

// WindowInfo describes a window a Window target can record.
type WindowInfo struct {
	// ID is the platform's window handle, Target.WindowID.
	ID uint32
	// App is the owning application's name; Title is the window's, which may be empty.
	App, Title string
	// Frame is the window's frame in global points, NSGo's desktop coordinates.
	Frame geom.Rect
	// DisplayID is the display holding the largest part of the window.
	DisplayID string
}

// Display is a display as the UI knows it, for a recorder whose system picker chooses the display to name the one chosen.
type Display struct {
	// ID is the display's core.DisplayInfo.ID.
	ID string
	// Frame is its frame in global points, geom.FromBounds of core.DisplayInfo.Frame.
	Frame geom.Rect
}

// Stats is a running recording's progress.
type Stats struct {
	// Duration is how long has been recorded; on macOS it advances in whole seconds.
	Duration time.Duration
	// Bytes is the size of what has been written so far.
	Bytes int64
}

// Caps says what a Recorder can do on this system, so the UI can choose its flow by capability rather than by GOOS. The zero Caps is a recorder that can do nothing.
type Caps struct {
	// ListWindows reports that Windows lists the windows a Window target can name; it is false on Wayland, where no app may enumerate windows.
	ListWindows bool
	// PickWindow reports that a Window target is chosen by a system picker that Start opens (the ScreenCast portal on Wayland); Target.WindowID is then ignored.
	PickWindow bool
	// PickDisplay reports that a Display target is chosen by a system picker that Start opens; Target.DisplayID is then only a hint.
	PickDisplay bool
	// Still reports that the Recorder implements StillGrabber, so a region can be selected on a frozen frame of the display where windows cannot be placed over it.
	Still bool
	// ShowClicks reports that Options.ShowClicks draws click rings; when false the option is ignored.
	ShowClicks bool
	// ExcludesSelf reports that this app's own windows never appear in a recording; when false the UI hides them, or keeps them outside the target, while recording.
	ExcludesSelf bool
	// VFR reports that recordings are variable frame rate, writing only frames that changed; when false they are constant frame rate at Options.FPS.
	VFR bool
	// Input reports that a recording started with Options.Input writes the pointer sidecar; it is false where the platform cannot observe the global pointer, as under Wayland, and on every platform until its monitor exists.
	Input bool
}

// StillGrabber is implemented by a Recorder whose Caps.Still is true. The UI decides by Caps.Still and only then asserts StillGrabber, because a fake or a wrapper that embeds one may have the method without the capability.
type StillGrabber interface {
	// Still captures one frame of the display named by displayID, a core.DisplayInfo.ID, at its full pixel size, and returns the ID of the display the frame shows. Where a system picker chooses the display (Caps.PickDisplay), displayID is only a hint and the user may pick another; the recorder tells which by displays, the displays the UI knows, and returns "" when it cannot, for the UI to fall back on the hint. It may show the same system prompt or picker Start does and fails like Start, with ErrPermission or ErrPickerCancelled wrapped.
	Still(ctx context.Context, displayID string, displays []Display) (img *image.RGBA, picked string, err error)
}

// Recorder starts recordings.
type Recorder interface {
	// Caps reports what this Recorder can do on this system; it does not block and its answer does not change while the app runs.
	Caps() Caps
	// Windows lists the on-screen windows that can be recorded, front to back, leaving out this app's own windows and the system's chrome (menu bar, Dock, desktop).
	Windows(ctx context.Context) ([]WindowInfo, error)
	// Codecs lists the codecs Options.Codec may name, CodecH264 first.
	Codecs(ctx context.Context) ([]Codec, error)
	// Start starts recording t to o.OutPath and returns once frames are being written. Where Caps.PickDisplay or Caps.PickWindow is set, it first opens the system picker for that kind of target and fails with ErrPickerCancelled when the user dismisses it; a TargetRegion fails when the user picks another display than the region's, which Options.Displays tells. Where Caps.ExcludesSelf is set, this app's own windows (overlays, borders, the editor) never appear in the recording. ctx bounds only the start, picker included.
	Start(ctx context.Context, t Target, o Options) (Session, error)
}

// Session is one running recording.
type Session interface {
	// Stats returns the progress so far; it does not block.
	Stats() Stats
	// Stop ends the recording and blocks until the file is complete, returning its path, Options.OutPath. It returns the path with its error too, after a failure Done reported or one of its own: the recorder then finished what the file holds as far as it could, and the file may play, be broken or be missing, which the caller finds out by probing it before keeping it or calling Cancel.
	Stop() (path string, err error)
	// Cancel ends the recording and deletes its file, and its pointer sidecar when it records one.
	Cancel() error
	// Mark records a zoom mark at the pointer's position now in the pointer sidecar, for the zoom-marker shortcut; a session that records no sidecar (Options.Input unset, or Caps.Input false) ignores it. It does not block.
	Mark()
	// Done delivers one value and then closes: nil after Stop or Cancel has ended the recording; an error wrapping ErrStoppedBySystem when the recording was stopped outside the app, as when the target display or window went away, and its file is complete; or, as soon as it happens, the error that ended it when it failed, as when the permission is revoked, the capture fails or the encoder cannot write, after which the caller calls Stop to finish what was written, and keeps it or calls Cancel to remove it.
	Done() <-chan error
}
