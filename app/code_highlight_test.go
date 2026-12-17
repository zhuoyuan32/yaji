package main

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A fence the lexer knows comes out coloured, its runs still spelling the line.
func TestCodeSpansColourTheLine(t *testing.T) {
	line := `let name = "雅记" // 演示`
	spans := codeSpansOf([]string{line}, "swift", false)
	if len(spans) != 1 {
		t.Fatalf("lines = %d", len(spans))
	}
	var rebuilt strings.Builder
	keyword, text, comment := false, false, false
	for _, span := range spans[0] {
		rebuilt.WriteString(span.text)
		switch {
		case span.ink == codeInk(0):
		case span.ink == mustHex("#CF222E"):
			keyword = true
		case span.ink == mustHex("#6E7781"):
			comment = true
		default:
			text = true
		}
	}
	if rebuilt.String() != line {
		t.Fatalf("spans spell %q, want %q", rebuilt.String(), line)
	}
	if !keyword || !text || !comment {
		t.Fatalf("keyword %v, other colour %v, comment %v", keyword, text, comment)
	}
}

// A language the lexer does not know, or none at all, stays one plain run.
func TestCodeSpansLeaveUnknownLanguagesPlain(t *testing.T) {
	for _, lang := range []string{"", "nosuchlanguage"} {
		spans := codeSpansOf([]string{"a := 1"}, lang, false)
		if len(spans[0]) != 1 || spans[0][0].text != "a := 1" {
			t.Fatalf("lang %q = %+v", lang, spans[0])
		}
	}
}

// The language a fence names is the word before Reveal's line groups.
func TestFenceLanguageDropsTheLineGroups(t *testing.T) {
	cases := map[string]string{
		"```swift [1|2-4]": "swift",
		"```go":            "go",
		"```":              "",
		"```python [3]":    "python",
	}
	for fence, want := range cases {
		if got := fenceLanguage(fence); got != want {
			t.Fatalf("fenceLanguage(%q) = %q, want %q", fence, got, want)
		}
	}
}

// mustHex is a colour from its hex, for comparing with what a span carries.
func mustHex(hex string) s.Color { return s.Hex(hex) }

// A dark slide keeps its code readable: the dark table, and its own ink.
func TestDarkSlideUsesTheDarkCodeTable(t *testing.T) {
	dark := mustHex("#1E1D1B")
	if !darkSlide(dark) {
		t.Fatalf("a near-black background is not dark")
	}
	if darkSlide(mustHex("#FFFFFF")) || darkSlide(mustHex("#F8CB9E")) {
		t.Fatalf("a light background is dark")
	}
	spans := codeSpansOf([]string{`let x = 1`}, "swift", true)
	found := false
	for _, span := range spans[0] {
		if span.ink == mustHex("#FF7B72") {
			found = true
		}
	}
	if !found {
		t.Fatalf("dark table did not colour a keyword: %+v", spans[0])
	}
	if slideInk(true) == slideInk(false) {
		t.Fatalf("dark and light slides share an ink")
	}
}

// The editor colours a fence by its language, as the reading view does: the
// paragraph of a fence names the language, and its runs take the colour of the
// token they are.
func TestTheEditorColoursAFence(t *testing.T) {
	app := &notebookApp{}
	spans := []ui.Span{{Text: "def check(x):"}}
	got := app.codeSpans(0, richtext.ParagraphStyle{CodeBlock: true, CodeInfo: "python"}, spans)
	if len(got) < 2 {
		t.Fatalf("a line of python was not split into tokens: %v", got)
	}
	coloured := false
	for _, sp := range got {
		if sp.Text == "def" && sp.Style != spans[0].Style {
			coloured = true
		}
	}
	if !coloured {
		t.Fatalf("`def` kept the paragraph's ink: %v", got)
	}
	var text string
	for _, sp := range got {
		text += sp.Text
	}
	if text != "def check(x):" {
		t.Fatalf("the runs changed the text: %q", text)
	}
}
