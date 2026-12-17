package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// watchShortcuts swaps the system-wide registration for a recorder, so a test
// can see what the app asks the system for.
func watchShortcuts(t *testing.T) *[]string {
	t.Helper()
	var calls []string
	oldRegister, oldUnregister := shortcutRegister, shortcutUnregister
	shortcutRegister = func(acc string, fn func()) error {
		calls = append(calls, "register "+acc)
		return nil
	}
	shortcutUnregister = func(acc string) { calls = append(calls, "unregister "+acc) }
	t.Cleanup(func() { shortcutRegister, shortcutUnregister = oldRegister, oldUnregister })
	return &calls
}

// The original advertises ⌥⌘M for Activate Shortcut, stores it as an
// accelerator, and reads it back.
func TestActivateShortcutDefaultsAndRoundTrips(t *testing.T) {
	// Nothing is bound until the user records a shortcut, as the original's
	// KeyboardShortcuts does for .activateWindow.
	if got := defaultPreferences().ActivateShortcut; got != "" {
		t.Fatalf("default 唤起快捷键 = %q, want none", got)
	}
	if got := keyShortcutOf("Alt+Super+M").String(); got != "⌥⌘M" {
		t.Fatalf("Alt+Super+M shows as %q, want ⌥⌘M", got)
	}
	path := filepath.Join(t.TempDir(), "preferences.json")
	if err := savePreferences(path, preferences{FontSize: 16, LineHeight: 1.3, ActivateShortcut: "Ctrl+Alt+Super+K"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.ActivateShortcut != "Ctrl+Alt+Super+K" {
		t.Fatalf("唤起快捷键 = %q, want Ctrl+Alt+Super+K", got.ActivateShortcut)
	}
	// A file that never had the row, or one holding nonsense, binds nothing.
	if p, err := loadPreferences(filepath.Join(t.TempDir(), "missing.json")); err != nil || p.ActivateShortcut != "" {
		t.Fatalf("missing file gave %q, %v", p.ActivateShortcut, err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := savePreferences(bad, preferences{FontSize: 16, LineHeight: 1.3, ActivateShortcut: "NotAKey+Q"}); err != nil {
		t.Fatalf("save bad: %v", err)
	}
	if p, err := loadPreferences(bad); err != nil || p.ActivateShortcut != "" {
		t.Fatalf("unknown shortcut came back as %q, %v", p.ActivateShortcut, err)
	}
}

// Changing the setting rebinds the system-wide hot key: the old one goes
// first, so two shortcuts never share one action.
func TestActivateShortcutRebindsAndReleases(t *testing.T) {
	a, tt := newUITest(t)
	calls := watchShortcuts(t)
	tt.Frame()

	a.workspace.activateShortcut.Set(ui.KeyShortcut{Mods: ui.Ctrl | ui.Alt | ui.Super, Key: ui.KeyK})
	tt.Frame()
	a.workspace.activateShortcut.Set(ui.KeyShortcut{Mods: ui.Ctrl | ui.Alt | ui.Super, Key: ui.KeyJ})
	tt.Frame()
	// The rule is visible in the tail: the old shortcut goes before the new one
	// takes over.
	n := len(*calls)
	if (*calls)[n-2] != "unregister Super+Ctrl+Alt+k" || (*calls)[n-1] != "register Super+Ctrl+Alt+j" {
		t.Fatalf("rebinding did not release the old shortcut before the new one: %v", *calls)
	}

	// Clearing the recorder gives the shortcut back and registers nothing.
	before := len(*calls)
	a.workspace.activateShortcut.Set(ui.KeyShortcut{})
	tt.Frame()
	if len(*calls) != before+1 || (*calls)[len(*calls)-1] != "unregister Super+Ctrl+Alt+j" {
		t.Fatalf("clearing the shortcut did not release it: %v", *calls)
	}
	if a.registeredShortcut != "" {
		t.Fatalf("still registered %q after clearing", a.registeredShortcut)
	}
}
