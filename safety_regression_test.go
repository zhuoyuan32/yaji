package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMutationCommitsSessionAfterScanFailure(t *testing.T) {
	a, tt := newUITest(t)
	blocked := filepath.Join(a.lib.root, "不可读目录")
	if err := os.Mkdir(blocked, 0000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(blocked, 0700)
	if _, _, err := a.lib.scan(); err == nil {
		t.Skip("platform does not enforce directory permissions")
	}
	n := a.current.Peek()
	a.title.Set("改名后")
	a.rename()
	settleIO(t, a, tt)
	if n.path != "改名后.md" || a.sessions["改名后.md"] != n || a.sessions["甲.md"] != nil {
		t.Fatal("rename left stale session", n.path)
	}
	n.doc.InsertText("改名后保存")
	a.edited(n)
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	if !strings.Contains(read(t, a.lib, "改名后.md").Body, "改名后保存") {
		t.Fatal("rename saved wrong file")
	}
	a.trash()
	settleIO(t, a, tt)
	if a.current.Peek() != nil || len(a.sessions) != 0 || a.lastTrash == "" {
		t.Fatal("trash left stale session")
	}
	a.restore()
	settleIO(t, a, tt)
	if a.lastTrash != "" {
		t.Fatal("restore left stale trash selection")
	}
	if _, err := os.Stat(filepath.Join(a.lib.root, "改名后.md")); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewDisablesFormattingMenu(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	if n.source {
		n.toggleMode()
		a.epoch.Update(func(v int) int { return v + 1 })
		tt.Frame()
	}
	original := n.body()
	a.togglePreview()
	tt.Frame()
	// The format menu must not reach a read-only preview.
	a.formatShortcut(func(n *editorSession) { n.doc.ToggleBold() })
	if n.body() != original || n.dirty {
		t.Fatal("format menu edited read-only preview")
	}
	if !a.flush() || read(t, a.lib, n.path).Body != original {
		t.Fatal("preview menu changed disk")
	}
}
