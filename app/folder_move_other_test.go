//go:build !darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUnsupportedFolderMoveLeavesHistoryUntouched(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "源/笔记.md", "保留原文")
	addManagementHistory(t, l, "源/笔记.md", []byte("旧版"), time.Unix(1700000000, 0))
	if err := os.Mkdir(filepath.Join(l.root, "目标"), 0755); err != nil {
		t.Fatal(err)
	}
	identity, err := l.folderIdentity("源")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.moveFolder("源", "目标", identity); err == nil {
		t.Fatal("unsupported platform moved folder")
	}
	entries, err := os.ReadDir(filepath.Join(l.root, ".yaji-history"))
	if err != nil || len(entries) != 1 || read(t, l, "源/笔记.md").Body != "保留原文" {
		t.Fatal("unsupported move changed history or source", entries, err)
	}
}
