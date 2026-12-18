package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Where the window draws its own caption buttons at the top right (Windows and
// Linux), the editor header's buttons keep clear of them: the header pads its
// right side by the room the window reports.
func TestHeaderButtonsKeepClearOfCaptionButtons(t *testing.T) {
	_, tt := newUITest(t)
	tt.SetTitleBar(ui.TitleBar{Height: 32, Right: 138, Bottom: 32})
	tt.Frame()
	r, ok := tt.Find("标题栏按钮")
	if !ok {
		t.Fatal("no header buttons")
	}
	const win float32 = 1200
	if r.X+r.W > win-138 {
		t.Fatalf("header buttons end at x=%.1f, under the caption buttons (they start at %.0f)", r.X+r.W, win-138)
	}
	// Without any reported room (macOS: the traffic lights are at the left)
	// the buttons reach the header's own right padding.
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	r2, ok := tt.Find("标题栏按钮")
	if !ok {
		t.Fatal("no header buttons without a title bar")
	}
	if r2.X+r2.W <= r.X+r.W {
		t.Fatalf("without caption buttons the header buttons should end further right: %.1f vs %.1f", r2.X+r2.W, r.X+r.W)
	}
}

// The sidebar's brand lockup opens the settings: Windows and Linux draw no app
// menu bar to hang 设置… on.
func TestBrandLockupOpensSettings(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	if a.workspace.settings.Peek() {
		t.Fatal("settings open before any press")
	}
	if err := tt.Click(tr("打开设置")); err != nil {
		t.Fatalf("press the brand lockup: %v", err)
	}
	tt.Frame()
	if !a.workspace.settings.Peek() {
		t.Fatal("a press on the brand lockup did not open the settings")
	}
}
