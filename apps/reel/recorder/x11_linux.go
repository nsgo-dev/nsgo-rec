package recorder

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/x11"
)

// x11Recorder records an X11 session without the ScreenCast portal: it reads the screen, or a redirected window's pixmap, with MIT-SHM at the frame rate and draws the XFixes cursor in. X11 cannot keep a client's windows out of what another client reads, so Reel's own windows are captured.
type x11Recorder struct{}

// x11Usable checks that the X server can be captured: libX11 loads, the display opens and it offers MIT-SHM.
func x11Usable() error {
	d, err := x11.Open()
	if err != nil {
		return err
	}
	defer d.Close()
	if d.L.ShmGetImage == nil || d.L.ShmQueryExtension(d.D) == 0 {
		return errors.New("recorder: the X server has no MIT-SHM")
	}
	return nil
}

func (x11Recorder) Caps() Caps { return Caps{ListWindows: true} }

func (x11Recorder) Codecs(ctx context.Context) ([]Codec, error) { return codecs(ctx) }

// x11Scale is the toolkit's scale on X11, where GTK applies one integer factor to every monitor from GDK_SCALE; NSGo's points are root window pixels divided by it.
func x11Scale() float64 {
	if s, err := strconv.Atoi(os.Getenv("GDK_SCALE")); err == nil && s > 0 {
		return float64(s)
	}
	return 1
}

// Windows lists the managed windows in EWMH stacking order, front to back, leaving out Reel's own (by _NET_WM_PID), hidden and unmapped ones, and docks, desktops and other chrome.
func (x11Recorder) Windows(context.Context) ([]WindowInfo, error) {
	d, err := x11.Open()
	if err != nil {
		return nil, err
	}
	defer d.Close()
	atom := d.Atom
	b, n, format := d.Property(d.Root, atom("_NET_CLIENT_LIST_STACKING"))
	if n == 0 {
		b, n, format = d.Property(d.Root, atom("_NET_CLIENT_LIST"))
	}
	if format != 32 {
		return nil, errors.New("recorder: the window manager publishes no EWMH client list")
	}
	clients := x11.Longs(b, n)
	slices.Reverse(clients)

	skipTypes := map[uint64]bool{}
	for _, t := range []string{"DESKTOP", "DOCK", "TOOLBAR", "MENU", "SPLASH", "NOTIFICATION", "DROPDOWN_MENU", "POPUP_MENU", "TOOLTIP"} {
		skipTypes[atom("_NET_WM_WINDOW_TYPE_"+t)] = true
	}
	hidden := atom("_NET_WM_STATE_HIDDEN")
	monitors := d.Monitors()
	rects := make([]image.Rectangle, len(monitors))
	for i, m := range monitors {
		rects[i] = m.Rect
	}
	scale := x11Scale()
	pid := uint64(os.Getpid())

	var out []WindowInfo
	for _, w := range clients {
		if b, n, _ := d.Property(w, atom("_NET_WM_PID")); n == 1 && x11.Longs(b, 1)[0] == pid {
			continue
		}
		if b, n, _ := d.Property(w, atom("_NET_WM_WINDOW_TYPE")); n > 0 && slices.ContainsFunc(x11.Longs(b, n), func(t uint64) bool { return skipTypes[t] }) {
			continue
		}
		if b, n, _ := d.Property(w, atom("_NET_WM_STATE")); n > 0 && slices.Contains(x11.Longs(b, n), hidden) {
			continue
		}
		var a x11.WindowAttributes
		if d.L.GetWindowAttributes(d.D, w, &a) == 0 || a.MapState != x11.IsViewable || a.Width <= 1 || a.Height <= 1 {
			continue
		}
		var rx, ry int32
		var child uint64
		d.L.TranslateCoordinates(d.D, w, d.Root, 0, 0, &rx, &ry, &child)
		px := image.Rect(int(rx), int(ry), int(rx+a.Width), int(ry+a.Height))
		info := WindowInfo{
			ID:    uint32(w),
			Title: x11Text(d, w, "_NET_WM_NAME", "WM_NAME"),
			App:   x11Class(d, w),
			Frame: geom.Rect{X: float64(px.Min.X) / scale, Y: float64(px.Min.Y) / scale, W: float64(px.Dx()) / scale, H: float64(px.Dy()) / scale},
		}
		if i := x11.Largest(px, rects); i >= 0 {
			info.DisplayID = monitors[i].Name
		}
		out = append(out, info)
	}
	d.Err()
	return out, nil
}

// x11Text reads the first of the text properties that a window has.
func x11Text(d *x11.Display, w uint64, names ...string) string {
	for _, name := range names {
		if b, n, format := d.Property(w, d.Atom(name)); n > 0 && format == 8 {
			return strings.TrimRight(string(b), "\x00")
		}
	}
	return ""
}

// x11Class is the application class of WM_CLASS, its second string, or the instance when there is no class.
func x11Class(d *x11.Display, w uint64) string {
	b, n, format := d.Property(w, d.Atom("WM_CLASS"))
	if n == 0 || format != 8 {
		return ""
	}
	parts := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
	return parts[len(parts)-1]
}

func (x11Recorder) Start(ctx context.Context, t Target, o Options) (Session, error) {
	if err := checkOptions(o); err != nil {
		return nil, err
	}
	enc, err := registeredEncoder()
	if err != nil {
		return nil, err
	}
	s := newSession(o, enc)
	c, err := startX11(t, o, s)
	if err != nil {
		s.Cancel()
		return nil, err
	}
	if err := s.begin(ctx, c); err != nil {
		return nil, err
	}
	return s, nil
}

// x11Capture grabs on a goroutine of its own, which owns the X connection.
type x11Capture struct {
	stop    chan struct{}
	stopped chan struct{}
	done    chan error
}

func (c *x11Capture) Stop() {
	select {
	case <-c.stop:
	default:
		close(c.stop)
	}
	<-c.stopped
}

func (c *x11Capture) Done() <-chan error { return c.done }

// x11Source is what a capture reads: a rectangle of the root window, or a redirected window.
type x11Source struct {
	d      *x11.Display
	window uint64
	rect   image.Rectangle
	shm    *x11.Shm
	pixmap uint64
}

// startX11 resolves the target, makes the shared memory image and starts grabbing; it returns once the first grab has worked or failed.
func startX11(t Target, o Options, s *session) (capture, error) {
	c := &x11Capture{stop: make(chan struct{}), stopped: make(chan struct{}), done: make(chan error, 1)}
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(c.stopped)
		src, err := openX11Source(t)
		if err != nil {
			ready <- err
			return
		}
		defer src.close()
		ready <- nil
		tick := time.NewTicker(time.Second / time.Duration(o.FPS))
		defer tick.Stop()
		for {
			if err := src.grab(s, o.ShowCursor); err != nil {
				c.done <- err
				<-c.stop
				return
			}
			select {
			case <-c.stop:
				return
			case <-tick.C:
			}
		}
	}()
	if err := <-ready; err != nil {
		<-c.stopped
		return nil, err
	}
	return c, nil
}

func openX11Source(t Target) (*x11Source, error) {
	d, err := x11.Open()
	if err != nil {
		return nil, err
	}
	src := &x11Source{d: d}
	switch t.Kind {
	case TargetWindow:
		if d.L.CompositeNameWindowPixmap == nil {
			d.Close()
			return nil, fmt.Errorf("recorder: recording a window on X11 needs libXcomposite: %w", errors.ErrUnsupported)
		}
		src.window = uint64(t.WindowID)
		d.L.CompositeRedirectWindow(d.D, src.window, x11.CompositeRedirectAuto)
		if code := d.Err(); code != 0 {
			d.Close()
			return nil, fmt.Errorf("recorder: window %#x cannot be redirected (X error %d)", t.WindowID, code)
		}
	case TargetDisplay, TargetRegion:
		var mon *x11.Monitor
		monitors := d.Monitors()
		for i := range monitors {
			if monitors[i].Name == t.DisplayID || len(monitors) == 1 {
				mon = &monitors[i]
				break
			}
		}
		if mon == nil {
			d.Close()
			return nil, fmt.Errorf("recorder: no X11 output named %q", t.DisplayID)
		}
		src.rect = mon.Rect
		if t.Kind == TargetRegion {
			c := cropPixels(t.Rect, t.Scale, 0, mon.Rect.Dx(), mon.Rect.Dy())
			if c.Empty() {
				d.Close()
				return nil, fmt.Errorf("recorder: region %v is outside display %s", t.Rect, t.DisplayID)
			}
			src.rect = c.Add(mon.Rect.Min)
		}
	default:
		d.Close()
		return nil, fmt.Errorf("recorder: unknown target kind %d", t.Kind)
	}
	return src, nil
}

// grab reads one frame and offers it to s. For a window it follows the window's size, making a new image when it changes, and reports ErrStoppedBySystem once the window is gone.
func (src *x11Source) grab(s *session, cursor bool) error {
	d := src.d
	drawable, origin := d.Root, src.rect.Min
	w, h := src.rect.Dx(), src.rect.Dy()
	visual, depth := uintptr(0), int32(0)
	if src.window != 0 {
		var a x11.WindowAttributes
		if d.L.GetWindowAttributes(d.D, src.window, &a) == 0 || d.Err() != 0 {
			return fmt.Errorf("recorder: the window was closed: %w", ErrStoppedBySystem)
		}
		if a.MapState != x11.IsViewable {
			// A minimized window, or one on another workspace, is unmapped and has no pixmap to name; the sink repeats the last frame until it is shown again.
			return nil
		}
		var rx, ry int32
		var child uint64
		d.L.TranslateCoordinates(d.D, src.window, d.Root, 0, 0, &rx, &ry, &child)
		origin = image.Pt(int(rx), int(ry))
		w, h, visual, depth = int(a.Width), int(a.Height), a.Visual, a.Depth
		if src.pixmap != 0 {
			d.L.FreePixmap(d.D, src.pixmap)
		}
		src.pixmap = d.L.CompositeNameWindowPixmap(d.D, src.window)
		if code := d.Err(); code != 0 || src.pixmap == 0 {
			src.pixmap = 0
			return fmt.Errorf("recorder: the window was closed: %w", ErrStoppedBySystem)
		}
		drawable = src.pixmap
	}
	if src.shm == nil || src.shm.W != w || src.shm.H != h || (src.window != 0 && src.shm.Depth != depth) {
		if src.shm != nil {
			src.shm.Close()
			src.shm = nil
		}
		if visual == 0 {
			var a x11.WindowAttributes
			d.L.GetWindowAttributes(d.D, d.Root, &a)
			visual, depth = a.Visual, a.Depth
		}
		shm, err := d.NewShm(visual, depth, w, h)
		if err != nil {
			return err
		}
		if !shm.BGRx() {
			shm.Close()
			return fmt.Errorf("recorder: the X server's %d-bit visual is not BGRx: %w", depth, errors.ErrUnsupported)
		}
		src.shm = shm
	}
	x, y := origin.X, origin.Y
	if src.window != 0 {
		x, y = 0, 0
	}
	px, code := src.shm.Grab(drawable, x, y)
	if code != 0 {
		if src.window != 0 {
			return fmt.Errorf("recorder: the window was closed: %w", ErrStoppedBySystem)
		}
		return fmt.Errorf("recorder: XShmGetImage failed with X error %d", code)
	}
	var cur x11.Cursor
	hasCursor := false
	if cursor {
		cur, hasCursor = d.Cursor(origin)
	}
	stride := src.shm.Stride()
	s.offer(w, h, pixBGRx, func(dst []byte) {
		copyRect(dst, px, stride, image.Rect(0, 0, w, h))
		if hasCursor {
			x11.BlendCursor(dst, 4*w, w, h, cur)
		}
	})
	return nil
}

func (src *x11Source) close() {
	d := src.d
	if src.shm != nil {
		src.shm.Close()
	}
	if src.pixmap != 0 {
		d.L.FreePixmap(d.D, src.pixmap)
	}
	if src.window != 0 {
		d.L.CompositeUnredirectWindow(d.D, src.window, x11.CompositeRedirectAuto)
	}
	d.Err()
	d.Close()
}
