// Package portalmsg holds the parts of the XDG desktop portal's ScreenCast protocol that need no bus: the object paths a request and a session will have, the response codes, the streams a Start returns, and the restore tokens that let a later recording skip the picker. It is pure Go so that it is tested on every platform; recorder/portal_linux.go speaks the protocol over D-Bus with it.
package portalmsg

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// Source types of SelectSources and of a stream's source_type (org.freedesktop.portal.ScreenCast).
const (
	SourceMonitor uint32 = 1
	SourceWindow  uint32 = 2
	SourceVirtual uint32 = 4
)

// Cursor modes of SelectSources.
const (
	CursorHidden   uint32 = 1
	CursorEmbedded uint32 = 2
	CursorMetadata uint32 = 4
)

// PersistUntilRevoked is the persist_mode that keeps a grant until the user revokes it, so its restore token works across runs; it needs ScreenCast version 4.
const PersistUntilRevoked uint32 = 2

const (
	requestPrefix = "/org/freedesktop/portal/desktop/request/"
	sessionPrefix = "/org/freedesktop/portal/desktop/session/"
)

// senderPart is the unique bus name as a portal puts it in object paths: without the leading colon and with every dot an underscore, so ":1.42" is "1_42".
func senderPart(sender string) string {
	return strings.ReplaceAll(strings.TrimPrefix(sender, ":"), ".", "_")
}

// RequestPath is the object path of the Request a call made with handle_token token returns, so that its Response can be subscribed to before the call, as the portal documentation asks.
func RequestPath(sender, token string) dbus.ObjectPath {
	return dbus.ObjectPath(requestPrefix + senderPart(sender) + "/" + token)
}

// SessionPath is the object path of the Session a CreateSession made with session_handle_token token creates.
func SessionPath(sender, token string) dbus.ObjectPath {
	return dbus.ObjectPath(sessionPrefix + senderPart(sender) + "/" + token)
}

// Errors a Response maps to.
var (
	// ErrCancelled is a Response of 1: the user dismissed the dialog.
	ErrCancelled = errors.New("portal: the user cancelled the request")
	// ErrEnded is a Response of 2: the request ended some other way, as when the system refuses screen casting.
	ErrEnded = errors.New("portal: the request was ended by the system")
)

// Response turns a Request's response code into nil, ErrCancelled or ErrEnded.
func Response(code uint32) error {
	switch code {
	case 0:
		return nil
	case 1:
		return ErrCancelled
	case 2:
		return ErrEnded
	}
	return fmt.Errorf("portal: response code %d", code)
}

// Stream is one PipeWire stream a ScreenCast Start returns.
type Stream struct {
	// Node is the PipeWire node to connect to.
	Node uint32
	// ID is the stream's id, an opaque string; the portal sets it from version 4.
	ID string
	// SourceType is SourceMonitor, SourceWindow or SourceVirtual, zero when the portal did not say.
	SourceType uint32
	// X and Y are the stream's position in the compositor's logical coordinates, valid when HasPosition; only monitors have one.
	X, Y        int32
	HasPosition bool
	// Width and Height are its size in logical pixels, zero when unknown; the buffers carry the physical size.
	Width, Height int32
}

// ParseStreams reads the "streams" result of Start, of D-Bus type a(ua{sv}), as godbus decodes it.
func ParseStreams(v any) ([]Stream, error) {
	if variant, ok := v.(dbus.Variant); ok {
		v = variant.Value()
	}
	var items [][]any
	switch v := v.(type) {
	case [][]any:
		items = v
	case []any:
		for _, e := range v {
			s, ok := e.([]any)
			if !ok {
				return nil, fmt.Errorf("portal: streams element is %T", e)
			}
			items = append(items, s)
		}
	default:
		return nil, fmt.Errorf("portal: streams is %T", v)
	}
	out := make([]Stream, 0, len(items))
	for _, item := range items {
		if len(item) != 2 {
			return nil, fmt.Errorf("portal: stream has %d fields", len(item))
		}
		node, ok := item[0].(uint32)
		if !ok {
			return nil, fmt.Errorf("portal: stream node is %T", item[0])
		}
		props, ok := item[1].(map[string]dbus.Variant)
		if !ok {
			return nil, fmt.Errorf("portal: stream properties are %T", item[1])
		}
		s := Stream{Node: node}
		if id, ok := props["id"].Value().(string); ok {
			s.ID = id
		}
		if t, ok := props["source_type"].Value().(uint32); ok {
			s.SourceType = t
		}
		if x, y, ok := pair(props["position"]); ok {
			s.X, s.Y, s.HasPosition = x, y, true
		}
		if w, h, ok := pair(props["size"]); ok {
			s.Width, s.Height = w, h
		}
		out = append(out, s)
	}
	return out, nil
}

// pair reads a (ii) property.
func pair(v dbus.Variant) (int32, int32, bool) {
	f, ok := v.Value().([]any)
	if !ok || len(f) != 2 {
		return 0, 0, false
	}
	a, okA := f[0].(int32)
	b, okB := f[1].(int32)
	return a, b, okA && okB
}

// Display is a display as the UI knows it: its ID (core.DisplayInfo.ID, the connector name on Linux) and its frame in the compositor's logical coordinates, which GDK's monitor geometry and the portal's stream position and size share.
type Display struct {
	ID         string
	X, Y, W, H float64
}

// matchSlack is how far, in logical pixels, a stream's position or size may stray from a display's frame and still be that display's: a fractional scale can round the two sides differently.
const matchSlack = 1

// MatchDisplay returns the ID of the display stream s shows, matching its position and size to the displays' frames; ok is false when s is not a monitor, says neither where it is nor how big, or matches no display or more than one. Only a matched stream may name a display: a restore token stored under a guess would restore the wrong monitor for good.
func MatchDisplay(s Stream, displays []Display) (id string, ok bool) {
	if s.SourceType != 0 && s.SourceType != SourceMonitor {
		return "", false
	}
	sized := s.Width > 0 && s.Height > 0
	if !s.HasPosition && !sized {
		return "", false
	}
	near := func(a int32, b float64) bool {
		d := float64(a) - b
		return d >= -matchSlack && d <= matchSlack
	}
	for _, d := range displays {
		if s.HasPosition && !(near(s.X, d.X) && near(s.Y, d.Y)) {
			continue
		}
		if sized && !(near(s.Width, d.W) && near(s.Height, d.H)) {
			continue
		}
		if ok {
			return "", false
		}
		id, ok = d.ID, true
	}
	return id, ok
}

// TokenKey names the restore token of a kind of target: a monitor's grant is kept per display, so that each display's recordings and stills reuse what the user picked for it; a window is picked anew every time and keeps no token.
func TokenKey(source uint32, displayID string) string {
	if source != SourceMonitor {
		return ""
	}
	return "monitor:" + displayID
}

// TokenKeys says where the restore tokens go once a Start of source answered, restoring the token stored for hint when restored, with picked the display MatchDisplay matched, "" for none. store is the key the new token goes under, picked's, or "" when nothing matched: under hint, a guess, it would restore the wrong monitor for good. spent, when not "", is hint's key, whose token restored another monitor than hint or one Reel cannot tell; a token is good for one restore, so it must not be offered for hint again.
func TokenKeys(source uint32, hint, picked string, restored bool) (store, spent string) {
	if picked != "" {
		store = TokenKey(source, picked)
	}
	if restored && picked != hint {
		spent = TokenKey(source, hint)
	}
	return store, spent
}

// PickedOther reports whether the user picked another display than want, the one a region was drawn on, so that cropping the region out of the picked display's stream would record the wrong screen. picked "", a display MatchDisplay could not name, is not known to be another and passes.
func PickedOther(want, picked string) bool { return picked != "" && picked != want }

// Tokens is the restore tokens Reel keeps between runs, in a JSON file of its own (portal.json in its configuration directory) rather than in the settings, which other code owns.
type Tokens struct {
	path string
	mu   sync.Mutex
}

// DefaultTokensPath is where Reel keeps its tokens: Reel/portal.json under os.UserConfigDir.
func DefaultTokensPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Reel", "portal.json"), nil
}

// NewTokens returns the tokens stored at path.
func NewTokens(path string) *Tokens { return &Tokens{path: path} }

// Get returns the token stored under key, or "" when there is none or the file cannot be read; a missing token only means the picker shows again.
func (t *Tokens) Get(key string) string {
	if key == "" {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.load()[key]
}

// Set stores token under key, or removes the key when token is "", replacing the file only once the new one is complete.
func (t *Tokens) Set(key, token string) error {
	if key == "" {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	m := t.load()
	if token == "" {
		delete(m, key)
	} else {
		m[key] = token
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(t.path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(t.path), filepath.Base(t.path)+".tmp*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), t.path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

func (t *Tokens) load() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(t.path); err == nil {
		if json.Unmarshal(b, &m) != nil {
			m = map[string]string{}
		}
	}
	return m
}
