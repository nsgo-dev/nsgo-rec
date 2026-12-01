//go:build !darwin && !windows

package input

import "errors"

// Start begins watching the pointer system-wide. A platform without a monitor of its own, this one included, returns errors.ErrUnsupported; so does Linux under Wayland, whose protocol does not let a client observe the global pointer.
func Start() (Monitor, error) { return nil, errors.ErrUnsupported }

// Supported reports whether Start can watch the pointer here; it is false on this platform.
func Supported() bool { return false }
