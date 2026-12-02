package output

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite testdata/naming-golden.json from FileName")

// goldenFile is the fixture Reel for Chrome's naming (apps/chrome/src/shared/naming.ts) is checked against, so a saved recording gets the same name from the desktop app and the extension. CI regenerates it with -update and fails when that changes it.
const goldenFile = "testdata/naming-golden.json"

// namingCase is one FileName call: the user's title, the recording's local wall-clock time as "2006-01-02T15:04:05" (no zone, so both sides read it as local time), the extension, and the name FileName returns.
type namingCase struct {
	Name string `json:"name"`
	Time string `json:"time"`
	Ext  string `json:"ext"`
	Want string `json:"want"`
}

// namingInputs are the titles the fixture covers: the default name, the characters CleanName drops, Go's whitespace at either end, Windows' reserved device names, the trailing dots and spaces Windows strips, and the MaxNameBytes cut between multibyte characters.
func namingInputs() []namingCase {
	const at = "2026-12-01T10:39:27"
	return []namingCase{
		{Name: "", Time: at, Ext: ".webm"},
		{Name: "", Time: "2026-01-02T03:04:05", Ext: ".mp4"},
		{Name: "", Time: "2026-12-31T23:59:59", Ext: ".gif"},
		{Name: "   ", Time: at, Ext: ".webm"},
		{Name: "Demo", Time: at, Ext: ".mp4"},
		{Name: "  Demo  ", Time: at, Ext: ".mp4"},
		{Name: `a/b\c:d*e?f"g<h>i|j`, Time: at, Ext: ".webm"},
		{Name: "tab\there\nnew\x7fline\x00", Time: at, Ext: ".webm"},
		{Name: `/\:*?"<>|`, Time: at, Ext: ".gif"},
		{Name: "\u00a0\u3000Demo\u2003\u0085", Time: at, Ext: ".webm"},
		{Name: "\ufeffDemo\ufeff", Time: at, Ext: ".webm"},
		{Name: "\u200bDemo", Time: at, Ext: ".webm"},
		{Name: "Demo...", Time: at, Ext: ".mp4"},
		{Name: "Demo . . ", Time: at, Ext: ".mp4"},
		{Name: "...", Time: at, Ext: ".mp4"},
		{Name: "v1.2 final", Time: at, Ext: ".mp4"},
		{Name: "CON", Time: at, Ext: ".webm"},
		{Name: "con", Time: at, Ext: ".webm"},
		{Name: "Con.txt", Time: at, Ext: ".webm"},
		{Name: "CON .txt", Time: at, Ext: ".webm"},
		{Name: "PRN", Time: at, Ext: ".gif"},
		{Name: "aux", Time: at, Ext: ".gif"},
		{Name: "NUL.tar.gz", Time: at, Ext: ".gif"},
		{Name: "COM1", Time: at, Ext: ".mp4"},
		{Name: "com0", Time: at, Ext: ".mp4"},
		{Name: "LPT9.log", Time: at, Ext: ".mp4"},
		{Name: "COM¹", Time: at, Ext: ".mp4"},
		{Name: "lpt³", Time: at, Ext: ".mp4"},
		{Name: "COM10", Time: at, Ext: ".mp4"},
		{Name: "CONSOLE", Time: at, Ext: ".mp4"},
		{Name: "LPT", Time: at, Ext: ".mp4"},
		{Name: "录屏 演示", Time: at, Ext: ".webm"},
		{Name: "Démo 🎬 ok", Time: at, Ext: ".webm"},
		{Name: strings.Repeat("a", 200), Time: at, Ext: ".webm"},
		{Name: strings.Repeat("a", 201), Time: at, Ext: ".webm"},
		{Name: strings.Repeat("a", 199) + "é", Time: at, Ext: ".webm"},
		{Name: strings.Repeat("日本語", 70), Time: at, Ext: ".mp4"},
		{Name: strings.Repeat("🎬", 51), Time: at, Ext: ".gif"},
		{Name: strings.Repeat("a", 198) + " .x", Time: at, Ext: ".webm"},
		{Name: strings.Repeat("a", 199) + ".", Time: at, Ext: ".webm"},
	}
}

func namingGolden(t *testing.T) []namingCase {
	t.Helper()
	cases := namingInputs()
	for i := range cases {
		at, err := time.ParseInLocation("2006-01-02T15:04:05", cases[i].Time, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		cases[i].Want = FileName(cases[i].Name, at, cases[i].Ext)
	}
	return cases
}

// TestNamingGolden checks testdata/naming-golden.json against FileName, or rewrites it with -update.
func TestNamingGolden(t *testing.T) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(namingGolden(t)); err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.MkdirAll(filepath.Dir(goldenFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenFile, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(goldenFile)
	if err != nil {
		t.Fatalf("%v; run go test ./output -run TestNamingGolden -update", err)
	}
	// A Windows checkout may turn the file's line endings into CRLF.
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), buf.Bytes()) {
		t.Errorf("%s is out of date; run go test ./output -run TestNamingGolden -update", goldenFile)
	}
}
