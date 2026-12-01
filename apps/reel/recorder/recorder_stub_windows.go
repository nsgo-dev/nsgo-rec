package recorder

// New returns the Windows Recorder, which does not capture yet: every method returns errors.ErrUnsupported. The Windows.Graphics.Capture recorder replaces this file.
func New() Recorder { return unsupported{} }
