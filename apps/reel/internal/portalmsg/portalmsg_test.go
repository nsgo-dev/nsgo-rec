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
