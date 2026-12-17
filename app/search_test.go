package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFullTextSearchBeyondPreviewAndNestedScope(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "工作", "深入"), 0700); err != nil {
		t.Fatal(err)
	}
	body := "# 长文\n" + strings.Repeat("普通正文\n", 15000) + "末尾火星🚀 AlphaBeta\n"
	if err := os.WriteFile(filepath.Join(root, "工作", "深入", "长文.md"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	lib, err := openLibrary(root)
	if err != nil {
		t.Fatal(err)
	}
	notes, folders, err := lib.scan()
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"火星", "ALPHABETA 火星", "工作 火星", "🚀"} {
		got := buildGallery(notes, folders, "工作", query, nil)
		if len(got) != 1 || !strings.Contains(strings.Join(got[0].Lines, ""), "火星") {
			t.Fatalf("query %q: %+v", query, got)
		}
	}
	if len(buildGallery(notes, folders, "别的", "火星", nil)) != 0 {
		t.Fatal("escaped folder scope")
	}
	if len(buildGallery(notes, folders, "*", "火星 不存在", nil)) != 0 {
		t.Fatal("terms not ANDed")
	}
	if len(buildGallery(notes, folders, "工作", "", nil)) != 1 || !buildGallery(notes, folders, "工作", "", nil)[0].Folder {
		t.Fatal("ordinary folder hierarchy changed")
	}
	if data, err := os.ReadFile(filepath.Join(root, "工作", "深入", "长文.md")); err != nil || string(data) != body {
		t.Fatal("search changed source", err)
	}
}

func TestSearchEnterPreservesConflictedEditor(t *testing.T) {
	a, tt := newUITest(t)
	a.open("工作/乙.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	n.doc.InsertText("必须保留的本地编辑")
	a.edited(n)
	external := "外部修改不可覆盖\n"
	if err := os.WriteFile(filepath.Join(a.lib.root, n.path), []byte(external), 0600); err != nil {
		t.Fatal(err)
	}
	a.query.Set("其他关键词")
	a.submitSearch()
	tt.Frame()
	if a.current.Peek() != n || !strings.Contains(n.body(), "必须保留的本地编辑") || !n.dirty {
		t.Fatal("conflicted editor was discarded")
	}
	if got, err := os.ReadFile(filepath.Join(a.lib.root, n.path)); err != nil || string(got) != external {
		t.Fatal("external content overwritten", err)
	}
}

func TestSearchSnippetUnicodeAndPathFallback(t *testing.T) {
	n := entry{Path: "工作/中文.md", SearchText: strings.Repeat("İ😀", 40) + "目标💚" + strings.Repeat("文", 200), Lines: []string{"原摘要"}}
	snippet := strings.Join(searchPreview(n, "目标"), "")
	if !utf8.ValidString(snippet) || !strings.Contains(snippet, "目标💚") || len([]rune(snippet)) > 133 {
		t.Fatal(snippet)
	}
	if got := searchPreview(n, "工作"); len(got) != 1 || got[0] != "原摘要" {
		t.Fatal(got)
	}
}

func TestSearchSaveUpdatesIndexAndEnterKeepsQuery(t *testing.T) {
	a, tt := newUITest(t)
	a.open("工作/乙.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	n.doc.InsertText("独特保存词🚀")
	a.edited(n)
	a.query.Set("独特保存词")
	a.submitSearch()
	tt.Frame()
	if a.current.Peek() != nil || a.query.Peek() != "独特保存词" {
		t.Fatal("search navigation lost query")
	}
	if _, ok := tt.Find("打开笔记：工作/乙.md"); !ok {
		t.Fatal("saved body absent from gallery index")
	}
	a.refreshSavedMetadata("工作/乙.md", "替换内容")
	if got := buildGallery(a.notes.Peek(), a.folders.Peek(), "*", "独特保存词", nil); len(got) != 0 {
		t.Fatal("stale search body")
	}
	a.query.Set("独特保存词")
	tt.Frame()
	if _, ok := tt.Find("没有找到匹配的笔记"); !ok {
		t.Fatal("missing no results message")
	}
}
