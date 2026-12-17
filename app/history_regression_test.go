package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenameCollisionDoesNotMixTargetHistory(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "来源.md", "来源第一版")
	saved, err := l.save("来源.md", digest([]byte("来源第一版")), "来源第二版")
	if err != nil {
		t.Fatal(err)
	}
	put(t, l, "目标.md", "目标原文")
	if _, err = l.rename("来源.md", "目标", saved.Revision); err == nil {
		t.Fatal("rename overwrote existing note")
	}
	versions, err := l.history("目标.md")
	if err != nil || len(versions) != 0 {
		t.Fatal("rejected rename mixed source history into target", versions, err)
	}
	if read(t, l, "目标.md").Body != "目标原文" {
		t.Fatal("target changed")
	}
}

func TestFolderRenameCarriesNestedNoteHistory(t *testing.T) {
	l := testLibrary(t)
	raw := "嵌套笔记原文 😀"
	put(t, l, "工作/项目/甲.md", raw)
	if _, err := l.save("工作/项目/甲.md", digest([]byte(raw)), "第二版"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(l.root, "工作/assets"), 0755); err != nil {
		t.Fatal(err)
	}
	put(t, l, "工作/assets/attachment.md", "附件保留")
	next, err := l.renameFolder("工作", "归档")
	if err != nil || next != "归档" {
		t.Fatal(next, err)
	}
	versions, err := l.history("归档/项目/甲.md")
	if err != nil || len(versions) != 1 {
		t.Fatal(versions, err)
	}
	historical, err := l.readHistory("归档/项目/甲.md", digest([]byte(raw)))
	if err != nil || historical.Body != raw {
		t.Fatal(historical, err)
	}
	if read(t, l, "归档/assets/attachment.md").Body != "附件保留" {
		t.Fatal("attachment changed")
	}
}
