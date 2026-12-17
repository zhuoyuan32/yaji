package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A picked file browses the notes beside it; a picked folder browses itself.
// That is what the original's reconfigureForSingleMode does with singleModeURL.
func TestSingleModeScopeRootsAtThePickedPlace(t *testing.T) {
	dir := t.TempDir()
	dir, _ = filepath.EvalSymlinks(dir)
	file := filepath.Join(dir, "单独.md")
	if err := os.WriteFile(file, []byte("# 单独\n"), 0600); err != nil {
		t.Fatal(err)
	}
	root, note, err := singleModeScope(file)
	if err != nil || root != dir || note != "单独.md" {
		t.Fatalf("file scope = %q %q %v", root, note, err)
	}
	root, note, err = singleModeScope(dir)
	if err != nil || root != dir || note != "" {
		t.Fatalf("folder scope = %q %q %v", root, note, err)
	}
	if _, _, err := singleModeScope(filepath.Join(dir, "不存在.md")); err == nil {
		t.Fatal("a missing path was accepted")
	}
}

// The mode survives a relaunch only while the file is still there; a vanished
// file ends it instead of failing the launch.
func TestSingleModeResumesOnlyWhileTheFileExists(t *testing.T) {
	dir := t.TempDir()
	dir, _ = filepath.EvalSymlinks(dir)
	file := filepath.Join(dir, "回来.md")
	if err := os.WriteFile(file, []byte("# 回来\n"), 0600); err != nil {
		t.Fatal(err)
	}
	root, note, ok := resumeSingleMode(file)
	if !ok || root != dir || note != "回来.md" {
		t.Fatalf("resume = %q %q %v", root, note, ok)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := resumeSingleMode(file); ok {
		t.Fatal("a vanished file resumed")
	}
	if _, _, ok := resumeSingleMode("相对/路径.md"); ok {
		t.Fatal("a relative path resumed")
	}
}

// 文件 ▸ 独立编辑模式 switches the window to the file's folder, remembers the
// choice, and ⌘⇧W goes back to the library on the note that was open.
func TestSingleModeSwitchesAndReturns(t *testing.T) {
	a, tt := newUITest(t)
	a.workspace.prefsPath = filepath.Join(t.TempDir(), "preferences.json")
	libraryRoot := a.lib.root
	outside := t.TempDir()
	outside, _ = filepath.EvalSymlinks(outside)
	picked := filepath.Join(outside, "外部.md")
	if err := os.WriteFile(picked, []byte("# 外部\n\n别处的笔记\n"), 0600); err != nil {
		t.Fatal(err)
	}

	lib, err := openLibrary(outside)
	if err != nil {
		t.Fatal(err)
	}
	notes, folders, err := lib.scan()
	if err != nil {
		t.Fatal(err)
	}
	// What openSingle's finish closure does once the panel returns a path.
	a.enterSingle(picked)
	a.switchLibrary(lib, notes, folders, "外部.md", "独立编辑模式 · "+lib.root)
	settleIO(t, a, tt)

	if a.lib.root != outside || !a.singleModeActive() {
		t.Fatalf("single mode did not switch: %q active=%v", a.lib.root, a.singleModeActive())
	}
	if n := a.current.Peek(); n == nil || n.path != "外部.md" {
		t.Fatalf("the picked note is not open: %+v", n)
	}
	if got := a.workspace.prefs.Peek().SingleModePath; got != picked {
		t.Fatalf("stored single path = %q", got)
	}
	if _, err := os.Stat(a.workspace.prefsPath); err != nil {
		t.Fatalf("the settings file was not written: %v", err)
	}

	// The menu follows the mode: leave it while it runs, and only then.
	file := findMenuItem(a.nativeMenu().Items(), "文件")
	leave := findMenuItem(file.Submenu, "离开独立编辑模式")
	if leave == nil || leave.Disabled || leave.Accelerator != "CmdOrCtrl+Shift+W" {
		t.Fatalf("leave item = %+v", leave)
	}

	a.closeSingle()
	settleIO(t, a, tt)
	if a.lib.root != libraryRoot || a.singleModeActive() {
		t.Fatalf("single mode did not end: %q active=%v", a.lib.root, a.singleModeActive())
	}
	if n := a.current.Peek(); n == nil || n.path != "甲.md" {
		t.Fatalf("the library note did not come back: %+v", n)
	}
	if got := a.workspace.prefs.Peek().SingleModePath; got != "" {
		t.Fatalf("the single path survived leaving: %q", got)
	}
	if !findMenuItem(findMenuItem(a.nativeMenu().Items(), "文件").Submenu, "离开独立编辑模式").Disabled {
		t.Fatal("leave stays enabled outside single mode")
	}
}

// Syncing inside single mode would push a stranger's folder to the endpoint,
// so it refuses the way the original's WebDAVSyncManager skips the run.
func TestSingleModeRefusesToSync(t *testing.T) {
	a, _ := newUITest(t)
	a.single = &singleState{path: "/tmp/单独.md", libraryRoot: a.lib.root}
	a.syncWebDAV()
	if got := a.workspace.webdavStatus.Peek(); !strings.Contains(got, "独立编辑模式下不同步") {
		t.Fatalf("sync status = %q", got)
	}
}

// The stored path is a setting: it has to survive the JSON round trip and be
// gone again once the mode ends.
func TestSingleModePathIsStoredAsASetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	p := defaultPreferences()
	p.SingleModePath = "/tmp/单独.md"
	if err := savePreferences(path, p); err != nil {
		t.Fatal(err)
	}
	saved, err := loadPreferences(path)
	if err != nil || saved.SingleModePath != "/tmp/单独.md" {
		t.Fatalf("loaded single path = %q, %v", saved.SingleModePath, err)
	}
	p.SingleModePath = ""
	if err := savePreferences(path, p); err != nil {
		t.Fatal(err)
	}
	saved, err = loadPreferences(path)
	if err != nil || saved.SingleModePath != "" {
		t.Fatalf("cleared single path = %q, %v", saved.SingleModePath, err)
	}
}
