package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// A display formula and a diagram fence are the two blocks the overlay draws;
// everything else stays with the editor's own renderer.
func TestOverlayPicksFormulasAndDiagrams(t *testing.T) {
	if got, ok := overlayBlockHTML("$$\n\\phi = \\frac{1+\\sqrt5}{2}\n$$"); !ok || !strings.Contains(got, "$$") {
		t.Fatalf("display formula: %q %v", got, ok)
	}
	got, ok := overlayBlockHTML("```mermaid\ngraph TD\n  A-->B\n```")
	if !ok || !strings.Contains(got, `class="language-mermaid"`) || !strings.Contains(got, "graph TD") {
		t.Fatalf("mermaid fence: %q %v", got, ok)
	}
	for _, block := range []string{"普通段落", "```swift\nlet a = 1\n```", "$a^2$", ""} {
		if _, ok := overlayBlockHTML(block); ok {
			t.Fatalf("%q should not be overlaid", block)
		}
	}
}

// The fence's source reaches the page escaped, so a diagram cannot inject HTML.
func TestOverlayEscapesFenceSource(t *testing.T) {
	got, ok := overlayBlockHTML("```mermaid\n<svg onload=alert(1)>\n```")
	if !ok {
		t.Fatal("fence not taken")
	}
	if strings.Contains(got, "<svg") {
		t.Fatalf("source not escaped: %q", got)
	}
}

// The block under the caret is the paragraph whose lines the caret sits in, and
// its source stops where the next paragraph begins.
func TestParagraphUnderTakesTheCaretsParagraph(t *testing.T) {
	body := "前言\n\n$$\na+b\n$$\n\n后记\n"
	boxes := []richtext.ParagraphBox{
		{Index: 0, Start: 0, Top: 0, Height: 20},
		{Index: 1, Start: 4, Top: 30, Height: 60},
		{Index: 2, Start: 15, Top: 100, Height: 20},
	}
	text, box, ok := paragraphUnder(body, boxes, 50)
	if !ok || box.Index != 1 {
		t.Fatalf("caret at 50 took box %+v, ok %v", box, ok)
	}
	if text != "$$\na+b\n$$" {
		t.Fatalf("paragraph text = %q", text)
	}
	if _, _, ok := paragraphUnder(body, boxes, 500); ok {
		t.Fatal("a caret outside every paragraph took one")
	}
}

// The height the overlay is placed at is the page's own report: a message that
// names none, or a height of none, leaves the block's own height standing.
func TestBlocksizeHeightReadsThePagesReport(t *testing.T) {
	if h, ok := blocksizeHeight(map[string]any{"h": float64(132), "w": float64(400)}); !ok || h != 132 {
		t.Fatalf("height = %d, ok %v", h, ok)
	}
	for _, message := range []any{
		map[string]any{"h": float64(0)},
		map[string]any{"w": float64(400)},
		"132",
		nil,
	} {
		if h, ok := blocksizeHeight(message); ok {
			t.Fatalf("%v read as a height of %d", message, h)
		}
	}
}

// The block the caret is in is the paragraph's attachment, whose own Markdown is
// the source the page draws: the document's text has one rune where the block is,
// so slicing the document's Markdown at the paragraph's start would name other
// lines than the note wrote.
func TestAttachmentSourceIsTheBlocksMarkdown(t *testing.T) {
	raw := "# 标题\n\n前言\n\n$$\n\\phi = \\frac{1+\\sqrt5}{2}\n$$\n\n```mermaid\ngraph TD\n  A-->B\n```\n\n后记\n"
	n := newSession("笔记.md", snapshot{raw, digest([]byte(raw))})
	if n.source {
		t.Fatalf("a note of rich text opened as source")
	}
	found := 0
	for start := range n.doc.Text().Paragraphs() {
		source, ok := attachmentSource(n, richtext.ParagraphBox{Start: start})
		if !ok {
			continue
		}
		if !strings.Contains(source, "phi") && !strings.Contains(source, "graph TD") {
			t.Fatalf("paragraph %d gave %q", start, source)
		}
		if _, ok := overlayBlockHTML(source); !ok {
			t.Fatalf("paragraph %d's %q is not a block the page draws", start, source)
		}
		found++
	}
	if found != 2 {
		t.Fatalf("%d blocks found, want the formula and the fence", found)
	}
}

// The document's own text is what the paragraphs' boxes index, and body() has the
// frontmatter in front of it.
func TestDocSourceLeavesTheFrontmatterOut(t *testing.T) {
	raw := "---\ntitle: 测试\n---\n前言\n"
	n := newSession("笔记.md", snapshot{raw, digest([]byte(raw))})
	if n.source {
		n.toggleMode()
	}
	if body := n.body(); !strings.HasPrefix(body, "---") {
		t.Fatalf("body = %q", body)
	}
	if source := docSource(n); strings.Contains(source, "title: 测试") || !strings.Contains(source, "前言") {
		t.Fatalf("source = %q", source)
	}
}

// The overlay takes the block under the caret, laid out by the editor itself: its
// box is where the editor drew the paragraph, and no block means nothing shows.
func TestOverlayTakesTheBlockUnderTheCaret(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	raw := "前言\n\n$$\n\\phi = \\frac{1+\\sqrt5}{2}\n$$\n\n```mermaid\ngraph TD\n  A-->B\n```\n\n后记\n"
	n.doc = richtext.NewDocument(richtext.ParseMarkdown(raw))
	n.doc.SetSelection(0, 0)
	a.epoch.Update(func(v int) int { return v + 1 })
	tt.Frame()
	// A formula and a fence this app draws are one paragraph each, an attachment
	// whose own Markdown is the block's source.
	want := map[int]string{}
	var starts []int
	for start := range n.doc.Text().Paragraphs() {
		starts = append(starts, start)
		source, ok := attachmentSource(n, richtext.ParagraphBox{Start: start})
		switch {
		case !ok:
		case strings.Contains(source, "phi"):
			want[start] = "\\phi"
		case strings.Contains(source, "graph TD"):
			want[start] = "graph TD"
		}
	}
	if len(want) != 2 {
		t.Fatalf("%d blocks found, want the formula and the fence", len(want))
	}
	for _, caret := range starts {
		n.doc.SetSelection(caret, caret)
		tt.Frame()
		markup, box, ok := overlayBlockUnder(n)
		wanted, isBlock := want[caret]
		if !isBlock {
			if ok {
				t.Fatalf("caret at %d drew %q", caret, markup)
			}
			continue
		}
		if !ok || !strings.Contains(markup, wanted) {
			t.Fatalf("caret at %d drew %q, ok %v", caret, markup, ok)
		}
		if box.Start != caret || box.Top < 0 || box.Height <= 0 {
			t.Fatalf("caret at %d took box %+v", caret, box)
		}
	}
}

// Every block in view gets the page, not only the one the caret is in: that is
// what makes a note of formulas and diagrams read in the editor as it does in the
// reader.
func TestBlocksInViewTakesEveryBlock(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	raw := "# 标题\n\n前言\n\n$$\na+b\n$$\n\n中间\n\n```mermaid\ngraph TD\n  A-->B\n```\n\n后记\n"
	n.doc = richtext.NewDocument(richtext.ParseMarkdown(raw))
	n.doc.SetSelection(0, 0)
	a.epoch.Update(func(v int) int { return v + 1 })
	tt.Frame()
	blocks := blocksInView(n)
	if len(blocks) != 2 {
		t.Fatalf("%d blocks in view, want the formula and the fence", len(blocks))
	}
	for _, b := range blocks {
		if b.box.Height <= 0 || b.box.Top < 0 {
			t.Fatalf("block at %d has no box: %+v", b.start, b.box)
		}
		if !strings.Contains(b.markup, "$$") && !strings.Contains(b.markup, "graph TD") {
			t.Fatalf("block at %d draws %q", b.start, b.markup)
		}
	}
}

// A block's picture is kept with the width it was painted at, and the faces it was
// painted with: another width or another theme is another picture of the block.
func TestBlockPicturesKeyWidthAndFaces(t *testing.T) {
	markup := "<p>$$a+b$$</p>"
	light := blockPictureKey(markup, "light")
	dark := blockPictureKey(markup, "dark")
	if light == dark {
		t.Fatal("the faces are not part of the key")
	}
	if blockPictureKey("<p>$$c$$</p>", "light") == light {
		t.Fatal("what the block shows is not part of the key")
	}
	png := captureTinyPNG(t)
	if !putBlockPicture(light, png, 300, 40) {
		t.Fatal("the picture was not kept")
	}
	if _, ok := blockPictureOf(light, 300); !ok {
		t.Fatal("the picture is not found at the width it was painted at")
	}
	if _, ok := blockPictureOf(light, 240); ok {
		t.Fatal("the picture is found at another width")
	}
	if _, ok := blockPictureOf(dark, 300); ok {
		t.Fatal("the picture is found under the other faces")
	}
	if putBlockPicture(light, []byte("not a png"), 300, 40) {
		t.Fatal("broken bytes were kept as a picture")
	}
}

// captureTinyPNG is a small PNG, as a page's capture is.
func captureTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for x := 0; x < 4; x++ {
		for y := 0; y < 2; y++ {
			img.SetRGBA(x, y, color.RGBA{0x30, 0x30, 0x30, 0xFF})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
