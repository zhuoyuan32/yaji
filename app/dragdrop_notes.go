package main

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

// Dragging a note onto a folder moves it there, as the original's sidebar does
// with the Finder's own drag: the row of the list and the row of the sidebar
// both drag the note they stand for, and a folder row takes it. The trash row
// takes a note to the Trash, and a folder takes a folder.

// draggedNote is what a note row drags: the note's path in the library.
type draggedNote struct{ path string }

// draggedFolder is what a folder row drags: the folder's path in the library.
type draggedFolder struct{ path string }

// dragNoteRow makes a note row the source of the note it stands for.
func dragNoteRow(row ui.Element, note entry) ui.Element {
	return row.Drag(draggedNote{path: note.Path})
}

// dragFolderRow makes a folder row the source of the folder it stands for, and
// the target of a note or a folder dragged onto it.
func (a *notebookApp) dragFolderRow(row ui.Element, folder string) ui.Element {
	row = row.Drag(draggedFolder{path: folder})
	row = row.OnDrop(func(v draggedNote, at ui.Point) { a.dropNoteInto(v.path, folder) })
	return row.OnDrop(func(v draggedFolder, at ui.Point) { a.dropFolderInto(v.path, folder) })
}

// dropNoteInto moves a note into a folder of the library: "" is the library
// itself. The note open stays open, under its new path.
func (a *notebookApp) dropNoteInto(path, folder string) {
	if a.busy.Peek() || a.lib == nil || path == "" || path == folder {
		return
	}
	if destination := filepath.Dir(path); destination == "." {
		destination = ""
	}
	if expected := filepath.Dir(path); (expected == "." && folder == "") || expected == folder {
		return // It is already there.
	}
	if !a.flush() {
		return
	}
	lib := a.lib
	expected := ""
	if n := a.sessions[path]; n != nil {
		expected = n.revision
	}
	a.runIO(func() (func(), error) {
		next, err := lib.moveNote(path, folder, expected)
		if err != nil {
			return nil, err
		}
		notes, folders, scanErr := lib.scan()
		snap, readErr := lib.read(next)
		return a.afterRefresh(func() {
			a.resetReading()
			if n := a.sessions[path]; n != nil {
				delete(a.sessions, path)
				n.path = next
				a.sessions[next] = n
				if readErr == nil {
					selected := newSession(next, snap)
					a.sessions[next] = selected
					a.current.Set(selected)
				}
			}
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.folder.Set(folder)
			a.epoch.Update(func(v int) int { return v + 1 })
			a.status.Set("已移动笔记：" + next)
		}, scanErr), nil
	})
}

// dropFolderInto moves a folder into another folder of the library: "" is the
// library itself.
func (a *notebookApp) dropFolderInto(path, parent string) {
	if a.busy.Peek() || a.lib == nil || path == "" || path == parent {
		return
	}
	if (parent == "" && filepath.Dir(path) == ".") || filepath.Dir(path) == parent {
		return // It is already there.
	}
	if pathInFolder(parent, path) {
		return // A folder cannot be moved into itself.
	}
	if err := a.checkFolderMoveSessions(path, parent); err != nil {
		a.report(err)
		return
	}
	if !a.flush() {
		return
	}
	lib := a.lib
	identity, err := lib.folderIdentity(path)
	if err != nil {
		a.report(err)
		return
	}
	a.runIO(func() (func(), error) {
		next, err := lib.moveFolder(path, parent, identity)
		if err != nil {
			return nil, err
		}
		notes, folders, scanErr := lib.scan()
		return func() { a.commitFolderMove(path, next, notes, folders, scanErr) }, nil
	})
}

// dropNoteInTrash moves a note to the Trash, as a drop on the trash row asks.
func (a *notebookApp) dropNoteInTrash(path string) { a.trashPath(path) }

// trashPath moves the note at path to the Trash: the note need not be the one
// open, which is how a drop on the trash row and 移入废纸篓 in a note's menu
// both reach it.
func (a *notebookApp) trashPath(path string) {
	if a.busy.Peek() || a.lib == nil || path == "" {
		return
	}
	if !a.flush() {
		return
	}
	lib, revision := a.lib, ""
	if n := a.sessions[path]; n != nil {
		revision = n.revision
	} else if abs, err := lib.path(path); err == nil {
		// A note that is not open has no session to take the digest from: it is
		// read here, so the Trash moves the note it was shown.
		if b, err := os.ReadFile(abs); err == nil {
			revision = digest(b)
		}
	}
	a.runIO(func() (func(), error) {
		id, err := lib.trash(path, revision)
		if err != nil {
			return nil, err
		}
		notes, folders, scanErr := lib.scan()
		return a.afterRefresh(func() {
			a.resetReading()
			delete(a.sessions, path)
			if cur := a.current.Peek(); cur != nil && cur.path == path {
				a.current.Set(nil)
			}
			a.lastTrash = id
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.epoch.Update(func(v int) int { return v + 1 })
			a.status.Set("已移入废纸篓 · 可点击恢复最近删除")
		}, scanErr), nil
	})
}
