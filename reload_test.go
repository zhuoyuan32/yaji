package main

import (
	"strings"
	"testing"
)

// Reload must observe changes another program made to the file on disk; a
// cached session would silently keep showing stale content.
func TestReloadCurrentNoteRereadsDisk(t *testing.T) {
	a, tt := newUITest(t)
	if !strings.Contains(a.current.Peek().body(), "初始内容") {
		t.Fatalf("unexpected initial body %q", a.current.Peek().body())
	}
	put(t, a.lib, "甲.md", "# 甲\n\n磁盘新内容\n")
	a.reloadCurrentNote()
	settleIO(t, a, tt)
	n := a.current.Peek()
	if n == nil {
		t.Fatal("reload dropped the current note")
	}
	if !strings.Contains(n.body(), "磁盘新内容") {
		t.Fatalf("reload kept stale content %q", n.body())
	}
	if n.dirty {
		t.Fatal("reloaded session must not be dirty")
	}
}

// With no note open, reload falls back to rescanning the library so newly
// created notes appear without reopening the library.
func TestReloadWithoutCurrentNoteRescansLibrary(t *testing.T) {
	a, tt := newUITest(t)
	a.current.Set(nil)
	put(t, a.lib, "新笔记.md", "# 新\n")
	a.reloadCurrentNote()
	settleIO(t, a, tt)
	for _, n := range a.notes.Peek() {
		if n.Path == "新笔记.md" {
			return
		}
	}
	t.Fatalf("reload did not rescan the library: %+v", a.notes.Peek())
}

// Trash lives in the note menu only; the original macOS app binds no key
// equivalent to it, and Cmd+Backspace belongs to text editing (delete to line
// start).
func TestTrashMenuItemKeepsNoShortcut(t *testing.T) {
	a, tt := newUITest(t)
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	file := findMenuItem((&notebookApp{}).nativeMenu().Items(), "文件")
	if file == nil {
		t.Fatal("missing 文件 menu")
	}
	item := findMenuItem(file.Submenu, "移入废纸篓")
	if item == nil {
		t.Fatal("missing 移入废纸篓 item")
	}
	if item.Accelerator != "" {
		t.Fatalf("移入废纸篓 accelerator = %q, want none", item.Accelerator)
	}
	_ = tt
}
