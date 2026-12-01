//go:build !darwin && !windows && !linux

package output

import "github.com/nsgo-dev/nsgo/core"

// CanCopyFiles reports whether Copy can put a file on this platform's clipboard; Reel supports none but macOS, Windows and Linux.
const CanCopyFiles = false

// clipboardReps is never called where CanCopyFiles is false.
func clipboardReps(string, []byte) []core.ClipboardRepresentation { return nil }
