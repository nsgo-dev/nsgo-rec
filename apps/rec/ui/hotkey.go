package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// HotKey is the global shortcut from the settings, which runs Controller.Toggle whichever app has the focus: it starts selecting a region when idle and stops a running recording.
type HotKey struct {
	key *core.Memo[string]
	reg *core.Signal[*desktop.HotKey]
}

// RegisterHotKey registers the settings' shortcut for c under app, and registers it again whenever the settings change it; an empty shortcut registers none. When another app holds the shortcut, c shows an error saying so once per shortcut, and State reports desktop.HotKeyTaken for the settings window to show.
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
	// Each run owns the registration it makes, so a new key disposes the old one before registering itself.
	app.Effect(func() {
		key := h.key.Get()
		if key == "" {
			h.reg.Set(nil)
			return
		}
		h.reg.Set(desktop.RegisterHotKey(app, key, func() { hotKeyPressed(c) }))
	})
	reported := ""
	app.Effect(func() {
		key, state := h.key.Get(), h.State()
		if state != desktop.HotKeyTaken || key == reported {
			return
		}
		reported = key
		c.ShowError(fmt.Errorf("Another app uses %s. Choose another shortcut in Settings.", ShortcutLabel(key)))
	})
}

// hotKeyPressed runs c.Toggle for the shortcut, except that when idle it starts nothing without the backends a recording needs, as a tray click does.
func hotKeyPressed(c *Controller) {
	if c.state.GetUntracked() == StateIdle && !c.canRecord() {
		return
	}
	c.Toggle()
}

// Key returns the shortcut registered, in NSGo's key syntax, "" for none; it subscribes the computation reading it.
func (h *HotKey) Key() string { return h.key.Get() }

// State returns whether the system registered the shortcut, desktop.HotKeyUnsupported when there is none; it subscribes the computation reading it.
func (h *HotKey) State() desktop.HotKeyState {
	reg := h.reg.Get()
	if reg == nil {
		return desktop.HotKeyUnsupported
	}
	return reg.State()
}

// ShortcutLabel spells a shortcut in NSGo's key syntax, such as "mod+shift+6", the way macOS menus do, "⇧⌘6".
func ShortcutLabel(key string) string {
	var mods, rest string
	for _, part := range splitKey(key) {
		switch part {
		case "ctrl":
			mods += "⌃"
		case "alt":
			mods += "⌥"
		case "shift":
			mods += "⇧"
		case "mod", "meta", "cmd":
			mods += "⌘"
		case "space":
			rest = "Space"
		case "enter":
			rest = "↩"
		case "escape":
			rest = "⎋"
		default:
			rest = upper(part)
		}
	}
	// macOS orders modifiers Control, Option, Shift, Command.
	return orderMods(mods) + rest
}

// splitKey splits a shortcut at its "+" signs, keeping a "+" key itself.
func splitKey(key string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(key); i++ {
		if key[i] == '+' && i > start {
			parts = append(parts, key[start:i])
			start = i + 1
		}
	}
	return append(parts, key[start:])
}

// upper upper-cases a key name's ASCII letters.
func upper(s string) string {
	b := []byte(s)
	for i, ch := range b {
		if ch >= 'a' && ch <= 'z' {
			b[i] = ch - 'a' + 'A'
		}
	}
	return string(b)
}

// orderMods puts modifier symbols in macOS's order.
func orderMods(mods string) string {
	out := ""
	for _, m := range []string{"⌃", "⌥", "⇧", "⌘"} {
		for _, r := range mods {
			if string(r) == m {
				out += m
				break
			}
		}
	}
	return out
}
