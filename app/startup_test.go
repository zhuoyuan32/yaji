package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStartupRememberedLibraryAndExplicitOverride(t *testing.T) {
	remembered, explicit := t.TempDir(), t.TempDir()
	remembered, _ = filepath.EvalSymlinks(remembered)
	explicit, _ = filepath.EvalSymlinks(explicit)
	if err := os.WriteFile(filepath.Join(remembered, "恢复.md"), []byte("恢复的正文"), 0600); err != nil {
		t.Fatal(err)
	}
	p := defaultPreferences()
	p.LastLibrary = remembered
	noFallback := func() (string, error) { t.Fatal("unexpected fallback"); return "", nil }
	l, notes, _, warning, err := startupLibrary("", p, noFallback)
	if err != nil || warning != "" || l.root != remembered || len(notes) != 1 {
		t.Fatal(l, notes, warning, err)
	}
	l, _, _, warning, err = startupLibrary(explicit, p, noFallback)
	if err != nil || warning != "" || l.root != explicit {
		t.Fatal(l, warning, err)
	}
	if p.LastLibrary != remembered {
		t.Fatal("CLI replaced remembered path")
	}
	if _, _, _, _, err = startupLibrary(filepath.Join(explicit, "missing"), p, noFallback); err == nil {
		t.Fatal("explicit invalid root silently replaced")
	}
}

func TestMissingRememberedLibraryFallsBackWithoutCreatingPath(t *testing.T) {
	base := t.TempDir()
	base, _ = filepath.EvalSymlinks(base)
	missing := filepath.Join(base, "disconnected", "notes")
	p := defaultPreferences()
	p.LastLibrary = missing
	l, _, _, warning, err := startupLibrary("", p, func() (string, error) { return base, nil })
	if err != nil || warning == "" || l.root != base {
		t.Fatal(l, warning, err)
	}
	if _, err := os.Stat(filepath.Dir(missing)); !os.IsNotExist(err) {
		t.Fatal("created remembered directory", err)
	}
	p.LastLibrary = "relative"
	if _, _, _, warning, err := startupLibrary("", p, func() (string, error) { return base, nil }); err != nil || warning == "" {
		t.Fatal(warning, err)
	}
}

func TestLibraryPreferenceSurvivesEditorSettings(t *testing.T) {
	a, tt := newUITest(t)
	a.workspace.prefsPath = filepath.Join(t.TempDir(), "preferences.json")
	if err := a.rememberLibrary(a.lib.root); err != nil {
		t.Fatal(err)
	}
	a.openSettings()
	tt.Frame()
	a.workspace.fontSize.Set(23)
	a.workspace.noteList.Set(false)
	a.applyPreferences()
	a.toggleNoteList()
	tt.Frame()
	p, err := loadPreferences(a.workspace.prefsPath)
	if err != nil || p.LastLibrary != a.lib.root || p.FontSize != 23 || !p.NoteList {
		t.Fatal(p, err)
	}
	a.workspace.prefsPath = filepath.Join(t.TempDir(), "block", "prefs.json")
	if err := os.WriteFile(filepath.Dir(a.workspace.prefsPath), []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	previous := a.workspace.prefs.Peek()
	if a.rememberLibrary(t.TempDir()) == nil {
		t.Fatal("ignored settings write failure")
	}
	if !samePreferences(a.workspace.prefs.Peek(), previous) {
		t.Fatal("committed unsaved preferences")
	}
}
