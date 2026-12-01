package recorder

import (
	"context"
	"errors"
	"runtime"
	"testing"
)

// TestCaps pins what New reports on each platform; macOS's answer must not change while the other platforms are ported. Linux answers by session, which caps_linux_test.go checks.
func TestCaps(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Linux's answer depends on the session; see TestLinuxCaps")
	}
	want := map[string]Caps{
		"darwin":  {ListWindows: true, ShowClicks: true, ExcludesSelf: true, VFR: true, Input: true},
		"windows": {ListWindows: true, ShowClicks: true, ExcludesSelf: true, Input: true},
	}[runtime.GOOS]
	r := New()
	if got := r.Caps(); got != want {
		t.Fatalf("New().Caps() on %s = %+v, want %+v", runtime.GOOS, got, want)
	}
	if _, ok := r.(StillGrabber); ok != want.Still {
		t.Fatalf("New() implements StillGrabber = %v, want Caps.Still = %v", ok, want.Still)
	}
}

func TestUnsupported(t *testing.T) {
	r := New()
	if r.Caps() != (Caps{}) {
		t.Skip("this platform and session have a recorder")
	}
	ctx := context.Background()
	if _, err := r.Windows(ctx); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Windows error = %v, want errors.ErrUnsupported", err)
	}
	if _, err := r.Codecs(ctx); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Codecs error = %v, want errors.ErrUnsupported", err)
	}
	if _, err := r.Start(ctx, Target{Kind: TargetDisplay, DisplayID: "1"}, Options{FPS: 30}); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Start error = %v, want errors.ErrUnsupported", err)
	}
}
