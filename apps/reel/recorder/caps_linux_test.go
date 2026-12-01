package recorder

import "testing"

// TestLinuxCaps checks that New picks the backend the session calls for and that each reports its own capabilities: the portal's pickers and stills, X11's window list, or nothing.
func TestLinuxCaps(t *testing.T) {
	r := New()
	_, still := r.(StillGrabber)
	switch r := r.(type) {
	case *portalRecorder:
		c := r.Caps()
		if !c.PickDisplay || !c.Still || c.ListWindows || c.ShowClicks || c.ExcludesSelf || c.VFR || c.Input {
			t.Errorf("portal Caps = %+v", c)
		}
		if c.PickWindow != (r.p.sources&2 != 0) {
			t.Errorf("portal Caps.PickWindow = %v with source types %#x", c.PickWindow, r.p.sources)
		}
	case x11Recorder:
		if !x11Session() {
			t.Errorf("the X11 recorder was chosen outside an X11 session")
		}
		if c := r.Caps(); c != (Caps{ListWindows: true}) {
			t.Errorf("X11 Caps = %+v, want only ListWindows", c)
		}
	case unsupported:
		// Neither a portal nor an X server with MIT-SHM answered, as on a CI runner with no display.
	default:
		t.Fatalf("New() = %T", r)
	}
	if still != r.Caps().Still {
		t.Errorf("New() implements StillGrabber = %v, want Caps.Still = %v", still, r.Caps().Still)
	}
}
