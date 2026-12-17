//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The move to the Trash across volumes, run against a directory on another
// volume when one is named: a library on a disk outside the startup disk cannot
// be renamed into ~/.Trash, and the move copies it across and deletes instead.
//
//	YA_CROSS_VOLUME_DIR=/Volumes/usb/probe go test -run TestTheTrashTakesAFolderFromAnotherVolume -v
func TestTheTrashTakesAFolderFromAnotherVolume(t *testing.T) {
	dir := os.Getenv("YA_CROSS_VOLUME_DIR")
	if dir == "" {
		t.Skip("YA_CROSS_VOLUME_DIR not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(dir, "待删目录")
	if err := os.MkdirAll(filepath.Join(inner, "子目录"), 0o755); err != nil {
		t.Fatal(err)
	}
	note := "# 跨卷探针\n"
	if err := os.WriteFile(filepath.Join(inner, "笔记.md"), []byte(note), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "子目录", "内层.md"), []byte(note), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := moveToSystemTrash(inner); err != nil {
		t.Fatalf("move to the Trash: %v", err)
	}
	trash, err := trashDir()
	if err != nil {
		t.Fatal(err)
	}
	// The folder landed in the Trash with what it held; the original is gone.
	// The Trash is read entry by entry — a listing of it is not allowed — so
	// the names the move picks are tried in turn.
	var landed string
	for n := -1; n < 10 && landed == ""; n++ {
		name := "待删目录"
		if n >= 0 {
			name = "待删目录_" + string(rune('0'+n))
		}
		candidate := filepath.Join(trash, name)
		if body, err := os.ReadFile(filepath.Join(candidate, "笔记.md")); err == nil && string(body) == note {
			landed = candidate
		}
	}
	if landed == "" {
		t.Fatalf("no 待删目录 in %s with its note", trash)
	}
	defer os.RemoveAll(landed)
	if _, err := os.Stat(filepath.Join(landed, "子目录", "内层.md")); err != nil {
		t.Fatalf("the nested file did not come across: %v", err)
	}
	if _, err := os.Stat(inner); !os.IsNotExist(err) {
		t.Fatalf("the original folder is still there: %v", err)
	}
	t.Logf("moved to %s", landed)
}
