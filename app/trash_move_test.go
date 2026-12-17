//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder on another volume cannot be renamed into ~/.Trash: the Finder copies
// it across and deletes the original, and the move does the same, so a library
// on a USB disk can still send a folder to the Trash.
func TestAFolderCrossesVolumesIntotheTrash(t *testing.T) {
	root := t.TempDir()
	trash := filepath.Join(root, "Trash")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		t.Fatal(err)
	}
	// The library, with a folder and everything in it.
	folder := filepath.Join(root, "note", "Trash")
	if err := os.MkdirAll(filepath.Join(folder, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "a.md"), []byte("# 甲\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "inner", "b.md"), []byte("# 乙\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(folder, "a.md"), filepath.Join(root, "hardlink-check")); err != nil {
		t.Log("hard links not available:", err)
	}
	// The copy the fallback makes, as the cross-volume move does after a
	// rename fails with EXDEV.
	target := filepath.Join(trash, "Trash")
	if err := copyTree(folder, target); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("the original folder is still there: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(target, "a.md"))
	if err != nil || string(body) != "# 甲\n" {
		t.Fatalf("a.md = %q, %v", body, err)
	}
	nested, err := os.ReadFile(filepath.Join(target, "inner", "b.md"))
	if err != nil || string(nested) != "# 乙\n" {
		t.Fatalf("inner/b.md = %q, %v", nested, err)
	}
	// The move keeps the file's permissions.
	info, err := os.Stat(filepath.Join(target, "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("a.md's mode is %v, want 0644", info.Mode().Perm())
	}
}

// A symbolic link is copied as the link it is, not as what it points at.
func TestASymlinkIsCopiedAsALink(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "file.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "file.md"), filepath.Join(src, "link.md")); err != nil {
		t.Skip("symbolic links not available:", err)
	}
	if err := copyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(dst, "link.md"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was copied as a plain file")
	}
}
