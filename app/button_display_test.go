package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The original's buttonShow: "Always" shows the editor header's buttons,
// "Hover" hides them until the pointer is on that row (GeneralPrefsViewController
// offers exactly those two).
func TestHeaderButtonOpacityFollowsButtonDisplay(t *testing.T) {
	a, _ := newUITest(t)
	a.workspace.buttonDisplay.Set("始终")
	a.headerHover.Set(false)
	if got := a.headerButtonOpacity(); got != 1 {
		t.Fatalf("始终 with no hover = %v, want 1", got)
	}
	a.workspace.buttonDisplay.Set("悬停时")
	if got := a.headerButtonOpacity(); got != 0 {
		t.Fatalf("悬停时 without hover = %v, want 0 (hidden)", got)
	}
	a.headerHover.Set(true)
	if got := a.headerButtonOpacity(); got != 1 {
		t.Fatalf("悬停时 while hovered = %v, want 1 (shown)", got)
	}
}

// Moving the pointer onto the header's button row is what shows them, through
// the real event path rather than by setting the signal by hand.
func TestHeaderButtonsShowWhenThePointerReachesThem(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	a.workspace.buttonDisplay.Set("悬停时")
	tt.Frame()
	if a.headerHover.Peek() {
		t.Fatal("the pointer is not on the button row yet, but it says hovered")
	}
	r, ok := tt.Find("标题栏按钮")
	if !ok {
		t.Fatal("the header's button row is not in the layout")
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if !a.headerHover.Peek() {
		t.Fatal("moving onto the button row did not report hover, so 悬停时 would never show them")
	}
	// Somewhere else in the window leaves it again.
	tt.MoveTo(ui.Point{X: 620, Y: 640})
	tt.Frame()
	if a.headerHover.Peek() {
		t.Fatal("leaving the button row kept the hover, so they would never hide")
	}
}

// The panel's 按钮显示 row saves by itself, like every other setting there.
func TestButtonDisplaySavesFromThePanel(t *testing.T) {
	a, _ := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	if err := savePreferences(path, a.workspace.prefs.Peek()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	tt := ui.NewTester(a.settingsWindowView, 568, 520)
	tt.Frame()

	a.workspace.buttonDisplay.Set("悬停时")
	tt.Frame()
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.ButtonDisplay != "悬停时" {
		t.Fatalf("按钮显示 = %q after picking 悬停时", got.ButtonDisplay)
	}
}

// A settings file that never had the row, or one holding an unknown value,
// shows the buttons the original shows by default.
func TestButtonDisplayDefaultsToAlways(t *testing.T) {
	if got := defaultPreferences().ButtonDisplay; got != "始终" {
		t.Fatalf("default 按钮显示 = %q, want 始终 (buttonShow Always)", got)
	}
	path := filepath.Join(t.TempDir(), "preferences.json")
	if err := savePreferences(path, preferences{FontSize: 16, LineHeight: 1.3, ButtonDisplay: "什么"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.ButtonDisplay != "始终" {
		t.Fatalf("unknown 按钮显示 came back as %q, want 始终", got.ButtonDisplay)
	}
}

// The General page's 自动隐藏顶部按钮 switch drives the stored buttonShow word,
// so existing preferences and the header buttons stay in step.
func TestAutoHideTopButtonsSwitchDrivesButtonDisplay(t *testing.T) {
	a, _ := newUITest(t)
	tt := ui.NewTester(a.settingsWindowView, 568, 520)
	tt.Frame()
	if _, ok := tt.Find("自动隐藏顶部按钮"); !ok {
		t.Fatal("settings has no 自动隐藏顶部按钮 row")
	}
	a.workspace.autoHideButtons.Set(true)
	tt.Frame()
	if got := a.workspace.buttonDisplay.Peek(); got != "悬停时" {
		t.Fatalf("自动隐藏 on left buttonDisplay = %q, want 悬停时", got)
	}
	a.workspace.autoHideButtons.Set(false)
	tt.Frame()
	if got := a.workspace.buttonDisplay.Peek(); got != "始终" {
		t.Fatalf("自动隐藏 off left buttonDisplay = %q, want 始终", got)
	}
}
