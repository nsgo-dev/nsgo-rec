package output

import (
	"bytes"
	"testing"
)

func TestClipboardRepsWindows(t *testing.T) {
	path := `C:\Users\me\AppData\Local\x\clipboard\a b.gif`
	reps := clipboardReps(path, []byte("GIF89a"))
	if len(reps) != 2 || reps[0].Type != "CF_HDROP" || !bytes.Equal(reps[0].Data, dropFiles([]string{path})) || reps[1].Type != "GIF" || string(reps[1].Data) != "GIF89a" {
		t.Errorf("clipboardReps = %q", reps)
	}
	if reps := clipboardReps(`C:\a.mp4`, nil); len(reps) != 1 || reps[0].Type != "CF_HDROP" {
		t.Errorf("clipboardReps of an MP4 = %q", reps)
	}
}

func TestFileURLWindows(t *testing.T) {
	if got, want := fileURL(`C:\Users\me\Videos\Reel\a.mp4`), "file:///C:/Users/me/Videos/Reel/a.mp4"; got != want {
		t.Errorf("fileURL = %q, want %q", got, want)
	}
	if got, want := fileURL(`\\server\share\Reel\a.mp4`), "file://server/share/Reel/a.mp4"; got != want {
		t.Errorf("fileURL of a UNC path = %q, want %q", got, want)
	}
}
