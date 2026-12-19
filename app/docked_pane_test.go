package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// On Windows and Linux the pane is a column of the note window (aiPaneDocked):
// no window of its own, so nothing of it can stand apart from the note, and its
// card fills the window's right side.
func TestDockedPaneIsAColumnOfTheNoteWindow(t *testing.T) {
	old := aiPaneDocked
	aiPaneDocked = true
	defer func() { aiPaneDocked = old }()
	a, tt := newUITest(t)
	a.workspace.skin.Set("磨砂")
	a.aiChatOpen.Set(true)
	tt.Frame()
	if a.aiWin != nil {
		t.Fatal("the docked pane made a window of its own")
	}
	pane, ok := tt.Find("AI 问答面板")
	if !ok {
		t.Fatal("no AI pane column in the note window")
	}
	if got := pane.X + pane.W; got != 1200 {
		t.Fatalf("the pane column ends at %.1f, not at the window's right edge 1200", got)
	}
	// The panel's 360pt card, five points in from the window on both sides.
	if want := float32(aiChatWidth + 2*frostedCardInset); pane.W != want {
		t.Fatalf("the pane column is %.1f wide, want %.0f", pane.W, want)
	}
	// With the pane closed the column is gone.
	a.aiChatOpen.Set(false)
	tt.Frame()
	if _, ok := tt.Find("AI 问答面板"); ok {
		t.Fatal("the pane column stays after the pane closed")
	}
}

// The divider on the pane column's left gives the pane width and takes it from
// the note, down to the note's own minimum and no further than the pane's
// limits.
func TestDockedPaneDividerDrags(t *testing.T) {
	old := aiPaneDocked
	aiPaneDocked = true
	defer func() { aiPaneDocked = old }()
	a, tt := newUITest(t)
	a.workspace.skin.Set("磨砂")
	a.aiChatOpen.Set(true)
	a.aiPaneWidth = 300
	tt.Frame()
	a.aiPaneColumnPointer(ui.PointerEvent{Kind: ui.PointerPress, Window: ui.Point{X: 900}})
	a.aiPaneColumnPointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 850}})
	if got := a.aiPanePanelWidth(); got != 350 {
		t.Fatalf("after dragging the divider 50pt left the pane is %d wide, want 350", got)
	}
	tt.Frame()
	pane, ok := tt.Find("AI 问答面板")
	if !ok {
		t.Fatal("no pane column after the drag")
	}
	if pane.W != 360 { // 350 + the card's 5pt insets on both sides
		t.Fatalf("after the drag the pane column is %.1f wide, want 360", pane.W)
	}
	// Wide open the pane stops at its own maximum.
	a.aiPaneColumnPointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 0}})
	if got := a.aiPanePanelWidth(); got != aiChatMaxWidth {
		t.Fatalf("dragged wide open the pane is %d wide, want %d", got, aiChatMaxWidth)
	}
	a.aiPaneColumnPointer(ui.PointerEvent{Kind: ui.PointerRelease})
	if a.aiPaneColumnPress.active {
		t.Fatal("the drag stayed active after its release")
	}
}

// Where the app draws the window's own buttons (appDrawsWindowButtons), they
// stand at the window's top left as macOS's traffic lights do, and nothing of
// the sidebar's top band covers them.
func TestWindowButtonsStandAtTheTopLeft(t *testing.T) {
	old := appDrawsWindowButtons
	appDrawsWindowButtons = true
	defer func() { appDrawsWindowButtons = old }()
	_, tt := newUITest(t)
	tt.Frame()
	prev := float32(-1)
	for _, name := range []string{"关闭窗口", "最小化窗口", "最大化窗口"} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no %s button in the window", name)
		}
		if r.X < 8 || r.X+r.W > trafficLightsRoom {
			t.Fatalf("%s stands at x=%.1f-%.1f, outside the traffic lights' room (0-%.0f)", name, r.X, r.X+r.W, float64(trafficLightsRoom))
		}
		if r.Y > 30 {
			t.Fatalf("%s stands at y=%.1f, below the top band", name, r.Y)
		}
		if r.X <= prev {
			t.Fatalf("%s at x=%.1f is not left to right after the button before it", name, r.X)
		}
		prev = r.X
	}
	// The band's buttons keep clear of them.
	if newNote, ok := tt.Find("新建笔记"); ok && newNote.X < trafficLightsRoom {
		t.Fatalf("新建笔记 at x=%.1f sits under the window buttons", newNote.X)
	}
}
