package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// sourceRangeOf returns the colour sourceRanges gives the runes of raw from
// start to end, and whether it found one.
func sourceRangeOf(raw string, start, end int) (string, bool) {
	for _, r := range sourceRanges(raw) {
		if r.Start <= start && r.End >= end {
			return fmt.Sprintf("%v", r.Color), r.Color.IsSet()
		}
	}
	return "", false
}

func TestSourceRangesColourMarkdown(t *testing.T) {
	raw := "# 标题\n\n- 列表项\n\n> 引文\n\n正文**加粗**和*斜体*与 `code`，还有[链接](https://example.com)。\n\n```go\nfunc main() {}\n```\n"
	rs := []rune(raw)
	at := func(sub string) (int, int) {
		i := indexOfRunes(rs, []rune(sub))
		if i < 0 {
			t.Fatalf("%q not in the note", sub)
		}
		return i, i + len([]rune(sub))
	}
	// Every part of the Markdown is coloured: the markup itself (a heading's
	// `#`, a list's `-`, a quotation's `>`) in one colour, and what it marks
	// in another.
	for _, sub := range []string{"# ", "标题", "- ", "> ", "加粗", "斜体", "code", "[链接](https://example.com)", "**"} {
		a, z := at(sub)
		if _, set := sourceRangeOf(raw, a, z); !set {
			t.Errorf("%q should be coloured", sub)
		}
	}
	ha, _ := at("标题")
	ma, _ := at("- ")
	qa, _ := at("> ")
	heading, _ := sourceRangeOf(raw, ha, ha+1)
	marker, _ := sourceRangeOf(raw, ma, ma+1)
	quote, _ := sourceRangeOf(raw, qa, qa+1)
	if heading == "" || marker == "" || quote == "" {
		t.Fatalf("heading %q, list marker %q, quote %q should all be coloured", heading, marker, quote)
	}
	if heading == marker {
		t.Errorf("heading %q and list marker %q should differ", heading, marker)
	}
	if marker != quote {
		t.Errorf("list marker %q and quote %q are the same markup grey", marker, quote)
	}
	// Bold and code within a line take the same gold; emphasis takes the title
	// purple; a link the teal.
	ba, _ := at("加粗")
	ca, _ := at("code")
	ea, _ := at("斜体")
	la, _ := at("[链接](https://example.com)")
	bold, _ := sourceRangeOf(raw, ba, ba+1)
	code, _ := sourceRangeOf(raw, ca, ca+1)
	em, _ := sourceRangeOf(raw, ea, ea+1)
	link, _ := sourceRangeOf(raw, la, la+1)
	if bold != code {
		t.Errorf("bold %q and code %q should share the gold", bold, code)
	}
	if em != heading {
		t.Errorf("emphasis %q should take the title colour %q", em, heading)
	}
	if link == bold || link == heading || link == marker {
		t.Errorf("link %q should have its own colour", link)
	}
	// A fence's own lines are markup; the code between them keeps the text's
	// ink (no colour of its own).
	fa, _ := at("```go")
	if _, set := sourceRangeOf(raw, fa, fa+3); !set {
		t.Error("the fence should be coloured")
	}
	ca, cz := at("func main() {}")
	if _, set := sourceRangeOf(raw, ca, cz); set {
		t.Error("code inside a fence should keep the text ink")
	}
}

func TestSourceColorLeavesTextAndUndo(t *testing.T) {
	raw := "# 标题\n\n- 列表项\n"
	doc := richtext.NewDocument(richtext.NewText(raw))
	sourceColor(doc)
	if got := doc.Text().PlainText(); got != raw {
		t.Fatalf("recolour changed the text: %q", got)
	}
	if doc.CanUndo() {
		t.Fatal("recolour should not be a step of undo")
	}
}

func indexOfRunes(rs, sub []rune) int {
	for i := 0; i+len(sub) <= len(rs); i++ {
		match := true
		for j := range sub {
			if rs[i+j] != sub[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
