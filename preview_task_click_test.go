package main

import (
	"strings"
	"testing"
)

// Clicking a task's box in the reading view is what writes the note: the box is
// a control, and Options.OnTask carries the block's line to the note's line.
func TestReadingViewCheckBoxWritesTheNote(t *testing.T) {
	a, tt := newUITest(t)
	body := "# 任务\n\n- [ ] 在预览里勾选我\n- [x] 已经勾好的\n"
	put(t, a.lib, "交互.md", body)
	a.open("交互.md")
	settleIO(t, a, tt)
	a.workspace.previewOnly.Set(true)
	tt.Frame()
	tt.Frame()
	box, ok := tt.Find("在预览里勾选我")
	if !ok {
		t.Fatal("the task line is not laid out")
	}
	// The box sits at the start of the item's line; a press on it is the write.
	tt.ClickAt(box.Center())
	tt.Frame()
	a.flush()
	settleIO(t, a, tt)

	got := read(t, a.lib, "交互.md").Body
	if !strings.Contains(got, "- [x] 在预览里勾选我") {
		t.Fatalf("the box did not write the note: %q", got)
	}
	if !strings.Contains(got, "- [x] 已经勾好的") {
		t.Fatalf("the other task changed: %q", got)
	}
}
