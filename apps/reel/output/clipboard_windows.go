package output

import "github.com/nsgo-dev/nsgo/core"

// CanCopyFiles reports whether Copy can put a file on this platform's clipboard.
const CanCopyFiles = true

// The clipboard's formats for a file list and for GIF data: CF_HDROP, which Explorer and chat apps paste as a file, and the registered "GIF" format that image editors and browsers read.
const (
	typeHDrop = "CF_HDROP"
	typeGIF   = "GIF"
)

// clipboardReps returns the clipboard formats of the file at path: a CF_HDROP list naming it, and gif, the GIF's bytes, when not nil.
func clipboardReps(path string, gif []byte) []core.ClipboardRepresentation {
	reps := []core.ClipboardRepresentation{{Type: typeHDrop, Data: dropFiles([]string{path})}}
	if gif != nil {
		reps = append(reps, core.ClipboardRepresentation{Type: typeGIF, Data: gif})
	}
	return reps
}
