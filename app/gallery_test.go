package main

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// enterFolder clicks a folder card and waits for it to land: the card drops its
// mouth and lifts its papers for folderOpenMotion before the folder takes the
// wall, so the click alone does not change the folder at once.
func enterFolder(t *testing.T, a *notebookApp, tt *ui.Tester, label string) {
	t.Helper()
	before := a.folder.Peek()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for a.folder.Peek() == before {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not open the folder", label)
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	settleIO(t, a, tt)
}

func TestGalleryNavigationRestoreAndBounds(t *testing.T) {
	a, tt := newUITest(t)
	a.browse("*")
	settleIO(t, a, tt)
	for _, size := range [][2]float32{{960, 640}, {1200, 800}} {
		tt.Resize(size[0], size[1])
		for _, label := range []string{"打开目录：工作", "打开目录：@trash", "打开笔记：甲.md"} {
			r, ok := tt.Find(label)
			if !ok || r.W < cardMinimum || r.X+r.W > size[0] {
				t.Fatalf("%s at %v: %+v", label, size, r)
			}
		}
	}
	enterFolder(t, a, tt, "打开目录：工作")
	if a.folder.Peek() != "工作" {
		t.Fatal("folder not entered")
	}
	if _, ok := tt.Find("打开笔记：甲.md"); ok {
		t.Fatal("wrong folder contents")
	}
	if err := tt.Click("打开笔记：工作/乙.md"); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	a.trash()
	settleIO(t, a, tt)
	if len(a.trashItems.Peek()) != 1 {
		t.Fatal("missing trash item")
	}
	a.browse("@trash")
	settleIO(t, a, tt)
	id := a.trashItems.Peek()[0].ID
	if err := tt.Click("恢复笔记：" + id); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	if len(a.trashItems.Peek()) != 0 {
		t.Fatal("stale trash list")
	}
	if _, err := os.Stat(a.lib.root + "/工作/乙.md"); err != nil {
		t.Fatal(err)
	}
}

func TestSidebarFolderTreeAndInlineNoteNavigation(t *testing.T) {
	a, tt := newUITest(t)
	if _, ok := tt.Find("全部笔记"); !ok {
		t.Fatal("all-notes row missing")
	}
	// With the note list shown the sidebar carries folders alone; hiding the
	// list is what hangs the notes under them, as the original does.
	if _, ok := tt.Find("打开笔记：工作/乙.md"); ok {
		t.Fatal("sidebar listed notes while the note list was shown")
	}
	p := a.workspace.prefs.Peek()
	p.NoteList = false
	a.workspace.prefs.Set(p)
	tt.Frame()
	if _, ok := tt.Find("打开笔记：工作/乙.md"); !ok {
		t.Fatal("hiding the note list did not show the note under its folder")
	}
	if err := tt.Click("收起：工作"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("打开笔记：工作/乙.md"); ok {
		t.Fatal("collapsed folder kept showing its note")
	}
	if err := tt.Click("展开：工作"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("打开笔记：工作/乙.md"); !ok {
		t.Fatal("expanded folder did not restore its note")
	}
	if err := tt.Click("打开笔记：工作/乙.md"); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	if n := a.current.Peek(); n == nil || n.path != "工作/乙.md" {
		t.Fatal("sidebar document did not open", n)
	}
}

func TestPreviewAndFolderCounts(t *testing.T) {
	lines := previewLines("---\ntitle: secret\n---\n# 标题\n\n**中文** 😀\n> 内容\n", "标题")
	if len(lines) != 2 || lines[0] != "中文 😀" {
		t.Fatal(lines)
	}
	notes := []entry{{Path: "工作/甲.md", Folder: "工作", Title: "甲"}, {Path: "工作/项目/乙.md", Folder: "工作/项目", Title: "乙"}}
	items := buildGallery(notes, []string{"", "工作", "工作/项目"}, "*", "", nil)
	if len(items) != 4 || !items[0].Folder || items[0].Count != 2 {
		t.Fatal(items)
	}
}

// The card wall is as wide as what is left of the window: the dividers as they
// are dragged, not the widths they started at — a wider sidebar or note list
// otherwise left the last column of cards past the wall's edge.
func TestTheCardWallFitsWhatTheWindowLeaves(t *testing.T) {
	a, _ := newUITest(t)
	window := float32(1600)
	room := a.galleryRoomWidth(window)
	want := window - 2*cardInset - a.sidebarW.Peek() - a.noteListW.Peek()
	if room != want {
		t.Fatalf("room = %v, want %v", room, want)
	}
	// A sidebar dragged wider leaves less room.
	a.sidebarW.Set(260)
	if got := a.galleryRoomWidth(window); got != want-122 {
		t.Fatalf("a wider sidebar left %v, want %v", got, want-122)
	}
	// The AI pane covers the right edge: the wall ends before it.
	a.sidebarW.Set(sidebarWidth)
	a.aiChatOpen.Set(true)
	if got := a.galleryRoomWidth(window); got != want-aiChatWidth {
		t.Fatalf("with the AI pane open the wall has %v, want %v", got, want-aiChatWidth)
	}
}
