package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSplitPreviewSaveRestoreAndPresentation(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	// The note under test is a two-slide deck: the original presents only a
	// note with a slide break in it (isMiaoYanPPT).
	put(t, a.lib, n.path, n.body()+"\n---\n\n第二张\n")
	a.open(n.path)
	settleIO(t, a, tt)
	n = a.current.Peek()
	source := n.source
	raw := n.body()
	a.toggleSplit()
	tt.Frame()
	if !a.splitMode.Peek() || !n.source {
		t.Fatal("split must show 源码 in its left pane")
	}
	if _, ok := tt.Find("笔记预览"); !ok {
		t.Fatal("preview missing")
	}
	if read(t, a.lib, n.path).Body != raw {
		t.Fatal("split rewrote file")
	}
	if err := tt.Focus("笔记正文"); err != nil {
		t.Fatal(err)
	}
	n.doc.SetSelection(n.doc.Text().Len(), n.doc.Text().Len())
	tt.Type("\n分栏新增 😀")
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	tt.Frame()
	if !strings.Contains(read(t, a.lib, n.path).Body, "分栏新增 😀") {
		t.Fatal("split not saved")
	}
	a.toggleSplit()
	tt.Frame()
	if n.source != source || a.splitMode.Peek() {
		t.Fatal("mode not restored")
	}
	if err := tt.Click("切换演示"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("演示正文"); !ok {
		t.Fatal("presentation missing")
	}
	if _, ok := tt.Find("打开笔记库"); ok {
		t.Fatal("sidebar visible during presentation")
	}
	saved := n.body()
	tt.Focus("演示正文")
	tt.Type("不可写入")
	if n.body() != saved {
		t.Fatal("presentation changed note")
	}
	tt.Key(0, ui.KeyEscape)
	if a.presenting.Peek() {
		t.Fatal("escape did not exit")
	}
	a.toggleSplit()
	a.togglePresentation()
	a.open("工作/乙.md")
	settleIO(t, a, tt)
	if a.splitMode.Peek() || a.presenting.Peek() || n.source != source {
		t.Fatal("reading state leaked")
	}
}

func TestHiddenSidebarUsesAvailableGalleryWidth(t *testing.T) {
	a, tt := newUITest(t)
	a.browse("*")
	settleIO(t, a, tt)
	tt.Resize(960, 640)
	before, _ := tt.Find("笔记卡片墙")
	if err := tt.Click("切换侧栏"); err != nil {
		t.Fatal(err)
	}
	after, _ := tt.Find("笔记卡片墙")
	if after.W <= before.W {
		t.Fatal("gallery did not grow")
	}
	for _, label := range []string{"打开目录：工作", "打开笔记：甲.md"} {
		b, ok := tt.Find(label)
		if !ok || b.X+b.W > 960 || b.X < 0 {
			t.Fatalf("card bounds %s: %+v", label, b)
		}
	}
}

func TestStandalonePreviewPreservesEditorAndDisk(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	raw := n.body()
	doc := n.doc
	source := n.source
	a.togglePreview()
	tt.Frame()
	if _, ok := tt.Find("笔记正文"); ok {
		t.Fatal("editor visible in preview")
	}
	// The reading view is MyGo's Markdown view, so there is no editor to
	// focus: typing at the window must still leave the note alone.
	tt.Type("禁止写入")
	a.togglePreview()
	tt.Frame()
	if n.doc != doc || n.source != source || n.body() != raw || read(t, a.lib, n.path).Body != raw {
		t.Fatal("preview changed editor or disk")
	}
}

func TestTidyMarkdownPreservesSyntax(t *testing.T) {
	raw := "---\r\ntitle: 原始  \r\n---\r\n# 标题 \r\n换行  \r\n```go\r\nx := 1  \r\n```\r\n<div>原始  \r\n</div>  \r\n\r\n末尾\t"
	want := "---\r\ntitle: 原始  \r\n---\r\n# 标题\r\n换行  \r\n```go\r\nx := 1  \r\n```\r\n<div>原始  \r\n</div>  \r\n\r\n末尾\r\n"
	if got := tidyMarkdown(raw); got != want {
		t.Fatalf("got %q", got)
	}
	if tidyMarkdown(want) != want {
		t.Fatal("not idempotent")
	}
}

// The window has no status bar (the original has none): messages appear as a
// toast over the content. A long message must not take a column of its own, as
// the old status row did.
func TestNoStatusLineTakesAColumn(t *testing.T) {
	a, tt := newUITest(t)
	a.status.Set("源码模式 · 保留原始 Markdown；切换富文本后编辑将规范化格式")
	tt.Frame()
	editor, ok := tt.Find("笔记正文")
	if !ok {
		t.Fatal("editor not found")
	}
	if _, ok := tt.Find("保存状态"); ok {
		t.Fatal("the window still carries a status line")
	}
	if editor.X+editor.W < 1100 {
		t.Fatalf("editor ends at %v, want the width of the 1200pt window", editor.X+editor.W)
	}
	if editor.Y+editor.H > 801 {
		t.Fatalf("editor ends at y=%v, past the 800pt window", editor.Y+editor.H)
	}
}

// A read-only preview of a long note used to keep its full content height and
// be centred in its row, so it grew past the top of the window and painted over
// the editor header (bounds y=-414, h=1655 on a 800pt window). The panes must be
// as tall as the window and scroll inside it.
func TestReadingPaneStaysInsideTheWindow(t *testing.T) {
	a, tt := newUITest(t)
	long := strings.Repeat("# 很长的笔记\n\n正文正文正文正文正文正文。\n\n", 60)
	put(t, a.lib, "长笔记.md", long)
	a.open("长笔记.md")
	settleIO(t, a, tt)
	tt.Frame()
	a.workspace.previewOnly.Set(true)
	tt.Frame()
	preview, ok := tt.Find("笔记预览")
	if !ok {
		t.Fatal("preview not found")
	}
	header, ok := tt.Find("编辑区头部")
	if !ok {
		t.Fatal("header not found")
	}
	if preview.Y < header.Y+header.H-1 {
		t.Fatalf("preview starts at y=%v, above the header's bottom %v", preview.Y, header.Y+header.H)
	}
	if preview.Y+preview.H > 801 {
		t.Fatalf("preview ends at %v, past the 800pt window", preview.Y+preview.H)
	}
	if preview.H > 800 {
		t.Fatalf("preview is %v tall, taller than the 800pt window", preview.H)
	}
	// Presentation mode keeps the same rule.
	a.workspace.previewOnly.Set(false)
	a.presenting.Set(true)
	tt.Frame()
	slide, ok := tt.Find("演示正文")
	if !ok {
		t.Fatal("slides not found")
	}
	if slide.Y < 0 || slide.Y+slide.H > 801 {
		t.Fatalf("slides overflow the window: y=%v h=%v", slide.Y, slide.H)
	}
}

// The eye button is the 所见即所得 ↔ 源码 switch, and it is tinted while the note
// is shown 所见即所得; 分栏 has its own button, and the reading view its own menu
// item. Coming from the reading view it returns to rich-text editing.
func TestEyeButtonSwitchesEditingMode(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	if n.source {
		t.Fatal("a note should open in 所见即所得")
	}
	tt.Frame()
	eye, ok := tt.Find("切换所见即所得 / 源码")
	if !ok {
		t.Fatal("eye button missing")
	}
	if eye.W <= 0 || eye.H <= 0 {
		t.Fatalf("eye button has no size: %+v", eye)
	}
	if _, ok := tt.Find("切换分栏"); !ok {
		t.Fatal("the split button is gone")
	}

	a.toggleWysiwyg()
	tt.Frame()
	if !n.source {
		t.Fatal("the eye did not switch to 源码")
	}
	if status := a.status.Peek(); !strings.Contains(status, "源码模式") {
		t.Fatalf("status = %q", status)
	}

	a.toggleWysiwyg()
	tt.Frame()
	if n.source {
		t.Fatal("the eye did not switch back to 所见即所得")
	}

	// From the reading view the eye goes back to editing, in rich text.
	a.togglePreview()
	tt.Frame()
	if !a.workspace.previewOnly.Peek() {
		t.Fatal("preview did not open")
	}
	a.toggleWysiwyg()
	tt.Frame()
	if a.workspace.previewOnly.Peek() {
		t.Fatal("the eye left the reading view open")
	}
	if n.source {
		t.Fatal("the eye flipped into 源码 instead of returning to editing")
	}
}

// The original's panel has no OK or Cancel: every control applies and saves at
// once. That only works if the live-apply effect watches the signals each page
// edits, so this changes the ones the effect used to miss.
func TestSettingsSaveWithoutAnApplyButton(t *testing.T) {
	a, _ := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	if err := savePreferences(path, a.workspace.prefs.Peek()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	tt := ui.NewTester(a.settingsWindowView, 568, 460)
	tt.Frame()

	a.workspace.windowFont.Set("STSong")
	tt.Frame()
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.WindowFont != "STSong" {
		t.Fatalf("界面字体 = %q after picking it; the panel did not save by itself", got.WindowFont)
	}

	a.workspace.previewFont.Set("Songti SC")
	a.workspace.previewSize.Set(18)
	a.workspace.aiEnabled.Set(true)
	a.workspace.aiGhost.Set(true)
	tt.Frame()
	got, err = loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.PreviewFont != "Songti SC" || got.PreviewSize != 18 {
		t.Fatalf("预览字体 = %q/%v, not saved live", got.PreviewFont, got.PreviewSize)
	}
	if !got.AIEnabled || !got.AIGhost {
		t.Fatalf("AI switches = %v/%v, not saved live", got.AIEnabled, got.AIGhost)
	}
}

// The window has no status bar, so a message worth reading appears as a toast at
// the bottom of the window, over the content, without moving it.
func TestMessagesAppearAsAToastWithoutMovingTheEditor(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	before, ok := tt.Find("笔记正文")
	if !ok {
		t.Fatal("editor not found")
	}
	a.status.Set("先选中一段文字")
	tt.Frame()
	toast, ok := tt.Find("先选中一段文字")
	if !ok {
		t.Fatal("the message never appeared")
	}
	after, _ := tt.Find("笔记正文")
	if after != before {
		t.Fatalf("the toast moved the editor: %+v → %+v", before, after)
	}
	if toast.Y < 700 || toast.Y+toast.H > 800 {
		t.Fatalf("the toast sits at %+v, not at the bottom of the 800pt window", toast)
	}
	if toast.X < 300 || toast.X+toast.W > 900 {
		t.Fatalf("the toast is not centred: %+v", toast)
	}

	// The save cycle never raises one.
	a.toast.Set("")
	a.status.Set("已保存 · 20:31")
	tt.Frame()
	if a.toast.Peek() != "" {
		t.Fatalf("the save cycle raised a toast: %q", a.toast.Peek())
	}
}

// The original's two dividers resize the sidebar and the note list, and the
// widths come back with the settings.
func TestPaneDividersResizeAndPersist(t *testing.T) {
	a, _ := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	if err := savePreferences(path, a.workspace.prefs.Peek()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	a.sidebarW.Set(198)
	a.noteListW.Set(336)
	a.persistPaneWidths(198, 336)
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.SidebarWidth != 198 || got.NoteListWidth != 336 {
		t.Fatalf("widths = %d/%d, not saved", got.SidebarWidth, got.NoteListWidth)
	}
	// And they come back into the panes.
	a.sidebarW.Set(sidebarWidth)
	a.noteListW.Set(noteListWidth)
	a.loadPaneWidths(got)
	if a.sidebarW.Peek() != 198 || a.noteListW.Peek() != 336 {
		t.Fatalf("restored widths = %v/%v", a.sidebarW.Peek(), a.noteListW.Peek())
	}
	// A nonsense width falls back to the original's defaults.
	a.loadPaneWidths(preferences{SidebarWidth: -5, NoteListWidth: 9999})
	if a.sidebarW.Peek() != sidebarWidth || a.noteListW.Peek() != noteListWidth {
		t.Fatalf("bad widths did not fall back: %v/%v", a.sidebarW.Peek(), a.noteListW.Peek())
	}
}

// The note list's header carries the original's new-folder button, which opens
// the same dialog the folder menu does.
func TestNoteListHeaderOpensTheNewFolderDialog(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	if _, ok := tt.Find("新建文件夹"); !ok {
		t.Fatal("the note list header has no 新建文件夹 button")
	}
	a.showFolderDialog("create")
	tt.Frame()
	if _, ok := tt.Find("文件夹名称"); !ok {
		t.Fatal("the new-folder dialog did not open")
	}
}
