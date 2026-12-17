package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// A fence this app draws becomes one block in the editor, not a block of
// code: the block is an attachment alone in its paragraph, which the editor
// draws at its own height (richtext.blockAttachment). The fence's Markdown
// stays in the attachment's Data, so the note is written back as it was.
func TestDiagramFenceIsDrawnInTheEditor(t *testing.T) {
	src := "# 图表\n\n```mermaid\ngraph TD\nA --> B\n```\n\n正文\n"
	var found *richtext.FenceText
	for _, p := range richtext.ParseMarkdown(src).Paragraphs() {
		at := paragraphAttachment(p)
		if at == nil {
			continue
		}
		f, ok := at.Data.(*richtext.FenceText)
		if !ok {
			continue
		}
		found = f
		if at.Element == nil {
			t.Fatal("the block has no element to draw: the editor would show a box")
		}
		if p.Style.CodeBlock {
			t.Fatal("the block kept the code block style: it would be drawn as code too")
		}
	}
	if found == nil {
		t.Fatal("no block was made of the fence")
	}
	if found.Info != "mermaid" || found.Text != "graph TD\nA --> B" {
		t.Fatalf("the block lost the fence: %+v", found)
	}
	if got, want := strings.TrimSpace(richtext.ParseMarkdown(src).Markdown()), strings.TrimSpace(src); got != want {
		t.Fatalf("the note changed:\n got %q\nwant %q", got, want)
	}
}

// A fence this app does not draw stays the code it is, editable line by line.
func TestFenceWithoutADrawingStaysCode(t *testing.T) {
	src := "```go\nfunc main() {}\n```\n"
	code := false
	for _, p := range richtext.ParseMarkdown(src).Paragraphs() {
		if paragraphAttachment(p) != nil {
			t.Fatal("a go fence was made a block")
		}
		code = code || p.Style.CodeBlock
	}
	if !code {
		t.Fatal("a go fence is no longer a block of code")
	}
}

// Editing a note elsewhere keeps the fence of the drawing it shows: the block
// holds the fence's text, and Markdown writes it back as the fence.
func TestDiagramBlockSavesBackItsFence(t *testing.T) {
	a, tt := newUITest(t)
	body := "# 图表\n\n```mermaid\ngraph TD\nA --> B\nB --> C\n```\n"
	put(t, a.lib, "图表画.md", body)
	a.open("图表画.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	if n == nil || n.source {
		t.Fatalf("the note did not open in 所见即所得: %+v", n)
	}
	if err := tt.Focus("笔记正文"); err != nil {
		t.Fatal(err)
	}
	n.doc.SetSelection(n.doc.Text().Len(), n.doc.Text().Len())
	tt.Type("\n补一句")
	if !a.flush() {
		t.Fatalf("save failed: %s", a.status.Peek())
	}
	settleIO(t, a, tt)
	got := read(t, a.lib, "图表画.md").Body
	if !strings.Contains(got, "```mermaid\ngraph TD\nA --> B\nB --> C\n```") {
		t.Fatalf("the fence was not written back as it was:\n%q", got)
	}
	if !strings.Contains(got, "补一句") {
		t.Fatalf("the edit was not saved:\n%q", got)
	}
}

// Editing a block writes its fence back where it was: the note keeps its own
// text, only the fence changes, and its bytes stay as written.
func TestEditingADrawingWritesItsFenceBack(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "改图.md", "# 图表\n\n```mermaid\ngraph TD\nA --> B\n```\n")
	a.open("改图.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	if n == nil || n.source {
		t.Fatalf("the note did not open in 所见即所得: %+v", n)
	}
	var fence *richtext.FenceText
	for _, p := range n.doc.Text().Paragraphs() {
		at := paragraphAttachment(p)
		if at == nil {
			continue
		}
		if f, ok := at.Data.(*richtext.FenceText); ok {
			fence = f
		}
	}
	if fence == nil {
		t.Fatal("the note has no block to edit")
	}
	if !a.editFence(fence, "graph TD\nA --> B\nB --> C") {
		t.Fatal("the edit was not taken")
	}
	if !a.flush() {
		t.Fatalf("save failed: %s", a.status.Peek())
	}
	settleIO(t, a, tt)
	want := "# 图表\n\n```mermaid\ngraph TD\nA --> B\nB --> C\n```\n"
	if got := read(t, a.lib, "改图.md").Body; got != want {
		t.Fatalf("the note reads:\n got %q\nwant %q", got, want)
	}
}

// A drawing's source is edited in the block itself: the area comes into the
// row, so the editor measures it as part of the note, and takes the keyboard
// as a text area anywhere else would (a press lands in it, not on the block).
func TestADrawingOpensItsSourceInItsRow(t *testing.T) {
	a, tt := newUITest(t)
	diagramEditing = a.diagram
	a.diagram.app, a.diagram.prefs = a, a.workspace.prefs
	defer func() { diagramEditing = nil }()
	put(t, a.lib, "就地改图.md", "# 图表\n\n```mermaid\ngraph TD\nA --> B\n```\n")
	a.open("就地改图.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	if n == nil || n.source {
		t.Fatalf("the note did not open in 所见即所得: %+v", n)
	}
	var fence *richtext.FenceText
	for _, p := range n.doc.Text().Paragraphs() {
		at := paragraphAttachment(p)
		if at == nil {
			continue
		}
		if f, ok := at.Data.(*richtext.FenceText); ok {
			fence = f
		}
	}
	if fence == nil {
		t.Fatal("the note has no block to edit")
	}
	if _, ok := tt.Find(tr("应用到笔记")); ok {
		t.Fatal("the source area was open before the block was pressed")
	}
	a.openDiagramSource(fence)
	settleIO(t, a, tt)
	// The source opens in a card over the note: the app holds the fence it
	// edits and the text typed into it, which the card draws.
	if a.diagram.fence.Peek() != fence {
		t.Fatal("a press on the drawing opened no source")
	}
	if _, ok := tt.Find(tr("应用到笔记")); !ok {
		t.Fatal("the source card has no 应用到笔记")
	}
	if got := a.diagram.draft.Peek(); got != fence.Text {
		t.Fatalf("the area holds %q, not the fence's %q", got, fence.Text)
	}
	a.diagram.draft.Set("graph TD\nA --> B\nB --> C")
	a.applyDiagramSource()
	if !a.flush() {
		t.Fatalf("save failed: %s", a.status.Peek())
	}
	settleIO(t, a, tt)
	want := "# 图表\n\n```mermaid\ngraph TD\nA --> B\nB --> C\n```\n"
	if got := read(t, a.lib, "就地改图.md").Body; got != want {
		t.Fatalf("the note reads:\n got %q\nwant %q", got, want)
	}
	if _, ok := tt.Find(tr("应用到笔记")); ok {
		t.Fatal("the source area stayed open after it was applied")
	}
}
