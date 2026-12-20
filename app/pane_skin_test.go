package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The pane's own window must rebuild its layout when the skin changes while it
// is open: the frosted pane keeps its card five points in from the backdrop,
// while the paper pane fills the panel whole. The view runs once per window, so
// a plain if over the skin would leave the frosted card hanging in the paper
// skin with the dark ring of the window showing round it.
func TestPaneWindowFollowsTheSkin(t *testing.T) {
	a, _ := newUITest(t)
	a.workspace.skin.Set("磨砂")
	tt := ui.NewTester(a.aiChatWindowView, 343, 910)

	wantPanel := ui.Rect{X: aiPaneInsetLeft, Y: aiPaneFrame, W: 343 - aiPaneInsetLeft - aiPaneFrame, H: 910 - 2*aiPaneFrame}
	card, ok := tt.Find("AI 问答面板")
	if !ok {
		t.Fatal("no pane panel in the frosted skin")
	}
	if want := (ui.Rect{X: wantPanel.X + frostedCardInset, Y: wantPanel.Y + frostedCardInset, W: wantPanel.W - 2*frostedCardInset, H: wantPanel.H - 2*frostedCardInset}); card != want {
		t.Fatalf("frosted pane card = %+v, want %+v", card, want)
	}

	a.workspace.skin.Set("纸色")
	tt.Frame()
	card, ok = tt.Find("AI 问答面板")
	if !ok {
		t.Fatal("no pane panel in the paper skin")
	}
	if card != wantPanel {
		t.Fatalf("paper pane panel = %+v, want it to fill the panel %+v", card, wantPanel)
	}

	a.workspace.skin.Set("磨砂")
	tt.Frame()
	card, ok = tt.Find("AI 问答面板")
	if !ok {
		t.Fatal("no pane panel after switching back to the frosted skin")
	}
	if want := (ui.Rect{X: wantPanel.X + frostedCardInset, Y: wantPanel.Y + frostedCardInset, W: wantPanel.W - 2*frostedCardInset, H: wantPanel.H - 2*frostedCardInset}); card != want {
		t.Fatalf("frosted pane card after switching back = %+v, want %+v", card, want)
	}
}
