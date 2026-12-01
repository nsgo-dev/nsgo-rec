package input

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
)

func TestPath(t *testing.T) {
	for in, want := range map[string]string{
		"/c/rec-17.mp4":     "/c/rec-17.input.json",
		"/c/rec-17":         "/c/rec-17.input.json",
		"/c/a.b/Clip 2.mov": "/c/a.b/Clip 2.input.json",
		"rec-1.mp4":         "rec-1.input.json",
	} {
		if got := Path(in); got != want {
			t.Errorf("Path(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rec-1.input.json")
	in := Track{
		Platform:     "darwin",
		Align:        AlignStartCallback,
		HostDuration: 12*time.Second + 345*time.Microsecond,
		Events: []Event{
			{T: 10 * time.Millisecond, Kind: Move, P: geom.Point{X: 0.1, Y: 0.2}},
			{T: 20 * time.Millisecond, Kind: Down, Count: 1, P: geom.Point{X: 0.3, Y: -0.25}},
			{T: 30 * time.Millisecond, Kind: Drag, P: geom.Point{X: 1.5, Y: 0.5}},
			{T: 40 * time.Millisecond, Kind: Up, Button: Secondary, P: geom.Point{X: 0.3, Y: 0.4}},
			{T: 50 * time.Millisecond, Kind: Mark, P: geom.Point{X: 0.5, Y: 0.5}},
		},
	}
	if err := Save(p, in); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	in.Version = Version
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("Load = %+v, want %+v", got, in)
	}
	entries, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("Save left %d files, want only the sidecar", len(entries))
	}
}

func TestSaveReplaces(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rec-1.input.json")
	for _, n := range []int{3, 1} {
		tr := Track{Events: make([]Event, n)}
		if err := Save(p, tr); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Events) != 1 {
		t.Fatalf("Load after a second Save has %d events, want 1", len(got.Events))
	}
}

func TestLoadMissing(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "none.input.json"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load of a missing sidecar = %v, want os.ErrNotExist", err)
	}
}

func TestLoadUnknownVersion(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"v2.json": `{"version":2,"events":[]}`,
		"v0.json": `{"events":[]}`,
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(p); !errors.Is(err, ErrVersion) {
			t.Errorf("Load(%s) = %v, want ErrVersion", name, err)
		}
	}
}

func TestLoadSortsEvents(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	body := `{"version":1,"events":[{"t":30,"k":1,"p":{"x":0,"y":0}},{"t":10,"k":2,"p":{"x":1,"y":1}},{"t":10,"k":3,"p":{"x":2,"y":2}}]}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	kinds := []Kind{got.Events[0].Kind, got.Events[1].Kind, got.Events[2].Kind}
	if want := []Kind{Down, Up, Move}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds after Load = %v, want %v (stable by T)", kinds, want)
	}
}

func TestClicksAndMarks(t *testing.T) {
	tr := Track{Events: []Event{
		{T: 1, Kind: Move},
		{T: 2, Kind: Down, Button: Primary},
		{T: 3, Kind: Up, Button: Primary},
		{T: 4, Kind: Down, Button: Secondary},
		{T: 5, Kind: Mark},
		{T: 6, Kind: Down, Button: Primary, Count: 2},
	}}
	if c := tr.Clicks(); len(c) != 2 || c[0].T != 2 || c[1].T != 6 {
		t.Errorf("Clicks = %+v, want the primary presses at 2 and 6", c)
	}
	if m := tr.Marks(); len(m) != 1 || m[0].T != 5 {
		t.Errorf("Marks = %+v, want the mark at 5", m)
	}
}

func TestStartUnsupported(t *testing.T) {
	if Supported() {
		t.Skip("this platform has a monitor")
	}
	if _, err := Start(); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("Start = %v, want errors.ErrUnsupported", err)
	}
}
