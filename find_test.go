package main

import (
	"strings"
	"testing"
)

// The find bar follows the original's: ⌘F opens it, Enter and ⌘G find the next
// match and select it, Shift finds the previous, and it wraps.
func TestFindBarSelectsNextAndPreviousMatch(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	// Three matches of 甲: the heading's plus two typed at the end.
	n.doc.SetSelection(n.doc.Text().Len(), n.doc.Text().Len())
	n.doc.InsertText("甲甲")
	n.doc.SetSelection(0, 0)
	tt.Frame()
	a.openFind()
	tt.Frame()
	if _, ok := tt.Find("查找栏"); !ok {
		t.Fatal("find bar did not open")
	}
	a.findQuery.Set("甲")
	a.findNext(true)
	tt.Frame()
	anchor, caret := n.doc.Selection()
	text := n.doc.Text().PlainText()
	runes := []rune(text)
	if anchor == caret || anchor < 0 || caret > len(runes) || !strings.EqualFold(string(runes[anchor:caret]), "甲") {
		t.Fatalf("first match selection = %d..%d of %q", anchor, caret, text)
	}
	first := anchor
	a.findNext(true)
	tt.Frame()
	anchor2, caret2 := n.doc.Selection()
	if anchor2 == first || anchor2 == caret2 {
		t.Fatalf("next did not move: %d -> %d", first, anchor2)
	}
	a.findNext(false)
	tt.Frame()
	anchor3, _ := n.doc.Selection()
	if anchor3 != first {
		t.Fatalf("previous did not come back: %d != %d", anchor3, first)
	}
	if got := a.findCount.Peek(); got != "1/3" && got != "2/3" && got != "3/3" {
		t.Fatalf("count = %q", got)
	}
	a.closeFind()
	tt.Frame()
	if _, ok := tt.Find("查找栏"); ok {
		t.Fatal("find bar stayed open")
	}
}

// ⌘F needs an editor: the gallery and the empty state have nothing to search.
func TestFindBarNeedsAnOpenNote(t *testing.T) {
	a, tt := newUITest(t)
	a.current.Set(nil)
	tt.Frame()
	a.openFind()
	tt.Frame()
	if a.findOpen.Peek() {
		t.Fatal("find bar opened with no note")
	}
}
