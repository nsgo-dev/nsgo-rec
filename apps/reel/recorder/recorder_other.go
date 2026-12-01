//go:build !darwin && !windows && !linux

package recorder

// New returns the platform's Recorder; on this platform every method returns errors.ErrUnsupported. recorder_darwin.go provides New on macOS.
func New() Recorder { return unsupported{} }
