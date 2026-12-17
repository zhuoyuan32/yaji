package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testLibrary(t *testing.T) *library {
	t.Helper()
	l, err := openLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return l
}
func put(t *testing.T, l *library, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(l.root, path)), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.root, path), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, l *library, path string) snapshot {
	t.Helper()
	n, err := l.read(path)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSaveBacksUpOriginalAndRejectsConflict(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "工作/笔记.md", "# 原文\r\n\r\n中文 😀\r\n")
	old := read(t, l, "工作/笔记.md")
	saved, err := l.save("工作/笔记.md", old.Revision, "# 修改\n\n第二版\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, l, "工作/笔记.md"); got != saved {
		t.Fatal(got)
	}
	backups, err := filepath.Glob(filepath.Join(l.root, ".yaji-history", "*.md"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups: %v %v", backups, err)
	}
	b, err := os.ReadFile(backups[0])
	if err != nil || string(b) != old.Body {
		t.Fatalf("backup changed: %q %v", b, err)
	}
	put(t, l, "工作/笔记.md", "外部修改")
	if _, err = l.save("工作/笔记.md", saved.Revision, "本地修改"); !errors.Is(err, errConflict) {
		t.Fatalf("expected conflict: %v", err)
	}
	if got := read(t, l, "工作/笔记.md").Body; got != "外部修改" {
		t.Fatal(got)
	}
}

func TestDeletedNoteNeverRecreatedBySave(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "笔记.md", "原文")
	n := read(t, l, "笔记.md")
	if err := os.Remove(filepath.Join(l.root, "笔记.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.save("笔记.md", n.Revision, "迟到的保存"); !errors.Is(err, errConflict) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(l.root, "笔记.md")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestCreateAndRenameNeverOverwrite(t *testing.T) {
	l := testLibrary(t)
	_, err := l.create("", "甲", "甲内容")
	if err != nil {
		t.Fatal(err)
	}
	_, err = l.create("", "乙", "乙内容")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = l.create("", "甲", "覆盖"); err == nil {
		t.Fatal("create overwrote")
	}
	n := read(t, l, "甲.md")
	if _, err = l.rename("甲.md", "乙", n.Revision); err == nil {
		t.Fatal("rename overwrote")
	}
	if read(t, l, "甲.md").Body != "甲内容" || read(t, l, "乙.md").Body != "乙内容" {
		t.Fatal("content lost")
	}
	next, err := l.rename("甲.md", "丙", n.Revision)
	if err != nil || read(t, l, next).Body != "甲内容" {
		t.Fatal(next, err)
	}
}

func TestTrashAndRestoreWithNameConflict(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "工作/笔记.md", "保留原文")
	n := read(t, l, "工作/笔记.md")
	id, err := l.trash("工作/笔记.md", n.Revision)
	if err != nil {
		t.Fatal(err)
	}
	notes, _, err := l.scan()
	if err != nil || len(notes) != 0 {
		t.Fatal(notes, err)
	}
	put(t, l, "工作/笔记.md", "新文件")
	if _, err = l.restore(id); err == nil {
		t.Fatal("restore overwrote")
	}
	if read(t, l, "工作/笔记.md").Body != "新文件" {
		t.Fatal("overwritten")
	}
	if err = os.Remove(filepath.Join(l.root, "工作/笔记.md")); err != nil {
		t.Fatal(err)
	}
	path, err := l.restore(id)
	if err != nil || read(t, l, path).Body != "保留原文" {
		t.Fatal(path, err)
	}
}

func TestScanAndPathBoundaries(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "工作/正常.md", "正文")
	put(t, l, ".hidden/隐藏.md", "秘密")
	put(t, l, "i/附件.md", "附件")
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(l.root, "别名")); err != nil {
		t.Fatal(err)
	}
	notes, folders, err := l.scan()
	if err != nil || len(notes) != 1 || len(folders) != 2 {
		t.Fatal(notes, folders, err)
	}
	for _, path := range []string{"../逃逸.md", "/tmp/逃逸.md", ".yaji-history/备份.md", "别名/逃逸.md"} {
		if _, err := l.path(path); err == nil {
			t.Fatal("accepted", path)
		}
	}
	for _, title := range []string{"", "..", "../坏名称", "带/斜线", "带\\斜线", "换\n行"} {
		if _, err := l.create("", title, ""); err == nil {
			t.Fatal("accepted", title)
		}
	}
}

func TestInvalidUTF8AndBackupSymlinkRejected(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "坏文件.md", string([]byte{0xff, 0xfe}))
	if _, err := l.read("坏文件.md"); err == nil {
		t.Fatal("accepted invalid utf8")
	}
	put(t, l, "笔记.md", "原文")
	n := read(t, l, "笔记.md")
	if err := os.Symlink(t.TempDir(), filepath.Join(l.root, ".yaji-history")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.save("笔记.md", n.Revision, "修改"); err == nil {
		t.Fatal("saved through history symlink")
	}
	if !strings.Contains(read(t, l, "笔记.md").Body, "原文") {
		t.Fatal("original changed")
	}
}
