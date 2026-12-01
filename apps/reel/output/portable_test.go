package output

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestCleanName(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Bug repro", "Bug repro"},
		{"  a/b: demo  ", "ab demo"},
		{`a\b*c?d"e<f>g|h`, "abcdefgh"},
		{"tab\there\nnewline\x7f", "tabherenewline"},
		{"trailing dots...", "trailing dots"},
		{"dots and spaces. . .", "dots and spaces"},
		{"...", ""},
		{"CON", "CON_"},
		{"con", "con_"},
		{"Nul.txt", "Nul_.txt"},
		{"aux .backup", "aux_ .backup"},
		{"COM1", "COM1_"},
		{"lpt9", "lpt9_"},
		{"COM0", "COM0_"},
		{"LPT²", "LPT²_"},
		{"COM", "COM"},
		{"LPTA", "LPTA"},
		{"COM10", "COM10"},
		{"CONSOLE", "CONSOLE"},
		{"my CON", "my CON"},
		{"录屏 演示", "录屏 演示"},
		{"/:*?", ""},
	} {
		if got := CleanName(c.in); got != c.want {
			t.Errorf("CleanName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// A title cut at MaxNameBytes drops the dots and spaces the cut leaves at its end.
	if got := CleanName(strings.Repeat("a", MaxNameBytes-1) + ". tail"); got != strings.Repeat("a", MaxNameBytes-1) {
		t.Errorf("CleanName kept %q at the cut", got[MaxNameBytes-3:])
	}
}

func TestDropFiles(t *testing.T) {
	got := hex.EncodeToString(dropFiles([]string{`C:\a.gif`, `D:\é`}))
	want := "14000000" + "0000000000000000" + "00000000" + "01000000" + // pFiles 20, pt (0,0), fNC false, fWide true
		"43003a005c0061002e00670069006600" + "0000" + // C:\a.gif NUL
		"44003a005c00e900" + "0000" + // D:\é NUL
		"0000" // the list's end
	if got != want {
		t.Errorf("dropFiles =\n%s\nwant\n%s", got, want)
	}
	// A path outside the BMP takes a surrogate pair.
	if got, want := hex.EncodeToString(dropFiles([]string{"😀"})[dropFilesHeader:]), "3dd800de"+"0000"+"0000"; got != want {
		t.Errorf("dropFiles(😀) list = %s, want %s", got, want)
	}
}

func TestIsCrossDevice(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errCrossDevice, true},
		{&os.LinkError{Op: "link", Old: "a", New: "b", Err: errCrossDevice}, true},
		{fmt.Errorf("save: %w", &os.LinkError{Op: "rename", Old: "a", New: "b", Err: errCrossDevice}), true},
		{&os.LinkError{Op: "link", Old: "a", New: "b", Err: fs.ErrExist}, false},
		{errors.New("cross-device"), false},
		{syscall.Errno(0), false},
	} {
		if got := isCrossDevice(c.err); got != c.want {
			t.Errorf("isCrossDevice(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

func TestVolumeFileURL(t *testing.T) {
	for _, c := range []struct{ vol, rest, want string }{
		{"", "/Users/me/Movies/Reel/a b.gif", "file:///Users/me/Movies/Reel/a%20b.gif"},
		{"C:", "/Users/me/Videos/Reel/#1.mp4", "file:///C:/Users/me/Videos/Reel/%231.mp4"},
		{"//server/share", "/Reel/a.mp4", "file://server/share/Reel/a.mp4"},
		{"", "/home/me/录屏.gif", "file:///home/me/%E5%BD%95%E5%B1%8F.gif"},
	} {
		if got := volumeFileURL(c.vol, c.rest); got != c.want {
			t.Errorf("volumeFileURL(%q, %q) = %q, want %q", c.vol, c.rest, got, c.want)
		}
	}
}
