// Package output places Reel's files: recordings in progress in the app's cache, saved ones in the save directory under readable names, and the file the clipboard holds. *Output implements ui.Output.
package output

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// AppName names the default save directory, ~/Movies/Reel.
const AppName = "Reel"

// StaleAge is how old a file left in the cache must be for New to delete it: what a crash or a quit left behind.
const StaleAge = 24 * time.Hour

// MaxClipboardGIF is the largest GIF whose bytes Copy puts on the clipboard beside its file URL, so that apps that paste images get the animation; NSGo limits a clipboard write to 48 MiB in all.
const MaxClipboardGIF = 40 << 20

// The clipboard's types for a file and for GIF data.
const (
	typeFileURL = "public.file-url"
	typeGIF     = "com.compuserve.gif"
)

// The cache's subdirectories: recordings and exports in progress, the clipboard's copy, and the editor's drag copies.
const (
	recordingsDir = "recordings"
	clipboardDir  = "clipboard"
	// DragDir is the subdirectory of the recordings directory where the editor puts the readable names it drags out; New cleans it with the rest.
	DragDir = "drag"
	// ReadyDir is the subdirectory of DragDir where the editor keeps the export it made ahead for a drag, apart from the recording's own link, which may have the same name; New cleans it with the rest.
	ReadyDir = "ready"
)

// Output keeps Reel's files. Its methods may be called from the graph goroutine; the ones taking a scope do their file work on a goroutine and call done on the scope's graph goroutine.
type Output struct {
	cache string
	now   func() time.Time

	mu      sync.Mutex
	clipped string
}

// New returns an Output keeping its files in cx's cache directory (~/Library/Caches/<bundle id> on macOS), after deleting the files there older than StaleAge.
func New(cx *core.Scope) (*Output, error) {
	dir := cx.CacheDir()
	if dir == "" {
		return nil, errors.New("output: the app has no cache directory")
	}
	return NewIn(dir, time.Now)
}

// NewIn returns an Output keeping its files in dir and telling the time with now, after deleting the files in dir older than StaleAge.
func NewIn(dir string, now func() time.Time) (*Output, error) {
	o := &Output{cache: dir, now: now}
	for _, d := range []string{o.recordings(), filepath.Join(o.recordings(), DragDir), filepath.Join(o.recordings(), DragDir, ReadyDir), o.clipboard()} {
		if err := removeStale(d, now().Add(-StaleAge)); err != nil {
			return nil, err
		}
	}
	return o, nil
}

func (o *Output) recordings() string { return filepath.Join(o.cache, recordingsDir) }
func (o *Output) clipboard() string  { return filepath.Join(o.cache, clipboardDir) }

// TempPath returns a new path in the cache's recordings directory, "rec-<unix nanoseconds><ext>", which does not exist yet; the directory does.
func (o *Output) TempPath(ext string) (string, error) {
	dir := o.recordings()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for n := o.now().UnixNano(); ; n++ {
		p := filepath.Join(dir, fmt.Sprintf("rec-%d%s", n, ext))
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			return p, nil
		} else if err != nil {
			return "", err
		}
	}
}

// Save moves src into the save directory under a new name, the user's title name or else one for the recording's time made (FileName), reveals it in the file manager and calls done with its path. The directory is the one s.SaveDirToken reopens, else s.SaveDir, else ~/Movies/Reel; it is created when missing. done's token is the grant OpenDirectory refreshed, as for a stale bookmark, which the caller stores in place of s.SaveDirToken; "" when it did not change.
func (o *Output) Save(cx *core.Scope, src string, made time.Time, name string, s settings.Settings, done func(path, token string, err error)) {
	o.saveDir(cx, s, func(dir, token string, err error) {
		if err != nil {
			done("", token, err)
			return
		}
		file := FileName(name, made, filepath.Ext(src))
		go func() {
			path, err := moveNew(src, dir, file)
			cx.Post(func() {
				if err == nil {
					desktop.RevealFile(cx, path, func(error) {})
				}
				done(path, token, err)
			})
		}()
	})
}

// saveDir calls done with the directory s saves to, and the refreshed grant to it when OpenDirectory gave a new one, on cx's graph goroutine.
func (o *Output) saveDir(cx *core.Scope, s settings.Settings, done func(dir, token string, err error)) {
	plain := func() {
		dir, err := o.plainDir(cx, s)
		done(dir, "", err)
	}
	if s.SaveDirToken == "" {
		plain()
		return
	}
	cx.OpenDirectory(s.SaveDirToken, func(dir core.Directory, err error) {
		if err != nil || dir.Path == "" {
			// A platform without persisted folder grants, or a grant the user revoked: the plain path still works for an app outside the sandbox.
			plain()
			return
		}
		token := dir.Token
		if token == s.SaveDirToken {
			token = ""
		}
		done(dir.Path, token, nil)
	})
}

// plainDir is s.SaveDir, or ~/Movies/Reel when it is empty.
func (o *Output) plainDir(cx *core.Scope, s settings.Settings) (string, error) {
	if s.SaveDir != "" {
		return s.SaveDir, nil
	}
	return DefaultDir(cx)
}

// DefaultDir returns ~/Movies/Reel, the save directory when the settings name none.
func DefaultDir(cx *core.Scope) (string, error) {
	movies, err := desktop.UserDir(cx, desktop.VideosDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(movies, AppName), nil
}

// SaveAs asks where to save src with the system's save dialog, suggesting the name Save gives it (FileName of name and made), writes it there, deletes src and calls done with the path; done gets "" and nil when the user cancels, and src stays.
func (o *Output) SaveAs(cx *core.Scope, src string, made time.Time, name string, done func(path string, err error)) {
	opts := core.SaveOptions{Name: FileName(name, made, filepath.Ext(src)), Path: src}
	if dir, err := DefaultDir(cx); err == nil {
		if _, err := os.Stat(dir); err == nil {
			opts.Start = dir
		}
	}
	cx.SaveFile(opts, func(saved bool, path string, err error) {
		switch {
		case err != nil:
			done("", err)
		case !saved:
			done("", nil)
		default:
			// The file is saved; a cache file left behind is the stale cleanup's to delete, and reporting it would have the user save again.
			o.Remove(src)
			done(path, nil)
		}
	})
}

// Copy puts the file at path on the clipboard as a file, and a GIF under MaxClipboardGIF as GIF data too. The clipboard gets a copy of its own in the cache, named as Save names it (FileName of name and made) and replacing the one copied before, so path may be removed once done is called.
func (o *Output) Copy(cx *core.Scope, path string, made time.Time, name string, done func(error)) {
	go func() {
		dst, data, err := o.clip(path, FileName(name, made, filepath.Ext(path)))
		cx.Post(func() {
			if err != nil {
				done(err)
				return
			}
			reps := []core.ClipboardRepresentation{{Type: typeFileURL, Data: []byte(fileURL(dst))}}
			if data != nil {
				reps = append(reps, core.ClipboardRepresentation{Type: typeGIF, Data: data})
			}
			cx.WriteClipboardItems([]core.ClipboardItem{{Representations: reps}}, done)
		})
	}()
}

// clip makes the clipboard's copy of path, named file, and returns it, with the GIF's bytes when it is a GIF small enough to paste as an image.
func (o *Output) clip(path, file string) (string, []byte, error) {
	dir := o.clipboard()
	if err := os.RemoveAll(dir); err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, err
	}
	dst := filepath.Join(dir, file)
	if err := linkOrCopy(path, dst); err != nil {
		return "", nil, err
	}
	o.mu.Lock()
	o.clipped = dst
	o.mu.Unlock()
	if !strings.EqualFold(filepath.Ext(dst), settings.FormatGIF.Ext()) {
		return dst, nil, nil
	}
	info, err := os.Stat(dst)
	if err != nil || info.Size() >= MaxClipboardGIF {
		return dst, nil, err
	}
	data, err := os.ReadFile(dst)
	return dst, data, err
}

// ClipboardFile returns the clipboard's copy that Copy made last, "" before the first; the editor reads it to show an exported GIF's size.
func (o *Output) ClipboardFile() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.clipped
}

// Remove deletes the file at path and, for an MP4 recording, its pointer sidecar (input.Path); a missing file is not an error.
func (o *Output) Remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return removeSidecar(path)
}

// removeSidecar deletes the pointer sidecar of the MP4 at path, if there is one. Only an MP4 has one: a GIF export may share its name stem with the recording it came from.
func removeSidecar(path string) error {
	if !strings.EqualFold(filepath.Ext(path), ".mp4") {
		return nil
	}
	if err := os.Remove(input.Path(path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// MaxNameBytes is the most bytes of a user's title FileName keeps, short of a file system's 255 with room for a number and an extension.
const MaxNameBytes = 200

// FileName returns a saved recording's name with extension ext: the user's title name, cleaned by CleanName, or when that is empty the name for the recording's time t, "Recording 2026-12-01 at 10.39.27.mp4".
func FileName(name string, t time.Time, ext string) string {
	if name = CleanName(name); name != "" {
		return name + ext
	}
	return "Recording " + t.Format("2006-01-02 at 15.04.05") + ext
}

// CleanName makes a user's title fit a file name: it drops "/" and ":", which macOS paths and Finder reserve, trims surrounding spaces and keeps at most MaxNameBytes bytes, cut between characters.
func CleanName(name string) string {
	name = strings.TrimSpace(strings.NewReplacer("/", "", ":", "").Replace(name))
	if len(name) > MaxNameBytes {
		cut := MaxNameBytes
		for cut > 0 && !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = strings.TrimSpace(name[:cut])
	}
	return name
}

// Numbered returns name as the nth file of that name: name itself for 1, else with " n" before its extension, as Finder numbers copies: "Recording … 2.mp4".
func Numbered(name string, n int) string {
	if n <= 1 {
		return name
	}
	ext := filepath.Ext(name)
	return fmt.Sprintf("%s %d%s", strings.TrimSuffix(name, ext), n, ext)
}

// moveNew moves src into dir, created when missing, under name, or Numbered(name, n) for the first n free, and returns the new path. It never replaces a file: on one volume it hard-links and then deletes src; across volumes it copies beside the destination first, so the name appears only once the file is complete. Once the new name exists the move has succeeded: a src that cannot be deleted then is left for the cache's stale cleanup, not reported, as an error would have the user save a second copy.
func moveNew(src, dir, name string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path, err := claim(src, dir, name)
	if !errors.Is(err, syscall.EXDEV) {
		return path, err
	}
	tmp, err := copyTemp(src, dir)
	if err != nil {
		return "", err
	}
	if path, err = claim(tmp, dir, name); err != nil {
		os.Remove(tmp)
		return "", err
	}
	os.Remove(src)
	return path, nil
}

// claim gives src, on dir's volume, the first free name of name in dir and deletes src's old name: by hard link, which fails rather than replace a file, or, on a file system without hard links, by a rename once the name is free. A failure to delete the old name after a link is not an error; see moveNew.
func claim(src, dir, name string) (string, error) {
	for n := 1; ; n++ {
		dst := filepath.Join(dir, Numbered(name, n))
		err := os.Link(src, dst)
		switch {
		case err == nil:
			os.Remove(src)
			return dst, nil
		case errors.Is(err, fs.ErrExist):
			continue
		case errors.Is(err, syscall.EXDEV):
			return "", err
		}
		if _, err := os.Lstat(dst); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		return dst, os.Rename(src, dst)
	}
}

// copyTemp copies src to a hidden temporary file in dir and returns its path.
func copyTemp(src, dir string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.CreateTemp(dir, ".rec-*.partial")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(out.Name(), 0o644)
	}
	if err != nil {
		os.Remove(out.Name())
		return "", err
	}
	return out.Name(), nil
}

// linkOrCopy makes dst the same content as src: a hard link on one volume, a complete copy otherwise.
func linkOrCopy(src, dst string) error {
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	tmp, err := copyTemp(src, filepath.Dir(dst))
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// removeStale deletes the regular files directly in dir last modified before cutoff; a missing dir has none.
func removeStale(dir string, cutoff time.Time) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return err
		}
		if info.ModTime().Before(cutoff) {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// fileURL returns the file: URL of the absolute path p.
func fileURL(p string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(p)}).String()
}
