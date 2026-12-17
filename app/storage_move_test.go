package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A volume without hard links — an SMB share, a FAT disk — cannot move a note
// into the Trash the way a local one does; the note is renamed instead, with its
// bytes and its mode.
func TestANoteMovesWhereHardLinksAreNotSupported(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "note.md")
	dst := filepath.Join(root, "box", "note.md")
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		t.Fatal(err)
	}
	body := "# 甲\n\n正文\n"
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := moveByRenameOrCopy(src, dst); err != nil {
		t.Fatalf("move: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("the note is still where it was: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != body {
		t.Fatalf("the note arrived as %q, %v", got, err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("the note's mode is %v, want 0600", info.Mode().Perm())
	}
}

// The Trash of a library on a share, run where one is named:
//
//	YA_SHARED_VOLUME_DIR=/Volumes/share/probe go test -run TestTheTrashWorksOnASharedVolume -v
func TestTheTrashWorksOnASharedVolume(t *testing.T) {
	root := os.Getenv("YA_SHARED_VOLUME_DIR")
	if root == "" {
		t.Skip("YA_SHARED_VOLUME_DIR not set")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := openLibrary(root)
	if err != nil {
		t.Fatal(err)
	}
	put(t, l, "甲.md", "# 甲\n\n正文\n")
	notes, _, err := l.scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Fatalf("the library holds %d notes", len(notes))
	}
	abs, err := l.path("甲.md")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.trash("甲.md", digest(b))
	if err != nil {
		t.Fatalf("trash: %v", err)
	}
	if _, err := os.Stat(abs); !os.IsNotExist(err) {
		t.Fatalf("the note is still there: %v", err)
	}
	back, err := l.restore(id)
	if err != nil || back != "甲.md" {
		t.Fatalf("restore: %q, %v", back, err)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("the note did not come back: %v", err)
	}
}
