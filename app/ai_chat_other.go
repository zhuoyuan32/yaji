//go:build !darwin

package main

import "github.com/egoist/mygo"

// The window system keeps no child windows here: the pane is placed by the note
// window's move and resize callbacks (see placeAIChatWindow).
func attachPaneToNoteWindow(note, pane *mygo.Window) bool { return false }

func detachPaneFromNoteWindow(note, pane *mygo.Window) {}

const paneMovesWithNoteWindow = false
