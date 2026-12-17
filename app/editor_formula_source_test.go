package main

import (
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// Editing a formula writes its TeX back where the formula was: the note keeps
// its own text, only the formula changes.
func TestEditingAFormulaWritesItBack(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "改公式.md", "# 公式\n\n行文一句。\n\n$$\\frac{1}{2}$$\n")
	a.open("改公式.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	if n == nil || n.source {
		t.Fatalf("the note did not open in 所见即所得: %+v", n)
	}
	var formula *richtext.MathText
	for _, p := range n.doc.Text().Paragraphs() {
		if at := paragraphAttachment(p); at != nil {
			if mt, ok := at.Data.(*richtext.MathText); ok && mt.Display {
				formula = mt
			}
		}
	}
	if formula == nil {
		t.Fatal("the note has no formula to edit")
	}
	if !a.editMath(formula, `\frac{3}{4}`) {
		t.Fatal("the edit was not taken")
	}
	if !a.flush() {
		t.Fatalf("save failed: %s", a.status.Peek())
	}
	settleIO(t, a, tt)
	want := "# 公式\n\n行文一句。\n\n$$\\frac{3}{4}$$\n"
	if got := read(t, a.lib, "改公式.md").Body; got != want {
		t.Fatalf("the note reads:\n got %q\nwant %q", got, want)
	}
}

// A formula written across lines stays that way when it is edited: only the TeX
// between the dollars changes.
func TestEditingAFormulaKeepsItsOwnLines(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "多行公式.md", "# 题\n\n$$\n\\frac{1}{2}\n$$\n\n尾\n")
	a.open("多行公式.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	if n == nil || n.source {
		t.Fatalf("the note did not open in 所见即所得: %+v", n)
	}
	var formula *richtext.MathText
	for _, p := range n.doc.Text().Paragraphs() {
		if at := paragraphAttachment(p); at != nil {
			if mt, ok := at.Data.(*richtext.MathText); ok {
				formula = mt
			}
		}
	}
	if formula == nil {
		t.Fatal("the note has no formula to edit")
	}
	if !a.editMath(formula, `x^2`) {
		t.Fatal("the edit was not taken")
	}
	if !a.flush() {
		t.Fatalf("save failed: %s", a.status.Peek())
	}
	settleIO(t, a, tt)
	want := "# 题\n\n$$\nx^2\n$$\n\n尾\n"
	if got := read(t, a.lib, "多行公式.md").Body; got != want {
		t.Fatalf("the note reads:\n got %q\nwant %q", got, want)
	}
}
