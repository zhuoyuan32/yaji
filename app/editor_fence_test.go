package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// A fence keeps its language through the editor's round trip. MyGo's document
// dropped it, so ```` ```mermaid ```` came back as ```` ``` ````: every note with
// a diagram failed the editor's own round-trip check and was opened in 源码
// instead of 所见即所得.
func TestFenceLanguageSurvivesTheEditor(t *testing.T) {
	src := "# 图表\n\n```mermaid\ngraph TD\nA --> B\n```\n\n正文 `code` 结束\n"
	parsed := richtext.ParseMarkdown(src)
	got := strings.TrimSpace(parsed.Markdown())
	if got != strings.TrimSpace(src) {
		t.Fatalf("round trip:\n got %q\nwant %q", got, strings.TrimSpace(src))
	}
}

// With that fixed, a note whose diagrams the editor cannot draw still opens in
// 所见即所得 rather than being forced into 源码.
func TestDiagramNoteOpensInWysiwyg(t *testing.T) {
	body := "# 图表\n\n```mermaid\ngraph TD\nA --> B\n```\n\n```plantuml\n@startuml\nclass A\n@enduml\n```\n"
	n := newSession("图表.md", snapshot{Body: body})
	if n.source {
		t.Fatalf("a note with diagram fences fell back to 源码:\n%s", n.body())
	}
	if got := n.body(); got != body {
		t.Fatalf("the note's bytes changed:\n got %q\nwant %q", got, body)
	}
}

// Editing a note in 所见即所得 keeps its code block's language on disk. The
// document used to write every fence back as a bare ```` ``` ````, so a ```go
// block became a plain one the first time the note was edited.
func TestEditingKeepsTheCodeBlockLanguage(t *testing.T) {
	a, tt := newUITest(t)
	body := "# 代码\n\n```go\nfunc main() {}\n```\n"
	put(t, a.lib, "代码.md", body)
	a.open("代码.md")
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
	got := read(t, a.lib, "代码.md").Body
	if !strings.Contains(got, "```go") {
		t.Fatalf("the fence lost its language: %q", got)
	}
	if !strings.Contains(got, "补一句") {
		t.Fatalf("the edit was not saved: %q", got)
	}
}

// A fence written without a language is drawn as the diagram its own text is:
// the guide writes mermaid's header under a bare ```, and the reading view
// draws it, so the editor must too.
func TestAFenceWithoutALanguageCanBeADiagram(t *testing.T) {
	body := "# 图表\n\n```\ngraph LR\nA[写下想法] --> B[预览排版]\nB --> C[分享或演示]\n```\n"
	n := newSession("裸围栏.md", snapshot{Body: body})
	if n.source {
		t.Fatalf("a note whose fence is a diagram opened in 源码:\\n%s", n.body())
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
		t.Fatal("the fence is not a block of its own")
	}
	if _, ok := editorDiagram(fence); !ok {
		t.Fatal("a fence of mermaid's own header was not drawn as a diagram")
	}
	if got := n.body(); got != body {
		t.Fatalf("the note's bytes changed:\n got %q\nwant %q", got, body)
	}
}
