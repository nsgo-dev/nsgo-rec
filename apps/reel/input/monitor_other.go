//go:build !darwin && !windows && !linux

package input

import "errors"

// Start begins watching the pointer system-wide. A platform without a monitor of its own, this one included, returns errors.ErrUnsupported.
func Start() (Monitor, error) { return nil, errors.ErrUnsupported }

// Supported reports whether Start can watch the pointer here; it is false on this platform.
func Supported() bool { return false }
