package recorder

// New returns the Linux Recorder, which does not capture yet: every method returns errors.ErrUnsupported. The ScreenCast portal and X11 recorder replaces this file.
func New() Recorder { return unsupported{} }
