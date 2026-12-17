package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestNoteManagementMoveCopyPreserveBytes(t *testing.T) {
	l := testLibrary(t)
	body := "# 标题\r\n\r\n中文 😀\r\n"
	put(t, l, "来源/笔记.markdown", body)
	if err := os.Mkdir(filepath.Join(l.root, "目标"), 0755); err != nil {
		t.Fatal(err)
	}
	revision := digest([]byte(body))
	copied, err := l.copyNote("来源/笔记.markdown", "目标/", "副本", revision)
	if err != nil || copied != filepath.Join("目标", "副本.markdown") {
		t.Fatal(copied, err)
	}
	if read(t, l, copied).Body != body || read(t, l, "来源/笔记.markdown").Body != body {
		t.Fatal("copy changed source or content")
	}
	if _, err := l.copyNote("来源/笔记.markdown", "目标", "副本", revision); err == nil {
		t.Fatal("copy overwrote existing note")
	}
	moved, err := l.moveNote("来源/笔记.markdown", "目标//", revision)
	if err != nil || moved != filepath.Join("目标", "笔记.markdown") {
		t.Fatal(moved, err)
	}
	if read(t, l, moved).Body != body {
		t.Fatal("move changed content")
	}
	if _, err := os.Lstat(filepath.Join(l.root, "来源/笔记.markdown")); !os.IsNotExist(err) {
		t.Fatal("source still exists", err)
	}
	if got, err := l.moveNote(moved, "目标", revision); err != nil || got != moved {
		t.Fatal("same-folder move", got, err)
	}
	if _, err := l.copyNote(moved, "目标", "笔记", revision); err == nil {
		t.Fatal("same-path copy succeeded")
	}
	rootCopy, err := l.copyNote(moved, "", "根副本", revision)
	if err != nil || rootCopy != "根副本.markdown" || read(t, l, rootCopy).Body != body {
		t.Fatal(rootCopy, err)
	}
	rootMove, err := l.moveNote(moved, "", revision)
	if err != nil || rootMove != "笔记.markdown" || read(t, l, rootMove).Body != body {
		t.Fatal(rootMove, err)
	}
	if _, err := os.Lstat(filepath.Join(l.root, ".yaji-history")); !os.IsNotExist(err) {
		t.Fatal("operations without history created a history directory", err)
	}
}

func TestNoteManagementConflictsDoNotChangeNotes(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "源/笔记.md", "源")
	put(t, l, "目标/笔记.md", "目标")
	revision := digest([]byte("源"))
	if _, err := l.moveNote("源/笔记.md", "目标", revision); !os.IsExist(err) {
		t.Fatal("expected destination collision", err)
	}
	for _, op := range []func() (string, error){
		func() (string, error) { return l.moveNote("源/笔记.md", "", "stale") },
		func() (string, error) { return l.moveNote("源/笔记.md", "源", "stale") },
		func() (string, error) { return l.copyNote("源/笔记.md", "", "副本", "stale") },
		func() (string, error) { return l.moveNote("缺失.md", "", revision) },
		func() (string, error) { return l.copyNote("缺失.md", "", "副本", revision) },
	} {
		if _, err := op(); !errors.Is(err, errConflict) {
			t.Fatal("expected source conflict", err)
		}
	}
	if read(t, l, "源/笔记.md").Body != "源" || read(t, l, "目标/笔记.md").Body != "目标" {
		t.Fatal("conflicting operation changed notes")
	}
	put(t, l, "损坏.md", string([]byte{0xff}))
	badRevision := digest([]byte{0xff})
	if _, err := l.moveNote("损坏.md", "目标", badRevision); err == nil {
		t.Fatal("moved invalid UTF-8")
	}
	if _, err := l.copyNote("损坏.md", "目标", "损坏副本", badRevision); err == nil {
		t.Fatal("copied invalid UTF-8")
	}
}

func TestNoteManagementPathBoundaries(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "正常.md", "正文")
	for _, name := range []string{"目录", "i", "assets", ".隐藏"} {
		if err := os.Mkdir(filepath.Join(l.root, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(l.root, "链接")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(l.root, "正常.md"), filepath.Join(l.root, "链接.md")); err != nil {
		t.Fatal(err)
	}
	revision := digest([]byte("正文"))
	for _, folder := range []string{"..", "../逃逸", outside, ".", ".隐藏", "i", "assets", "i/../目录", ".隐藏/../目录", "链接", "链接/../目录", "目录/../目录", "缺失", "正常.md"} {
		t.Run("destination:"+folder, func(t *testing.T) {
			if _, err := l.moveNote("正常.md", folder, revision); err == nil {
				t.Fatal("move accepted unsafe folder")
			}
			if _, err := l.copyNote("正常.md", folder, "副本", revision); err == nil {
				t.Fatal("copy accepted unsafe folder")
			}
		})
	}
	for _, rel := range []string{"../正常.md", filepath.Join(outside, "正常.md"), ".隐藏/笔记.md", "i/笔记.md", "assets/笔记.md", "链接/笔记.md", "链接.md", "i/../正常.md", ".隐藏/../正常.md", "目录/../正常.md", "目录.md"} {
		if rel == "目录.md" {
			if err := os.Mkdir(filepath.Join(l.root, rel), 0755); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := l.moveNote(rel, "目录", revision); err == nil {
			t.Fatal("move accepted unsafe source", rel)
		}
		if _, err := l.copyNote(rel, "目录", "副本", revision); err == nil {
			t.Fatal("copy accepted unsafe source", rel)
		}
		if rel != "目录.md" {
			if _, err := l.history(rel); err == nil {
				t.Fatal("history accepted unsafe path", rel)
			}
			if _, err := l.readHistory(rel, revision); err == nil {
				t.Fatal("readHistory accepted unsafe path", rel)
			}
		}
	}
	for _, title := range []string{"", ".隐藏", "../逃逸", "坏/名称", "坏\\名称", "换\n行"} {
		if _, err := l.copyNote("正常.md", "目录", title, revision); err == nil {
			t.Fatal("accepted invalid title", title)
		}
	}
	if read(t, l, "正常.md").Body != "正文" {
		t.Fatal("boundary checks changed source")
	}
}

func addManagementHistory(t *testing.T, l *library, rel string, body []byte, date time.Time) string {
	t.Helper()
	revision := digest(body)
	name := filepath.Join(".yaji-history", historyFilename(rel, revision))
	put(t, l, name, string(body))
	path := filepath.Join(l.root, name)
	if err := os.Chtimes(path, date, date); err != nil {
		t.Fatal(err)
	}
	return revision
}

func TestNoteManagementHistoryFiltersAndSorts(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "笔记.md", "当前")
	base := time.Unix(1700000000, 0)
	old := addManagementHistory(t, l, "笔记.md", []byte("旧版"), base)
	newer := []string{
		addManagementHistory(t, l, "笔记.md", []byte("新版甲"), base.Add(time.Hour)),
		addManagementHistory(t, l, "笔记.md", []byte("新版乙"), base.Add(time.Hour)),
	}
	sort.Strings(newer)
	want := append(newer, old)
	other := addManagementHistory(t, l, "其他.md", []byte("其他笔记"), base)
	invalidUTF8 := addManagementHistory(t, l, "笔记.md", []byte{0xff}, base)
	corrupt := digest([]byte("原始版本"))
	put(t, l, filepath.Join(".yaji-history", historyFilename("笔记.md", corrupt)), "被篡改")
	put(t, l, filepath.Join(".yaji-history", digest([]byte("笔记.md"))+"-invalid.md"), "无效名称")
	dirRevision := digest([]byte("目录"))
	if err := os.Mkdir(filepath.Join(l.root, ".yaji-history", historyFilename("笔记.md", dirRevision)), 0700); err != nil {
		t.Fatal(err)
	}
	linkRevision := digest([]byte("当前"))
	if err := os.Symlink(filepath.Join(l.root, "笔记.md"), filepath.Join(l.root, ".yaji-history", historyFilename("笔记.md", linkRevision))); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 3; attempt++ {
		entries, err := l.history("笔记.md")
		if err != nil || len(entries) != len(want) {
			t.Fatal(entries, err)
		}
		for i, entry := range entries {
			if entry.Revision != want[i] {
				t.Fatalf("unstable history order: %v, want %v", entries, want)
			}
			snap, err := l.readHistory("笔记.md", entry.Revision)
			if err != nil || digest([]byte(snap.Body)) != entry.Revision || int64(len(snap.Body)) != entry.Size {
				t.Fatal(entry, snap, err)
			}
			wantDate := base.Add(time.Hour)
			if entry.Revision == old {
				wantDate = base
			}
			if !entry.Date.Equal(wantDate) {
				t.Fatal("incorrect mtime", entry)
			}
		}
	}
	for _, revision := range []string{other, invalidUTF8, corrupt, dirRevision, linkRevision, "../escape", strings.Repeat("a", 63), strings.Repeat("G", 64)} {
		if _, err := l.readHistory("笔记.md", revision); err == nil {
			t.Fatal("accepted invalid or unrelated history", revision)
		}
	}
}

func TestNoteManagementMissingAndSymlinkHistoryDirectory(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "笔记.md", "正文")
	entries, err := l.history("笔记.md")
	if err != nil || entries == nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	if _, err := l.readHistory("笔记.md", digest([]byte("旧版"))); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(l.root, ".yaji-history")); !os.IsNotExist(err) {
		t.Fatal("read created history directory", err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(l.root, ".yaji-history")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.history("笔记.md"); err == nil {
		t.Fatal("listed symlink history directory")
	}
	if _, err := l.readHistory("笔记.md", digest([]byte("旧版"))); err == nil {
		t.Fatal("read symlink history directory")
	}
	if _, err := l.moveNote("笔记.md", "", digest([]byte("正文"))); err != nil {
		t.Fatal("same-path no-op should not need history", err)
	}
	if _, err := l.rename("笔记.md", "改名", digest([]byte("正文"))); err == nil {
		t.Fatal("rename ignored unsafe history directory")
	}
	if read(t, l, "笔记.md").Body != "正文" {
		t.Fatal("failed rename changed source")
	}
}

func TestNoteManagementMoveAndRenameCarryHistory(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "笔记.md", "第一版\r\n")
	old := read(t, l, "笔记.md")
	current, err := l.save("笔记.md", old.Revision, "第二版\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(l.root, "目标"), 0755); err != nil {
		t.Fatal(err)
	}
	before, err := l.history("笔记.md")
	if err != nil || len(before) != 1 {
		t.Fatal(before, err)
	}
	moved, err := l.moveNote("笔记.md", "目标", current.Revision)
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := l.rename(moved, "改名", current.Revision)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"笔记.md", moved, renamed} {
		entries, err := l.history(rel)
		if err != nil || !reflect.DeepEqual(entries, before) {
			t.Fatal("history not preserved", rel, entries, err)
		}
		snap, err := l.readHistory(rel, old.Revision)
		if err != nil || snap != old {
			t.Fatal(rel, snap, err)
		}
	}
	if read(t, l, renamed) != current {
		t.Fatal("move or rename changed current content")
	}
	// Safe copying keeps the carried snapshots independent of later writes
	// through an old path, while retaining all original history files.
	put(t, l, filepath.Join(".yaji-history", historyFilename("笔记.md", old.Revision)), "外部篡改")
	if snap, err := l.readHistory(renamed, old.Revision); err != nil || snap != old {
		t.Fatal("old history inode changed carried history", snap, err)
	}
}

func TestNoteManagementHistoryConflictBlocksMovement(t *testing.T) {
	for _, operation := range []string{"move", "rename"} {
		for _, destination := range []string{"corrupt", "symlink", "identical"} {
			t.Run(operation+"/"+destination, func(t *testing.T) {
				l := testLibrary(t)
				put(t, l, "笔记.md", "当前")
				if err := os.Mkdir(filepath.Join(l.root, "目标"), 0755); err != nil {
					t.Fatal(err)
				}
				revision := addManagementHistory(t, l, "笔记.md", []byte("旧版"), time.Unix(1700000000, 0))
				target := "改名.md"
				if operation == "move" {
					target = filepath.Join("目标", "笔记.md")
				}
				dstHistory := filepath.Join(l.root, ".yaji-history", historyFilename(target, revision))
				wantBody := "冲突内容"
				switch destination {
				case "symlink":
					if err := os.Symlink(filepath.Join(l.root, ".yaji-history", historyFilename("笔记.md", revision)), dstHistory); err != nil {
						t.Fatal(err)
					}
				case "identical":
					wantBody = "旧版"
					fallthrough
				default:
					if err := os.WriteFile(dstHistory, []byte(wantBody), 0600); err != nil {
						t.Fatal(err)
					}
				}
				var err error
				if operation == "move" {
					_, err = l.moveNote("笔记.md", "目标", digest([]byte("当前")))
				} else {
					_, err = l.rename("笔记.md", "改名", digest([]byte("当前")))
				}
				if destination == "identical" {
					if err != nil || read(t, l, target).Body != "当前" {
						t.Fatal("identical history should be reusable", err)
					}
				} else {
					if err == nil || read(t, l, "笔记.md").Body != "当前" {
						t.Fatal("history conflict did not block movement", err)
					}
					if _, err := os.Lstat(filepath.Join(l.root, target)); !os.IsNotExist(err) {
						t.Fatal("failed movement created target note", err)
					}
				}
				if destination != "symlink" {
					b, err := os.ReadFile(dstHistory)
					if err != nil || string(b) != wantBody {
						t.Fatal("destination history overwritten", string(b), err)
					}
				}
				if snap, err := l.readHistory("笔记.md", revision); err != nil || snap.Body != "旧版" {
					t.Fatal("source history changed", snap, err)
				}
			})
		}
	}
}
