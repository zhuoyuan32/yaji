package main

import (
	"runtime"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func (a *notebookApp) toggleMode() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	a.workspace.previewOnly.Set(false)
	a.exitPresentation()
	if a.splitMode.Peek() {
		a.leaveSplit()
	} else {
		n.toggleMode()
	}
	a.epoch.Update(func(v int) int { return v + 1 })
	a.status.Set("已切换编辑模式；尚未修改文件")
}

// switchEditorMode puts the editor into 源码 (source) or 所见即所得 for this note.
func (a *notebookApp) switchEditorMode(n *editorSession, source bool) {
	if n == nil || n.source == source {
		return
	}
	if !a.flush() {
		return
	}
	for n.source != source {
		n.toggleMode()
	}
}

func (a *notebookApp) toggleSplit() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	a.workspace.previewOnly.Set(false)
	a.exitPresentation()
	if !a.splitMode.Peek() {
		a.splitWasSource = n.source
		// Splitting shows the note's source on the left and the reading page on
		// the right, whatever mode the editor was in; leaving the split puts the
		// editor back the way it was.
		a.switchEditorMode(n, true)
		a.splitMode.Set(true)
	} else {
		a.leaveSplit()
	}
	a.epoch.Update(func(v int) int { return v + 1 })
}

func (a *notebookApp) togglePresentation() {
	if a.busy.Peek() || !a.flush() || a.current.Peek() == nil {
		return
	}
	if a.presenting.Peek() {
		a.exitPresentation()
		return
	}
	// The original refuses a deck for a note with no slides in it: `---` is
	// what makes a note a deck, and a note without one says so instead of
	// opening a single full-screen page (isMiaoYanPPT).
	if !isDeckNote(a.current.Peek().body()) {
		a.showToast(tr("用 --- 分隔幻灯片后才能演示"))
		return
	}
	a.presenting.Set(true)
	// A deck takes the whole screen: the pane's own window stands down with it.
	if a.aiChatOpen.Peek() {
		a.closeAIChat()
	}
	// A deck takes the whole screen, as the original's Reveal page does, and
	// gives the window back when it ends — unless the window was already full
	// screen, which the original leaves alone too.
	if a.win != nil && !a.win.IsFullScreen() {
		a.deckFullScreen = true
		a.win.SetFullScreen(true)
	}
	// A deck opens on its first slide, as a Reveal deck does, with all its
	// fragments still to come and no motion left over from a previous run.
	a.presentSlide.Set(0)
	a.presentStep.Set(0)
	if a.deckShift != nil {
		a.deckShift.Set(s.Transform{})
	}
	if a.deckAlpha != nil {
		a.deckAlpha.Set(1)
	}
	// The original says how to leave the deck as it opens ("按 Esc 退出演示").
	a.showToast(tr("按 Esc 退出演示"))
}

// exitPresentation ends the deck, handing the window back when the deck itself
// took it full screen. Escape, the 演示 button over the slide and every command
// that leaves the deck come through here.
func (a *notebookApp) exitPresentation() {
	if !a.presenting.Peek() {
		return
	}
	a.presenting.Set(false)
	if a.deckPaused != nil {
		a.deckPaused.Set(false)
	}
	// Leaving the deck puts its outline away too, so the next one opens on the
	// slide rather than on a list over it.
	if a.outlineOpen != nil {
		a.outlineOpen.Set(false)
	}
	if a.deckFullScreen && a.win != nil {
		a.win.SetFullScreen(false)
	}
	a.deckFullScreen = false
	// A slide's background page is no part of a deck once the deck is gone.
	a.closeDeckFrame()
}

// leaveSplit restores the editor that was active before opening the preview.
// Call only after flushing, so conversion never changes an unsaved buffer.
func (a *notebookApp) leaveSplit() {
	if n := a.current.Peek(); n != nil && a.splitMode.Peek() && n.source != a.splitWasSource {
		n.toggleMode()
	}
	a.splitMode.Set(false)
}

func (a *notebookApp) resetReading() {
	a.leaveSplit()
	a.presenting.Set(false)
	a.workspace.previewOnly.Set(false)
	a.management.close()
}

func (a *notebookApp) formatMarkdown() {
	if a.busy.Peek() || a.presenting.Peek() || a.workspace.previewOnly.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	raw := n.body()
	next := tidyMarkdown(raw)
	if next == raw {
		a.status.Set("Markdown 格式无需调整")
		return
	}
	wasSource := n.source
	if !n.source {
		n.toggleMode()
	}
	n.doc.SetText(richtext.NewText(next))
	if n.source {
		sourceColor(n.doc)
	}
	a.edited(n)
	if a.flush() && !wasSource {
		n.toggleMode()
	}
	a.epoch.Update(func(v int) int { return v + 1 })
}

func (a *notebookApp) formatShortcut(action func(*editorSession)) {
	if a.busy.Peek() || a.presenting.Peek() || a.workspace.previewOnly.Peek() {
		return
	}
	n := a.current.Peek()
	if n == nil || n.source {
		return
	}
	action(n)
	a.edited(n)
}

// leadingOf is where a column's first control starts: normally 25pt in, and
// past the traffic lights when the column is the window's leftmost one, as the
// original lays its title and search out (LayoutConstants).
func (a *notebookApp) leadingOf(normal float32) float32 {
	if a.sidebarVisible.Peek() || a.presenting.Peek() {
		return normal
	}
	if a.workspace.prefs.Peek().NoteList {
		return normal
	}
	// The traffic lights stand at the window's top left on macOS only.
	if runtime.GOOS != "darwin" {
		return normal
	}
	return 92
}

// windowControlsRoom is the room the window's own controls take at its top,
// as the window reports it (ui.Context.TitleBar): the traffic lights at the
// left on macOS, the caption buttons at the right on Windows and Linux, over
// the whole title band. It is zero in full screen, where they hide.
func (a *notebookApp) windowControlsRoom() ui.TitleBar {
	if a.ctx == nil {
		return ui.TitleBar{}
	}
	return a.ctx.TitleBar().Get()
}

// editorHeader is the original's 52pt TitleBarView inside the editor column: a
// bold 20pt title on the left, the format, presentation and preview buttons on
// the right.
func (a *notebookApp) editorHeader(n *editorSession) {
	left := a.leadingOf(25)
	ui.Row().Label(tr("编辑区头部")).DragWindow().OnHover(func(in bool) { a.headerHover.Set(in) }).Style(
		s.Height(chromeHeight), s.NoShrink(true), s.Gap(6),
		s.Background(func() s.Color { return a.pageFill() }),
		// On Windows and Linux the window's caption buttons stand at the top
		// right of the window, over this header: its buttons keep clear of
		// them, as the sidebar's top band keeps clear of the traffic lights on
		// macOS. The room is zero on macOS.
		s.Dynamic(func() s.Attr { return s.Padding(12, 18+a.windowControlsRoom().Right, 8, left) }),
	).Children(func() {
		ui.TextInput(a.title).OnSubmit(a.rename).Label(tr("笔记名称")).Tooltip(tr("编辑标题后按回车重命名")).Ref(&a.titleInput).Style(
			s.Grow(1), s.MinWidth(0), s.FontSize(20), s.FontWeight(s.Bold),
			s.Background(s.Transparent), s.BorderWidth(0), s.Radius(0), s.Padding(0),
		)
		// The original's cluster, in its order: List → Format → Split → Preview
		// → Presentation, each tinted with the accent while it is on. The modes
		// are read here so the tint follows them.
		//
		// buttonShow "Hover": the row is hidden until the pointer is on it, and
		// fades in over Theme.Motion.feedback (0.12s, ease out) as the original's
		// HoverToolbarView does.
		ui.Row().Label(tr("标题栏按钮")).Style(
			s.Gap(2), s.NoShrink(true), s.Align(s.Center), s.Translate(0, -4),
			ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}}),
			s.Opacity(func() float32 { return a.headerButtonOpacity() }),
		).Children(func() {
			ui.Dynamic(func() {
				sidebar, split := a.sidebarShown(), a.splitShown()
				preview, presenting := a.previewOnly(), a.presentingNote()
				source := n.source
				wysiwyg := !source && !preview && !presenting && !split
				iconButtonActive("sidebar", tr("显示或隐藏侧栏"), sidebar, func() {
					a.sidebarVisible.Set(!a.sidebarVisible.Peek())
				})
				iconButton("format", tr("格式化 Markdown"), a.formatMarkdown).Disabled(a.busy)
				iconButtonActive("split", tr("切换分栏"), split, a.toggleSplit).Disabled(a.busy)
				// The eye is the 所见即所得 ↔ 源码 switch, as it was: the reading
				// view has its own menu item, and 分栏 its own button.
				iconButtonActive("preview", tr("切换所见即所得 / 源码"), wysiwyg, a.toggleWysiwyg).Disabled(a.busy)
				iconButtonActive("presentation", tr("切换演示"), presenting, a.togglePresentation).Disabled(a.busy)
				// The original hangs an "AI" pill in the editor's corner; here it
				// rides the header's button row, hidden unless AI is on.
				if a.workspace.prefs.Get().AIEnabled && !presenting {
					a.aiChatPill()
				}
			})
		})
	})
}

// sidebarCreateButtons says whether the two creation buttons fit in the
// sidebar's top row: they ride to the right of the window buttons, clear of
// them, so a narrow sidebar leaves them in the note list header instead.
func (a *notebookApp) sidebarCreateButtons() bool {
	return a.sidebarVisible.Get() && a.sidebarW.Get() >= sidebarCreateButtonsWidth
}

// headerButtonOpacity is the original's buttonShow: 始终 shows the editor
// header's buttons, 悬停时 hides them until the pointer is on that row (its
// HoverToolbarView fades them in over 0.12s).
func (a *notebookApp) headerButtonOpacity() float32 {
	if a.workspace.buttonDisplay.Get() != "悬停时" {
		return 1
	}
	if a.headerHover.Get() {
		return 1
	}
	return 0
}

// iconButtonActive is iconButton with the accent tint while the mode is on.
func iconButtonActive(icon, label string, active bool, fn func()) ui.Element {
	style := quietButton
	if active {
		style = s.Of(s.Padding(0), s.MinWidth(30), s.MinHeight(30), s.Radius(6), s.Background(s.Transparent), s.BorderWidth(0), s.TextColor(ink), s.Hover(s.Background(hoverFill)), s.Pressed(s.Background(selection), s.Scale(.97)))
	}
	el := ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).Style(style).Children(func() {
		tint := iconColor
		if active {
			tint = green
		}
		ui.Icon(icons[icon]).Style(s.Width(17), s.Height(17), s.TextColor(tint))
	})
	return el
}

// editorHeaderEmpty is the editor's title bar with no note open: the title
// field empty, the three text commands grayed out.
func (a *notebookApp) editorHeaderEmpty() {
	left := a.leadingOf(25)
	ui.Row().Label(tr("编辑区头部")).DragWindow().OnHover(func(in bool) { a.headerHover.Set(in) }).Style(s.Height(chromeHeight), s.NoShrink(true), s.Gap(8), s.Background(func() s.Color { return a.pageFill() }), s.Padding(12, 18, 8, left)).Children(func() {
		ui.TextInput(a.title).Label(tr("笔记名称")).Ref(&a.titleInput).Style(
			s.Grow(1), s.MinWidth(0), s.FontSize(20), s.FontWeight(s.Bold),
			s.Background(s.Transparent), s.BorderWidth(0), s.Radius(0), s.Padding(0),
		)
		// Same row as with a note open: 悬停时 hides these until the pointer
		// reaches them (the original's titleBarAdditionalView follows buttonShow).
		ui.Row().Label(tr("标题栏按钮")).Style(
			s.Gap(2), s.NoShrink(true), s.Align(s.Center), s.Translate(0, -4),
			ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}}),
			s.Opacity(func() float32 { return a.headerButtonOpacity() }),
		).Children(func() {
			iconButton("format", tr("格式化 Markdown"), a.formatMarkdown).Disabled(true)
			iconButton("presentation", tr("切换演示"), a.togglePresentation).Disabled(true)
			iconButton("preview", tr("切换所见即所得 / 源码"), a.toggleMode).Disabled(true)
		})
	})
}

// galleryHeader keeps the same 52pt band while the card wall is shown, naming the
// folder the cards show.
func (a *notebookApp) galleryHeader() {
	left := a.leadingOf(21)
	ui.Row().Label("笔记墙头部").DragWindow().Style(s.Height(chromeHeight), s.NoShrink(true), s.Gap(8), s.Background(func() s.Color { return a.pageFill() }), s.Padding(12, 18, 8, left)).Children(func() {
		ui.Text(func() string {
			f := a.folder.Get()
			if f == "*" {
				return "全部笔记"
			}
			if f == "@trash" {
				return "废纸篓"
			}
			return displayFolder(folderLabel(f))
		}).Style(s.Grow(1), s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(ink))
		iconButton("new-note", "新建笔记", func() { a.create(false) }).Disabled(a.busy)
		iconButton("sidebar", "切换侧栏", func() { a.sidebarVisible.Set(!a.sidebarVisible.Peek()) })
		iconButton("list", "切换笔记列表", a.toggleNoteList)
		iconButton("more", "更多操作", func() {}).PopoverMenuButton(a.noteMenu)
	})
}

func (a *notebookApp) noteMenu(m *ui.Menu) {
	m.Item("打开笔记库").OnClick(a.chooseLibrary)
	m.Item("刷新笔记库").OnClick(a.reload)
	m.Item("恢复本地草稿…").OnClick(a.showDrafts)
	m.Item("保留草稿并退出").OnClick(a.keepDraftsAndQuit)
	m.Item("设置…").OnClick(a.openSettings)
	m.Separator()
	m.Item("新建文件夹").OnClick(func() { a.showFolderDialog("create") })
	f := a.folder.Peek()
	m.Item("重命名文件夹").Disabled(f == "" || f == "*" || f == "@trash").OnClick(func() { a.showFolderDialog("rename") })
	m.Item("移动文件夹…").Disabled(f == "" || f == "*" || f == "@trash").OnClick(func() { a.showFolderDialog("move") })
	m.Item(tr("移入废纸篓…")).Disabled(f == "" || f == "*" || f == "@trash").OnClick(func() { a.showFolderDialog("remove") })
	if n := a.current.Peek(); n != nil {
		m.Separator()
		m.Item(a.pinLabel()).OnClick(a.togglePin)
		m.Item("保存").OnClick(func() { a.flush() })
		m.Item("重命名").OnClick(a.rename)
		m.Item("另存副本").OnClick(func() { a.create(true) })
		m.Item("移动笔记…").OnClick(func() { a.showTransfer(false) })
		m.Item("复制笔记到…").OnClick(func() { a.showTransfer(true) })
		m.Item("笔记历史…").OnClick(a.showHistory)
		m.Item("导出 Markdown…").OnClick(func() { a.exportNote(false) })
		m.Item("导出纯文本…").OnClick(func() { a.exportNote(true) })
		m.Item("废纸篓").OnClick(a.trash)
		m.Separator()
		m.Item("切换编辑模式").OnClick(a.toggleMode)
		a.formatMenu(m, n)
	}
	m.Separator()
	m.Item("恢复最近删除").Disabled(a.lastTrash == "").OnClick(a.restore)
}

func (a *notebookApp) formatMenu(m *ui.Menu, n *editorSession) {
	tool := func(label string, action func()) {
		blocked := func() bool {
			return n.source || a.busy.Peek() || a.presenting.Peek() || a.workspace.previewOnly.Peek() || a.current.Peek() != n
		}
		m.Item(label).Disabled(blocked()).OnClick(func() {
			if blocked() {
				return
			}
			action()
			a.edited(n)
		})
	}
	tool("标题", func() { n.doc.SetHeading(1) })
	tool("正文", func() { n.doc.SetHeading(0) })
	m.Separator()
	tool("加粗", n.doc.ToggleBold)
	tool("斜体", n.doc.ToggleItalic)
	tool("下划线", n.doc.ToggleUnderline)
	tool("删除线", n.doc.ToggleStrikethrough)
	tool("行内代码", n.doc.ToggleCode)
	tool("代码块", n.doc.ToggleCodeBlock)
	tool("清单", func() { n.doc.ToggleList(richtext.Tasks) })
	tool("无序列表", func() { n.doc.ToggleList(richtext.Bullets) })
	tool("有序列表", func() { n.doc.ToggleList(richtext.Numbers) })
	tool("引用", n.doc.ToggleQuote)
}

// previewPadV is the room the reading pane keeps above and below the note:
// the page leaves its own top margin to the pane, as the original's page does.
const previewPadV float32 = 12

func (a *notebookApp) preview(n *editorSession, presentation bool) {
	ui.Dynamic(func() {
		a.previewEpoch.Get()
		_, body := splitFrontmatter(n.body())
		label := "笔记预览"
		p := a.workspace.prefs.Get()
		// The preview keeps its own face and size, falling back to the editor's.
		face, size := previewFontOf(p), previewSizeOf(p)
		if presentation {
			label = "演示正文"
			size = float32(p.SlideSize)
			if size <= 0 {
				size = 24
			}
		}
		// Reading shows the note the way the original's webview renders it:
		// tables, task lists, alerts, footnotes, math and inline images. The
		// presentation keeps the slide renderer, which pages pictures of its own.
		if !presentation {
			// The reading pane keeps its margin inside the page, as the
			// original's does: the view fills the pane to its edges, so its
			// scroll bar stands against the pane's edge, and the page pads its
			// text by the margin the pane gives it.
			padH, capW := float32(32), previewWidthOf(p)
			if a.splitMode.Peek() {
				padH, capW = 24, 0
			}
			// The original reads notes in a web view, where KaTeX and Mermaid
			// draw the formulas and diagrams; this version feeds it the page in
			// web/render (see render_mount.go and markdown_page.go), and draws
			// the note here where that page cannot be made.
			if a.webPreview(n, body, false, previewPadV, padH, capW) {
				return
			}
			a.markdownPreview(n, body, label, face, size, p, previewPadV, padH, capW)
			return
		}
		if a.webPreview(n, body, true, 0, 0, 0) {
			return
		}
		a.previewTextWith(body, label, face, size, p)
	})
}

// toggleWysiwyg is the eye button: 所见即所得 (rich text) and 源码 are the two
// ways to edit a note, so the button says which one you are in and switches to
// the other. The original storyboard wires this button to togglePreview:, which
// this version keeps as 视图 ▸ 预览 on its own.
func (a *notebookApp) toggleWysiwyg() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	// Coming from the reading view, split or slides: back to editing, in rich
	// text, instead of flipping into 源码 as a side effect of toggling.
	if a.workspace.previewOnly.Peek() || a.presenting.Peek() || a.splitMode.Peek() {
		a.workspace.previewOnly.Set(false)
		a.exitPresentation()
		if a.splitMode.Peek() {
			a.leaveSplit()
		}
		if n.source {
			n.toggleMode()
		}
		a.epoch.Update(func(v int) int { return v + 1 })
		a.status.Set("所见即所得编辑")
		return
	}
	n.toggleMode()
	a.epoch.Update(func(v int) int { return v + 1 })
	if n.source {
		a.status.Set("源码模式 · 保留原始 Markdown；切换富文本后编辑将规范化格式")
	} else {
		a.status.Set("所见即所得编辑")
	}
}

// viewMode is which of the three ways the note is shown: 0 edits it, 1 splits
// it with a reading pane, 2 reads it alone.
func (a *notebookApp) viewMode() int {
	switch {
	case a.workspace.previewOnly.Peek():
		return 2
	case a.splitMode.Peek():
		return 1
	}
	return 0
}

// cycleViewMode walks the eye through the three ways of showing a note, as the
// original's 预览 button steps its modes: 编辑 → 分栏 → 阅读 → 编辑.
func (a *notebookApp) cycleViewMode() {
	if a.busy.Peek() || !a.flush() || a.current.Peek() == nil {
		return
	}
	switch a.viewMode() {
	case 0:
		a.toggleSplit()
	case 1:
		a.leaveSplit()
		a.workspace.previewOnly.Set(true)
		a.exitPresentation()
		a.epoch.Update(func(v int) int { return v + 1 })
	default:
		a.workspace.previewOnly.Set(false)
		a.epoch.Update(func(v int) int { return v + 1 })
	}
}

// viewModeLabel names what the eye switches to next, for its tooltip.
func (a *notebookApp) viewModeLabel() string {
	switch a.viewMode() {
	case 1:
		return tr("切换到阅读模式")
	case 2:
		return tr("切换到编辑模式")
	}
	return tr("切换到分栏模式")
}

func (a *notebookApp) togglePreview() {
	if a.busy.Peek() || !a.flush() || a.current.Peek() == nil {
		return
	}
	a.leaveSplit()
	a.exitPresentation()
	a.workspace.previewOnly.Set(!a.workspace.previewOnly.Peek())
}
