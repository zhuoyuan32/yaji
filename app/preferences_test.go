package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreferencesApplyPersistCancelAndListNavigation(t *testing.T) {
	a, tt := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	a.openSettings()
	tt.Frame()
	a.workspace.fontSize.Set(21)
	a.workspace.lineHeight.Set(1.9)
	a.workspace.noteList.Set(true)
	if err := tt.Click("应用设置"); err != nil {
		t.Fatal(err)
	}
	saved, err := loadPreferences(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.FontSize != 21 || saved.LineHeight != 1.9 || !saved.NoteList {
		t.Fatal(saved)
	}
	if _, ok := tt.Find("笔记列表"); !ok {
		t.Fatal("list missing")
	}
	if err := tt.Click("列表笔记：工作/乙.md"); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	if a.current.Peek().path != "工作/乙.md" {
		t.Fatal("list did not switch note")
	}
	a.openSettings()
	tt.Frame()
	a.workspace.fontSize.Set(30)
	if err := tt.Click("取消设置"); err != nil {
		t.Fatal(err)
	}
	if a.workspace.prefs.Peek().FontSize != 21 {
		t.Fatal("cancel applied changes")
	}
	tt.Resize(960, 640)
	a.toggleSplit()
	tt.Frame()
	for _, label := range []string{"编辑区头部", "笔记正文", "笔记预览"} {
		r, ok := tt.Find(label)
		if !ok || r.W <= 0 || r.X+r.W > 960.1 {
			t.Fatalf("bounds %s %+v", label, r)
		}
	}
}

func TestInvalidPreferencesPreserveExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	p := defaultPreferences()
	if err := savePreferences(path, p); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	p.FontSize = 1000
	if savePreferences(path, p) == nil {
		t.Fatal("invalid settings accepted")
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(before) {
		t.Fatal("invalid settings replaced file")
	}
	if err := os.WriteFile(path, []byte(`{"fontSize":-1}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := loadPreferences(path)
	if err == nil || !samePreferences(got, defaultPreferences()) {
		t.Fatal(got, err)
	}
}

func TestFolderDialogRenamePreservesSavedNotes(t *testing.T) {
	a, tt := newUITest(t)
	a.browse("工作")
	settleIO(t, a, tt)
	a.open("工作/乙.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	n.doc.InsertText("重命名前编辑")
	a.edited(n)
	a.showFolderDialog("rename")
	tt.Frame()
	a.workspace.folderName.Set("项目")
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	if a.current.Peek() != nil || a.folder.Peek() != "项目" {
		t.Fatal("stale folder selection")
	}
	if !strings.Contains(read(t, a.lib, "项目/乙.md").Body, "重命名前编辑") {
		t.Fatal("edit lost during folder rename")
	}
	a.open("项目/乙.md")
	settleIO(t, a, tt)
	if a.current.Peek().path != "项目/乙.md" {
		t.Fatal("renamed note not available")
	}
	// A folder that vanished from under the dialog is reported, not ignored;
	// a real folder goes to the Trash, which the darwin folder trash test covers.
	if err := os.RemoveAll(filepath.Join(a.lib.root, "项目")); err != nil {
		t.Fatal(err)
	}
	a.showFolderDialog("remove")
	tt.Frame()
	a.submitFolder()
	settleIO(t, a, tt)
	if !a.workspace.folderOpen.Peek() {
		t.Fatal("removal of a vanished folder was accepted")
	}
	if !strings.Contains(a.status.Peek(), "操作失败") {
		t.Fatal(a.status.Peek())
	}
}

// 0.8.1's own defaults were not a user's choice: they must move to the
// original's system face, 16pt, 1.3 and a shown note list, keeping the library.
func TestOldDefaultsMigrateToOriginalDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	old := `{"font":"TsangerJinKai02","fontSize":17,"lineHeight":1.7,"noteList":false,"lastLibrary":"/tmp/lib"}`
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := loadPreferences(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Font != "" || p.FontSize != 16 || p.LineHeight != 1.3 || !p.NoteList || p.LastLibrary != "/tmp/lib" {
		t.Fatalf("migration produced %+v", p)
	}
	saved, err := loadPreferences(path)
	if err != nil || saved.FontSize != 16 || !saved.NoteList || saved.LastLibrary != "/tmp/lib" {
		t.Fatalf("migration not persisted: %+v %v", saved, err)
	}
	// A user's own choice of face and size is left alone.
	custom := `{"font":"Songti SC","fontSize":19,"lineHeight":1.6,"noteList":true}`
	if err := os.WriteFile(path, []byte(custom), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = loadPreferences(path)
	if err != nil || p.Font != "Songti SC" || p.FontSize != 19 || p.LineHeight != 1.6 {
		t.Fatalf("custom preferences changed: %+v %v", p, err)
	}
}

// The preview and the interface keep their own faces, as the original's 字体
// page sets them; an empty face means the system font, and the preview falls
// back to the editor's when unspecified.
func TestPreviewAndInterfaceFontsApply(t *testing.T) {
	p := defaultPreferences()
	if previewFontOf(p) != p.Font || previewSizeOf(p) != float32(p.FontSize) {
		t.Fatalf("preview defaults do not follow the editor: %q %v", previewFontOf(p), previewSizeOf(p))
	}
	p.PreviewFont, p.PreviewSize = "Songti SC", 19
	if previewFontOf(p) != "Songti SC" || previewSizeOf(p) != 19 {
		t.Fatalf("preview font not used: %q %v", previewFontOf(p), previewSizeOf(p))
	}
	if windowFontOf(preferences{}) != "" {
		t.Fatal("interface font must default to the system face")
	}
	p.WindowFont = "Heiti SC"
	if windowFontOf(p) != "Heiti SC" {
		t.Fatalf("interface font = %q", windowFontOf(p))
	}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	p.PreviewSize = 60
	if err := p.validate(); err == nil {
		t.Fatal("out-of-range preview size accepted")
	}
}
