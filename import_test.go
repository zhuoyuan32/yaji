package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The import scan mirrors the original's: folders are walked, Markdown comes
// in, and the attachment folders, the library's own trash, hidden entries and
// everything that is not Markdown are left behind.
func TestImportScanFindsTheNotesOnly(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.md", "# 甲\n")
	write("sub/b.markdown", "# 乙\n")
	write("sub/deep/c.md", "# 丙\n")
	write("sub/deep/note.txt", "也是笔记\n")
	write("sub/deep/pic.png", "\x89PNG")
	write("i/附件.md", "附件目录\n")
	write("files/附件.md", "附件目录\n")
	write(".Trash/删掉的.md", "废纸篓\n")
	write(".hidden/隐藏.md", "隐藏\n")

	files := importableFiles([]string{dir})
	var names []string
	for _, f := range files {
		rel, err := filepath.Rel(dir, f)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, filepath.ToSlash(rel))
	}
	sort.Strings(names)
	want := []string{"a.md", "sub/b.markdown", "sub/deep/c.md", "sub/deep/note.txt"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("importable = %v, want %v", names, want)
	}

	// A note of any extension the library reads is taken; anything else is not.
	if got := importableFiles([]string{filepath.Join(dir, "sub", "deep", "note.txt")}); len(got) != 1 {
		t.Fatalf("a .txt note was not taken: %v", got)
	}
	if got := importableFiles([]string{filepath.Join(dir, "sub", "deep", "pic.png")}); len(got) != 0 {
		t.Fatalf("a picture was taken: %v", got)
	}
	// The same file picked twice is imported once.
	once := filepath.Join(dir, "a.md")
	if got := importableFiles([]string{once, once}); len(got) != 1 {
		t.Fatalf("duplicate pick = %v", got)
	}
}

// Importing copies the bytes and never overwrites: a name already in the folder
// gains a number.
func TestImportCopiesWithoutOverwriting(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "已有.md", "库里原来的\n")

	src := filepath.Join(t.TempDir(), "已有.md")
	if err := os.WriteFile(src, []byte("# 导入的\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := l.importFile("", src)
	if err != nil {
		t.Fatal(err)
	}
	if first != "已有 2.md" {
		t.Fatalf("first import = %q, want 已有 2.md", first)
	}
	second, err := l.importFile("", src)
	if err != nil {
		t.Fatal(err)
	}
	if second != "已有 3.md" {
		t.Fatalf("second import = %q", second)
	}
	if got := read(t, l, "已有.md").Body; got != "库里原来的\n" {
		t.Fatalf("the existing note was rewritten: %q", got)
	}
	if got := read(t, l, first).Body; got != "# 导入的\n" {
		t.Fatalf("imported bytes changed: %q", got)
	}
	// A folder of its own takes the copy, and its own name.
	if err := os.MkdirAll(filepath.Join(l.root, "资料"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub, err := l.importFile("资料", src)
	if err != nil {
		t.Fatal(err)
	}
	if sub != filepath.Join("资料", "已有.md") {
		t.Fatalf("import into a folder = %q", sub)
	}
}

// A file that is not UTF-8 text is refused rather than written into the library.
func TestImportRefusesBinary(t *testing.T) {
	l := testLibrary(t)
	src := filepath.Join(t.TempDir(), "图.md")
	if err := os.WriteFile(src, []byte{0xff, 0xfe, 0x00}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := l.importFile("", src); err == nil {
		t.Fatal("a binary file was imported")
	}
	if _, _, err := l.scan(); err != nil {
		t.Fatal(err)
	}
	if len(listNotes(t, l)) != 0 {
		t.Fatal("a binary file reached the library")
	}
}

// listNotes is the note paths the library lists now.
func listNotes(t *testing.T, l *library) []string {
	t.Helper()
	notes, _, err := l.scan()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(notes))
	for _, n := range notes {
		out = append(out, n.Path)
	}
	return out
}
