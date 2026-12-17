package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

// 文件 ▸ 关闭窗口 (⌘W) and 视图 ▸ 始终置顶 (⌘T) are the two the original's
// storyboard has and Native was missing.
func TestMenuHasCloseWindowAndAlwaysOnTop(t *testing.T) {
	a, _ := newUITest(t)
	items := a.nativeMenu().Items()

	file := findMenuItem(items, "文件")
	if file == nil {
		t.Fatal("no 文件 menu")
	}
	closeItem := findMenuItem(file.Submenu, "关闭窗口")
	if closeItem == nil || closeItem.Accelerator != "CmdOrCtrl+W" {
		t.Fatalf("关闭窗口 = %+v, want ⌘W", closeItem)
	}
	if closeItem.Click == nil {
		t.Fatal("关闭窗口 has no action")
	}

	view := findMenuItem(items, "视图")
	if view == nil {
		t.Fatal("no 视图 menu")
	}
	top := findMenuItem(view.Submenu, "始终置顶")
	if top == nil || top.Accelerator != "CmdOrCtrl+T" {
		t.Fatalf("始终置顶 = %+v, want ⌘T", top)
	}
	if top.Type != mygo.MenuItemCheckbox {
		t.Fatalf("始终置顶 type = %v, want a check mark item", top.Type)
	}
}

// ⌘T saves the choice, so the settings page's switch shows the same state after
// a relaunch.
func TestAlwaysOnTopMenuTogglesAndSaves(t *testing.T) {
	a, tt := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	if err := savePreferences(path, a.workspace.prefs.Peek()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	tt.Frame()

	if a.alwaysOnTopShown() {
		t.Fatal("始终置顶 starts checked")
	}
	a.toggleAlwaysOnTop()
	tt.Frame()
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !got.AlwaysOnTop {
		t.Fatal("⌘T did not save 始终置顶")
	}
	if !a.alwaysOnTopShown() || !a.workspace.alwaysOnTop.Peek() {
		t.Fatal("⌘T did not check the menu or flip the settings switch")
	}
	// And back again.
	a.toggleAlwaysOnTop()
	tt.Frame()
	if got, err = loadPreferences(path); err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.AlwaysOnTop || a.alwaysOnTopShown() {
		t.Fatal("⌘T again did not clear 始终置顶")
	}
}
