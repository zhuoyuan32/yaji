package main

import (
	"strings"
	"testing"
)

// The syntax guide writes H<sub>2</sub>O and 16<sup>世纪</sup>; the reading view
// shows the Unicode a font has, and keeps the rest as plain text.
func TestHTMLSubsetSubAndSup(t *testing.T) {
	cases := map[string]string{
		"水分子为H<sub>2</sub>O":            "水分子为H₂O",
		"约16<sup>世纪</sup>末期":            "约16世纪末期",
		"x<sup>2</sup> + y<sup>2</sup>": "x² + y²",
		"<sub>a</sub><sub>e</sub>":      "ₐₑ",
	}
	for in, want := range cases {
		if got := htmlSubset(in); got != want {
			t.Fatalf("htmlSubset(%q) = %q, want %q", in, got, want)
		}
	}
}

// An image tag becomes a Markdown image, so the reading view shows the file it
// names; other tags go and their text stays.
func TestHTMLSubsetImagesAndTags(t *testing.T) {
	cases := map[string]string{
		`<img src="/i/图.png" width="500">`:     "![图片](/i/图.png)",
		`<img alt="示意图" src="图.png">`:          "![示意图](图.png)",
		`<img alt="只有文字">`:                     "只有文字",
		`<div style="display: flex;">左右</div>`: "左右",
		`<p class="fragment">淡入效果</p>`:         "淡入效果",
		`<u>下划线</u>`:                           "下划线",
		"第一行<br>第二行":                           "第一行\n第二行",
	}
	for in, want := range cases {
		if got := htmlSubset(in); got != want {
			t.Fatalf("htmlSubset(%q) = %q, want %q", in, got, want)
		}
	}
}

// Reveal's directives are comments: they never reach the reader, but one inside
// a code fence is code and stays.
func TestStripHTMLCommentsSkipsCodeFences(t *testing.T) {
	body := "# 页\n\n<!-- .slide: data-background=\"#F8CB9E\" -->\n正文 <!-- .element: class=\"fragment\" -->\n\n```html\n<!-- 这是代码里的注释 -->\n```\n"
	got := stripHTMLComments(body)
	if strings.Contains(got, ".slide:") || strings.Contains(got, ".element:") {
		t.Fatalf("directives survived: %q", got)
	}
	if !strings.Contains(got, "这是代码里的注释") {
		t.Fatalf("the comment inside the fence was removed: %q", got)
	}
}

// A fence's line-highlight spec is not part of the language: `swift [1|2-4]`
// shows a Swift block.
func TestStripFenceSpecKeepsTheLanguage(t *testing.T) {
	cases := map[string]string{
		"```swift [1|2-4|5-7|8]": "```swift",
		"```go":                  "```go",
		"```":                    "```",
		"~~~python [3]":          "~~~python",
	}
	for in, want := range cases {
		if got := stripFenceSpec(in); got != want {
			t.Fatalf("stripFenceSpec(%q) = %q, want %q", in, got, want)
		}
	}
}

// A slide's background is the colour its directive names; a picture, an iframe
// or an interactive background is not a colour and is reported as none.
func TestSlideBackgroundReadsColours(t *testing.T) {
	cases := map[string]string{
		`<!-- .slide: data-background="#F8CB9E" -->`:          "#F8CB9E",
		`<!-- .slide: data-background-color="#12345678" -->`:  "#12345678",
		`<!-- .slide: data-background="#abc" -->`:             "#abc",
		`<!-- .slide: data-background="/i/图.png" -->`:         "",
		`<!-- .slide: data-background-iframe="https://x" -->`: "",
		`<!-- .slide: data-background-interactive -->`:        "",
		`没有指令`: "",
	}
	for in, want := range cases {
		if got := slideBackground(in); got != want {
			t.Fatalf("slideBackground(%q) = %q, want %q", in, got, want)
		}
	}
}

// The outline names a slide by its first heading, or by its first line.
func TestSlideTitleUsesTheFirstHeadingOrLine(t *testing.T) {
	cases := map[string]string{
		"## 雅记 PPT 模式\n\n让演示文稿制作变得简单优雅":                          "雅记 PPT 模式",
		"<!-- .slide: data-background=\"#F8CB9E\" -->\n## 自定义背景": "自定义背景",
		"只有一行文字":      "只有一行文字",
		"\n\n## 空行之后": "空行之后",
		"":            "（空页）",
	}
	for in, want := range cases {
		if got := slideTitle(in); got != want {
			t.Fatalf("slideTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

// displayMarkdown is the order the reading view needs: comments gone, the line
// spec gone, the HTML subset shown, and short codes as emoji.
func TestDisplayMarkdownCombinesTheSteps(t *testing.T) {
	in := "<!-- .element: class=\"fragment\" -->H<sub>2</sub>O :smile:\n\n```swift [1|2]\nlet a = 1\n```"
	want := "H₂O 😄\n\n```swift\nlet a = 1\n```"
	if got := displayMarkdown(in); got != want {
		t.Fatalf("displayMarkdown = %q, want %q", got, want)
	}
}

// The reading view lays out <sub> and <sup> itself, so a script with letters the
// font has no character for keeps its tag — 16<sup>世纪</sup> is raised instead
// of flattened — while one it can write becomes the character.
func TestHTMLSubsetForViewKeepsScriptsItCannotWrite(t *testing.T) {
	cases := map[string]string{
		"约16<sup>世纪</sup>末期":            "约16<sup>世纪</sup>末期",
		"H<sub>2</sub>O":                "H₂O",
		"x<sup>2</sup> + y<sup>2</sup>": "x² + y²",
		"<b>粗</b>与<sub>甲</sub>":         "粗与<sub>甲</sub>",
	}
	for in, want := range cases {
		if got := htmlSubsetForView(in); got != want {
			t.Fatalf("htmlSubsetForView(%q) = %q, want %q", in, got, want)
		}
	}
}
