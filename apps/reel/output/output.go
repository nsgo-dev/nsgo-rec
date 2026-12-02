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
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// AppName names the default save directory, Reel in the user's videos directory: ~/Movies/Reel on macOS, ~/Videos/Reel on Windows and Linux.
const AppName = "Reel"

// StaleAge is how old a file left in the cache must be for New to delete it: what a crash or a quit left behind.
const StaleAge = 24 * time.Hour

// MaxClipboardGIF is the largest GIF whose bytes Copy puts on the clipboard beside the file, so that apps that paste images get the animation; NSGo limits a clipboard write to 48 MiB in all.
const MaxClipboardGIF = 40 << 20

// ErrClipboardUnavailable is what Copy reports where the platform cannot put a file on the clipboard yet (CanCopyFiles is false), on Linux until NSGo can write files there (nsgo-dev/nsgo#2867 adds WriteClipboardFiles after the NSGo version Reel pins).
var ErrClipboardUnavailable = errors.New("output: this platform cannot put files on the clipboard")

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

// Save moves src into the save directory under a new name, the user's title name or else one for the recording's time made (FileName), deletes src's pointer sidecar (input.Path), which only the editor reads, reveals it in the file manager and calls done with its path. The directory is the one s.SaveDirToken reopens, else s.SaveDir, else DefaultDir; it is created when missing. done's token is the grant OpenDirectory refreshed, as for a stale bookmark, which the caller stores in place of s.SaveDirToken; "" when it did not change.
func (o *Output) Save(cx *core.Scope, src string, made time.Time, name string, s settings.Settings, done func(path, token string, err error)) {
	o.saveDir(cx, s, func(dir, token string, err error) {
		if err != nil {
			done("", token, err)
			return
		}
		file := FileName(name, made, filepath.Ext(src))
		go func() {
			path, err := moveNew(src, dir, file)
			if err == nil {
				// Saving a whole MP4 moves the recording itself, whose sidecar would otherwise stay in the cache. The file is saved, so a sidecar that cannot be deleted is left for the stale cleanup, as moveNew leaves src.
				removeSidecar(src)
			}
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

// plainDir is s.SaveDir, or DefaultDir when it is empty.
func (o *Output) plainDir(cx *core.Scope, s settings.Settings) (string, error) {
	if s.SaveDir != "" {
		return s.SaveDir, nil
	}
	return DefaultDir(cx)
}

// DefaultDir returns the save directory when the settings name none: Reel in the user's videos directory, ~/Movies/Reel on macOS and ~/Videos/Reel on Windows and Linux.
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

// Copy puts the file at path on the clipboard as a file, and a GIF under MaxClipboardGIF as GIF data too, in the platform's formats (clipboardReps). The clipboard gets a copy of its own in the cache, named as Save names it (FileName of name and made) and replacing the one copied before, so path may be removed once done is called. Where CanCopyFiles is false it calls done with ErrClipboardUnavailable and copies nothing.
func (o *Output) Copy(cx *core.Scope, path string, made time.Time, name string, done func(error)) {
	go func() {
		if !CanCopyFiles {
			cx.Post(func() { done(ErrClipboardUnavailable) })
			return
		}
		dst, data, err := o.clip(path, FileName(name, made, filepath.Ext(path)))
		cx.Post(func() {
			if err != nil {
				done(err)
				return
			}
			cx.WriteClipboardItems([]core.ClipboardItem{{Representations: clipboardReps(dst, data)}}, done)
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

// CleanName makes a user's title fit a file name on every platform, so that a title saves under the same name on each: it drops the characters a macOS, Windows or Linux file name cannot hold or Finder and Explorer reserve (`/ \ : * ? " < > |`) and control characters, trims surrounding spaces, keeps at most MaxNameBytes bytes, cut between characters, drops the trailing dots and spaces Windows strips, and puts "_" after a name Windows reserves for a device (CON, PRN, AUX, NUL, COM0–COM9, LPT0–LPT9 and COM or LPT with ¹, ² or ³, in any case and before any extension).
func CleanName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			return -1
		}
		return r
	}, name))
	if len(name) > MaxNameBytes {
		cut := MaxNameBytes
		for cut > 0 && !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = name[:cut]
	}
	name = strings.TrimRight(name, ". ")
	base, _, _ := strings.Cut(name, ".")
	if base = strings.TrimRight(base, " "); reservedName(base) {
		name = base + "_" + name[len(base):]
	}
	return name
}

// reservedName reports whether base, a file name before its first dot, names a device on Windows.
func reservedName(base string) bool {
	u := strings.ToUpper(base)
	switch u {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	port, ok := strings.CutPrefix(u, "COM")
	if !ok {
		port, ok = strings.CutPrefix(u, "LPT")
	}
	return ok && (len(port) == 1 && port[0] >= '0' && port[0] <= '9' || port == "¹" || port == "²" || port == "³")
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
	if !isCrossDevice(err) {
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

// isCrossDevice reports whether err is a link or rename failing because its two paths are on different volumes: EXDEV on Unix, ERROR_NOT_SAME_DEVICE on Windows.
func isCrossDevice(err error) bool { return errors.Is(err, errCrossDevice) }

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
		case isCrossDevice(err):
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

// fileURL returns the file: URL of the absolute path p: file:///Users/… on macOS and Linux, file:///C:/Users/… for a Windows drive and file://server/share/… for a Windows UNC path.
func fileURL(p string) string {
	vol := filepath.VolumeName(p)
	return volumeFileURL(filepath.ToSlash(vol), filepath.ToSlash(p[len(vol):]))
}

// volumeFileURL is fileURL of a path split into its volume, "" outside Windows, "C:" for a drive or "//server/share" for a UNC share, and the rest, both with forward slashes.
func volumeFileURL(vol, rest string) string {
	u := url.URL{Scheme: "file", Path: rest}
	if host, share, ok := strings.Cut(strings.TrimPrefix(vol, "//"), "/"); ok && strings.HasPrefix(vol, "//") {
		u.Host, u.Path = host, "/"+share+rest
	} else if vol != "" {
		u.Path = "/" + vol + rest
	}
	return u.String()
}
