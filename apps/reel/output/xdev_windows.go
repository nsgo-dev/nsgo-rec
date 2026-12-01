//go:build windows

package output

import "syscall"

// errCrossDevice is what linking or renaming a file onto another volume fails with: ERROR_NOT_SAME_DEVICE.
var errCrossDevice error = syscall.Errno(17)
