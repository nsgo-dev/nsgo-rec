package output

import "testing"

func TestClipboardRepsDarwin(t *testing.T) {
	reps := clipboardReps("/Users/me/Library/Caches/x/clipboard/a b.gif", []byte("GIF89a"))
	if len(reps) != 2 || reps[0].Type != "public.file-url" || string(reps[0].Data) != "file:///Users/me/Library/Caches/x/clipboard/a%20b.gif" || reps[1].Type != "com.compuserve.gif" || string(reps[1].Data) != "GIF89a" {
		t.Errorf("clipboardReps = %q", reps)
	}
	if reps := clipboardReps("/a.mp4", nil); len(reps) != 1 || reps[0].Type != "public.file-url" {
		t.Errorf("clipboardReps of an MP4 = %q", reps)
	}
}
