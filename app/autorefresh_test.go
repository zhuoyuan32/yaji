package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func enableRefreshTest(t *testing.T, a *notebookApp) {
	t.Helper()
	a.auto.running = true
	a.auto.lifetime++
	t.Cleanup(a.stopAutoRefresh)
}
func applyPoll(t *testing.T, a *notebookApp) {
	t.Helper()
	r := a.refreshRequest()
	w, err := a.lib.pollLibrary(a.auto.cache)
	if !a.applyAutoRefresh(r, w, err) {
		t.Fatalf("poll failed: %v / %s", err, a.status.Peek())
	}
}
func externalWrite(t *testing.T, a *notebookApp, path, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(a.lib.root, path), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestAutoRefreshExternalTreeAndSearch(t *testing.T) {
	a, tt := newUITest(t)
	enableRefreshTest(t, a)
	a.browse("*")
	settleIO(t, a, tt)
	a.query.Set("自动发现🚀")
	put(t, a.lib, "新增/深入/外部.md", "# 外部\n\n自动发现🚀\n")
	applyPoll(t, a)
	tt.Frame()
	if _, ok := tt.Find("打开笔记：新增/深入/外部.md"); !ok {
		t.Fatal("new body absent from search")
	}
	if a.query.Peek() != "自动发现🚀" || a.folder.Peek() != "*" {
		t.Fatal("navigation reset")
	}
	if err := os.Rename(filepath.Join(a.lib.root, "新增/深入/外部.md"), filepath.Join(a.lib.root, "新增/深入/移动.markdown")); err != nil {
		t.Fatal(err)
	}
	applyPoll(t, a)
	tt.Frame()
	if _, ok := tt.Find("打开笔记：新增/深入/移动.markdown"); !ok {
		t.Fatal("move not indexed")
	}
	if _, ok := tt.Find("打开笔记：新增/深入/外部.md"); ok {
		t.Fatal("old path retained")
	}
	externalWrite(t, a, "新增/深入/移动.markdown", "# 修改\n已更换关键词\n")
	applyPoll(t, a)
	tt.Frame()
	if _, ok := tt.Find("没有找到匹配的笔记"); !ok {
		t.Fatal("stale body retained")
	}
	if err := os.Remove(filepath.Join(a.lib.root, "新增/深入/移动.markdown")); err != nil {
		t.Fatal(err)
	}
	applyPoll(t, a)
	if _, ok := a.auto.cache.notes["新增/深入/移动.markdown"]; ok {
		t.Fatal("deleted file retained")
	}
}

func TestAutoRefreshCleanEditorPreservesReadingAndSelection(t *testing.T) {
	for _, mode := range []string{"rich", "source", "split", "preview", "presentation"} {
		t.Run(mode, func(t *testing.T) {
			a, tt := newUITest(t)
			enableRefreshTest(t, a)
			n := a.current.Peek()
			switch mode {
			case "source":
				n.toggleMode()
				a.epoch.Update(func(v int) int { return v + 1 })
			case "split":
				a.toggleSplit()
			case "preview":
				a.togglePreview()
			case "presentation":
				// A deck needs a slide break, as the original requires.
				put(t, a.lib, n.path, "# 甲\n\n初始内容\n\n---\n\n第二张\n")
				a.open(n.path)
				settleIO(t, a, tt)
				n = a.current.Peek()
				a.togglePresentation()
			}
			n.doc.SetSelection(1, 2)
			source := n.source
			a.query.Set("保留查询")
			a.folder.Set("工作")
			body := "---\r\ntitle: 保留元数据\r\n---\r\n# 外部修改\n\n新正文内容🚀\n"
			externalWrite(t, a, n.path, body)
			applyPoll(t, a)
			tt.Frame()
			if a.current.Peek() != n || n.source != source || n.dirty || n.original != body || n.body() != body {
				t.Fatal("session or mode lost")
			}
			anchor, caret := n.doc.Selection()
			if anchor != 1 || caret != 2 {
				t.Fatal("selection lost", anchor, caret)
			}
			if a.splitMode.Peek() != (mode == "split") || a.workspace.previewOnly.Peek() != (mode == "preview") || a.presenting.Peek() != (mode == "presentation") {
				t.Fatal("reading view reset")
			}
			if a.query.Peek() != "保留查询" || a.folder.Peek() != "工作" {
				t.Fatal("scope lost")
			}
			if read(t, a.lib, n.path).Body != body {
				t.Fatal("disk changed")
			}
		})
	}
}

func TestAutoRefreshDirtyPendingAndLateEdits(t *testing.T) {
	for _, state := range []string{"dirty", "pending", "late-edit"} {
		t.Run(state, func(t *testing.T) {
			a, _ := newUITest(t)
			enableRefreshTest(t, a)
			n := a.current.Peek()
			doc, revision := n.doc, n.revision
			if state == "dirty" {
				n.doc.InsertText("本地必须保留")
				n.observe()
			}
			if state == "pending" {
				n.pending = &saveJob{}
			}
			r := a.refreshRequest()
			external := "# 外部正文\n不可覆盖\n"
			externalWrite(t, a, n.path, external)
			w, err := a.lib.pollLibrary(nil)
			if err != nil {
				t.Fatal(err)
			}
			if state == "late-edit" {
				n.doc.InsertText("扫描后本地编辑")
			}
			if !a.applyAutoRefresh(r, w, nil) {
				t.Fatal("index should still refresh")
			}
			if n.doc != doc || n.revision != revision {
				t.Fatal("protected session replaced")
			}
			if state != "pending" {
				if !n.dirty || !strings.Contains(n.body(), "本地") || a.flush() {
					t.Fatal("conflict protection failed", a.status.Peek())
				}
			}
			if read(t, a.lib, n.path).Body != external {
				t.Fatal("external file overwritten")
			}
		})
	}
}

func TestAutoRefreshMissingInvalidAndDisconnected(t *testing.T) {
	a, _ := newUITest(t)
	enableRefreshTest(t, a)
	n := a.current.Peek()
	doc, original := n.doc, n.body()
	applyPoll(t, a)
	if err := os.Remove(filepath.Join(a.lib.root, n.path)); err != nil {
		t.Fatal(err)
	}
	applyPoll(t, a)
	if n.doc != doc || n.body() != original || !strings.Contains(a.status.Peek(), "移动或删除") {
		t.Fatal("deleted note discarded")
	}
	n.doc.InsertText("删除后本地编辑")
	n.observe()
	if a.flush() {
		t.Fatal("deleted note recreated")
	}
	if _, err := os.Stat(filepath.Join(a.lib.root, n.path)); !os.IsNotExist(err) {
		t.Fatal("deleted note recreated", err)
	}
	// Restore a clean session only to check invalid encoding separately.
	n.dirty = false
	n.original = original
	externalWrite(t, a, n.path, string([]byte{0xff, 0xfe}))
	applyPoll(t, a)
	if n.doc != doc || a.auto.cache.notes[n.path].valid || !strings.Contains(a.status.Peek(), "UTF-8") {
		t.Fatal("invalid file loaded")
	}
	before := a.notes.Peek()
	root, offline := a.lib.root, a.lib.root+"-offline"
	if err := os.Rename(root, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, root)
	r := a.refreshRequest()
	w, err := a.lib.pollLibrary(a.auto.cache)
	if err == nil || a.applyAutoRefresh(r, w, err) {
		t.Fatal("disconnection accepted")
	}
	if !reflect.DeepEqual(before, a.notes.Peek()) || n.doc != doc {
		t.Fatal("disconnection cleared state")
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("offline root recreated")
	}
	if err := os.Rename(offline, root); err != nil {
		t.Fatal(err)
	}
	externalWrite(t, a, n.path, "# 重新连接\n恢复正文\n")
	applyPoll(t, a)
	if !strings.Contains(n.body(), "恢复正文") || a.auto.errorText != "" {
		t.Fatal("reconnect failed")
	}
}

func TestAutoRefreshRejectsStaleResults(t *testing.T) {
	for _, kind := range []string{"library", "operation-start", "operation-finish", "save-start", "save-finish", "stopped", "restart", "session"} {
		t.Run(kind, func(t *testing.T) {
			a, tt := newUITest(t)
			enableRefreshTest(t, a)
			n := a.current.Peek()
			original := n.body()
			r := a.refreshRequest()
			externalWrite(t, a, n.path, "# 迟到的外部结果\n")
			w, err := a.lib.pollLibrary(nil)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "library":
				a.lib = testLibrary(t)
			case "operation-start":
				a.runIO(func() (func(), error) { return nil, nil })
			case "operation-finish":
				a.runIO(func() (func(), error) { return nil, nil })
				settleIO(t, a, tt)
			case "save-start":
				n.doc.InsertText("本地")
				n.observe()
				a.startSave(n)
			case "save-finish":
				n.doc.InsertText("本地")
				n.observe()
				a.startSave(n)
				job := n.pending
				<-job.done
				a.applySave(n, job)
			case "stopped":
				a.stopAutoRefresh()
			case "restart":
				a.stopAutoRefresh()
				a.startAutoRefresh()
			case "session":
				replacement := newSession(n.path, snapshot{original, n.revision})
				a.sessions[n.path] = replacement
				a.current.Set(replacement)
			}
			accepted := a.applyAutoRefresh(r, w, nil)
			if accepted && kind != "session" {
				t.Fatal("stale result accepted")
			}
			if kind == "session" && a.current.Peek().body() != original {
				t.Fatal("replacement session overwritten")
			}
			if n.pending != nil {
				job := n.pending
				<-job.done
				a.applySave(n, job)
				tt.Frame()
			}
			settleIO(t, a, tt)
		})
	}
}

func TestAutoRefreshManagementAndIMEFocus(t *testing.T) {
	a, tt := newUITest(t)
	enableRefreshTest(t, a)
	n := a.current.Peek()
	doc := n.doc
	a.showTransfer(false)
	tt.Frame()
	externalWrite(t, a, n.path, "# 面板期间外部修改\n")
	applyPoll(t, a)
	if n.doc != doc || a.management.owner != n || !a.management.transferOpen.Peek() {
		t.Fatal("management binding changed")
	}
	a.management.close()
	applyPoll(t, a)
	tt.Frame()
	if n.doc == doc || !strings.Contains(n.body(), "面板期间") {
		t.Fatal("deferred load failed")
	}
	if err := tt.Focus("笔记正文"); err != nil {
		t.Fatal(err)
	}
	tt.Compose("中文候选", 4)
	if !n.focused {
		t.Fatal("focus not observed")
	}
	doc = n.doc
	externalWrite(t, a, n.path, "# 输入期间外部修改\n")
	applyPoll(t, a)
	tt.Frame()
	if n.doc != doc || n.dirty {
		t.Fatal("IME buffer replaced")
	}
	tt.Type("中文提交")
	applyPoll(t, a)
	if !strings.Contains(n.body(), "中文提交") || n.doc != doc || !n.dirty {
		t.Fatal("composition commit lost")
	}
}

func TestAutoRefreshMetadataCacheAndExclusions(t *testing.T) {
	l := testLibrary(t)
	put(t, l, "正常.md", "正文")
	// A .txt is a note, as the original's allowedExtensions counts it; hidden
	// folders and the attachment folders are not.
	put(t, l, "其他.txt", "也是笔记")
	for _, p := range []string{".hidden/秘密.md", "i/附件.md", "assets/附件.md"} {
		put(t, l, p, "不应出现")
	}
	if err := os.Symlink(filepath.Join(l.root, "正常.md"), filepath.Join(l.root, "别名.md")); err != nil {
		t.Fatal(err)
	}
	w, err := l.pollLibrary(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.notes) != 2 {
		t.Fatal(w.entries())
	}
	// Cache marker proves unchanged metadata bypasses content reads.
	cached := w.notes["正常.md"]
	cached.note.SearchText = "缓存标记"
	w.notes["正常.md"] = cached
	next, err := l.pollLibrary(w)
	if err != nil {
		t.Fatal(err)
	}
	if next.notes["正常.md"].note.SearchText != "缓存标记" {
		t.Fatal("cache not reused")
	}
	put(t, l, "正常.md", "已发生变化的新正文")
	next, err = l.pollLibrary(next)
	if err != nil {
		t.Fatal(err)
	}
	if next.notes["正常.md"].note.SearchText != "已发生变化的新正文" {
		t.Fatal("changed body not read")
	}
}

func TestAutoRefreshUnsupportedMarkdownRemainsLosslessAfterEdit(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(map[bool]string{false: "rich", true: "split"}[split], func(t *testing.T) {
			a, tt := newUITest(t)
			enableRefreshTest(t, a)
			n := a.current.Peek()
			if n.source {
				t.Fatal("fixture should start rich")
			}
			if split {
				a.toggleSplit()
			}
			body := "# 外部复杂内容\n\n<table><tr><td>必须保留</td></tr></table>\n\n[引用][ref]\n\n[ref]: https://example.test \"title\"\n"
			if !newSession(n.path, snapshot{body, digest([]byte(body))}).source {
				t.Fatal("fixture must require source")
			}
			externalWrite(t, a, n.path, body)
			applyPoll(t, a)
			if split {
				a.toggleSplit()
			}
			tt.Frame()
			if !n.source || n.doc.Text().PlainText() != body {
				t.Fatal("unsafe automatic conversion")
			}
			n.doc.SetSelection(n.doc.Text().Len(), n.doc.Text().Len())
			n.doc.InsertText("追加文字")
			n.observe()
			if !a.flush() {
				t.Fatal(a.status.Peek())
			}
			// The file ended with a newline and keeps one: typing at its end
			// does not take that byte away.
			if got := read(t, a.lib, n.path).Body; got != body+"追加文字\n" {
				t.Fatal("external syntax damaged", got)
			}
		})
	}
}

func TestAutoRefreshTimerStopsAndManualRefreshInvalidatesCache(t *testing.T) {
	a, tt := newUITest(t)
	a.startAutoRefresh()
	t.Cleanup(a.stopAutoRefresh)
	externalWrite(t, a, a.current.Peek().path, "# 定时自动刷新\n")
	tt.Advance(autoRefreshInterval)
	deadline := time.Now().Add(5 * time.Second)
	for a.auto.inFlight && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	if a.auto.inFlight || !strings.Contains(a.current.Peek().body(), "定时自动刷新") {
		t.Fatal("timer did not apply", a.status.Peek())
	}
	cache := a.auto.cache
	if cache == nil {
		t.Fatal("missing cache")
	}
	a.stopAutoRefresh()
	externalWrite(t, a, a.current.Peek().path, "# 停止后不再读取\n")
	tt.Advance(3 * autoRefreshInterval)
	tt.Frame()
	if a.auto.inFlight || a.auto.cache != cache || strings.Contains(a.current.Peek().body(), "停止后") {
		t.Fatal("timer survived stop")
	}
	a.reload()
	settleIO(t, a, tt)
	if a.auto.cache != nil {
		t.Fatal("manual refresh retained stale metadata cache")
	}
	a.auto.running = true
	r := a.refreshRequest()
	if a.applyAutoRefresh(r, nil, errUnstableScan) || a.auto.errorText != "" {
		t.Fatal("unstable scan treated as disconnected")
	}
	if a.applyAutoRefresh(r, nil, errors.New("断线")) || a.auto.errorText == "" {
		t.Fatal("error not surfaced")
	}
}
