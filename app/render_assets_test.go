package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The reading view is the original's own page, so the files it loads must reach
// the disk a web view can read them from.
func TestTheOriginalPageUnpacksWithItsAssets(t *testing.T) {
	dir := t.TempDir()
	root, err := renderDir(dir)
	if err != nil {
		t.Fatalf("renderDir: %v", err)
	}
	want := []string{
		"index.html",
		filepath.Join("js", "common.js"),
		filepath.Join("js", "katex.min.js"),
		filepath.Join("js", "mermaid.min.js"),
		filepath.Join("js", "plantuml-encoder.min.js"),
		filepath.Join("js", "markmap.min.js"),
		filepath.Join("js", "tocbot.min.js"),
		filepath.Join("js", "highlight.min.js"),
		filepath.Join("js", "lightense.min.js"),
		filepath.Join("css", "theme-dark.css"),
		filepath.Join("css", "theme-light.css"),
		filepath.Join("css", "typography.css"),
		"ppt.html",
	}
	for _, rel := range want {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
	}
}

// A second call must reuse what it already unpacked, not rewrite it.
func TestAnUnpackedOriginalPageIsKept(t *testing.T) {
	dir := t.TempDir()
	first, err := renderDir(dir)
	if err != nil {
		t.Fatalf("renderDir: %v", err)
	}
	page := filepath.Join(first, "index.html")
	before, err := os.Stat(page)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	second, err := renderDir(dir)
	if err != nil {
		t.Fatalf("renderDir again: %v", err)
	}
	if second != first {
		t.Fatalf("unpacked twice: %q then %q", first, second)
	}
	after, err := os.Stat(page)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("the page was written again")
	}
}

// The page carries the note through MiaoYanCommon.showNote, and the scripts it
// needs to draw formulas, diagrams, code, emoji and the table of contents.
func TestThePageTakesANoteAndRendersIt(t *testing.T) {
	page, err := renderAssets.ReadFile("web/miaoyan/index.html")
	if err != nil {
		t.Fatalf("index.html: %v", err)
	}
	for _, need := range []string{
		`id="write"`,
		"js/katex.min.js",
		"js/auto-render.min.js",
		"js/mermaid.min.js",
		"js/plantuml-encoder.min.js",
		"js/markmap.min.js",
		"js/common.js",
		"js/diagram-handler.js",
		"css/typography.css",
	} {
		if !strings.Contains(string(page), need) {
			t.Fatalf("index.html does not mention %q", need)
		}
	}
	common, err := renderAssets.ReadFile("web/miaoyan/js/common.js")
	if err != nil {
		t.Fatalf("common.js: %v", err)
	}
	if !strings.Contains(string(common), "showNote(html)") {
		t.Fatal("common.js no longer takes a note through showNote")
	}
}
