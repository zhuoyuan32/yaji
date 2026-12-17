//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// isolateTrash points "Move to Trash" at a temporary directory, so a test never
// moves anything into the user's own Trash.
func isolateTrash(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	dir, _ = filepath.EvalSymlinks(dir)
	original := trashDir
	trashDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { trashDir = original })
	return dir
}

// The original's confirmDeleteFolder moves the folder and everything in it to
// the Trash, notes and attachments included, and only then drops it from the
// library. An empty folder goes the same way.
func TestFolderTrashMovesEverythingToTheSystemTrash(t *testing.T) {
	trash := isolateTrash(t)
	l := testLibrary(t)
	put(t, l, "工作/计划.md", "# 计划\n")
	put(t, l, "工作/附件/图说明.txt", "附件说明")
	if err := os.MkdirAll(filepath.Join(l.root, "工作", "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.root, "工作", "assets", "a.png"), []byte("png"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := l.createFolder("", "空目录"); err != nil {
		t.Fatal(err)
	}

	if _, err := l.trashFolder("工作"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(l.root, "工作")); !os.IsNotExist(err) {
		t.Fatalf("the folder is still in the library: %v", err)
	}
	moved := filepath.Join(trash, "工作")
	if body, err := os.ReadFile(filepath.Join(moved, "计划.md")); err != nil || string(body) != "# 计划\n" {
		t.Fatalf("the note did not move with its folder: %q %v", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(moved, "附件", "图说明.txt")); err != nil || string(body) != "附件说明" {
		t.Fatalf("the attachment did not move with the folder: %q %v", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(moved, "assets", "a.png")); err != nil || string(body) != "png" {
		t.Fatalf("the assets did not move with the folder: %q %v", body, err)
	}
	// The library no longer lists either note or the folder.
	notes, folders, err := l.scan()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if n.Path == "工作/计划.md" {
			t.Fatal("the trashed note is still listed")
		}
	}
	trashed := map[string]bool{"工作": true}
	for _, f := range folders {
		if trashed[f] {
			t.Fatalf("the trashed folder %q is still listed", f)
		}
	}
	if !containsFolder(folders, "空目录") {
		t.Fatal("an untouched folder left the list")
	}

	if _, err := l.trashFolder("空目录"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(trash, "空目录")); err != nil {
		t.Fatalf("the empty folder did not reach the Trash: %v", err)
	}
}

// The original's Storage.trashItem asks for "%@_%d.%@", so a second folder of the
// same name lands beside the first as "名字_0" instead of replacing it.
func TestFolderTrashKeepsBothOfTheSameName(t *testing.T) {
	trash := isolateTrash(t)
	l := testLibrary(t)
	first, err := l.createFolder("", "重名")
	if err != nil {
		t.Fatal(err)
	}
	put(t, l, filepath.Join(first, "第一篇.md"), "第一")
	if _, err := l.trashFolder(first); err != nil {
		t.Fatal(err)
	}
	second, err := l.createFolder("", "重名")
	if err != nil {
		t.Fatal(err)
	}
	put(t, l, filepath.Join(second, "第二篇.md"), "第二")
	if _, err := l.trashFolder(second); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(trash, "重名", "第一篇.md")); err != nil || string(body) != "第一" {
		t.Fatalf("the first folder was replaced: %q %v", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(trash, "重名_0", "第二篇.md")); err != nil || string(body) != "第二" {
		t.Fatalf("the second folder did not keep its own name: %q %v", body, err)
	}
}

// A missing Trash is reported, never worked around by deleting the folder.
func TestFolderTrashWithoutATrashKeepsTheFolder(t *testing.T) {
	isolateTrash(t)
	trashDir = func() (string, error) { return filepath.Join(t.TempDir(), "没有废纸篓"), nil }
	l := testLibrary(t)
	put(t, l, "保留/笔记.md", "保留")
	if _, err := l.trashFolder("保留"); err == nil {
		t.Fatal("trashed without a Trash directory")
	}
	if body, err := os.ReadFile(filepath.Join(l.root, "保留", "笔记.md")); err != nil || string(body) != "保留" {
		t.Fatalf("the folder was lost: %q %v", body, err)
	}
}

func containsFolder(folders []string, want string) bool {
	for _, f := range folders {
		if f == want {
			return true
		}
	}
	return false
}
