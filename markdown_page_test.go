package main

import (
	"strings"
	"testing"
)

func TestPageHeadingsAndParagraphs(t *testing.T) {
	got := markdownPage("---\ntitle: 标题\n---\n\n# 第一节\n\n正文一段。\n\n## 第二节\n")
	if strings.Contains(got, "title: 标题") {
		t.Fatalf("frontmatter reached the page: %q", got)
	}
	for _, want := range []string{">第一节</h1>", ">正文一段。</p>", ">第二节</h2>"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing from %q", want, got)
		}
	}
}

// Formulas must reach the page as the source KaTeX reads, both ways.
func TestPageKeepsFormulasAsSource(t *testing.T) {
	got := markdownPage("行内 $a^2+b^2=c^2$ 结束\n\n$$\\int_0^1 x\\,dx$$\n")
	if !strings.Contains(got, "$a^2+b^2=c^2$") {
		t.Fatalf("inline formula: %q", got)
	}
	if !strings.Contains(got, "$$\\int_0^1 x\\,dx$$") {
		t.Fatalf("display formula: %q", got)
	}
}

// A fenced diagram keeps its source and names its language, so the page's
// Mermaid finds it.
func TestPageKeepsFenceSourceAndLanguage(t *testing.T) {
	got := markdownPage("```mermaid\ngraph TD\n  A-->B\n```\n")
	if !strings.Contains(got, `<code class="language-mermaid">`) {
		t.Fatalf("the fence lost its language: %q", got)
	}
	if !strings.Contains(got, "graph TD") {
		t.Fatalf("the fence lost its source: %q", got)
	}
}

// Tables are a document structure the drawing renderer has none of.
func TestPageTables(t *testing.T) {
	got := markdownPage("| 名称 | 数量 |\n|:---|---:|\n| 甲 | 3 |\n")
	for _, want := range []string{"<table>", "<th style=\"text-align:right\">数量</th>", "<td>甲</td>", "<td style=\"text-align:right\">3</td>"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing from %q", want, got)
		}
	}
}

func TestPageListsAndTasks(t *testing.T) {
	got := markdownPage("- [ ] 待办\n- [x] 已办\n\n1. 第一\n2. 第二\n")
	for _, want := range []string{
		"<ul>", `<input type="checkbox" disabled> 待办`, `<input type="checkbox" checked disabled> 已办`,
		"<ol>", ">第一</li>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing from %q", want, got)
		}
	}
}

func TestPageInlineMarkupAndEscaping(t *testing.T) {
	got := markdownPage("**粗** *斜* `代码` [链接](https://example.com) ![图](pics/a.png) <危险>\n")
	for _, want := range []string{
		"<b>粗</b>", "<i>斜</i>", "<code>代码</code>",
		`<a href="https://example.com">链接</a>`,
		`<img src="pics/a.png" alt="图">`,
		"&lt;危险&gt;",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing from %q", want, got)
		}
	}
}

func TestPageBlockQuoteAndRule(t *testing.T) {
	got := markdownPage("> 引用一句\n\n---\n")
	if !strings.Contains(got, "<blockquote") || !strings.Contains(got, "引用一句") {
		t.Fatalf("block quote: %q", got)
	}
	if !strings.Contains(got, "<hr") {
		t.Fatalf("rule: %q", got)
	}
}

// An alert is the original's div with its class, title and icon, not a quote.
func TestPageAlerts(t *testing.T) {
	got := markdownPage("> [!WARNING]\n> 小心这一步。\n")
	for _, want := range []string{
		`class="markdown-alert markdown-alert-warning"`,
		`<p class="markdown-alert-title"><svg class="markdown-alert-icon"`,
		"Warning",
		"小心这一步。",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing from %q", want, got)
		}
	}
	if strings.Contains(got, "<blockquote") {
		t.Fatalf("the alert stayed a block quote: %q", got)
	}
}

// A box with no text still draws, as the original lets a task list be laid out
// before its items are written.
func TestPageEmptyTaskItem(t *testing.T) {
	got := markdownPage("- [ ]\n- [x]\n")
	if !strings.Contains(got, `<input type="checkbox" disabled>`) {
		t.Fatalf("empty unchecked item: %q", got)
	}
	if !strings.Contains(got, `<input type="checkbox" checked disabled>`) {
		t.Fatalf("empty checked item: %q", got)
	}
	if strings.Contains(got, "[ ]") || strings.Contains(got, "[x]") {
		t.Fatalf("the brackets stayed as text: %q", got)
	}
}

// Every block names the lines it came from, as the original's cmark does: the
// page maps a click or a scroll through it.
func TestPageBlocksNameTheirLines(t *testing.T) {
	got := markdownPage("# 标题\n\n第一段\n\n- 一项\n")
	for _, want := range []string{
		`<h1 data-sourcepos="1:1-1:1">`,
		`<p data-sourcepos="3:1-3:1">`,
		`<li data-sourcepos="5:1-5:1">`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing from %q", want, got)
		}
	}
}

// The frontmatter is not shown, but the note's own line numbers count it.
func TestPageLinesCountTheFrontmatter(t *testing.T) {
	got := markdownPage("---\ntitle: 标题\n---\n\n正文\n")
	if !strings.Contains(got, `<p data-sourcepos="5:1-5:1">`) {
		t.Fatalf("the paragraph's line did not count the frontmatter: %q", got)
	}
}

// CJK text touches the emphasis markers on both sides, where CommonMark's
// intraword rule would leave the asterisks as text. The original fixes this up
// after rendering (Emphasis.markCJK); here the inline pass must not lose them.
func TestPageCJKMakesEmphasis(t *testing.T) {
	cases := map[string]string{
		"中*文*字":      "<i>文</i>",
		"中文**加粗**中文": "<b>加粗</b>",
		"中文~~删除~~中文": "<del>删除</del>",
	}
	for in, want := range cases {
		got := markdownPage(in + "\n")
		if !strings.Contains(got, want) {
			t.Fatalf("%q → %q, want %q", in, got, want)
		}
	}
}

// A display formula spread over lines keeps its TeX, and no <br> is pushed into
// it (the original protects that with a marker before rendering).
func TestPageMultiLineDisplayMath(t *testing.T) {
	got := markdownPage("$$\na + b\n= c\n$$\n")
	if !strings.Contains(got, "$$") {
		t.Fatalf("the delimiters went missing: %q", got)
	}
	for _, part := range []string{"a + b", "= c"} {
		if !strings.Contains(got, part) {
			t.Fatalf("%q missing from %q", part, got)
		}
	}
	if strings.Contains(got, "a + b<br>") || strings.Contains(got, "<br>= c") {
		t.Fatalf("a <br> was pushed into the formula: %q", got)
	}
}

// A note writes H<sub>2</sub>O and 16<sup>世纪</sup> itself; the original passes
// such inline HTML through (CMARK_OPT_UNSAFE), so the page must get the tags,
// not their escaped text.
func TestPageKeepsInlineHTMLTags(t *testing.T) {
	got := markdownPage("水分子为H<sub>2</sub>O，约16<sup>世纪</sup>末期。\n")
	for _, want := range []string{"<sub>2</sub>", "<sup>世纪</sup>"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing from %q", want, got)
		}
	}
	if strings.Contains(got, "&lt;sub&gt;") {
		t.Fatalf("the tags were escaped: %q", got)
	}
}

// Anything else stays text: a note is not a script tag.
func TestPageEscapesOtherHTML(t *testing.T) {
	got := markdownPage("<script>alert(1)</script>\n")
	if strings.Contains(got, "<script>") {
		t.Fatalf("a script tag survived: %q", got)
	}
}
