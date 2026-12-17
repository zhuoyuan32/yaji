package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Dragging a note onto a folder moves it there, as the Finder's own drag does in
// the original's sidebar.
func TestANoteDroppedOnAFolderMovesThere(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "工作/乙.md", "# 乙\n\n内容\n")
	notes, folders, err := a.lib.scan()
	if err != nil {
		t.Fatal(err)
	}
	a.notes.Set(notes)
	a.folders.Set(folders)
	a.open("甲.md")
	settleIO(t, a, tt)

	a.dropNoteInto("甲.md", "工作")
	settleIO(t, a, tt)
	tt.Frame()

	if _, err := os.Stat(filepath.Join(a.lib.root, "甲.md")); !os.IsNotExist(err) {
		t.Fatalf("the note is still at the top: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(a.lib.root, "工作", "甲.md"))
	if err != nil {
		t.Fatalf("the note did not arrive: %v", err)
	}
	if string(body) != "# 甲\n\n初始内容\n" {
		t.Fatalf("the note's body changed: %q", body)
	}
	// The open note stays open, under its new path.
	n := a.current.Peek()
	if n == nil || n.path != "工作/甲.md" {
		t.Fatalf("the open note is %v, want 工作/甲.md", n)
	}
	// A drop where it already is does nothing.
	a.dropNoteInto("工作/甲.md", "工作")
	settleIO(t, a, tt)
	if _, err := os.Stat(filepath.Join(a.lib.root, "工作", "甲.md")); err != nil {
		t.Fatalf("a drop on the same folder lost the note: %v", err)
	}
}

// A folder dropped on another moves into it, and a folder cannot be dropped into
// itself.
func TestAFolderDroppedOnAnotherMovesThere(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "工作/乙.md", "# 乙\n")
	put(t, a.lib, "归档/丙.md", "# 丙\n")
	notes, folders, err := a.lib.scan()
	if err != nil {
		t.Fatal(err)
	}
	a.notes.Set(notes)
	a.folders.Set(folders)
	tt.Frame()

	a.dropFolderInto("归档", "工作")
	settleIO(t, a, tt)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(a.lib.root, "工作", "归档", "丙.md")); err != nil {
		t.Fatalf("the folder did not move: %v", err)
	}
	// Into itself: no change.
	a.dropFolderInto("工作", "工作/归档")
	settleIO(t, a, tt)
	if _, err := os.Stat(filepath.Join(a.lib.root, "工作", "归档", "丙.md")); err != nil {
		t.Fatalf("a drop into itself moved the folder: %v", err)
	}
}

var _ = draggedNote{}
var _ = draggedFolder{}

// A note dropped on the trash row goes to the Trash, without being opened first.
func TestANoteDroppedOnTheTrashIsDeleted(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "工作/乙.md", "# 乙\n")
	notes, folders, err := a.lib.scan()
	if err != nil {
		t.Fatal(err)
	}
	a.notes.Set(notes)
	a.folders.Set(folders)
	tt.Frame()

	a.dropNoteInTrash("工作/乙.md")
	settleIO(t, a, tt)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(a.lib.root, "工作", "乙.md")); !os.IsNotExist(err) {
		t.Fatalf("the note is still there: %v", err)
	}
	if a.lastTrash == "" {
		t.Fatal("the Trash has nothing to restore")
	}
	// It can be restored, as 恢复最近删除 does.
	a.restore()
	settleIO(t, a, tt)
	if _, err := os.Stat(filepath.Join(a.lib.root, "工作", "乙.md")); err != nil {
		t.Fatalf("the note did not come back: %v", err)
	}
}

// A note's menu acts on the note the row stands for: 移入废纸篓 trashes that
// note even when another one is open, and the actions that need the note on
// screen open it first and then run.
func TestANotesMenuActsOnItsOwnNote(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "工作/乙.md", "# 乙\n")
	notes, folders, err := a.lib.scan()
	if err != nil {
		t.Fatal(err)
	}
	a.notes.Set(notes)
	a.folders.Set(folders)
	tt.Frame()
	if n := a.current.Peek(); n == nil || n.path != "甲.md" {
		t.Fatalf("the note open is %v, want 甲.md", n)
	}
	// 移入废纸篓 on 工作/乙.md leaves the open note alone.
	a.trashPath("工作/乙.md")
	settleIO(t, a, tt)
	if _, err := os.Stat(filepath.Join(a.lib.root, "工作", "乙.md")); !os.IsNotExist(err) {
		t.Fatalf("the note was not trashed: %v", err)
	}
	if n := a.current.Peek(); n == nil || n.path != "甲.md" {
		t.Fatalf("trashing 乙 moved the open note: %v", n)
	}
	// An action on a note that is not open opens it first, then runs on it.
	put(t, a.lib, "工作/丙.md", "# 丙\n")
	notes, folders, _ = a.lib.scan()
	a.notes.Set(notes)
	a.folders.Set(folders)
	ran := false
	a.withNote("工作/丙.md", func() {
		ran = true
		if n := a.current.Peek(); n == nil || n.path != "工作/丙.md" {
			t.Errorf("the action ran on %v, want 工作/丙.md", n)
		}
		a.trashPath("工作/丙.md")
	})
	settleIO(t, a, tt)
	if !ran {
		t.Fatal("the action of a note that was not open never ran")
	}
	if _, err := os.Stat(filepath.Join(a.lib.root, "工作", "丙.md")); !os.IsNotExist(err) {
		t.Fatalf("the action did not reach the note: %v", err)
	}
}
