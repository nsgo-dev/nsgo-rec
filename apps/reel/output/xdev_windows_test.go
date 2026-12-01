package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSaveAcrossVolumes saves from the cache to another drive, where a hard link fails with ERROR_NOT_SAME_DEVICE and Save has to copy. It needs a second writable drive, which a GitHub Windows runner usually has as D:, and skips without one.
func TestSaveAcrossVolumes(t *testing.T) {
	app, cx, o := start(t)
	cache := filepath.VolumeName(o.recordings())
	var dir string
	for c := 'C'; c <= 'Z' && dir == ""; c++ {
		root := string(c) + `:\`
		if strings.EqualFold(string(c)+":", cache) {
			continue
		}
		if _, err := os.Stat(root); err != nil {
			continue
		}
		if d, err := os.MkdirTemp(root, "reel-xdev-*"); err == nil {
			dir = d
		}
	}
	if dir == "" {
		t.Skipf("no writable drive besides %s", cache)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for i, want := range []string{"Demo.mp4", "Demo 2.mp4"} {
		got := save(t, app, cx, o, dir, "Demo", "movie")
		if got != filepath.Join(dir, want) || read(t, got) != "movie" {
			t.Fatalf("save %d to %s = %q, want %s", i+1, dir, got, want)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Errorf("%s holds %d entries (%v), want the two saves and no partial copy", dir, len(entries), err)
	}
}
