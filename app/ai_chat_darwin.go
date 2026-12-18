//go:build darwin

package main

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// The pane's window is an AppKit child window of the note window while it
// shows, so the window server moves the two together: a drag carries the pane
// with the note window on the same frame. AppKit learns where a window the
// window server is moving is only about ten times a second, so a pane placed by
// the move callbacks (`OnMove`) trails behind a drag and catches up when it
// ends.
//
// windowAbove is NSWindowAbove: a child is ordered above its parent.
const windowAbove = 1

// attachPaneToNoteWindow makes pane an AppKit child window of note.
func attachPaneToNoteWindow(note, pane *mygo.Window) bool {
	if note == nil || pane == nil || note.IsDestroyed() || pane.IsDestroyed() {
		return false
	}
	parent, child := note.NativeHandle(), pane.NativeHandle()
	if parent == 0 || child == 0 {
		return false
	}
	objc.Send[objc.ID](objc.ID(parent), objc.RegisterName("addChildWindow:ordered:"),
		objc.ID(child), uintptr(windowAbove))
	return true
}

// detachPaneFromNoteWindow takes the pane out of the note window's children.
func detachPaneFromNoteWindow(note, pane *mygo.Window) {
	if note == nil || pane == nil || note.IsDestroyed() || pane.IsDestroyed() {
		return
	}
	parent, child := note.NativeHandle(), pane.NativeHandle()
	if parent == 0 || child == 0 {
		return
	}
	objc.Send[objc.ID](objc.ID(parent), objc.RegisterName("removeChildWindow:"), objc.ID(child))
}

// paneMovesWithNoteWindow says that the window server moves the pane with the
// note window by itself.
const paneMovesWithNoteWindow = true
