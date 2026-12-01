package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// HotKey is the global shortcut from the settings, which runs Controller.Toggle whichever app has the focus: it starts selecting a region when idle and stops a running recording. It also holds the zoom-marker shortcut, which runs Controller.MarkZoom and is registered only while a recording runs.
type HotKey struct {
	key    *core.Memo[string]
	reg    *core.Signal[*desktop.HotKey]
	paused *core.Signal[bool]

	markKey *core.Memo[string]
	markReg *core.Signal[*desktop.HotKey]
}

// RegisterHotKey registers the settings' shortcut for c under app, and registers it again whenever the settings change it; an empty shortcut registers none. When another app holds the shortcut, State reports desktop.HotKeyTaken, which the settings window shows.
func RegisterHotKey(app *core.Scope, c *Controller) *HotKey {
	h := &HotKey{}
	// The app owns the registration and its effects, whoever calls this.
	app.Run(func() { h.register(app, c) })
	return h
}

// register sets h up under the current owner.
func (h *HotKey) register(app *core.Scope, c *Controller) {
	h.key = core.NewMemo(app, func() string { return c.Settings().HotKey })
	h.reg = core.NewSignal[*desktop.HotKey](app, nil)
	h.paused = core.NewSignal(app, false)
	// Each run owns the registration it makes, so a new key or a pause disposes the old one before registering again.
	app.Effect(func() {
		key := h.key.Get()
		if key == "" || h.paused.Get() {
			h.reg.Set(nil)
			return
		}
		h.reg.Set(desktop.RegisterHotKey(app, key, func() { pressed(c) }))
	})
	// The zoom marker holds its shortcut only while recording, so the key stays free for other apps the rest of the time. One equal to the main shortcut is not registered, as the main one stops the recording.
	h.markKey = core.NewMemo(app, func() string {
		if c.State() != StateRecording {
			return ""
		}
		if key := c.Settings().ZoomMarkKey; key != c.Settings().HotKey {
			return key
		}
		return ""
	})
	h.markReg = core.NewSignal[*desktop.HotKey](app, nil)
	app.Effect(func() {
		key := h.markKey.Get()
		if key == "" || h.paused.Get() {
			h.markReg.Set(nil)
			return
		}
		h.markReg.Set(desktop.RegisterHotKey(app, key, c.MarkZoom))
	})
}

// Pause unregisters the shortcut while on is true and registers it again once it is false. The settings window's shortcut field pauses it while it records a shortcut: the system hands a registered shortcut to its callback before any window sees the key, so typing the current shortcut there would start a selection instead.
func (h *HotKey) Pause(on bool) { h.paused.Set(on) }

// Key returns the shortcut registered, in NSGo's key syntax, "" for none; it subscribes the computation reading it.
func (h *HotKey) Key() string { return h.key.Get() }

// MarkKey returns the zoom-marker shortcut registered now, "" when none is, as outside a recording; it subscribes the computation reading it.
func (h *HotKey) MarkKey() string { return h.markKey.Get() }

// MarkState returns whether the system registered the zoom-marker shortcut, desktop.HotKeyUnsupported when none is registered; it subscribes the computation reading it.
func (h *HotKey) MarkState() desktop.HotKeyState {
	reg := h.markReg.Get()
	if reg == nil {
		return desktop.HotKeyUnsupported
	}
	return reg.State()
}

// State returns whether the system registered the shortcut, desktop.HotKeyUnsupported when there is none or it is paused; it subscribes the computation reading it.
func (h *HotKey) State() desktop.HotKeyState {
	reg := h.reg.Get()
	if reg == nil {
		return desktop.HotKeyUnsupported
	}
	return reg.State()
}
