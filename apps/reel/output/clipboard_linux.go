package output

import "github.com/nsgo-dev/nsgo/core"

// CanCopyFiles reports whether Copy can put a file on this platform's clipboard. NSGo cannot write files or typed data to the Linux clipboard yet (nsgo-dev/nsgo#2867 adds WriteClipboardFiles after the NSGo version Reel pins), so Copy reports ErrClipboardUnavailable and the UI disables it.
const CanCopyFiles = false

// clipboardReps is never called where CanCopyFiles is false.
func clipboardReps(string, []byte) []core.ClipboardRepresentation { return nil }
