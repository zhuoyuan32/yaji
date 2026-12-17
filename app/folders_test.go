package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestFolderNestedLifecycle(t *testing.T) {
	l := testLibrary(t)
	parent, err := l.createFolder("", "工作")
	if err != nil || parent != "工作" {
		t.Fatalf("create parent: %q %v", parent, err)
	}
	child, err := l.createFolder(parent, "项目")
	if err != nil || child != filepath.Join(parent, "项目") {
		t.Fatalf("create child: %q %v", child, err)
	}
	put(t, l, filepath.Join(child, "笔记.md"), "保留原文")
	put(t, l, filepath.Join(child, "assets", "附件.txt"), "保留附件")
	before, err := os.Stat(filepath.Join(l.root, child))
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := l.renameFolder(child+string(os.PathSeparator), "归档")
	if err != nil || renamed != filepath.Join(parent, "归档") {
		t.Fatalf("rename child: %q %v", renamed, err)
	}
	after, err := os.Stat(filepath.Join(l.root, renamed))
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("rename did not preserve directory identity: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(l.root, child)); !os.IsNotExist(err) {
		t.Fatalf("old path still exists: %v", err)
	}
	for path, want := range map[string]string{"笔记.md": "保留原文", "assets/附件.txt": "保留附件"} {
		body, err := os.ReadFile(filepath.Join(l.root, renamed, path))
		if err != nil || string(body) != want {
			t.Fatalf("content %s: %q %v", path, body, err)
		}
	}
	// Trashing a folder is covered by the darwin-only folder trash test: it
	// needs a Trash directory of its own. Here only the tree is checked.
	_, err = l.createFolder(renamed, "空目录")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.createFolder(renamed, "另一目录"); err != nil {
		t.Fatal(err)
	}
	_, folders, err := l.scan()
	if err != nil || len(folders) != 5 {
		t.Fatalf("scan folders: %v %v", folders, err)
	}
}

func TestFolderExistingTargetsRejected(t *testing.T) {
	for _, kind := range []string{"empty directory", "nonempty directory", "file", "symlink", "dangling symlink", "same name"} {
		t.Run(kind, func(t *testing.T) {
			l := testLibrary(t)
			src, err := l.createFolder("", "来源")
			if err != nil {
				t.Fatal(err)
			}
			put(t, l, filepath.Join(src, "原文.md"), "原文")
			name := "目标"
			target := filepath.Join(l.root, name)
			switch kind {
			case "empty directory", "nonempty directory":
				err = os.Mkdir(target, 0755)
				if err == nil && kind == "nonempty directory" {
					put(t, l, "目标/原文.md", "目标原文")
				}
			case "file":
				err = os.WriteFile(target, []byte("目标原文"), 0644)
			case "symlink":
				err = os.Symlink(t.TempDir(), target)
			case "dangling symlink":
				err = os.Symlink(filepath.Join(t.TempDir(), "missing"), target)
			case "same name":
				name = src
				target = filepath.Join(l.root, src)
			}
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(target)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := l.createFolder("", name); err == nil {
				t.Fatal("create accepted existing target")
			}
			if _, err := l.renameFolder(src, name); err == nil {
				t.Fatal("rename accepted existing target")
			}
			after, err := os.Lstat(target)
			if err != nil || !os.SameFile(before, after) {
				t.Fatalf("target was replaced: %v", err)
			}
			if got := read(t, l, filepath.Join(src, "原文.md")).Body; got != "原文" {
				t.Fatalf("source changed: %q", got)
			}
		})
	}
}

// A folder action must never take a file or a folder that is not there; what a
// real folder does when trashed is in the darwin-only folder trash test.
func TestFolderRemoveRejectsFilesAndMissing(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "file.md", "保留")
	for _, rel := range []string{"file.md", "missing"} {
		if _, err := l.trashFolder(rel); err == nil {
			t.Fatalf("trash accepted %q", rel)
		}
		if _, err := l.renameFolder(rel, "new"); err == nil {
			t.Fatalf("rename accepted %q", rel)
		}
		if _, err := l.createFolder(rel, "new"); err == nil {
			t.Fatalf("create accepted parent %q", rel)
		}
	}
	if got := read(t, l, "file.md").Body; got != "保留" {
		t.Fatal("regular file changed")
	}
}

func TestFolderUnsafePathsRejected(t *testing.T) {
	l := testLibrary(t)
	outside := t.TempDir()
	for _, rel := range []string{"safe", ".hidden", "i", "assets", "safe/i", "safe/assets"} {
		if err := os.MkdirAll(filepath.Join(l.root, rel), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(l.root, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "missing"), filepath.Join(l.root, "dangling")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"..", "../escape", outside, l.root,
		".hidden", ".hidden/../safe", "safe/.hidden", "safe/..",
		"i", "assets", "safe/i", "safe/assets", "i/../safe",
		"alias", "alias/child", "alias/../safe", "dangling", "dangling/child",
		"safe\\child", "bad\x00path",
	} {
		t.Run(rel, func(t *testing.T) {
			if _, err := l.createFolder(rel, "new"); err == nil {
				t.Fatalf("create accepted parent %q", rel)
			}
			if _, err := l.renameFolder(rel, "new"); err == nil {
				t.Fatalf("rename accepted %q", rel)
			}
			if _, err := l.trashFolder(rel); err == nil {
				t.Fatalf("trash accepted %q", rel)
			}
		})
	}
	for _, rel := range []string{"", ".", "safe/.."} {
		if _, err := l.renameFolder(rel, "new"); err == nil {
			t.Fatalf("renamed root via %q", rel)
		}
		if _, err := l.trashFolder(rel); err == nil {
			t.Fatalf("trashed root via %q", rel)
		}
	}
	for _, name := range []string{"", ".", "..", ".hidden", "i", "assets", "a/b", "a\\b", " name", "name ", "a\n", "a\r", "a\x00"} {
		if _, err := l.createFolder("safe", name); err == nil {
			t.Fatalf("create accepted name %q", name)
		}
		if _, err := l.renameFolder("safe", name); err == nil {
			t.Fatalf("rename accepted name %q", name)
		}
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("outside directory changed: %v %v", entries, err)
	}
	for _, rel := range []string{"safe", ".hidden", "i", "assets", "safe/i", "safe/assets"} {
		if info, err := os.Stat(filepath.Join(l.root, rel)); err != nil || !info.IsDir() {
			t.Fatalf("protected directory %q changed: %v", rel, err)
		}
	}
}

func TestFolderConcurrentCreateHasOneWinner(t *testing.T) {
	l := testLibrary(t)
	const workers = 12
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := l.createFolder("", "same")
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("successful creates: %d", winners)
	}
}
