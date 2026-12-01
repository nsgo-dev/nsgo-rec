//go:build windows || linux

package media

// New returns the Media of Windows and Linux, which have no backend yet: every method returns errors.ErrUnsupported. The FFmpeg backend shared by both replaces this file.
func New() Media { return unsupported{} }
