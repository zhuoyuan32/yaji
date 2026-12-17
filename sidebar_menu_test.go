package main

import (
	"strings"
	"testing"
)

// A right-click in the sidebar offers what the original's Folder submenu offers:
// a new folder, a rename, the folder in the Finder and in the terminal. Before
// 0.10.19 nothing there answered a right-click at all.
func TestTheSidebarOffersAMenuOnEachRow(t *testing.T) {
	a, _ := newUITest(t)
	titles := func(items []sidebarItem) []string {
		var out []string
		for _, item := range items {
			out = append(out, item.title)
		}
		return out
	}
	folder := titles(a.folderMenuItems("工作"))
	want := []string{"新建文件夹", "重命名文件夹", "移动文件夹…", "移入废纸篓…", "在文件管理器中显示", "在终端中打开"}
	if strings.Join(folder, "|") != strings.Join(want, "|") {
		t.Fatalf("a folder's menu is %v, want %v", folder, want)
	}
	// 全部 is the library itself: no rename, and a reload of the whole library.
	all := titles(a.folderMenuItems("*"))
	for _, title := range all {
		if title == "重命名文件夹" {
			t.Fatalf("the library row offers a rename: %v", all)
		}
	}
	if !sidebarMenuHas(all, "刷新笔记库") {
		t.Fatalf("the library row does not offer a reload: %v", all)
	}
	// The trash row restores what was deleted last, and only when there is one.
	trash := a.trashMenuItems()
	if len(trash) == 0 || trash[0].title != "恢复最近删除" {
		t.Fatalf("the trash menu is %v", titles(trash))
	}
	if trash[0].enabled {
		t.Fatal("the trash menu offers a restore with nothing in the trash")
	}
	a.lastTrash = "an-id"
	if !a.trashMenuItems()[0].enabled {
		t.Fatal("the trash menu does not offer a restore after a deletion")
	}
	// A folder row acts on its own folder, not on the one selected: renaming
	// from the menu sets the folder first.
	var rename func()
	for _, item := range a.folderMenuItems("工作") {
		if item.title == "重命名文件夹" {
			rename = item.run
		}
	}
	if rename == nil {
		t.Fatal("no rename in the folder's menu")
	}
	rename()
	if got := a.folder.Peek(); got != "工作" {
		t.Fatalf("the rename acts on %q, not on the folder of the row", got)
	}
	if !a.workspace.folderOpen.Peek() {
		t.Fatal("the rename did not open its dialog")
	}
}

func sidebarMenuHas(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// A right-click on a note offers what the original's File menu offers the note
// it has selected — and not only 打开 and 妙言 PPT, which was all a note's menu
// had when a sidebar row was right-clicked.
func TestANotesMenuOffersTheFileMenusItems(t *testing.T) {
	a, _ := newUITest(t)
	note := entry{Path: "工作/乙.md", Title: "乙"}
	var titles []string
	for _, item := range a.noteRowItems(note) {
		titles = append(titles, item.title)
	}
	want := []string{
		"打开", "妙言 PPT", "重命名", "另存副本", "移动笔记…", "复制笔记到…",
		"笔记历史…", "重新载入当前笔记", "固定笔记", "在文件管理器中显示",
		"导出 Markdown…", "导出纯文本…", "移入废纸篓",
	}
	if strings.Join(titles, "|") != strings.Join(want, "|") {
		t.Fatalf("a note's menu is %v, want %v", titles, want)
	}
	// A pinned note offers to unpin.
	pinned := a.noteRowItems(entry{Path: "工作/乙.md", Title: "乙", Pinned: true})
	if !sidebarMenuHas(func() []string {
		var out []string
		for _, item := range pinned {
			out = append(out, item.title)
		}
		return out
	}(), "取消固定笔记") {
		t.Fatal("a pinned note does not offer to unpin")
	}
}
