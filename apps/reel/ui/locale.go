package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
)

// localized builds content again when the language the app shows changes, as NSGo's gallery does: content's words come from locales/ as it builds, and what it builds mounts untracked (core.Func), so only a new language rebuilds it. Every window's and panel's root goes through it, so a language chosen in the settings applies at once.
func localized(content func(cx *core.Scope) core.Node) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.Language(cx)
		return core.Func(content)
	})
}
