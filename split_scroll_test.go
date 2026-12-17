package main

import (
	"strconv"
	"testing"
)

// 分栏's two sides stand at the same place in the note: the editor's offset and
// the reading view's fraction are the same place, and each side leads when the
// reader drags it.
func TestTheSplitSidesFollowEachOther(t *testing.T) {
	a, tt := newUITest(t)
	// A note long enough for both sides to scroll.
	body := "# 长文\n\n"
	for i := 0; i < 60; i++ {
		body += "第 " + strconv.Itoa(i) + " 段：王子服游学期间，偶遇一位绝色佳人。\n\n"
	}
	put(t, a.lib, "长文.md", body)
	a.open("长文.md")
	settleIO(t, a, tt)
	tt.Frame()
	n := a.current.Peek()
	if n == nil || n.doc == nil {
		t.Fatal("the note did not open")
	}
	if _, _, _, ok := n.doc.ScrollY(); !ok {
		t.Skip("the editor has not laid the note out in this test harness")
	}
	a.splitMode.Set(true)
	a.splitScrollFromPage(n, 0.5)
	if a.splitPageFrac != 0.5 {
		t.Fatalf("the page's place is %v, not 0.5", a.splitPageFrac)
	}
	y, content, view, _ := n.doc.ScrollY()
	if y <= 0 {
		t.Fatalf("the editor stayed at %v after the page scrolled to the middle of %v", y, content-view)
	}
}

// The side the sync set is level already: it must not be read as a scroll of its
// own, or 分栏 would drag the other side back to it — a reading view dragged by
// hand was pinned to the top by an editor standing at the top.
func TestASideTheSyncSetDoesNotLeadAgain(t *testing.T) {
	a, tt := newUITest(t)
	body := "# 长文\n\n"
	for i := 0; i < 60; i++ {
		body += "第 " + strconv.Itoa(i) + " 段：王子服游学期间，偶遇一位绝色佳人。\n\n"
	}
	put(t, a.lib, "长文.md", body)
	a.open("长文.md")
	settleIO(t, a, tt)
	tt.Frame()
	n := a.current.Peek()
	if n == nil || n.doc == nil {
		t.Fatal("the note did not open")
	}
	if _, _, _, ok := n.doc.ScrollY(); !ok {
		t.Skip("the editor has not laid the note out in this test harness")
	}
	a.splitMode.Set(true)
	a.splitScrollFromPage(n, 0.4)
	if !a.splitSeen {
		t.Fatal("the editor was not marked as seen where the page put it")
	}
	// The editor stands where the page left it: another look is no scroll.
	y, content, view, _ := n.doc.ScrollY()
	a.splitScrollFromEditor(n)
	if a.splitPageFrac != 0.4 {
		t.Fatalf("the page's place became %v after looking at an editor standing at %v of %v", a.splitPageFrac, y, content-view)
	}
}
