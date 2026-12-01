package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo-rec/apps/rec/recorder"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPermissionGuideThenRestart(t *testing.T) {
	u := startRecUI(t, noCountdown())
	u.app.Permissions[core.PermissionScreenRecording] = core.PermissionDenied
	u.do(func() { u.c.StartSelect(recorder.TargetRegion) })
	if s := u.state(); s != StateIdle {
		t.Fatalf("state = %v without permission, want idle", s)
	}
	w := u.app.Surface("title:Screen Recording")
	w.Press("Open System Settings")
	if u.app.Guide != core.PermissionScreenRecording {
		t.Fatalf("guide = %q", u.app.Guide)
	}
	u.app.GrantPermission(core.PermissionScreenRecording)
	w.Press("Restart to Enable")
	if u.app.Restarts != 1 {
		t.Fatalf("restarts = %d", u.app.Restarts)
	}
	// Opening it again brings back the same window.
	u.do(func() { u.c.Views.OpenPermission() })
	n := 0
	for _, s := range u.surfaces(nsgotest.SurfaceWindow) {
		if s.Config().Title == "Screen Recording" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d permission windows", n)
	}
}
