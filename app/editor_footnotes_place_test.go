package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// The definitions of a note's footnotes are read at its foot, wherever the note
// wrote them: the reading view gathers them there, and a definition in the
// middle of a note is one the reader never looks for.
func TestFootnotesReadAtTheFootOfTheNote(t *testing.T) {
	body := "# 脚注\n\n正文[^1]在此。\n\n中间还有一段。\n\n[^1]: 定义一\n[^2]: 定义二\n"
	got := hoistFootnotes(body)
	want := "# 脚注\n\n正文[^1]在此。\n\n中间还有一段。\n\n[^1]: 定义一\n[^2]: 定义二\n"
	if got != want {
		t.Fatalf("moved to:\n%q\nwant\n%q", got, want)
	}
	// Hoisted, the note is still what the editor holds: it opens in 所见即所得
	// and its definitions stay where the editor shows them.
	if back := strings.TrimSpace(richtext.ParseMarkdown(got).Markdown()); back != strings.TrimSpace(got) {
		t.Fatalf("round trip of the hoisted note:\n got %q\nwant %q", back, strings.TrimSpace(got))
	}
}

// A definition moves with the indented lines under it.
func TestAFootnoteKeepsItsIndentedLines(t *testing.T) {
	body := "正文[^1]。\n\n[^1]: 第一行\n    第二行\n\n后文\n"
	got := hoistFootnotes(body)
	if !strings.HasSuffix(strings.TrimSpace(got), "[^1]: 第一行\n    第二行") {
		t.Fatalf("the definition lost its second line: %q", got)
	}
	if !strings.Contains(got, "正文[^1]。\n\n后文") {
		t.Fatalf("the text between the definition and the end was touched: %q", got)
	}
}
