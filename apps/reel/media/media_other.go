//go:build !darwin && !windows && !linux

package media

// New returns the platform's Media; on this platform every method returns errors.ErrUnsupported. media_darwin.go provides New on macOS.
func New() Media { return unsupported{} }
