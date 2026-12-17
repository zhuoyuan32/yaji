package main

import (
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestOpenAndModeSwitchDoNotRewriteOriginal(t *testing.T) {
	samples := []string{"# 标题\r\n\r\n中文 😀\r\n", "---\r\ntitle: 私人笔记\r\n---\r\n# 正文\r\n", "<details><summary>更多</summary>原始 HTML</details>\n", "$$\na+b\n$$\n", "[标签](<a b.md>)\n", "```mermaid\ngraph TD; A-->B\n```\n"}
	for _, raw := range samples {
		n := newSession("笔记.md", snapshot{raw, digest([]byte(raw))})
		if n.body() != raw || n.dirty {
			t.Fatalf("open changed %q", raw)
		}
		n.toggleMode()
		n.toggleMode()
		if n.body() != raw || n.dirty {
			t.Fatalf("switch changed %q", raw)
		}
	}
}

func TestFrontmatterPreservedAfterRichTextEdit(t *testing.T) {
	raw := "---\r\ntitle: 测试\r\n---\r\n# 正文\n\n内容\n"
	n := newSession("笔记.md", snapshot{raw, digest([]byte(raw))})
	if n.source {
		n.toggleMode()
	}
	n.doc.SetSelection(n.doc.Text().Len(), n.doc.Text().Len())
	n.doc.InsertText("新增 😀")
	n.observe()
	if !strings.HasPrefix(n.body(), "---\r\ntitle: 测试\r\n---\r\n") || !strings.Contains(n.body(), "新增 😀") {
		t.Fatal(n.body())
	}
}

func newUITest(t *testing.T) (*notebookApp, *ui.Tester) {
	t.Helper()
	l := testLibrary(t)
	put(t, l, "甲.md", "# 甲\n\n初始内容\n")
	put(t, l, "工作/乙.md", "# 乙\n\n其他内容\n")
	notes, folders, err := l.scan()
	if err != nil {
		t.Fatal(err)
	}
	a := newNotebook(l, notes, folders)
	n := newSession("甲.md", read(t, l, "甲.md"))
	a.sessions[n.path] = n
	a.current.Set(n)
	a.title.Set("甲")
	tt := ui.NewTester(a.view, 1200, 800)
	return a, tt
}

func settleIO(t *testing.T, a *notebookApp, tt *ui.Tester) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for a.busy.Peek() {
		if time.Now().After(deadline) {
			t.Fatal("IO did not finish")
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
}

func TestNativeEditorChineseIMEUndoSaveAndSelection(t *testing.T) {
	a, tt := newUITest(t)
	if err := tt.Focus("笔记正文"); err != nil {
		t.Fatal(err)
	}
	n := a.current.Peek()
	n.doc.SetSelection(n.doc.Text().Len(), n.doc.Text().Len())
	tt.Frame()
	tt.Compose("中文候选", 4)
	if strings.Contains(n.doc.Text().PlainText(), "中文候选") {
		t.Fatal("uncommitted IME saved")
	}
	tt.Type("中文提交 😀")
	if !strings.Contains(n.doc.Text().PlainText(), "中文提交 😀") {
		t.Fatal(n.doc.Text().PlainText())
	}
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	if !strings.Contains(read(t, a.lib, "甲.md").Body, "中文提交 😀") {
		t.Fatal("edit not saved")
	}
	tt.Command("undo")
	tt.Frame()
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	if strings.Contains(read(t, a.lib, "甲.md").Body, "中文提交 😀") {
		t.Fatal("undo not saved")
	}
	tt.Type("只写入甲")
	a.browse("*")
	settleIO(t, a, tt)
	if err := tt.Click("打开笔记：工作/乙.md"); err != nil {
		t.Fatal(err)
	}
	settleIO(t, a, tt)
	if a.current.Peek().path != "工作/乙.md" || !strings.Contains(read(t, a.lib, "甲.md").Body, "只写入甲") || strings.Contains(read(t, a.lib, "工作/乙.md").Body, "只写入甲") {
		t.Fatal("note ownership broken")
	}
}

func TestNativeFormattingSearchAndSourceMode(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	if n.source {
		a.toggleMode()
		tt.Frame()
	}
	n.doc.SetSelection(0, 1)
	tt.Frame()
	// The format commands live in the menu bar now; the menu item runs the
	// same formatShortcut the editor uses.
	a.formatShortcut(func(n *editorSession) { n.doc.ToggleBold() })
	tt.Frame()
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	if !strings.Contains(read(t, a.lib, "甲.md").Body, "**甲**") {
		t.Fatal(read(t, a.lib, "甲.md").Body)
	}
	a.toggleMode()
	tt.Frame()
	if !a.current.Peek().source {
		t.Fatal("source mode not entered")
	}
	a.browse("*")
	settleIO(t, a, tt)
	if err := tt.Focus("搜索笔记"); err != nil {
		t.Fatal(err)
	}
	tt.Type("乙")
	if _, ok := tt.Find("打开笔记：甲.md"); ok {
		t.Fatal("search retained unrelated note")
	}
	if _, ok := tt.Find("打开笔记：工作/乙.md"); !ok {
		t.Fatal("search omitted matching note")
	}
}

func TestConflictRetainsBufferAndCopyResolves(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	n.doc.InsertText("本地内容")
	a.edited(n)
	put(t, a.lib, "甲.md", "外部版本")
	if a.flush() {
		t.Fatal("conflict accepted")
	}
	a.open("工作/乙.md")
	if a.current.Peek() != n || !strings.Contains(n.body(), "本地内容") {
		t.Fatal("local buffer lost")
	}
	a.create(true)
	settleIO(t, a, tt)
	if a.current.Peek() == n || !strings.Contains(read(t, a.lib, a.current.Peek().path).Body, "本地内容") {
		t.Fatal("copy not selected")
	}
	if read(t, a.lib, "甲.md").Body != "外部版本" || !a.flush() {
		t.Fatal("conflict not resolved safely")
	}
}

func TestAsyncSaveIncludesLaterTyping(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	n.doc.InsertText("第一轮")
	a.edited(n)
	a.startSave(n)
	n.doc.InsertText("第二轮")
	a.edited(n)
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	tt.Frame()
	saved := read(t, a.lib, "甲.md").Body
	if !strings.Contains(saved, "第一轮") || !strings.Contains(saved, "第二轮") || n.dirty {
		t.Fatal(saved, n.dirty)
	}
}

func TestNativeLayoutAndScreenshot(t *testing.T) {
	_, tt := newUITest(t)
	for _, size := range [][2]float32{{960, 640}, {1200, 800}} {
		width, height := size[0], size[1]
		tt.Resize(width, height)
		r, ok := tt.Find("笔记正文")
		if !ok || r.W < 300 || r.H < 260 || r.X+r.W > width {
			t.Fatalf("editor bounds at %v: %+v", size, r)
		}
		for _, label := range []string{"编辑区头部", "笔记名称", "格式化 Markdown", "切换所见即所得 / 源码", "切换分栏"} {
			b, found := tt.Find(label)
			if !found || b.X+b.W > width || b.Y+b.H > height {
				t.Fatalf("control %s outside %v: %+v", label, size, b)
			}
		}
	}
	// The sidebar ends with the trash row now; the ink check below keeps
	// watching a real sidebar row.
	b, ok := tt.Find("废纸篓")
	if !ok {
		t.Fatal("sidebar trash row missing")
	}
	img := tt.Image()
	darkPixels := 0
	for y := int(b.Y); y < int(b.Y+b.H); y++ {
		for x := int(b.X); x < int(b.X+b.W); x++ {
			p := img.RGBAAt(x, y)
			if p.R < 180 && p.G < 180 && p.B < 180 {
				darkPixels++
			}
		}
	}
	if darkPixels < 25 {
		t.Fatalf("sidebar button has insufficient visible ink: %d pixels", darkPixels)
	}
	if path := os.Getenv("YAJI_TEST_SCREENSHOT"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}
