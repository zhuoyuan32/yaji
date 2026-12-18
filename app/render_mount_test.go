package main

import (
	"strings"
	"testing"
)

// A window that cannot host a web view must leave the reading view to this
// app's own drawing rather than showing nothing.
func TestWithoutAWindowTheNoteIsDrawnHere(t *testing.T) {
	a := &notebookApp{}
	if a.webPreview(nil, "# 正文\n", false, 0, 0, 0) {
		t.Fatal("webPreview claimed to show a note without a window")
	}
}

// A checkbox click reaches the host as the note's line, which is what has to be
// toggled in the editor.
func TestACheckboxMessageNamesItsLine(t *testing.T) {
	line, ok := checkboxLine("line:42")
	if !ok || line != 42 {
		t.Fatalf("checkboxLine(line:42) = %d, %v", line, ok)
	}
	for _, bad := range []string{"", "line:", "line:abc", "line:0", "id:7"} {
		if _, ok := checkboxLine(bad); ok {
			t.Fatalf("checkboxLine(%q) claimed a line", bad)
		}
	}
}

// The page posts to handlers this host has to provide, or its checkbox clicks
// and image probes go nowhere.
func TestTheHostShimProvidesWhatThePagePostsTo(t *testing.T) {
	for _, want := range []string{"messageHandlers", "'checkbox'", "'imageSize'", "'imageProbe'", "__yajiOutbox", "__miaoyanSync", "scrollToLine"} {
		if !strings.Contains(hostShim, want) {
			t.Fatalf("the shim does not provide %q", want)
		}
	}
}

// A click on a task's box must flip exactly that line's marker.
func TestATaskClickReadsItsStateFromTheLine(t *testing.T) {
	body := "第一行\n- [ ] 未办\n- [x] 已办\n"
	if checked, ok := taskCheckedAt(body, 2); !ok || checked {
		t.Fatalf("line 2 = %v, %v", checked, ok)
	}
	if checked, ok := taskCheckedAt(body, 3); !ok || !checked {
		t.Fatalf("line 3 = %v, %v", checked, ok)
	}
	for _, line := range []int{0, 1, 4, -1} {
		if _, ok := taskCheckedAt(body, line); ok {
			t.Fatalf("line %d claimed to hold a task", line)
		}
	}
}

// The reading page shows the window's paper under it, not the page's own white:
// a skin's page would otherwise read as a slab of another color.
func TestPaperCSSFollowsTheWindow(t *testing.T) {
	a := &notebookApp{}
	a.workspace = newWorkspaceState()
	if got := paperCSS(paper, false); got != "#FFFFFF" {
		t.Fatalf("light paper = %s", got)
	}
	if got := paperCSS(paper, true); got != "#1E1D1B" {
		t.Fatalf("dark paper = %s", got)
	}
	a.workspace.skin.Set("磨砂")
	if got := paperCSS(a.pageFill(), false); got != "#FAFBFD" {
		t.Fatalf("frosted paper = %s, want the skin's page", got)
	}
	if got := paperCSS(a.pageFill(), true); got != "#111113" {
		t.Fatalf("frosted dark paper = %s, want the skin's page", got)
	}
}
