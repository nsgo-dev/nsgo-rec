package recorder

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/internal/portalmsg"
)

const (
	portalBus       = "org.freedesktop.portal.Desktop"
	portalPath      = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	screenCast      = "org.freedesktop.portal.ScreenCast"
	portalRequest   = "org.freedesktop.portal.Request"
	portalSession   = "org.freedesktop.portal.Session"
	portalProbeTime = 2 * time.Second
)

// portal is Reel's connection to the XDG desktop portal's ScreenCast interface on the session bus.
type portal struct {
	conn    *dbus.Conn
	sender  string
	version uint32
	sources uint32
	cursors uint32
	tokens  *portalmsg.Tokens
	n       atomic.Uint64

	mu      sync.Mutex
	waiters map[dbus.ObjectPath]chan *dbus.Signal
}

// sessionBusAddress is the session bus's address, from DBUS_SESSION_BUS_ADDRESS or the systemd user bus socket. It never starts a bus: godbus's own fallback runs dbus-launch, which must not happen just because Reel asked whether a portal exists.
func sessionBusAddress() string {
	if a := os.Getenv("DBUS_SESSION_BUS_ADDRESS"); a != "" {
		return a
	}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		sock := filepath.Join(dir, "bus")
		if _, err := os.Stat(sock); err == nil {
			return "unix:path=" + sock
		}
	}
	return ""
}

// newPortal connects to the session bus and reads the ScreenCast interface's properties; it fails when there is no bus, no portal, or a portal that cannot cast monitors.
func newPortal() (*portal, error) {
	addr := sessionBusAddress()
	if addr == "" {
		return nil, errors.New("recorder: no session bus")
	}
	conn, err := dbus.Connect(addr)
	if err != nil {
		return nil, err
	}
	p := &portal{conn: conn, sender: conn.Names()[0], waiters: map[dbus.ObjectPath]chan *dbus.Signal{}}
	ctx, cancel := context.WithTimeout(context.Background(), portalProbeTime)
	defer cancel()
	obj := conn.Object(portalBus, portalPath)
	for name, dst := range map[string]*uint32{"version": &p.version, "AvailableSourceTypes": &p.sources, "AvailableCursorModes": &p.cursors} {
		var v dbus.Variant
		if err := obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, screenCast, name).Store(&v); err != nil {
			conn.Close()
			return nil, fmt.Errorf("recorder: no ScreenCast portal: %w", err)
		}
		*dst, _ = v.Value().(uint32)
	}
	if p.sources&portalmsg.SourceMonitor == 0 {
		conn.Close()
		return nil, errors.New("recorder: the ScreenCast portal cannot cast monitors")
	}
	if path, err := portalmsg.DefaultTokensPath(); err == nil {
		p.tokens = portalmsg.NewTokens(path)
	}
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	go p.route(signals)
	return p, nil
}

// route hands each signal to whoever waits on its object path.
func (p *portal) route(signals chan *dbus.Signal) {
	for sig := range signals {
		p.mu.Lock()
		ch := p.waiters[sig.Path]
		p.mu.Unlock()
		if ch != nil {
			select {
			case ch <- sig:
			default:
			}
		}
	}
}

// watch subscribes to member of iface on path and returns the channel its signals arrive on; the returned function unsubscribes.
func (p *portal) watch(path dbus.ObjectPath, iface, member string) (chan *dbus.Signal, func()) {
	ch := make(chan *dbus.Signal, 2)
	opts := []dbus.MatchOption{dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(iface), dbus.WithMatchMember(member)}
	p.conn.AddMatchSignal(opts...)
	p.mu.Lock()
	p.waiters[path] = ch
	p.mu.Unlock()
	return ch, func() {
		p.conn.RemoveMatchSignal(opts...)
		p.mu.Lock()
		delete(p.waiters, path)
		p.mu.Unlock()
	}
}

func (p *portal) token() string { return "reel" + strconv.FormatUint(p.n.Add(1), 10) }

// request calls a ScreenCast method that answers through a Request object and waits for its Response, subscribing first so that a fast answer is not lost. Dismissing a dialog is ErrPickerCancelled and a refusal by the system is ErrPermission, both wrapped. ctx cancels the request.
func (p *portal) request(ctx context.Context, method string, opts map[string]dbus.Variant, args ...any) (map[string]dbus.Variant, error) {
	tok := p.token()
	opts["handle_token"] = dbus.MakeVariant(tok)
	want := portalmsg.RequestPath(p.sender, tok)
	ch, unwatch := p.watch(want, portalRequest, "Response")
	defer unwatch()
	var handle dbus.ObjectPath
	if err := p.conn.Object(portalBus, portalPath).CallWithContext(ctx, screenCast+"."+method, 0, append(args, opts)...).Store(&handle); err != nil {
		return nil, fmt.Errorf("recorder: ScreenCast.%s: %w", method, err)
	}
	if handle != want {
		// A portal older than the handle_token convention picks its own path.
		unwatch()
		ch, unwatch = p.watch(handle, portalRequest, "Response")
		defer unwatch()
	}
	select {
	case sig := <-ch:
		var code uint32
		var results map[string]dbus.Variant
		if err := dbus.Store(sig.Body, &code, &results); err != nil {
			return nil, fmt.Errorf("recorder: ScreenCast.%s response: %w", method, err)
		}
		switch err := portalmsg.Response(code); {
		case errors.Is(err, portalmsg.ErrCancelled):
			return nil, fmt.Errorf("recorder: ScreenCast.%s: %w", method, ErrPickerCancelled)
		case errors.Is(err, portalmsg.ErrEnded):
			return nil, fmt.Errorf("recorder: ScreenCast.%s: %w: %w", method, ErrPermission, err)
		case err != nil:
			return nil, err
		}
		return results, nil
	case <-ctx.Done():
		p.conn.Object(portalBus, handle).Call(portalRequest+".Close", 0)
		return nil, ctx.Err()
	}
}

// castSession is a ScreenCast session that is streaming.
type castSession struct {
	p      *portal
	path   dbus.ObjectPath
	stream portalmsg.Stream
	// displayID is the display the user picked, matched by the stream's position and size; "" for a window or when no display matched.
	displayID string
	fd        int
	closed    chan *dbus.Signal
	stop      func()
	once      sync.Once
}

// open starts a session casting one source: a monitor, restoring the grant stored for displayID when there is one, or a window the user picks. The picked monitor is matched to one of displays by its position and size, and the new grant is stored under that display's ID; when none matches it is not stored, since under displayID, a guess, it would restore the wrong monitor for good.
func (p *portal) open(ctx context.Context, source uint32, displayID string, displays []Display, cursor bool) (*castSession, error) {
	stok := p.token()
	path := portalmsg.SessionPath(p.sender, stok)
	closed, unwatch := p.watch(path, portalSession, "Closed")
	s := &castSession{p: p, path: path, closed: closed, stop: unwatch, fd: -1}
	ok := false
	defer func() {
		if !ok {
			s.close()
		}
	}()
	res, err := p.request(ctx, "CreateSession", map[string]dbus.Variant{"session_handle_token": dbus.MakeVariant(stok)})
	if err != nil {
		return nil, err
	}
	if h, ok := res["session_handle"].Value().(string); ok && dbus.ObjectPath(h) != path {
		return nil, fmt.Errorf("recorder: the portal made session %s, want %s", h, path)
	}

	sel := map[string]dbus.Variant{"types": dbus.MakeVariant(source), "multiple": dbus.MakeVariant(false)}
	mode := portalmsg.CursorHidden
	if cursor {
		mode = portalmsg.CursorEmbedded
	}
	if p.cursors&mode != 0 {
		sel["cursor_mode"] = dbus.MakeVariant(mode)
	}
	key := portalmsg.TokenKey(source, displayID)
	restored := false
	if p.version >= 4 && key != "" && p.tokens != nil {
		sel["persist_mode"] = dbus.MakeVariant(portalmsg.PersistUntilRevoked)
		if t := p.tokens.Get(key); t != "" {
			sel["restore_token"] = dbus.MakeVariant(t)
			restored = true
		}
	}
	if _, err := p.request(ctx, "SelectSources", sel, path); err != nil {
		return nil, err
	}
	// NSGo exposes no portal parent handle for its windows yet, so the picker opens unparented.
	res, err = p.request(ctx, "Start", map[string]dbus.Variant{}, path, "")
	if err != nil {
		return nil, err
	}
	streams, err := portalmsg.ParseStreams(res["streams"])
	if err != nil {
		return nil, err
	}
	if len(streams) == 0 {
		return nil, errors.New("recorder: the portal started no stream")
	}
	s.stream = streams[0]
	if source == portalmsg.SourceMonitor {
		s.displayID, _ = portalmsg.MatchDisplay(s.stream, portalDisplays(displays))
	}
	if p.tokens != nil {
		store, spent := portalmsg.TokenKeys(source, displayID, s.displayID, restored)
		p.tokens.Set(spent, "")
		if t, ok := res["restore_token"].Value().(string); ok {
			p.tokens.Set(store, t)
		}
	}

	var fd dbus.UnixFD
	if err := p.conn.Object(portalBus, portalPath).CallWithContext(ctx, screenCast+".OpenPipeWireRemote", 0, path, map[string]dbus.Variant{}).Store(&fd); err != nil {
		return nil, fmt.Errorf("recorder: ScreenCast.OpenPipeWireRemote: %w", err)
	}
	s.fd = int(fd)
	ok = true
	return s, nil
}

// close ends the session, which stops the portal's stream and its indicator.
func (s *castSession) close() {
	s.once.Do(func() {
		s.p.conn.Object(portalBus, s.path).Call(portalSession+".Close", 0)
		s.stop()
	})
}

// portalRecorder records through the ScreenCast portal and PipeWire.
type portalRecorder struct{ p *portal }

func (r *portalRecorder) Caps() Caps {
	return Caps{PickWindow: r.p.sources&portalmsg.SourceWindow != 0, PickDisplay: true, Still: true}
}

// Windows fails: under the portal no application may list windows, and Caps.ListWindows says so.
func (r *portalRecorder) Windows(context.Context) ([]WindowInfo, error) {
	return nil, fmt.Errorf("recorder: windows are chosen in the portal's picker: %w", errors.ErrUnsupported)
}

func (r *portalRecorder) Codecs(ctx context.Context) ([]Codec, error) { return codecs(ctx) }

func (r *portalRecorder) Start(ctx context.Context, t Target, o Options) (Session, error) {
	if err := checkOptions(o); err != nil {
		return nil, err
	}
	enc, err := registeredEncoder()
	if err != nil {
		return nil, err
	}
	source := portalmsg.SourceMonitor
	if t.Kind == TargetWindow {
		source = portalmsg.SourceWindow
	}
	cs, err := r.p.open(ctx, source, t.DisplayID, o.Displays, o.ShowCursor)
	if err != nil {
		return nil, err
	}
	// A region is a rectangle of the display it was drawn on: cropped out of another display's stream it would record the wrong screen.
	if t.Kind == TargetRegion && portalmsg.PickedOther(t.DisplayID, cs.displayID) {
		cs.close()
		return nil, fmt.Errorf("recorder: the region is on display %s, but display %s was picked", t.DisplayID, cs.displayID)
	}
	s := newSession(o, enc)
	c, err := startPortalCapture(cs, t, o.FPS, s.offer)
	if err != nil {
		cs.close()
		s.Cancel()
		return nil, err
	}
	if err := s.begin(ctx, c); err != nil {
		return nil, err
	}
	return s, nil
}

// Still casts the display for one frame, reusing the grant stored for it so that, once the user has let Reel remember the choice, no picker shows. It returns the display the user picked, "" when the stream matches none of displays.
func (r *portalRecorder) Still(ctx context.Context, displayID string, displays []Display) (*image.RGBA, string, error) {
	cs, err := r.p.open(ctx, portalmsg.SourceMonitor, displayID, displays, false)
	if err != nil {
		return nil, "", err
	}
	got := make(chan *image.RGBA, 1)
	var once sync.Once
	c, err := startPortalCapture(cs, Target{Kind: TargetDisplay, DisplayID: displayID}, 30, func(w, h int, f pixFormat, fill func([]byte)) {
		once.Do(func() {
			px := make([]byte, 4*w*h)
			fill(px)
			got <- toRGBA(frame{px: px, stride: 4 * w, w: w, h: h, format: f})
		})
	})
	if err != nil {
		cs.close()
		return nil, "", err
	}
	defer c.Stop()
	select {
	case img := <-got:
		return img, cs.displayID, nil
	case err := <-c.Done():
		return nil, "", err
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
}

// portalDisplays converts the UI's displays for portalmsg.MatchDisplay.
func portalDisplays(displays []Display) []portalmsg.Display {
	out := make([]portalmsg.Display, len(displays))
	for i, d := range displays {
		out[i] = portalmsg.Display{ID: d.ID, X: d.Frame.X, Y: d.Frame.Y, W: d.Frame.W, H: d.Frame.H}
	}
	return out
}
