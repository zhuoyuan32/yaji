package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransferSavesAndMaintainsNoteOwnership(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	original := n.body()
	n.doc.InsertText("移动前新增 😀")
	a.edited(n)
	a.showTransfer(false)
	tt.Frame()
	if err := tt.Click("目标文件夹"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("/工作"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("确定笔记操作"); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	moved := a.current.Peek()
	if moved.path != "工作/甲.md" || a.sessions["甲.md"] != nil {
		t.Fatal("stale source ownership", moved.path)
	}
	if _, err := os.Stat(filepath.Join(a.lib.root, "甲.md")); !os.IsNotExist(err) {
		t.Fatal("source remains", err)
	}
	if !strings.Contains(read(t, a.lib, moved.path).Body, "移动前新增 😀") {
		t.Fatal("pending edit lost")
	}
	history, err := a.lib.history(moved.path)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range history {
		if v.Revision == digest([]byte(original)) {
			found = true
		}
	}
	if !found {
		t.Fatal("history did not follow moved note")
	}
	moved.doc.InsertText("移动后继续保存")
	a.edited(moved)
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	beforeCopy := read(t, a.lib, moved.path).Body
	a.showTransfer(true)
	tt.Frame()
	a.management.name.Set("独立副本")
	a.management.destination.Set("/")
	if err := tt.Click("确定笔记操作"); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	copy := a.current.Peek()
	if copy.path != "独立副本.md" || read(t, a.lib, copy.path).Body != beforeCopy {
		t.Fatal("copy content/selection wrong")
	}
	copy.doc.InsertText("仅副本新增")
	a.edited(copy)
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	if read(t, a.lib, moved.path).Body != beforeCopy {
		t.Fatal("copy edit changed source")
	}
	a.showTransfer(true)
	tt.Frame()
	a.management.name.Set("独立副本")
	a.submitTransfer()
	settleIO(t, a, tt)
	if !a.management.transferOpen.Peek() || a.current.Peek() != copy {
		t.Fatal("collision changed selection")
	}
}

func TestHistoryPreviewConfirmRestoreAndBackup(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	original := n.body()
	n.doc.InsertText("当前第二版 😀")
	a.edited(n)
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	second := read(t, a.lib, n.path)
	a.showHistory()
	settleIO(t, a, tt)
	revision := digest([]byte(original))
	if err := tt.Click("历史版本：" + revision); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	if a.management.historyBody.Peek() != original {
		t.Fatal("history preview differs")
	}
	if err := tt.Focus("历史原文预览"); err != nil {
		t.Fatal(err)
	}
	tt.Type("预览不能修改")
	if a.management.historyBody.Peek() != original || read(t, a.lib, n.path) != second {
		t.Fatal("history preview modified note")
	}
	a.restoreHistory()
	settleIO(t, a, tt)
	if read(t, a.lib, n.path) != second {
		t.Fatal("restored without confirmation")
	}
	if err := tt.Click("确认将当前笔记恢复为所选版本"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("恢复所选版本"); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	if read(t, a.lib, n.path).Body != original || a.current.Peek().body() != original {
		t.Fatal("restore failed")
	}
	previous, err := a.lib.readHistory(n.path, second.Revision)
	if err != nil || previous.Body != second.Body {
		t.Fatal("pre-restore version was not backed up", err)
	}
	tt.Resize(960, 640)
	for _, label := range []string{"笔记历史面板", "历史原文预览", "关闭笔记历史", "恢复所选版本"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 960.1 || r.Y+r.H > 640.1 {
			t.Fatalf("%s clipped: %+v", label, r)
		}
	}
}

func TestHistoryRestoreRejectsExternalChanges(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	original := n.body()
	n.doc.InsertText("本地第二版")
	a.edited(n)
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	local := n.body()
	a.showHistory()
	settleIO(t, a, tt)
	a.selectHistory(digest([]byte(original)))
	settleIO(t, a, tt)
	put(t, a.lib, n.path, "外部第三版")
	a.management.confirmRestore.Set(true)
	a.restoreHistory()
	settleIO(t, a, tt)
	if read(t, a.lib, n.path).Body != "外部第三版" || a.current.Peek().body() != local {
		t.Fatal("restore overwrote an external change")
	}
	if !a.management.historyOpen.Peek() || !strings.Contains(a.status.Peek(), "操作失败") {
		t.Fatal("conflict not reported")
	}
}
