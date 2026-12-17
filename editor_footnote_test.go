package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// A footnote keeps its bytes through the editor: the reference was written back
// as `[1]`, without the caret, so the first edit of a note with footnotes
// turned its `[^1]` — and the parser's reading of it — into plain text.
func TestAFootnoteSurvivesTheEditor(t *testing.T) {
	src := "# 脚注\n\n《聊斋志异》[^1]是中国古典文学的瑰宝。\n\n[^1]: 清代蒲松龄创作的文言短篇小说集\n"
	got := strings.TrimSpace(richtext.ParseMarkdown(src).Markdown())
	if got != strings.TrimSpace(src) {
		t.Fatalf("round trip:\n got %q\nwant %q", got, strings.TrimSpace(src))
	}
}

// The reference is drawn as a mark of the app's, not as the brackets of the
// markup: an attachment as high as a superscript's, raised over the line.
func TestAFootnoteReferenceIsASuperscript(t *testing.T) {
	at := footnoteAttachment("1")
	if at == nil {
		t.Fatal("a footnote reference drew nothing")
	}
	sup := scriptAttachment("sup", "1")
	if at.Height != sup.Height || at.Depth != sup.Depth {
		t.Fatalf("the mark takes %v above and %v below, not a superscript's %v and %v",
			at.Height, at.Depth, sup.Height, sup.Depth)
	}
}

// The card shows what the note says the footnote is, read from its own
// definitions: the one written under an indented second line included.
func TestTheCardReadsTheDefinition(t *testing.T) {
	body := "# 脚注\n\n正文[^1]。\n\n[^1]: 清代蒲松龄创作的文言短篇小说集\n[^2]: 第一行\n    第二行\n"
	if got, want := footnoteText(body, "1"), "清代蒲松龄创作的文言短篇小说集"; got != want {
		t.Fatalf("the definition of [^1] read %q, want %q", got, want)
	}
	if got, want := footnoteText(body, "2"), "第一行\n第二行"; got != want {
		t.Fatalf("the definition of [^2] read %q, want %q", got, want)
	}
	if got := footnoteText(body, "9"); got != "" {
		t.Fatalf("a label with no definition read %q", got)
	}
}
