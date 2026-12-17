package main

import (
	"strings"
	"testing"
)

// A fence written without a language, whose text is a mermaid diagram, is named
// mermaid for the reading page: the page draws the diagrams it is told about by
// the code block's class, and the guide puts mermaid's header under a bare ```.
func TestABareFenceWithAMermaidHeaderIsADiagramInTheReadingView(t *testing.T) {
	page := string(markdownPage("```\ngraph LR\nA[写下想法] --> B[预览排版]\n```\n"))
	if !strings.Contains(page, `class="language-mermaid"`) {
		t.Fatalf("the mermaid fence was not named for the page:\n%s", page)
	}
	plain := string(markdownPage("```\nfmt.Println(1)\n```\n"))
	if strings.Contains(plain, "language-mermaid") {
		t.Fatalf("a fence that is not a diagram was named mermaid:\n%s", plain)
	}
	// A fence that names its own language keeps it.
	named := string(markdownPage("```swift\nlet a = 1\n```\n"))
	if !strings.Contains(named, `class="language-swift"`) {
		t.Fatalf("a named fence lost its language:\n%s", named)
	}
}

// A formula keeps its backslashes through the editor: every TeX command is the
// formula's own, and a writer that escaped them turned \phi into letters.
func TestAFormulaKeepsItsBackslashes(t *testing.T) {
	body := "古代数学中的美学比例：\n\n$$\\phi = \\frac{1 + \\sqrt{5}}{2} \\approx 1.618$$\n"
	n := newSession("probe.md", snapshot{Body: body})
	if got := n.body(); got != body {
		t.Fatalf("the note came back as %q, want %q", got, body)
	}
	// The inline form keeps them too, beside a code span that holds a backslash.
	inline := "行内 $\\pi \\approx 3.14$ 与 `\\` 反斜杠\n"
	if got := newSession("probe2.md", snapshot{Body: inline}).body(); got != inline {
		t.Fatalf("the inline formula came back as %q, want %q", got, inline)
	}
}

// The reading view this app draws itself reads the same rule: a fence written
// without a language, whose text is a mermaid diagram, is named mermaid there.
func TestABareMermaidFenceIsNamedForTheNativeReadingView(t *testing.T) {
	bare := "一张流程图：\n\n```\ngraph LR\nA[写下想法] --> B[预览排版]\n```\n"
	named := displayFenceSpec(bare)
	if !strings.Contains(named, "```mermaid") {
		t.Fatalf("the bare mermaid fence was not named:\n%s", named)
	}
	plain := displayFenceSpec("```\nfmt.Println(1)\n```\n")
	if strings.Contains(plain, "mermaid") {
		t.Fatalf("a fence that is not a diagram was named mermaid:\n%s", plain)
	}
	kept := displayFenceSpec("```plantuml\n@startuml\nA -> B\n@enduml\n```\n")
	if !strings.Contains(kept, "```plantuml") {
		t.Fatalf("a named fence lost its language:\n%s", kept)
	}
}
