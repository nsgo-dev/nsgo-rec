package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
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
	w := u.app.Surface("title:" + onbTitle)
	w.Press("label:" + onbOpenSettings)
	if u.app.Guide != core.PermissionScreenRecording {
		t.Fatalf("guide = %q", u.app.Guide)
	}
	// The user says Reel is on while macOS still refuses it, as it does for a running app: a restart applies it.
	w.Press("label:" + onbTurnedItOn)
	w.Press("label:" + onbRestart)
	if u.app.Restarts != 1 {
		t.Fatalf("restarts = %d", u.app.Restarts)
	}
	if w.Enabled("id:onboarding-next") {
		t.Fatal("Next is enabled without the permission")
	}
	// Once macOS reports it, the step says so and lets the user go on.
	u.app.GrantPermission(core.PermissionScreenRecording)
	u.app.Advance(time.Second)
	w.WaitFor("label:"+onbTurnedOn, wait)
	if !w.Enabled("id:onboarding-next") {
		t.Fatal("Next stays disabled with the permission")
	}
	// Opening it again brings back the same window.
	u.do(func() { u.c.Views.OpenPermission() })
	n := 0
	for _, s := range u.surfaces(nsgotest.SurfaceWindow) {
		if s.Config().Title == onbTitle {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d onboarding windows", n)
	}
}
