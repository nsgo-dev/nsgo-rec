package output

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

var at = time.Date(2026, 12, 1, 10, 39, 27, 0, time.Local)

// made is the recording's time the tests pass, earlier than the clock's at, so that the names show which one they use.
var made = at.Add(-time.Hour)

func TestFileName(t *testing.T) {
	if got, want := FileName("", at, ".mp4"), "Recording 2026-12-01 at 10.39.27.mp4"; got != want {
		t.Errorf("FileName = %q, want %q", got, want)
	}
	if got, want := FileName("", at, ".gif"), "Recording 2026-12-01 at 10.39.27.gif"; got != want {
		t.Errorf("FileName = %q, want %q", got, want)
	}
}

func TestNumbered(t *testing.T) {
	name := FileName("", at, ".mp4")
	for n, want := range map[int]string{
		0: name,
		1: name,
		2: "Recording 2026-12-01 at 10.39.27 2.mp4",
		3: "Recording 2026-12-01 at 10.39.27 3.mp4",
	} {
		if got := Numbered(name, n); got != want {
			t.Errorf("Numbered(%d) = %q, want %q", n, got, want)
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMoveNewNumbersTakenNames(t *testing.T) {
	src, dir := t.TempDir(), filepath.Join(t.TempDir(), "Movies", "Reel")
	name := FileName("", at, ".mp4")
	var got []string
	for i := range 3 {
		p := filepath.Join(src, "rec.mp4")
		write(t, p, strings.Repeat("x", i+1))
		path, err := moveNew(p, dir, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("source %d still exists: %v", i, err)
		}
		if c := read(t, path); c != strings.Repeat("x", i+1) {
			t.Errorf("file %d holds %q", i, c)
		}
		got = append(got, filepath.Base(path))
	}
	want := []string{name, "Recording 2026-12-01 at 10.39.27 2.mp4", "Recording 2026-12-01 at 10.39.27 3.mp4"}
	if !slices.Equal(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
}

func TestMoveNewSkipsAGap(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	name := FileName("", at, ".gif")
	write(t, filepath.Join(dir, name), "first")
	write(t, filepath.Join(dir, Numbered(name, 2)), "second")
	p := filepath.Join(src, "rec.gif")
	write(t, p, "third")
	path, err := moveNew(p, dir, name)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != Numbered(name, 3) {
		t.Errorf("path = %q, want the third name", path)
	}
	if read(t, filepath.Join(dir, name)) != "first" || read(t, filepath.Join(dir, Numbered(name, 2))) != "second" {
		t.Error("an existing file was replaced")
	}
}

func TestMoveNewSucceedsWhenTheSourceStays(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	p := filepath.Join(src, "rec.mp4")
	write(t, p, "movie")
	// A source directory without write permission lets the file be linked but not deleted.
	if err := os.Chmod(src, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(src, 0o755) })
	path, err := moveNew(p, dir, FileName("", at, ".mp4"))
	if err != nil {
		t.Fatalf("moveNew reported %v once the file was saved", err)
	}
	if read(t, path) != "movie" {
		t.Errorf("%s does not hold the recording", path)
	}
}

func TestTempPathIsNewAndCleaned(t *testing.T) {
	dir := t.TempDir()
	now := at
	o, err := NewIn(dir, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	a, err := o.TempPath(".mp4")
	if err != nil {
		t.Fatal(err)
	}
	write(t, a, "a")
	b, err := o.TempPath(".mp4")
	if err != nil {
		t.Fatal(err)
	}
	if a == b || filepath.Dir(a) != filepath.Join(dir, "recordings") || !strings.HasPrefix(filepath.Base(a), "rec-") || filepath.Ext(b) != ".mp4" {
		t.Fatalf("temp paths %q and %q", a, b)
	}
	if _, err := os.Stat(b); !os.IsNotExist(err) {
		t.Fatalf("TempPath returned an existing file: %v", err)
	}

	// A file older than StaleAge goes when the next Output starts; a newer one stays.
	write(t, b, "b")
	old := at.Add(-StaleAge - time.Minute)
	if err := os.Chtimes(a, old, old); err != nil {
		t.Fatal(err)
	}
	drag := filepath.Join(dir, "recordings", DragDir)
	if err := os.MkdirAll(drag, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(drag, FileName("", at, ".mp4"))
	write(t, link, "d")
	if err := os.Chtimes(link, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := NewIn(dir, func() time.Time { return now }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Errorf("stale %s stayed: %v", a, err)
	}
	if _, err := os.Stat(link); !os.IsNotExist(err) {
		t.Errorf("stale %s stayed: %v", link, err)
	}
	if _, err := os.Stat(b); err != nil {
		t.Errorf("fresh %s went: %v", b, err)
	}
}

func TestRemoveMissing(t *testing.T) {
	o, err := NewIn(t.TempDir(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Remove(filepath.Join(t.TempDir(), "none.mp4")); err != nil {
		t.Errorf("Remove of a missing file = %v", err)
	}
}

func TestRemoveSidecar(t *testing.T) {
	dir := t.TempDir()
	o, err := NewIn(dir, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	mp4 := filepath.Join(dir, "rec-1.mp4")
	gif := filepath.Join(dir, "rec-1.gif")
	side := input.Path(mp4)
	for _, p := range []string{mp4, gif, side} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := o.Remove(gif); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(side); err != nil {
		t.Fatalf("removing a GIF took the recording's sidecar: %v", err)
	}
	if err := o.Remove(mp4); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{mp4, side} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s stayed after Remove: %v", filepath.Base(p), err)
		}
	}
	if err := o.Remove(mp4); err != nil {
		t.Errorf("Remove of a recording already gone = %v", err)
	}
}

var desktopMac = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

// start runs an app whose scope o works in and returns both.
func start(t *testing.T) (*nsgotest.App, *core.Scope, *Output) {
	t.Helper()
	o, err := NewIn(t.TempDir(), func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	var cx *core.Scope
	app := nsgotest.StartApp(t, func(app *core.Scope) { cx = app }, desktopMac)
	return app, cx, o
}

// temp makes a temporary file of o holding content.
func temp(t *testing.T, o *Output, ext, content string) string {
	t.Helper()
	p, err := o.TempPath(ext)
	if err != nil {
		t.Fatal(err)
	}
	write(t, p, content)
	return p
}

func TestSaveMovesAndReveals(t *testing.T) {
	app, cx, o := start(t)
	dir := filepath.Join(t.TempDir(), "Saved")
	s := settings.Defaults()
	s.SaveDir = dir
	var paths []string
	for _, content := range []string{"one", "two"} {
		src := temp(t, o, ".mp4", content)
		var got string
		app.Post(func() {
			o.Save(cx, src, made, "", s, func(path, token string, err error) {
				if err != nil || token != "" {
					t.Error(token, err)
				}
				got = path
			})
		})
		app.WaitUntil(5*time.Second, func() bool { return got != "" })
		if _, err := os.Stat(src); !os.IsNotExist(err) {
			t.Errorf("%s stayed after Save: %v", src, err)
		}
		if read(t, got) != content {
			t.Errorf("%s does not hold %q", got, content)
		}
		paths = append(paths, got)
	}
	want := []string{filepath.Join(dir, FileName("", made, ".mp4")), filepath.Join(dir, Numbered(FileName("", made, ".mp4"), 2))}
	if !slices.Equal(paths, want) {
		t.Errorf("saved %q, want %q", paths, want)
	}
	if !slices.Equal(app.RevealedFiles, want) {
		t.Errorf("revealed %q, want %q", app.RevealedFiles, want)
	}
}

// Saving a whole MP4 moves the recording itself; its pointer sidecar must not stay behind in the cache.
func TestSaveRemovesTheSidecar(t *testing.T) {
	app, cx, o := start(t)
	s := settings.Defaults()
	s.SaveDir = filepath.Join(t.TempDir(), "Saved")
	src := temp(t, o, ".mp4", "movie")
	side := input.Path(src)
	write(t, side, "{}")
	var got string
	app.Post(func() {
		o.Save(cx, src, made, "", s, func(path, _ string, err error) {
			if err != nil {
				t.Error(err)
			}
			got = path
		})
	})
	app.WaitUntil(5*time.Second, func() bool { return got != "" })
	if read(t, got) != "movie" {
		t.Errorf("%s does not hold the recording", got)
	}
	for _, p := range []string{src, side} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s stayed in the cache after Save: %v", filepath.Base(p), err)
		}
	}
	if _, err := os.Stat(input.Path(got)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Save put a sidecar beside the saved file: %v", err)
	}
}

func TestSaveUsesTheDirectoryToken(t *testing.T) {
	app, cx, o := start(t)
	granted := t.TempDir()
	app.PersistedDirectories = map[string]core.Directory{"tok": {Name: "Granted", Path: granted, Token: "tok"}}
	s := settings.Defaults()
	s.SaveDir, s.SaveDirToken = filepath.Join(t.TempDir(), "stale"), "tok"
	save := func() (path, token string) {
		t.Helper()
		src := temp(t, o, ".gif", "gif")
		done := false
		app.Post(func() {
			o.Save(cx, src, made, "", s, func(p, tok string, err error) {
				if err != nil {
					t.Error(err)
				}
				path, token, done = p, tok, true
			})
		})
		app.WaitUntil(5*time.Second, func() bool { return done })
		return path, token
	}
	got, token := save()
	if want := filepath.Join(granted, FileName("", made, ".gif")); got != want || token != "" {
		t.Errorf("saved %q with token %q, want %q and no new token", got, token, want)
	}

	// A stale bookmark reopens with a new grant, which Save hands back to be stored.
	app.PersistedDirectories["tok"] = core.Directory{Name: "Granted", Path: granted, Token: "tok2"}
	if got, token := save(); filepath.Dir(got) != granted || token != "tok2" {
		t.Errorf("saved %q with token %q, want in %s with token tok2", got, token, granted)
	}
}

func TestSaveAs(t *testing.T) {
	app, cx, o := start(t)
	dst := filepath.Join(t.TempDir(), "Mine.mp4")
	app.SaveFile = func(r nsgotest.FileSave) string {
		if r.Name != FileName("", made, ".mp4") {
			t.Errorf("suggested %q", r.Name)
		}
		return dst
	}
	src := temp(t, o, ".mp4", "movie")
	var got string
	done := false
	app.Post(func() {
		o.SaveAs(cx, src, made, "", func(path string, err error) {
			if err != nil {
				t.Error(err)
			}
			got, done = path, true
		})
	})
	app.WaitUntil(5*time.Second, func() bool { return done })
	if got != dst || read(t, dst) != "movie" {
		t.Errorf("saved at %q", got)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("%s stayed after SaveAs: %v", src, err)
	}

	// A cancel reports "" and keeps the source.
	app.SaveFile = func(nsgotest.FileSave) string { return "" }
	src = temp(t, o, ".mp4", "again")
	done = false
	app.Post(func() {
		o.SaveAs(cx, src, made, "", func(path string, err error) {
			if path != "" || err != nil {
				t.Errorf("cancel gave %q, %v", path, err)
			}
			done = true
		})
	})
	app.WaitUntil(5*time.Second, func() bool { return done })
	if read(t, src) != "again" {
		t.Error("the source went on cancel")
	}
}

func TestCopyKeepsItsOwnFile(t *testing.T) {
	app, cx, o := start(t)
	src := temp(t, o, ".gif", "GIF89a")
	done := false
	var copyErr error
	app.Post(func() {
		o.Copy(cx, src, made, "", func(err error) {
			copyErr, done = err, true
		})
	})
	app.WaitUntil(5*time.Second, func() bool { return done })
	if !CanCopyFiles {
		if !errors.Is(copyErr, ErrClipboardUnavailable) || len(app.ClipboardItems) != 0 || o.ClipboardFile() != "" {
			t.Fatalf("Copy without clipboard files = %v, %d items, file %q", copyErr, len(app.ClipboardItems), o.ClipboardFile())
		}
		return
	}
	if copyErr != nil {
		t.Fatal(copyErr)
	}
	if err := o.Remove(src); err != nil {
		t.Fatal(err)
	}
	clip := o.ClipboardFile()
	if filepath.Base(clip) != FileName("", made, ".gif") || read(t, clip) != "GIF89a" {
		t.Fatalf("clipboard file %q", clip)
	}
	if len(app.ClipboardItems) != 1 {
		t.Fatalf("clipboard items = %d, want 1", len(app.ClipboardItems))
	}
	if got, want := app.ClipboardItems[0].Representations, clipboardReps(clip, []byte("GIF89a")); !slices.EqualFunc(got, want, sameRep) || len(want) != 2 {
		t.Errorf("GIF clipboard item = %q, want %q", got, want)
	}

	// The next copy replaces the clipboard's file; an MP4 goes as a file alone.
	src = temp(t, o, ".mp4", "movie")
	done = false
	app.Post(func() { o.Copy(cx, src, made, "", func(error) { done = true }) })
	app.WaitUntil(5*time.Second, func() bool { return done })
	if _, err := os.Stat(clip); !os.IsNotExist(err) {
		t.Errorf("the previous clipboard file stayed: %v", err)
	}
	last := app.ClipboardItems[len(app.ClipboardItems)-1]
	if want := clipboardReps(o.ClipboardFile(), nil); !slices.EqualFunc(last.Representations, want, sameRep) || len(want) != 1 {
		t.Errorf("MP4 clipboard item = %q, want %q", last.Representations, want)
	}
}

func sameRep(a, b core.ClipboardRepresentation) bool {
	return a.Type == b.Type && string(a.Data) == string(b.Data)
}

// save saves a new temporary file holding content under name into dir and returns its path.
func save(t *testing.T, app *nsgotest.App, cx *core.Scope, o *Output, dir, name, content string) string {
	t.Helper()
	s := settings.Defaults()
	s.SaveDir = dir
	src := temp(t, o, ".mp4", content)
	var got string
	app.Post(func() {
		o.Save(cx, src, made, name, s, func(path, _ string, err error) {
			if err != nil {
				t.Error(err)
			}
			got = path
		})
	})
	app.WaitUntil(5*time.Second, func() bool { return got != "" })
	return got
}

func TestSaveUsesName(t *testing.T) {
	app, cx, o := start(t)
	dir := t.TempDir()
	if got, want := save(t, app, cx, o, dir, "Bug repro", "one"), filepath.Join(dir, "Bug repro.mp4"); got != want || read(t, got) != "one" {
		t.Fatalf("saved %q, want %q", got, want)
	}
	if got, want := save(t, app, cx, o, dir, "", "two"), filepath.Join(dir, FileName("", made, ".mp4")); got != want {
		t.Fatalf("saved %q without a name, want %q", got, want)
	}
}

func TestSaveNameSanitizedAndDeduped(t *testing.T) {
	app, cx, o := start(t)
	dir := t.TempDir()
	var paths []string
	for _, content := range []string{"one", "two", "three"} {
		paths = append(paths, save(t, app, cx, o, dir, "  a/b: demo  ", content))
	}
	want := []string{filepath.Join(dir, "ab demo.mp4"), filepath.Join(dir, "ab demo 2.mp4"), filepath.Join(dir, "ab demo 3.mp4")}
	if !slices.Equal(paths, want) {
		t.Fatalf("saved %q, want %q", paths, want)
	}
	// A long title is cut to MaxNameBytes between characters; one of separators alone is no title.
	long := strings.Repeat("é", MaxNameBytes)
	if got := CleanName(long); len(got) != MaxNameBytes || got != strings.Repeat("é", MaxNameBytes/2) {
		t.Fatalf("CleanName kept %d bytes", len(got))
	}
	if got := CleanName("x" + long); len(got) > MaxNameBytes || !strings.HasPrefix(got, "x") {
		t.Fatalf("CleanName cut %q", got)
	}
	if got := FileName(" /: ", made, ".gif"); got != FileName("", made, ".gif") {
		t.Fatalf("FileName of separators alone = %q", got)
	}
}
