package main

import (
	"strings"
	"testing"
)

// A comment is nothing a reader sees, and a deck's directives are comments: the
// editor draws them at no width, and the note keeps them for the deck.
func TestACommentIsNothingInTheEditor(t *testing.T) {
	body := "观察这些项目按顺序出现：\n\n" +
		"- 项目 3：第一个出现 <!-- .element: class=\"fragment\" data-fragment-index=\"1\" -->\n" +
		"- 项目 2：第二个出现 <!-- .element: class=\"fragment\" data-fragment-index=\"2\" -->\n\n" +
		"<!-- .slide: data-background=\"#F8CB9E\" -->\n\n后面的文字\n"
	n := newSession("probe.md", snapshot{Body: body})
	if text := n.doc.Text().String(); strings.Contains(text, "<!--") {
		t.Fatalf("the comment is still text in the editor: %q", text)
	}
	if got := n.body(); got != body {
		t.Fatalf("the note came back as %q, want %q", got, body)
	}
	if n.source {
		t.Fatal("a note of comments alone fell back to 源码")
	}
}

// The reading page drops comments too: an escaped one showed as the text it is.
func TestTheReadingPageDropsComments(t *testing.T) {
	page := markdownPage("- 项目 3：第一个出现 <!-- .element: class=\"fragment\" -->\n\n<!-- .slide: data-background=\"#F8CB9E\" -->\n")
	if strings.Contains(page, "&lt;!--") || strings.Contains(page, "<!--") {
		t.Fatalf("a comment reached the page: %s", page)
	}
	if !strings.Contains(page, "项目 3：第一个出现") {
		t.Fatalf("the line the comment followed was lost: %s", page)
	}
}

// A Reveal column layout is laid out by the reading page's own flexbox, and by
// the editor as the columns it means — neither shows the HTML it is written as.
func TestAColumnLayoutIsDrawnBothWays(t *testing.T) {
	body := "### 双栏布局\n\n" +
		"<div style=\"display: flex; gap: 2rem;\">\n" +
		"<div style=\"flex: 1;\">\n\n**左栏**\n\n- 功能 1\n- 功能 2\n\n</div>\n" +
		"<div style=\"flex: 1;\">\n\n**右栏**\n\n- 优势 A\n\n</div>\n" +
		"</div>\n"
	// The reading page: two nested divs the browser lays out side by side.
	page := markdownPage(body)
	if !strings.Contains(page, "yaji-columns") || !strings.Contains(page, "display:flex") {
		t.Fatalf("the page did not lay the columns out: %s", page)
	}
	if strings.Contains(page, "&lt;div") {
		t.Fatalf("the page showed the HTML as text: %s", page)
	}
	// The editor: an attachment where the block was, and the note's bytes kept.
	n := newSession("probe.md", snapshot{Body: body})
	if text := n.doc.Text().String(); strings.Contains(text, "<div") {
		t.Fatalf("the editor showed the HTML as text: %q", text)
	}
	if got := n.body(); got != body {
		t.Fatalf("the note came back as %q, want %q", got, body)
	}
	if n.source {
		t.Fatal("a note with a column layout fell back to 源码")
	}
}

// A slide's fragments are `<p class="fragment">…</p>` lines: both views show the
// text they hold, and the editor keeps the tags that make them steps.
func TestAParagraphBlockIsItsText(t *testing.T) {
	body := "## 视觉效果\n\n" +
		"<p class=\"fragment\">淡入效果</p>\n" +
		"<p class=\"fragment fade-out\">淡出效果</p>\n" +
		"<p class=\"fragment highlight-red\">红色高亮</p>\n"
	n := newSession("probe.md", snapshot{Body: body})
	if text := n.doc.Text().String(); strings.Contains(text, "<p class") {
		t.Fatalf("the editor showed the tags: %q", text)
	}
	if got := n.body(); got != body {
		t.Fatalf("the note came back as %q, want %q", got, body)
	}
	if n.source {
		t.Fatal("a note of paragraph fragments fell back to 源码")
	}
	page := markdownPage(body)
	if strings.Contains(page, "&lt;p class") {
		t.Fatalf("the reading page showed the tags: %s", page)
	}
	if !strings.Contains(page, ">淡入效果</p>") {
		t.Fatalf("the reading page lost the paragraph's text: %s", page)
	}
}

// A directive written right above its slide keeps the note's single line break:
// the deck reads it as the next slide's, and a blank line added there changes
// the note's bytes on the first save.
func TestADirectiveKeepsItsPlaceAboveItsSlide(t *testing.T) {
	body := "---\n\n<!-- .slide: data-background=\"#F8CB9E\" -->\n## 自定义背景\n\n正文\n"
	n := newSession("probe.md", snapshot{Body: body})
	if got := n.body(); got != body {
		t.Fatalf("the note came back as %q, want %q", got, body)
	}
	if n.source {
		t.Fatal("a note with a tight directive fell back to 源码")
	}
}
