package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The original ships two skins (InterfaceSkin.paper, .frosted); Paper is the
// default and anything unknown falls back to it.
func TestSkinDefaultsToPaper(t *testing.T) {
	if got := defaultPreferences().Skin; got != "纸色" {
		t.Fatalf("default skin = %q, want 纸色 (InterfaceSkin.paper)", got)
	}
	path := filepath.Join(t.TempDir(), "preferences.json")
	if err := savePreferences(path, preferences{FontSize: 16, LineHeight: 1.3, Skin: "木纹"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Skin != "纸色" {
		t.Fatalf("unknown skin came back as %q, want 纸色", got.Skin)
	}
}

// The panel's 皮肤 row saves by itself, like every other setting there.
func TestSkinSavesFromThePanel(t *testing.T) {
	a, _ := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	if err := savePreferences(path, a.workspace.prefs.Peek()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	tt := ui.NewTester(a.settingsWindowView, 568, 520)
	tt.Frame()

	a.workspace.skin.Set("磨砂")
	tt.Frame()
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Skin != "磨砂" {
		t.Fatalf("皮肤 = %q after picking 磨砂", got.Skin)
	}
}

// 磨砂 leaves the shell and the sidebar unpainted so the window's material
// shows, and paints the original's slightly grey page behind the columns;
// 纸色 paints paper everywhere, as before.
func TestFrostedSkinLeavesTheSidebarToTheMaterial(t *testing.T) {
	a, _ := newUITest(t)

	a.workspace.skin.Set("纸色")
	if a.frosted() {
		t.Fatal("纸色 reports itself as frosted")
	}
	if !a.shellFill().IsSet() || !a.sidebarFill().IsSet() || !a.pageFill().IsSet() {
		t.Fatal("纸色 left part of the shell unpainted")
	}
	if got, want := hexOf(ui.LightTheme().Resolve(a.pageFill())), hexOf(ui.LightTheme().Resolve(paper)); got != want {
		t.Fatalf("纸色 page = %s, want the paper tone %s", got, want)
	}

	a.workspace.skin.Set("磨砂")
	if !a.frosted() {
		t.Fatal("磨砂 does not report itself as frosted")
	}
	if a.shellFill().A != 0 {
		t.Fatalf("the shell still paints over the material: %+v", a.shellFill())
	}
	if a.sidebarFill().A != 0 {
		t.Fatalf("the sidebar still paints over the material: %+v", a.sidebarFill())
	}
	if got := hexOf(ui.LightTheme().Resolve(a.pageFill())); got != "FAFBFD" {
		t.Fatalf("light frosted page = %s, want Theme's #FAFBFD", got)
	}
	if got := hexOf(ui.DarkTheme().Resolve(a.pageFill())); got != "101012" {
		t.Fatalf("dark frosted page = %s, want Theme's #101012", got)
	}
	// The frosted selection plate is the original's translucent grey-blue, not
	// the paper skin's sand.
	if got := hexOf(ui.LightTheme().Resolve(frostedSand)); got != "8993A4" {
		t.Fatalf("frosted selection plate = %s, want #8993A4", got)
	}
}
