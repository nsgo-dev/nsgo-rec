// Package outputfake is a deterministic ui.Output for tests: it keeps every file under one directory, names them in sequence, and records what was saved, copied and removed.
package outputfake

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/input"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/settings"
	"github.com/nsgo-dev/nsgo/core"
)

// Output is a fake ui.Output rooted at Dir. Its methods call done before they return, except SaveAs while HoldSaveAs is set.
type Output struct {
	// Dir holds the temporary files in Dir/cache and the saved ones in Dir/saved.
	Dir string
	// SaveAsPath is where SaveAs saves; "" is the user cancelling.
	SaveAsPath string
	// Err, when set, fails Save, SaveAs and Copy.
	Err error
	// RefreshedToken, when set, is what Save reports as the save directory's refreshed grant.
	RefreshedToken string
	// HoldSaveAs, when set, keeps SaveAs's dialog open until FinishSaveAs, as a user who has not picked yet.
	HoldSaveAs bool

	mu      sync.Mutex
	held    func()
	n       int
	saved   []string
	copied  []string
	removed []string
	names   []string
}

// New returns an Output rooted at dir, such as a test's t.TempDir().
func New(dir string) *Output { return &Output{Dir: dir} }

// TempPath returns Dir/cache/tmp-N.ext.
func (o *Output) TempPath(ext string) (string, error) {
	o.mu.Lock()
	o.n++
	n := o.n
	o.mu.Unlock()
	dir := filepath.Join(o.Dir, "cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, fmt.Sprintf("tmp-%d%s", n, ext)), nil
}

// Save moves src to Dir/saved/Recording N.ext, or name.ext when name is set, or into s.SaveDir when set, deletes src's pointer sidecar, as output.Output.Save does, and reports RefreshedToken.
func (o *Output) Save(cx *core.Scope, src string, made time.Time, name string, s settings.Settings, done func(path, token string, err error)) {
	o.named(name)
	if o.Err != nil {
		done("", o.RefreshedToken, o.Err)
		return
	}
	dir := s.SaveDir
	if dir == "" {
		dir = filepath.Join(o.Dir, "saved")
	}
	o.mu.Lock()
	o.n++
	dst := filepath.Join(dir, fmt.Sprintf("Recording %d%s", o.n, filepath.Ext(src)))
	if name != "" {
		dst = filepath.Join(dir, name+filepath.Ext(src))
	}
	o.mu.Unlock()
	path, err := o.move(src, dst)
	if err == nil && strings.EqualFold(filepath.Ext(src), ".mp4") {
		os.Remove(input.Path(src))
	}
	done(path, o.RefreshedToken, err)
}

// SaveAs moves src to SaveAsPath, or reports a cancel when it is "".
func (o *Output) SaveAs(cx *core.Scope, src string, made time.Time, name string, done func(string, error)) {
	o.named(name)
	if o.HoldSaveAs {
		o.mu.Lock()
		o.held = func() { o.saveAs(src, done) }
		o.mu.Unlock()
		return
	}
	o.saveAs(src, done)
}

// HeldSaveAs reports whether a SaveAs waits for FinishSaveAs.
func (o *Output) HeldSaveAs() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.held != nil
}

// FinishSaveAs completes the SaveAs held by HoldSaveAs, as the user picking SaveAsPath or cancelling; call it on the graph goroutine of the scope SaveAs got. It reports whether a SaveAs was held.
func (o *Output) FinishSaveAs() bool {
	o.mu.Lock()
	held := o.held
	o.held = nil
	o.mu.Unlock()
	if held == nil {
		return false
	}
	held()
	return true
}

func (o *Output) saveAs(src string, done func(string, error)) {
	if o.Err != nil {
		done("", o.Err)
		return
	}
	if o.SaveAsPath == "" {
		done("", nil)
		return
	}
	done(o.move(src, o.SaveAsPath))
}

func (o *Output) move(src, dst string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(src, dst); err != nil {
		return "", err
	}
	o.mu.Lock()
	o.saved = append(o.saved, dst)
	o.mu.Unlock()
	return dst, nil
}

// Copy records path as copied to the clipboard; the file must exist.
func (o *Output) Copy(cx *core.Scope, path string, made time.Time, name string, done func(error)) {
	o.named(name)
	if o.Err != nil {
		done(o.Err)
		return
	}
	if _, err := os.Stat(path); err != nil {
		done(err)
		return
	}
	o.mu.Lock()
	o.copied = append(o.copied, path)
	o.mu.Unlock()
	done(nil)
}

// Remove deletes path and, for an MP4, its pointer sidecar, as output.Output.Remove does, and records path.
func (o *Output) Remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if strings.EqualFold(filepath.Ext(path), ".mp4") {
		if err := os.Remove(input.Path(path)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	o.mu.Lock()
	o.removed = append(o.removed, path)
	o.mu.Unlock()
	return nil
}

// named records the name a Save, SaveAs or Copy was given.
func (o *Output) named(name string) {
	o.mu.Lock()
	o.names = append(o.names, name)
	o.mu.Unlock()
}

// Names returns the names Save, SaveAs and Copy were given so far, in order, "" for the default.
func (o *Output) Names() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.names...)
}

// Saved returns the paths saved so far.
func (o *Output) Saved() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.saved...)
}

// Copied returns the paths copied so far.
func (o *Output) Copied() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.copied...)
}

// Removed returns the paths removed so far.
func (o *Output) Removed() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.removed...)
}
