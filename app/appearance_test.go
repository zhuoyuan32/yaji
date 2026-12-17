package main

import (
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The original offers three appearances (GeneralPrefsViewController's
// AppearanceType: System, Light, Dark), and only the first follows macOS.
func TestAppearanceThemeFollowsTheSetting(t *testing.T) {
	for _, setting := range []string{"跟随系统", ""} {
		light, dark, follow := appearanceTheme(setting)
		if !follow {
			t.Fatalf("%q must follow the system's appearance", setting)
		}
		if light == nil || dark == nil || light.Dark || !dark.Dark {
			t.Fatalf("%q got light=%+v dark=%+v", setting, light, dark)
		}
	}
	if _, _, follow := appearanceTheme("浅色"); follow {
		t.Fatal("浅色 must pin the light theme")
	}
	if _, _, follow := appearanceTheme("深色"); follow {
		t.Fatal("深色 must pin the dark theme")
	}
}

// luminosity is a cheap read of how light a color is, enough to tell the dark
// appearance's #1E1D1B page from the light one's #FFFFFF.
func luminosity(c s.Color) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
}

// Every token is a pair, so the same style paints on the dark page as it does
// on the light one: the paper goes dark and the ink goes light.
func TestTokensFollowTheWindowTheme(t *testing.T) {
	if got := luminosity(ui.LightTheme().Resolve(paper)); got < 0.99 {
		t.Fatalf("light paper = %.3f, want the original's white", got)
	}
	if got := luminosity(ui.DarkTheme().Resolve(paper)); got > 0.15 {
		t.Fatalf("dark paper = %.3f, want mainBackground's #1E1D1B", got)
	}
	lightInk := luminosity(ui.LightTheme().Resolve(ink))
	darkInk := luminosity(ui.DarkTheme().Resolve(ink))
	if lightInk > 0.3 || darkInk < 0.85 {
		t.Fatalf("ink light=%.3f dark=%.3f, want dark-on-white then light-on-dark", lightInk, darkInk)
	}
	lightSelection := luminosity(ui.LightTheme().Resolve(selection))
	darkSelection := luminosity(ui.DarkTheme().Resolve(selection))
	if lightSelection <= darkSelection {
		t.Fatalf("selection light=%.3f dark=%.3f, want the sand plate then the graphite one", lightSelection, darkSelection)
	}
}

// The panel's 外观 row saves the choice as the original's settings do, without
// an Apply button.
func TestAppearanceSettingSavesFromThePanel(t *testing.T) {
	a, _ := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	if err := savePreferences(path, a.workspace.prefs.Peek()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	tt := ui.NewTester(a.settingsWindowView, 568, 460)
	tt.Frame()

	a.workspace.appearance.Set("深色")
	tt.Frame()
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Appearance != "深色" {
		t.Fatalf("外观 = %q after picking 深色; the panel did not save by itself", got.Appearance)
	}

	a.workspace.appearance.Set("跟随系统")
	tt.Frame()
	got, err = loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Appearance != "跟随系统" {
		t.Fatalf("外观 = %q after picking 跟随系统", got.Appearance)
	}
}

// A settings file written with 浅色 still loads, and a fresh install starts on
// the original's default, 跟随系统.
func TestAppearanceDefaultsToTheSystem(t *testing.T) {
	if got := defaultPreferences().Appearance; got != "跟随系统" {
		t.Fatalf("default appearance = %q, want 跟随系统 (AppearanceType.System)", got)
	}
	path := filepath.Join(t.TempDir(), "preferences.json")
	if err := savePreferences(path, preferences{Appearance: "浅色", FontSize: 16, LineHeight: 1.3}); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Appearance != "浅色" {
		t.Fatalf("saved 浅色 came back as %q", got.Appearance)
	}
}

// applyAppearance gives the window the theme the setting asks for: 深色 pins
// the dark theme rather than following the system's.
func TestApplyAppearancePinsTheTheme(t *testing.T) {
	var dark, light bool
	tt := ui.NewTester(func() {
		applyAppearance(ui.Current(), "深色")
		dark = ui.Current().Theme().Dark
	}, 100, 100)
	tt.Frame()
	if !dark {
		t.Fatal("深色 did not give the window the dark theme")
	}
	tt = ui.NewTester(func() {
		applyAppearance(ui.Current(), "浅色")
		light = ui.Current().Theme().Dark
	}, 100, 100)
	tt.Frame()
	if light {
		t.Fatal("浅色 left the window on the dark theme")
	}
}
