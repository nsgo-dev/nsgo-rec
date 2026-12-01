// Package outputfake is a deterministic ui.Output for tests: it keeps every file under one directory, names them in sequence, and records what was saved, copied and removed.
package outputfake

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/settings"
	"github.com/nsgo-dev/nsgo/core"
)

// Output is a fake ui.Output rooted at Dir. Its methods call done before they return.
type Output struct {
	// Dir holds the temporary files in Dir/cache and the saved ones in Dir/saved.
	Dir string
	// SaveAsPath is where SaveAs saves; "" is the user cancelling.
	SaveAsPath string
	// Err, when set, fails Save, SaveAs and Copy.
	Err error
	// RefreshedToken, when set, is what Save reports as the save directory's refreshed grant.
	RefreshedToken string

	mu      sync.Mutex
	n       int
	saved   []string
	copied  []string
	removed []string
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

// Save moves src to Dir/saved/Recording N.ext, or into s.SaveDir when set, and reports RefreshedToken.
func (o *Output) Save(cx *core.Scope, src string, made time.Time, s settings.Settings, done func(path, token string, err error)) {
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
	o.mu.Unlock()
	path, err := o.move(src, dst)
	done(path, o.RefreshedToken, err)
}

// SaveAs moves src to SaveAsPath, or reports a cancel when it is "".
func (o *Output) SaveAs(cx *core.Scope, src string, made time.Time, done func(string, error)) {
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
func (o *Output) Copy(cx *core.Scope, path string, made time.Time, done func(error)) {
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

// Remove deletes path and records it.
func (o *Output) Remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	o.mu.Lock()
	o.removed = append(o.removed, path)
	o.mu.Unlock()
	return nil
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
