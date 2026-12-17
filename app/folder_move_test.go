//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func moveIdentity(t *testing.T, l *library, rel string) os.FileInfo {
	t.Helper()
	info, err := l.folderIdentity(rel)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestFolderMovePreservesTreeAndHistory(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "工作/项目/笔记.markdown", "原版\r\n中文 😀\r\n")
	old := read(t, l, "工作/项目/笔记.markdown")
	if _, err := l.save("工作/项目/笔记.markdown", old.Revision, "当前版\r\n"); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{"工作/assets/图.bin": "\x00\xff", "工作/.隐藏": "保留", "工作/资料.txt": "资料", "工作簿/旁边.md": "不移动"} {
		put(t, l, path, body)
	}
	if err := os.MkdirAll(filepath.Join(l.root, "归档"), 0755); err != nil {
		t.Fatal(err)
	}
	identity := moveIdentity(t, l, "工作")
	before, err := os.Stat(filepath.Join(l.root, "工作/项目/笔记.markdown"))
	if err != nil {
		t.Fatal(err)
	}
	next, err := l.moveFolder("工作/", "归档/", identity)
	if err != nil || next != "归档/工作" {
		t.Fatal(next, err)
	}
	if _, err := os.Lstat(filepath.Join(l.root, "工作")); !os.IsNotExist(err) {
		t.Fatal("source remains", err)
	}
	after, err := os.Stat(filepath.Join(l.root, "归档/工作/项目/笔记.markdown"))
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("note identity/mtime changed", err)
	}
	if !os.SameFile(identity, moveIdentity(t, l, next)) {
		t.Fatal("directory identity changed")
	}
	for path, body := range map[string]string{"assets/图.bin": "\x00\xff", ".隐藏": "保留", "资料.txt": "资料", "项目/笔记.markdown": "当前版\r\n"} {
		b, err := os.ReadFile(filepath.Join(l.root, next, path))
		if err != nil || string(b) != body {
			t.Fatal("tree bytes changed", path, err)
		}
	}
	for _, rel := range []string{"工作/项目/笔记.markdown", "归档/工作/项目/笔记.markdown"} {
		snap, err := l.readHistory(rel, old.Revision)
		if err != nil || snap != old {
			t.Fatal("history lost", rel, snap, err)
		}
	}
	if read(t, l, "工作簿/旁边.md").Body != "不移动" {
		t.Fatal("sibling prefix moved")
	}
	// A same-parent request is a no-op, and nested folders can return to root.
	if got, err := l.moveFolder(next, "归档", identity); err != nil || got != next {
		t.Fatal(got, err)
	}
	if got, err := l.moveFolder(next, "", identity); err != nil || got != "工作" {
		t.Fatal("return to root", got, err)
	}
}

func TestFolderMoveRejectsUnsafePaths(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "源/子目录/笔记.md", "保留")
	for _, path := range []string{"目标", "i", "assets", ".隐藏"} {
		if err := os.Mkdir(filepath.Join(l.root, path), 0755); err != nil {
			t.Fatal(err)
		}
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(l.root, "链接")); err != nil {
		t.Fatal(err)
	}
	id := moveIdentity(t, l, "源")
	for _, dst := range []string{"源", "源/子目录", "源/子目录/", ".", "..", "../逃逸", outside, "i", "assets", ".隐藏", "链接", "链接/../目标", "目标/../目标", "缺失", "源/子目录/笔记.md"} {
		t.Run(dst, func(t *testing.T) {
			if _, err := l.moveFolder("源", dst, id); err == nil {
				t.Fatal("unsafe destination accepted", dst)
			}
		})
	}
	for _, src := range []string{"", ".", "..", "../逃逸", outside, "i", "assets", ".隐藏", "链接", "链接/../源", "源/../源", "源/子目录/笔记.md", "缺失"} {
		if _, err := l.moveFolder(src, "目标", id); err == nil {
			t.Fatal("unsafe source accepted", src)
		}
	}
	if _, err := l.moveFolder("源", "目标", nil); err == nil {
		t.Fatal("missing identity accepted")
	}
	if read(t, l, "源/子目录/笔记.md").Body != "保留" {
		t.Fatal("source changed")
	}
}

func TestFolderMoveExistingTargetsDoNotGainHistory(t *testing.T) {
	for _, kind := range []string{"empty", "nonempty", "file", "symlink", "dangling"} {
		t.Run(kind, func(t *testing.T) {
			l := testLibrary(t)
			put(t, l, "源/笔记.md", "当前")
			addManagementHistory(t, l, "源/笔记.md", []byte("旧版"), time.Unix(1700000000, 0))
			if err := os.Mkdir(filepath.Join(l.root, "目标"), 0755); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(l.root, "目标/源")
			var err error
			switch kind {
			case "empty", "nonempty":
				err = os.Mkdir(dst, 0755)
				if err == nil && kind == "nonempty" {
					put(t, l, "目标/源/笔记.md", "目标原文")
				}
			case "file":
				err = os.WriteFile(dst, []byte("保留目标"), 0600)
			case "symlink":
				err = os.Symlink(t.TempDir(), dst)
			case "dangling":
				err = os.Symlink(filepath.Join(t.TempDir(), "missing"), dst)
			}
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(dst)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := l.moveFolder("源", "目标", moveIdentity(t, l, "源")); !os.IsExist(err) {
				t.Fatal("expected collision", err)
			}
			after, err := os.Lstat(dst)
			if err != nil || !os.SameFile(before, after) || read(t, l, "源/笔记.md").Body != "当前" {
				t.Fatal("collision changed data", err)
			}
			entries, err := os.ReadDir(filepath.Join(l.root, ".yaji-history"))
			if err != nil || len(entries) != 1 {
				t.Fatal("rejected move mixed history", entries, err)
			}
		})
	}
}

func TestFolderMoveRejectsReplacedSourceAndBadHistory(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "源/笔记.md", "保留")
	id := moveIdentity(t, l, "源")
	if err := os.Rename(filepath.Join(l.root, "源"), filepath.Join(l.root, "旧源")); err != nil {
		t.Fatal(err)
	}
	put(t, l, "源/笔记.md", "新目录")
	if err := os.Mkdir(filepath.Join(l.root, "目标"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := l.moveFolder("源", "目标", id); err == nil {
		t.Fatal("moved a replacement source")
	}
	if read(t, l, "旧源/笔记.md").Body != "保留" || read(t, l, "源/笔记.md").Body != "新目录" {
		t.Fatal("replaced source changed")
	}
	rev := addManagementHistory(t, l, "源/笔记.md", []byte("旧历史"), time.Unix(1700000000, 0))
	put(t, l, filepath.Join(".yaji-history", historyFilename("目标/源/笔记.md", rev)), "目标历史不能覆盖")
	if _, err := l.moveFolder("源", "目标", moveIdentity(t, l, "源")); err == nil {
		t.Fatal("ignored history conflict")
	}
	if read(t, l, "源/笔记.md").Body != "新目录" {
		t.Fatal("failed history carry moved source")
	}
}

func TestDirectoryExclusiveRenameRejectsLateCollision(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"source-a", "source-b", "occupied"} {
		if err := os.Mkdir(filepath.Join(root, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := renameDirectoryExclusive(filepath.Join(root, "source-a"), filepath.Join(root, "occupied")); !os.IsExist(err) {
		t.Fatal("replaced an empty directory", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, name := range []string{"source-a", "source-b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- renameDirectoryExclusive(filepath.Join(root, name), filepath.Join(root, "winner"))
		}()
	}
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		} else if !os.IsExist(err) {
			t.Fatal(err)
		}
	}
	if winners != 1 {
		t.Fatal("concurrent exclusive renames", winners)
	}
}

func TestFolderMoveKeepsEditorSelectionAndDraftPath(t *testing.T) {
	a, tt := newUITest(t)
	a.initDraftStore(filepath.Join(t.TempDir(), "prefs.json"))
	put(t, a.lib, "归档/占位.md", "独立")
	a.folder.Set("工作")
	a.open("工作/乙.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	a.toggleSplit()
	n.doc.SetSelection(1, 3)
	doc := n.doc
	n.doc.InsertText("移动前")
	a.edited(n)
	a.showFolderDialog("move")
	a.workspace.folderDestination.Set("/归档")
	a.submitFolder()
	settleIO(t, a, tt)
	if a.current.Peek() != n || n.doc != doc || !a.splitMode.Peek() || !n.source || n.path != "归档/工作/乙.md" || a.folder.Peek() != "归档/工作" || a.sessions[n.path] != n || a.sessions["工作/乙.md"] != nil {
		t.Fatal("session ownership or reading state lost", n.path)
	}
	anchor, caret := n.doc.Selection()
	if anchor != caret || caret != 4 {
		t.Fatal("selection changed", anchor, caret)
	}
	n.doc.InsertText("移动后💚")
	a.edited(n)
	a.waitDrafts()
	records, err := a.drafts.store.list()
	if err != nil || len(records) != 1 || records[0].Path != n.path || !strings.Contains(records[0].Body, "移动后💚") {
		t.Fatal("draft retained old path", records, err)
	}
	if !a.flush() || !strings.Contains(read(t, a.lib, n.path).Body, "移动后💚") {
		t.Fatal("post-move save failed", a.status.Peek())
	}
	if _, err := os.Lstat(filepath.Join(a.lib.root, "工作")); !os.IsNotExist(err) {
		t.Fatal("save recreated old folder", err)
	}
}

func TestFolderMoveCommitsAfterScanFailure(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "归档/占位.md", "独立")
	a.folder.Set("工作")
	a.open("工作/乙.md")
	settleIO(t, a, tt)
	before := a.notes.Peek()
	n := a.current.Peek()
	blocked := filepath.Join(a.lib.root, "不可读目录")
	if err := os.Mkdir(blocked, 0000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(blocked, 0700)
	if _, _, err := a.lib.scan(); err == nil {
		t.Skip("directory permissions not enforced")
	}
	a.showFolderDialog("move")
	a.workspace.folderDestination.Set("/归档")
	a.submitFolder()
	settleIO(t, a, tt)
	if n.path != "归档/工作/乙.md" || !reflect.DeepEqual(before, a.notes.Peek()) || !strings.Contains(a.status.Peek(), "刷新失败") {
		t.Fatal("failed scan prevented ownership commit", n.path, a.status.Peek())
	}
	n.doc.InsertText("刷新失败后保存")
	a.edited(n)
	if !a.flush() || !strings.Contains(read(t, a.lib, n.path).Body, "刷新失败后保存") {
		t.Fatal("saved wrong path")
	}
}

func TestFolderMoveDialogBindingConflictAndBounds(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "归档/工作/已有.md", "保留目标")
	a.reload()
	settleIO(t, a, tt)
	a.folder.Set("工作")
	a.showFolderDialog("move")
	for _, size := range [][2]float32{{960, 640}, {1200, 800}} {
		tt.Resize(size[0], size[1])
		panel, ok := tt.Find("文件夹操作")
		if !ok {
			t.Fatal("missing panel")
		}
		for _, label := range []string{"文件夹移动目标", "取消", "移动"} {
			r, ok := tt.Find(label)
			if !ok || r.W <= 0 || r.X < panel.X || r.Y < panel.Y || r.X+r.W > panel.X+panel.W+.1 || r.Y+r.H > panel.Y+panel.H+.1 || r.Y+r.H > size[1] {
				t.Fatal("control outside panel", size, label, r, panel)
			}
		}
	}
	a.workspace.folderDestination.Set("/归档")
	a.submitFolder()
	settleIO(t, a, tt)
	if !a.workspace.folderOpen.Peek() || !strings.Contains(a.status.Peek(), "操作失败") || read(t, a.lib, "归档/工作/已有.md").Body != "保留目标" {
		t.Fatal("collision did not retain panel/data")
	}
	old := a.lib
	a.lib = testLibrary(t)
	a.submitFolder()
	if a.busy.Peek() {
		t.Fatal("stale dialog acted on another library")
	}
	a.lib = old
	a.workspace.folderOpen.Set(false)
	a.submitFolder()
	if a.busy.Peek() {
		t.Fatal("closed dialog submitted")
	}
}

func TestFolderMoveRetainsDeletedDestinationSession(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "归档/工作/乙.md", "磁盘删除后的唯一正文")
	old := newSession("归档/工作/乙.md", read(t, a.lib, "归档/工作/乙.md"))
	old.doc.SetSelection(1, 3)
	a.sessions[old.path] = old
	if err := os.RemoveAll(filepath.Join(a.lib.root, "归档/工作")); err != nil {
		t.Fatal(err)
	}
	a.folder.Set("工作")
	a.showFolderDialog("move")
	a.workspace.folderDestination.Set("/归档")
	a.submitFolder()
	settleIO(t, a, tt)
	if !a.workspace.folderOpen.Peek() || a.sessions[old.path] != old || old.body() != "磁盘删除后的唯一正文" || !strings.Contains(a.status.Peek(), "缓存") {
		t.Fatal("move discarded deleted destination buffer", a.status.Peek())
	}
	if _, err := os.Stat(filepath.Join(a.lib.root, "工作/乙.md")); err != nil {
		t.Fatal("source moved despite retained destination session", err)
	}
}

func TestFolderMoveFlushConflictPreservesBufferAndSource(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "归档/占位.md", "独立")
	a.folder.Set("工作")
	a.open("工作/乙.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	a.showFolderDialog("move")
	a.workspace.folderDestination.Set("/归档")
	n.doc.InsertText("本地不能丢失")
	a.edited(n)
	put(t, a.lib, "工作/乙.md", "外部不能覆盖")
	a.submitFolder()
	if a.busy.Peek() || !a.workspace.folderOpen.Peek() || n.path != "工作/乙.md" || !n.dirty || !strings.Contains(n.body(), "本地不能丢失") || read(t, a.lib, n.path).Body != "外部不能覆盖" {
		t.Fatal("save conflict did not block folder move", a.status.Peek())
	}
	if _, err := os.Lstat(filepath.Join(a.lib.root, "归档/工作")); !os.IsNotExist(err) {
		t.Fatal("conflicting move created target", err)
	}
}

func TestFolderMoveMigratesAllOwnedSessionsOnly(t *testing.T) {
	a, tt := newUITest(t)
	for path, body := range map[string]string{"工作/项目/丙.md": "嵌套", "工作簿/丁.md": "旁边", "归档/占位.md": "目标"} {
		put(t, a.lib, path, body)
		n := newSession(path, read(t, a.lib, path))
		a.sessions[path] = n
	}
	root := a.current.Peek()
	nested := a.sessions["工作/项目/丙.md"]
	sibling := a.sessions["工作簿/丁.md"]
	a.folder.Set("工作")
	a.showFolderDialog("move")
	a.workspace.folderDestination.Set("/归档")
	a.submitFolder()
	settleIO(t, a, tt)
	if nested.path != "归档/工作/项目/丙.md" || a.sessions[nested.path] != nested || a.sessions["工作/项目/丙.md"] != nil || sibling.path != "工作簿/丁.md" || a.sessions[sibling.path] != sibling || a.current.Peek() != root || root.path != "甲.md" {
		t.Fatal("incorrect session subtree migration")
	}
}
