package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A .txt is a note, as the original's storage.allowedExtensions has it since
// always: the library lists it, opens it, saves it, renames it and trashes it
// like the Markdown around it.
func TestTxtNotesBehaveLikeMarkdown(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "便条.txt", "第一行\n第二行\n")
	put(t, l, "笔记.md", "# 笔记\n")

	notes, _, err := l.scan()
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, n := range notes {
		titles = append(titles, n.Path)
	}
	if len(titles) != 2 {
		t.Fatalf("the library lists %v", titles)
	}

	// Reading and saving keep the file's own extension and bytes.
	snap := read(t, l, "便条.txt")
	if snap.Body != "第一行\n第二行\n" {
		t.Fatalf("read %q", snap.Body)
	}
	if _, err := l.save("便条.txt", snap.Revision, "第一行改过\n第二行\n"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, l, "便条.txt").Body; got != "第一行改过\n第二行\n" {
		t.Fatalf("save wrote %q", got)
	}

	// Renaming keeps the extension it found.
	renamed, err := l.rename("便条.txt", "便条改名", read(t, l, "便条.txt").Revision)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(renamed) != ".txt" || filepath.Base(renamed) != "便条改名.txt" {
		t.Fatalf("renamed to %q", renamed)
	}

	// The history keeps a .txt's revisions too, and the trash takes it.
	body := read(t, l, renamed).Body
	if _, err := l.save(renamed, read(t, l, renamed).Revision, body+"第三行\n"); err != nil {
		t.Fatal(err)
	}
	l.mu.Lock()
	revisions, histErr := l.historyLocked(renamed)
	l.mu.Unlock()
	if histErr != nil || len(revisions) < 1 {
		t.Fatalf("a .txt note has no history: %v", histErr)
	}
	if _, err := l.trash(renamed, read(t, l, renamed).Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(l.root, renamed)); !os.IsNotExist(err) {
		t.Fatal("the .txt note is still in the library")
	}
}

// New notes are Markdown whatever the library also reads, as the original's
// create writes .md.
func TestNewNotesAreMarkdown(t *testing.T) {
	l := testLibrary(t)
	rel, err := l.create("", "新笔记", "# 新笔记\n")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(rel) != ".md" {
		t.Fatalf("a new note was created as %q", rel)
	}
}
