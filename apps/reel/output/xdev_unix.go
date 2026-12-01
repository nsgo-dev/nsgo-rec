//go:build !windows

package output

import "syscall"

// errCrossDevice is what linking or renaming a file onto another volume fails with.
var errCrossDevice error = syscall.EXDEV
