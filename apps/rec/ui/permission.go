package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// PermissionKey is the permission window's desktop.WindowOptions.Key: opening it again brings the open one to the front.
const PermissionKey = "permission"

// OpenPermission opens the window that guides the user to grant Screen Recording, or brings it to the front; it is what Views.OpenPermission does. Its button opens the system's settings with desktop.GuidePermission, then, as macOS gives the permission to a running app only once it starts again, becomes a button that restarts the app.
func OpenPermission(app *core.Scope) *desktop.Window {
	return desktop.OpenWindow(app, desktop.WindowOptions{Title: "Screen Recording", Width: 380, Height: 150, Key: PermissionKey,
		Constraints: desktop.WindowConstraints{NoResize: true, NoMinimize: true, NoMaximize: true}}, permissionView)
}

// permissionView is the permission window's content: one sentence and one button.
func permissionView(cx *core.Scope) core.Node {
	// guided is set once the guide ended: whatever it reports, the permission applies only after a restart.
	guided := core.NewSignal(cx, false)
	var stop func()
	cx.Cleanup(func() {
		if stop != nil {
			stop()
		}
	})
	guide := func() {
		stop = desktop.GuidePermission(cx, core.PermissionScreenRecording, desktop.GuideOptions{}, func(core.PermissionStatus) {
			stop = nil
			guided.Set(true)
		})
	}
	colors := nsui.ColorsOf(cx)
	return core.View{Class: "flex-1 p-6 gap-5 justify-between", StyleFunc: func() core.Style { return core.Style{Background: colors.Background()} }, Children: []core.Node{
		core.Text{Content: "Rec needs permission to record the screen.", Class: "text-sm",
			StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }},
		core.View{Class: "flex-row justify-end", Children: []core.Node{
			core.Show{
				When: guided.Get,
				Then: func(cx *core.Scope) core.Node {
					return nsui.Button{Text: "Restart to Enable", Variant: nsui.ButtonPrimary, AutoFocus: true, OnPress: func() { desktop.Restart(cx) }}
				},
				Else: func(cx *core.Scope) core.Node {
					return nsui.Button{Text: "Open System Settings", Variant: nsui.ButtonPrimary, AutoFocus: true, OnPress: guide}
				},
			},
		}},
	}}
}
