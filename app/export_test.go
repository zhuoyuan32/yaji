package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportPreservesMarkdownAndRejectsOverwrite(t *testing.T) {
	raw := "---\r\ntitle: 私密元数据\r\n---\r\n# 标题\r\n\r\n**中文** 😀\r\n"
	if exportBody(raw, false) != raw {
		t.Fatal("markdown changed")
	}
	plain := exportBody(raw, true)
	if !strings.Contains(plain, "中文") || strings.Contains(plain, "**") || strings.Contains(plain, "私密元数据") {
		t.Fatal(plain)
	}
	path := filepath.Join(t.TempDir(), "导出.md")
	if err := exportFile(path, raw); err != nil {
		t.Fatal(err)
	}
	if exportFile(path, "不可覆盖") == nil {
		t.Fatal("export overwrote existing file")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != raw {
		t.Fatal(err, string(got))
	}
}

// The HTML export is a standalone page: no script, no external file, the
// note's own title escaped, the front matter left out, and the preview's look.
func TestExportHTMLIsAStandalonePage(t *testing.T) {
	page := exportHTMLDocument("甲 <b>&", "---\ntitle: 私密\n---\n# 标题\n\n**粗**与`代码`\n\n- 一\n- 二\n")
	for _, want := range []string{
		"<!DOCTYPE html>", `<meta charset="utf-8">`, "<title>甲 &lt;b&gt;&amp;</title>",
		"#28785A", "prefers-color-scheme:dark", "<h1", "<b>", "<code>", "<li",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page has no %q", want)
		}
	}
	for _, unwanted := range []string{"<script", "私密", "http://", "https://cdn"} {
		if strings.Contains(page, unwanted) {
			t.Fatalf("the page carries %q", unwanted)
		}
	}
	if !strings.HasSuffix(page, "</html>\n") {
		t.Fatal("the page is not closed")
	}
	// The file itself is written as it is, and never over an existing one.
	path := filepath.Join(t.TempDir(), "导出.html")
	if err := exportFile(path, page); err != nil {
		t.Fatal(err)
	}
	if exportFile(path, "不可覆盖") == nil {
		t.Fatal("the HTML export overwrote an existing file")
	}
}

// A note with formulas and a Mermaid diagram exports as a real page: no empty
// image placeholders, the scripts and KaTeX styles inlined so it renders
// offline.
func TestExportHTMLRendersMathAndMermaid(t *testing.T) {
	md := "一张流程图：\n\n```mermaid\ngraph TD\nA-->B\n```\n\n一个公式：\n\n$$\n\\phi = \\frac{1+\\sqrt{5}}{2}\n$$\n"
	page := exportHTMLDocument("公式与图", md)
	for _, want := range []string{
		`class="language-mermaid"`,
		"renderMathInElement",
		"mermaid.run",
		"data:font/woff2;base64,",
		"KaTeX",
		"$$",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("exported page has no %q", want)
		}
	}
	if strings.Contains(page, `src=""`) {
		t.Fatal("exported page still has an empty image placeholder")
	}
	for _, external := range []string{`<script src=`, `<link rel="stylesheet" href="http`, `src="http`} {
		if strings.Contains(page, external) {
			t.Fatalf("exported page loads an external resource: %q", external)
		}
	}
}
