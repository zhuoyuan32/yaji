package main

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// The scan reports the attachments no note points at, from every folder's i/
// and files/, and keeps what a note refers to — even from a subfolder note that
// reaches its parent's i/ with ../.
func TestOrphanAttachmentsFindsTheUnreferenced(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "甲.md", "# 甲\n\n![](/i/用的.png)\n")
	put(t, l, "工作/乙.md", "# 乙\n\n![](../i/用的.png)\n\n[附件](../files/报告.pdf)\n")
	attach := func(rel string) {
		path := filepath.Join(l.root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte{0x89}, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	attach("i/用的.png")
	attach("i/没人用.png")
	attach("工作/i/工作图.png")
	attach("files/报告.pdf")
	attach("files/重复的报告.pdf")
	// Hidden entries are not candidates, and neither is a directory.
	if err := os.MkdirAll(filepath.Join(l.root, "i", "子目录", "深"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.root, "i", ".隐藏.png"), []byte{0x89}, 0o644); err != nil {
		t.Fatal(err)
	}

	orphans, err := l.orphanAttachments()
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(orphans)
	want := []string{"files/重复的报告.pdf", "i/没人用.png", "工作/i/工作图.png"}
	if len(orphans) != len(want) {
		t.Fatalf("orphans = %v, want %v", orphans, want)
	}
	for i, rel := range want {
		if filepath.ToSlash(orphans[i]) != rel {
			t.Fatalf("orphans = %v, want %v", orphans, want)
		}
	}
}

// An attachment a trashed note points at stays: restoring that note has to find
// its picture again.
func TestOrphanAttachmentsKeepWhatTrashedNotesUse(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "草稿.md", "# 草稿\n\n![](/i/存档.png)\n")
	if _, err := l.trash("草稿.md", digest([]byte("# 草稿\n\n![](/i/存档.png)\n"))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(l.root, "i"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"存档.png", "别的.png"} {
		if err := os.WriteFile(filepath.Join(l.root, "i", name), []byte{0x89}, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	orphans, err := l.orphanAttachments()
	if err != nil {
		t.Fatal(err)
	}
	if len(orphans) != 1 || filepath.Base(orphans[0]) != "别的.png" {
		t.Fatalf("orphans = %v, want only 别的.png", orphans)
	}
}

// removeAttachments moves the files it can and counts the rest, leaving the
// library's notes alone.
func TestRemoveAttachmentsCountsWhatMoved(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "甲.md", "# 甲\n")
	dir := filepath.Join(l.root, "i")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "图.png"), []byte{0x89}, 0o644); err != nil {
		t.Fatal(err)
	}
	moved, failed := l.removeAttachments([]string{"i/图.png", "i/不存在.png", "../outside.png"})
	if moved != 1 || failed != 2 {
		t.Fatalf("moved, failed = %d, %d", moved, failed)
	}
	if _, err := os.Stat(filepath.Join(dir, "图.png")); !os.IsNotExist(err) {
		t.Fatal("the attachment is still in the library")
	}
	if read(t, l, "甲.md").Body != "# 甲\n" {
		t.Fatal("the note changed")
	}
}

// The attachment folders are not browsing folders: the sidebar lists 工作 but
// never i/ or files/, and theirs is not the folder a note lands in.
func TestAttachmentFoldersStayOutOfTheSidebar(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "工作/甲.md", "# 甲\n")
	for _, dir := range []string{"i", "files", "工作/i", "工作/files"} {
		if err := os.MkdirAll(filepath.Join(l.root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_, folders, err := l.scan()
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range folders {
		if folder == "i" || folder == "files" || folder == filepath.Join("工作", "i") || folder == filepath.Join("工作", "files") {
			t.Fatalf("the sidebar lists the attachment folder %q", folder)
		}
	}
	found := false
	for _, folder := range folders {
		if folder == "工作" {
			found = true
		}
	}
	if !found {
		t.Fatalf("a real folder went missing: %v", folders)
	}
}
