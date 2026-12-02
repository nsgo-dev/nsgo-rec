package portalmsg

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestPaths(t *testing.T) {
	if got, want := RequestPath(":1.42", "reel3"), dbus.ObjectPath("/org/freedesktop/portal/desktop/request/1_42/reel3"); got != want {
		t.Errorf("RequestPath = %s, want %s", got, want)
	}
	if got, want := SessionPath(":1.2048", "reel_s1"), dbus.ObjectPath("/org/freedesktop/portal/desktop/session/1_2048/reel_s1"); got != want {
		t.Errorf("SessionPath = %s, want %s", got, want)
	}
	if !RequestPath(":1.42", "reel3").IsValid() {
		t.Error("RequestPath is not a valid object path")
	}
}

func TestResponse(t *testing.T) {
	if err := Response(0); err != nil {
		t.Errorf("Response(0) = %v", err)
	}
	if err := Response(1); !errors.Is(err, ErrCancelled) {
		t.Errorf("Response(1) = %v, want ErrCancelled", err)
	}
	if err := Response(2); !errors.Is(err, ErrEnded) {
		t.Errorf("Response(2) = %v, want ErrEnded", err)
	}
	if err := Response(7); err == nil || errors.Is(err, ErrCancelled) || errors.Is(err, ErrEnded) {
		t.Errorf("Response(7) = %v, want an unknown code error", err)
	}
}

func TestParseStreams(t *testing.T) {
	// What godbus decodes a(ua{sv}) into: one []any per struct.
	monitor := []any{uint32(57), map[string]dbus.Variant{
		"id":          dbus.MakeVariant("0"),
		"source_type": dbus.MakeVariant(SourceMonitor),
		"position":    dbus.MakeVariant([]any{int32(-1920), int32(0)}),
		"size":        dbus.MakeVariant([]any{int32(1920), int32(1080)}),
	}}
	window := []any{uint32(61), map[string]dbus.Variant{
		"source_type": dbus.MakeVariant(SourceWindow),
		"size":        dbus.MakeVariant([]any{int32(800), int32(600)}),
	}}
	want := []Stream{
		{Node: 57, ID: "0", SourceType: SourceMonitor, X: -1920, HasPosition: true, Width: 1920, Height: 1080},
		{Node: 61, SourceType: SourceWindow, Width: 800, Height: 600},
	}
	for _, v := range []any{[][]any{monitor, window}, []any{monitor, window}, dbus.MakeVariant([][]any{monitor, window})} {
		got, err := ParseStreams(v)
		if err != nil {
			t.Fatalf("ParseStreams(%T): %v", v, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ParseStreams(%T) = %+v, want %+v", v, got, want)
		}
	}
	for _, bad := range []any{
		"streams",
		[][]any{{uint32(1)}},
		[][]any{{"1", map[string]dbus.Variant{}}},
		[][]any{{uint32(1), map[string]any{}}},
		[]any{"x"},
	} {
		if _, err := ParseStreams(bad); err == nil {
			t.Errorf("ParseStreams(%#v) succeeded", bad)
		}
	}
	got, err := ParseStreams([][]any{{uint32(3), map[string]dbus.Variant{"position": dbus.MakeVariant([]any{"a", "b"})}}})
	if err != nil || got[0].HasPosition {
		t.Errorf("a malformed position: %+v, %v; want the stream without a position", got, err)
	}
}

func TestTokenKey(t *testing.T) {
	if got := TokenKey(SourceMonitor, "DP-1"); got != "monitor:DP-1" {
		t.Errorf("TokenKey(monitor) = %q", got)
	}
	if got := TokenKey(SourceWindow, "DP-1"); got != "" {
		t.Errorf("TokenKey(window) = %q, want none", got)
	}
}

func TestTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Reel", "portal.json")
	tok := NewTokens(path)
	if got := tok.Get("monitor:DP-1"); got != "" {
		t.Fatalf("Get before any Set = %q", got)
	}
	if err := tok.Set("monitor:DP-1", "a"); err != nil {
		t.Fatal(err)
	}
	if err := tok.Set("monitor:HDMI-1", "b"); err != nil {
		t.Fatal(err)
	}
	if err := tok.Set("", "ignored"); err != nil {
		t.Fatal(err)
	}
	again := NewTokens(path)
	if a, b := again.Get("monitor:DP-1"), again.Get("monitor:HDMI-1"); a != "a" || b != "b" {
		t.Fatalf("after reopening: %q, %q; want a, b", a, b)
	}
	if err := again.Set("monitor:DP-1", ""); err != nil {
		t.Fatal(err)
	}
	if got := tok.Get("monitor:DP-1"); got != "" {
		t.Fatalf("a removed token reads %q", got)
	}
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := tok.Get("monitor:HDMI-1"); got != "" {
		t.Fatalf("a corrupt file reads %q", got)
	}
	if err := tok.Set("monitor:HDMI-1", "c"); err != nil {
		t.Fatalf("Set over a corrupt file: %v", err)
	}
	if got := tok.Get("monitor:HDMI-1"); got != "c" {
		t.Fatalf("after replacing a corrupt file: %q", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("the directory holds %d files, want only portal.json", len(entries))
	}
}

func TestMatchDisplay(t *testing.T) {
	// The main display at the origin and a second one to its left, as GDK reports them in logical pixels; the second runs at 1.5x, so its 2560×1440 pixels are 1707×960 logical ones.
	two := []Display{
		{ID: "eDP-1", X: 0, Y: 0, W: 1920, H: 1080},
		{ID: "DP-1", X: -1706.67, Y: 0, W: 1706.67, H: 960},
	}
	one := two[:1]
	monitor := func(x, y, w, h int32) Stream {
		return Stream{Node: 57, SourceType: SourceMonitor, X: x, Y: y, HasPosition: true, Width: w, Height: h}
	}
	for _, c := range []struct {
		name     string
		s        Stream
		displays []Display
		want     string
	}{
		{"single display", monitor(0, 0, 1920, 1080), one, "eDP-1"},
		{"single display, size only", Stream{SourceType: SourceMonitor, Width: 1920, Height: 1080}, one, "eDP-1"},
		{"single display, source type unsaid", Stream{X: 0, Y: 0, HasPosition: true, Width: 1920, Height: 1080}, one, "eDP-1"},
		{"multi, the main display", monitor(0, 0, 1920, 1080), two, "eDP-1"},
		{"multi, the other display", monitor(-1707, 0, 1707, 960), two, "DP-1"},
		{"multi, position only", Stream{SourceType: SourceMonitor, X: -1707, HasPosition: true}, two, "DP-1"},
		{"unmatched position", monitor(1920, 0, 1920, 1080), two, ""},
		{"unmatched size", monitor(0, 0, 3840, 2160), two, ""},
		{"no displays", monitor(0, 0, 1920, 1080), nil, ""},
		{"neither position nor size", Stream{SourceType: SourceMonitor}, one, ""},
		{"a window", Stream{SourceType: SourceWindow, Width: 1920, Height: 1080}, one, ""},
		{"two displays of the size, no position", Stream{SourceType: SourceMonitor, Width: 1920, Height: 1080}, []Display{
			{ID: "DP-1", X: 0, Y: 0, W: 1920, H: 1080}, {ID: "DP-2", X: 1920, Y: 0, W: 1920, H: 1080},
		}, ""},
		{"mirrored displays", monitor(0, 0, 1920, 1080), []Display{
			{ID: "DP-1", X: 0, Y: 0, W: 1920, H: 1080}, {ID: "HDMI-1", X: 0, Y: 0, W: 1920, H: 1080},
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := MatchDisplay(c.s, c.displays)
			if got != c.want || ok != (c.want != "") {
				t.Fatalf("MatchDisplay = %q, %v; want %q, %v", got, ok, c.want, c.want != "")
			}
		})
	}
}

func TestTokenKeys(t *testing.T) {
	for _, c := range []struct {
		name           string
		source         uint32
		hint, picked   string
		restored       bool
		store, cleared string
	}{
		{"picked the hint", SourceMonitor, "eDP-1", "eDP-1", false, "monitor:eDP-1", ""},
		{"restored the hint", SourceMonitor, "eDP-1", "eDP-1", true, "monitor:eDP-1", ""},
		{"picked another display", SourceMonitor, "eDP-1", "DP-1", false, "monitor:DP-1", ""},
		{"restored another display", SourceMonitor, "eDP-1", "DP-1", true, "monitor:DP-1", "monitor:eDP-1"},
		{"unmatched", SourceMonitor, "eDP-1", "", false, "", ""},
		{"unmatched after a restore", SourceMonitor, "eDP-1", "", true, "", "monitor:eDP-1"},
		{"a window", SourceWindow, "eDP-1", "", false, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			store, cleared := TokenKeys(c.source, c.hint, c.picked, c.restored)
			if store != c.store || cleared != c.cleared {
				t.Fatalf("TokenKeys = %q, %q; want %q, %q", store, cleared, c.store, c.cleared)
			}
		})
	}
}

func TestUnmatchedStoresNoToken(t *testing.T) {
	tok := NewTokens(filepath.Join(t.TempDir(), "portal.json"))
	if err := tok.Set("monitor:eDP-1", "old"); err != nil {
		t.Fatal(err)
	}
	// The stream lies where no display is, so it names none: the new token is dropped and the spent one cleared.
	picked, _ := MatchDisplay(Stream{SourceType: SourceMonitor, X: 5000, HasPosition: true, Width: 1920, Height: 1080}, []Display{{ID: "eDP-1", W: 1920, H: 1080}})
	store, cleared := TokenKeys(SourceMonitor, "eDP-1", picked, true)
	tok.Set(cleared, "")
	tok.Set(store, "new")
	if b, err := os.ReadFile(tok.path); err != nil || string(b) != "{}" {
		t.Fatalf("tokens file = %q, %v; want no token", b, err)
	}
}

func TestPickedOther(t *testing.T) {
	for _, c := range []struct {
		name         string
		want, picked string
		other        bool
	}{
		{"picked the region's display", "DP-1", "DP-1", false},
		{"picked another display", "DP-1", "eDP-1", true},
		{"unmatched", "DP-1", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := PickedOther(c.want, c.picked); got != c.other {
				t.Fatalf("PickedOther(%q, %q) = %v; want %v", c.want, c.picked, got, c.other)
			}
		})
	}
}
