package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The reading view is the original's renderer set, in Go: GitHub's tables, task
// lists and alerts, footnotes, TeX math and inline images. It reads the note and
// never writes it.
func TestReadingViewRendersGitHubExtensionsAndMath(t *testing.T) {
	a, tt := newUITest(t)
	body := strings.Join([]string{
		"# 渲染",
		"",
		"| 列 | 值 |",
		"| --- | --- |",
		"| 甲 | 1 |",
		"",
		"> [!NOTE]",
		"> 提示内容",
		"",
		"- [x] 已经做完",
		"- [ ] 还没做",
		"",
		"脚注引用[^1]，行内公式 $a^2+b^2=c^2$。",
		"",
		"$$",
		`\frac{1}{2}`,
		"$$",
		"",
		"[^1]: 脚注正文",
		"",
	}, "\n")
	put(t, a.lib, "渲染.md", body)
	a.open("渲染.md")
	settleIO(t, a, tt)
	a.workspace.previewOnly.Set(true)
	tt.Frame()
	tt.Frame()

	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"渲染", "甲", "提示内容", "已经做完", "还没做", "脚注正文"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("the reading view is missing %q:\n%s", want, texts)
		}
	}
	// Formulas are drawn as TeX lays them out since 0.9.5 — a display one as a
	// block, one within a line as an object of the line — so neither is the
	// flattened glyphs they used to be. TestInlineMathIsAnObjectOfTheLine and
	// mathlayout_test.go measure the boxes themselves.
	for _, gone := range []string{"1/2", "a²+b²=c²"} {
		if strings.Contains(texts, gone) {
			t.Fatalf("the formula was flattened into glyphs again (%q):\n%s", gone, texts)
		}
	}
	if got := read(t, a.lib, "渲染.md").Body; got != body {
		t.Fatalf("the preview rewrote the note: %q", got)
	}
	if n := a.current.Peek(); n == nil || n.doc.Text().Markdown() == "" {
		t.Fatal("the editor document was dropped")
	}
}

// An image reference in the reading view is resolved the way the original's
// webview resolves it, and a remote one is refused rather than fetched.
func TestReadingViewResolvesImagesInsideTheLibraryOnly(t *testing.T) {
	a, _ := newUITest(t)
	writePreviewPNG(t, a.lib.root+"/工作/图.png", 40, 30)
	if err := os.MkdirAll(filepath.Join(a.lib.root, "i"), 0755); err != nil {
		t.Fatal(err)
	}
	writePreviewPNG(t, a.lib.root+"/i/根图.png", 20, 20)
	if abs, err := a.resolvePreviewImagePath("工作/乙.md", "图.png"); err != nil || !strings.HasSuffix(abs, "工作/图.png") {
		t.Fatalf("resolve = %q %v", abs, err)
	}
	if abs, err := a.resolvePreviewImagePath("工作/乙.md", "/i/根图.png"); err != nil || !strings.HasSuffix(abs, "i/根图.png") {
		t.Fatalf("root-relative resolve = %q %v", abs, err)
	}
	if _, err := a.resolvePreviewImagePath("工作/乙.md", "https://example.com/a.png"); err == nil {
		t.Fatal("a remote image was resolved")
	}
	if _, err := a.resolvePreviewImagePath("工作/乙.md", "../../etc/passwd"); err == nil {
		t.Fatal("a path outside the library was resolved")
	}
}
