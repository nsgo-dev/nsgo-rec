package output

import "github.com/nsgo-dev/nsgo/core"

// CanCopyFiles reports whether Copy can put a file on this platform's clipboard.
const CanCopyFiles = true

// The pasteboard's types for a file and for GIF data.
const (
	typeFileURL = "public.file-url"
	typeGIF     = "com.compuserve.gif"
)

// clipboardReps returns the pasteboard representations of the file at path: its file URL, and gif, the GIF's bytes, when not nil.
func clipboardReps(path string, gif []byte) []core.ClipboardRepresentation {
	reps := []core.ClipboardRepresentation{{Type: typeFileURL, Data: []byte(fileURL(path))}}
	if gif != nil {
		reps = append(reps, core.ClipboardRepresentation{Type: typeGIF, Data: gif})
	}
	return reps
}
