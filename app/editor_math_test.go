package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// A display formula written with its dollars on lines of their own keeps that
// shape: the note's bytes stay as written, so the editor opens it (a note whose
// Markdown differs from its text opens in 源码), and the formula is a block the
// editor draws — laid out as TeX lays it out since 0.9.5 (mathlayout.go).
func TestAMultiLineFormulaOpensInTheEditor(t *testing.T) {
	a, tt := newUITest(t)
	body := "# 题\n\n$$\n\\frac{a}{b} = c\n$$\n\n尾\n"
	put(t, a.lib, "多行公式.md", body)
	a.open("多行公式.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	if n == nil {
		t.Fatal("the note did not open")
	}
	if n.source {
		t.Fatalf("a formula across lines opened in 源码: Markdown wrote it back as %q", n.doc.Text().Markdown())
	}
	var formula *richtext.MathText
	for _, p := range n.doc.Text().Paragraphs() {
		at := paragraphAttachment(p)
		if at == nil {
			continue
		}
		mt, ok := at.Data.(*richtext.MathText)
		if !ok {
			continue
		}
		formula = mt
		if at.Element == nil {
			t.Fatal("the formula has no element: nothing would be drawn")
		}
	}
	if formula == nil {
		t.Fatal("the note has no formula")
	}
	if !formula.Display || !formula.OwnLines {
		t.Fatalf("the formula lost how it was written: %+v", formula)
	}
	if got := n.doc.Text().Markdown(); strings.TrimSpace(got) != strings.TrimSpace(body) {
		t.Fatalf("the note reads:\n got %q\nwant %q", got, strings.TrimSpace(body))
	}
	if got := read(t, a.lib, "多行公式.md").Body; got != body {
		t.Fatalf("opening the note changed it:\n got %q\nwant %q", got, body)
	}
}

// A formula written on one line stays on one line: the shape is the note's, not
// the layout's.
func TestAFormulaOnOneLineStaysOnOneLine(t *testing.T) {
	src := "# 题\n\n$$x = \\frac{1}{2}$$\n"
	doc := richtext.ParseMarkdown(src)
	if got := doc.Markdown(); strings.TrimSpace(got) != strings.TrimSpace(src) {
		t.Fatalf("the one-line formula was not written back as it was: %q", got)
	}
	for _, p := range doc.Paragraphs() {
		at := paragraphAttachment(p)
		if at == nil {
			continue
		}
		if mt, ok := at.Data.(*richtext.MathText); ok && mt.OwnLines {
			t.Fatal("a one-line formula was written back across lines")
		}
	}
}
