package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The original's Activate Shortcut (KeyboardShortcuts' .activateWindow) brings
// the app in front from any app. MyGo registers the same kind of system-wide
// hot key; these two exist so a test can watch what gets registered without
// touching the system.
var (
	shortcutRegister = func(acc string, fn func()) error {
		// A tester draws the window without an application behind it, and
		// MyGo's shortcut module needs one; the setting still applies there.
		if !mygo.App.IsReady() {
			return nil
		}
		return mygo.GlobalShortcut.Register(acc, fn)
	}
	shortcutUnregister = func(acc string) {
		if !mygo.App.IsReady() {
			return
		}
		mygo.GlobalShortcut.Unregister(acc)
	}
)

// keyShortcutOf reads a stored accelerator, "" or a broken one being no
// shortcut at all.
func keyShortcutOf(acc string) ui.KeyShortcut {
	k, err := ui.ParseKeyShortcut(acc)
	if err != nil {
		return ui.KeyShortcut{}
	}
	return k
}

// activateWindow is what the system-wide shortcut does: it brings the app and
// the notebook's window in front, as the original's handler does.
func (a *notebookApp) activateWindow() {
	mygo.App.Focus()
	if a.win != nil {
		a.win.Show()
		a.win.Focus()
	}
}

// useActivateShortcut keeps the registered shortcut in step with the setting:
// the old one goes first, so a rebind never leaves two shortcuts behind. An
// accelerator the system refuses is reported instead of silently ignored.
func (a *notebookApp) useActivateShortcut(k ui.KeyShortcut) {
	acc := k.Accelerator()
	if acc == a.registeredShortcut {
		return
	}
	if a.registeredShortcut != "" {
		shortcutUnregister(a.registeredShortcut)
		a.registeredShortcut = ""
	}
	if acc == "" {
		return
	}
	if err := shortcutRegister(acc, a.activateWindow); err != nil {
		a.report(errShortcut{acc: acc, err: err})
		return
	}
	a.registeredShortcut = acc
}

// releaseActivateShortcut gives the system back the shortcut, as the app quits.
func (a *notebookApp) releaseActivateShortcut() {
	if a.registeredShortcut == "" {
		return
	}
	shortcutUnregister(a.registeredShortcut)
	a.registeredShortcut = ""
}

// errShortcut says which shortcut the system would not take.
type errShortcut struct {
	acc string
	err error
}

func (e errShortcut) Error() string {
	return "唤起快捷键无法注册（" + e.acc + "）：" + e.err.Error()
}
