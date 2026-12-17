package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/richtext"
)

// hasCurrentNote reports whether a note is open; a nil-safe check so the menu
// can be built before the window exists, as the tests do.
func (a *notebookApp) hasCurrentNote() bool {
	return a.current != nil && a.current.Peek() != nil
}

func (a *notebookApp) sidebarShown() bool {
	return a.sidebarVisible == nil || a.sidebarVisible.Peek()
}

func (a *notebookApp) noteListShown() bool {
	return a.workspace != nil && a.workspace.prefs != nil && a.workspace.prefs.Peek().NoteList
}

func (a *notebookApp) presentingNote() bool {
	return a.presenting != nil && a.presenting.Peek()
}

func (a *notebookApp) previewOnly() bool {
	return a.workspace != nil && a.workspace.previewOnly != nil && a.workspace.previewOnly.Peek()
}

func (a *notebookApp) splitShown() bool {
	return a.splitMode != nil && a.splitMode.Peek()
}

// editingText mirrors formatShortcut: text formats only apply to a writable
// rich-text editor that is on screen.
func (a *notebookApp) editingText() bool {
	if a.busy != nil && a.busy.Peek() {
		return false
	}
	n := a.current
	if n == nil || n.Peek() == nil || n.Peek().source || a.presentingNote() || a.previewOnly() {
		return false
	}
	return true
}

// selectedFolder reports whether the sidebar selection is a real folder that
// the folder commands may act on.
func (a *notebookApp) selectedFolder() bool {
	if a.folder == nil {
		return false
	}
	f := a.folder.Peek()
	return f != "" && f != "*" && f != "@trash"
}

func (a *notebookApp) nativeMenu() *mygo.Menu {
	item := func(label, key string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: key, Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			if a.ctx != nil {
				a.ctx.Post(fn)
			}
		}}
	}
	// off disables what has nothing to act on, as the original's menu items
	// gray out; checked marks the on/off commands, drawn with a check mark.
	off := func(it *mygo.MenuItem, disabled bool) *mygo.MenuItem {
		it.Disabled = disabled
		return it
	}
	checked := func(it *mygo.MenuItem, on bool) *mygo.MenuItem {
		it.Type = mygo.MenuItemCheckbox
		it.Checked = on
		return it
	}
	hasNote := a.hasCurrentNote()
	// 编辑 ▸ AI: the five actions the editor can really run, with the
	// original's ⌘⌥1–5. They gray out when AI is off or no note is open.
	aiItems := make([]*mygo.MenuItem, 0, len(aiActionTitles))
	for _, action := range aiActionTitles {
		id := action.ID
		aiItems = append(aiItems, off(item(action.Title, action.Key, func() { a.aiRunAction(id) }), !a.aiReady()))
	}
	canFormat := a.editingText()
	// The bar is the original's: the app's own menu, then 文件, 编辑, 格式, 视图
	// and 窗口. What a writer reaches for is on one of them; what is done now
	// and then — importing, exporting, the note's files — sits one level in,
	// where it does not push the bar's width out for commands nobody reads.
	folderItems := []*mygo.MenuItem{
		item(tr("新建文件夹…"), "CmdOrCtrl+Shift+N", func() { a.showFolderDialog("create") }),
		off(item(tr("重命名文件夹…"), "", func() { a.showFolderDialog("rename") }), !a.selectedFolder()),
		off(item(tr("移动文件夹…"), "", func() { a.showFolderDialog("move") }), !a.selectedFolder()),
		off(item(tr("移入废纸篓…"), "", func() { a.showFolderDialog("remove") }), !a.selectedFolder()),
	}
	importItems := []*mygo.MenuItem{
		item(tr("导入 Markdown…"), "", func() { a.importNotes(false) }),
		item(tr("导入文件夹…"), "", func() { a.importNotes(true) }),
	}
	exportItems := []*mygo.MenuItem{
		off(item(tr("导出 Markdown…"), "", func() { a.exportNote(false) }), !hasNote),
		off(item(tr("导出 HTML…"), "", a.exportNoteHTML), !hasNote),
		off(item(tr("导出 PDF…"), "Ctrl+CmdOrCtrl+P", a.exportNotePDF), !hasNote),
		off(item(tr("导出雅记 PPT PDF…"), "", a.exportNoteDeckPDF), !hasNote),
		off(item(tr("导出图片…"), "Ctrl+CmdOrCtrl+I", a.exportNoteImage), !hasNote),
		off(item(tr("导出纯文本…"), "", func() { a.exportNote(true) }), !hasNote),
	}
	moreItems := []*mygo.MenuItem{
		off(item(tr("移动笔记…"), "", func() { a.showTransfer(false) }), !hasNote),
		off(item(tr("复制笔记到…"), "", func() { a.showTransfer(true) }), !hasNote),
		off(item(tr("重新载入当前笔记"), "CmdOrCtrl+Shift+R", a.reloadCurrentNote), !hasNote),
		off(item(a.pinLabel(), "CmdOrCtrl+Shift+P", a.togglePin), !hasNote),
		mygo.Separator(),
		item(tr("独立编辑模式…"), "CmdOrCtrl+O", a.openSingle),
		off(item(tr("离开独立编辑模式"), "CmdOrCtrl+Shift+W", a.closeSingle), !a.singleModeActive()),
		item(tr("打开笔记库…"), "", a.chooseLibrary),
		mygo.Separator(),
		item(tr("恢复本地草稿…"), "", a.showDrafts),
		item(tr("保留草稿并退出"), "", a.keepDraftsAndQuit),
	}
	// The app menu, item for item as the original's storyboard lays it out
	// (MiaoYan's apple menu): 关于, 开源许可, 检查更新, 设置…, 全局唤起, the three
	// hide commands, 清理未使用的附件 on the original's ⌥⇧⌘⌫, and 退出. The title
	// stays the role's, the app's own name.
	appItems := []*mygo.MenuItem{
		item(tr("关于雅记"), "", a.showAbout),
		item(tr("开源许可"), "", a.showLicenses),
		item(tr("检查更新"), "", a.checkForUpdates),
		mygo.Separator(),
		item(tr("设置…"), "CmdOrCtrl+,", a.openSettings),
		mygo.Separator(),
		item(tr("全局唤起雅记"), a.activateAccelerator(), a.activateWindow),
		{Label: tr("隐藏雅记"), Role: mygo.RoleHide},
		{Label: tr("隐藏其他"), Role: mygo.RoleHideOthers},
		{Label: tr("显示全部"), Role: mygo.RoleUnhide},
		mygo.Separator(),
		item(tr("清理未使用的附件"), "Alt+Shift+CmdOrCtrl+Backspace", a.cleanUnusedAttachments),
		{Label: tr("退出雅记"), Role: mygo.RoleQuit},
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: appItems},
		{Label: tr("文件"), Submenu: []*mygo.MenuItem{
			item(tr("新建笔记"), "CmdOrCtrl+N", func() { a.create(false) }),
			item(tr("搜索笔记…"), "CmdOrCtrl+/", func() { a.searchInput.Focus() }),
			mygo.Separator(),
			off(item(tr("保存"), "CmdOrCtrl+S", func() { a.flush() }), !hasNote),
			off(item(tr("重命名笔记"), "CmdOrCtrl+R", func() { a.titleInput.Focus() }), !hasNote),
			off(item(tr("另存副本"), "CmdOrCtrl+D", func() { a.create(true) }), !hasNote),
			mygo.Separator(),
			{Label: tr("导入"), Submenu: importItems},
			{Label: tr("导出"), Submenu: exportItems},
			mygo.Separator(),
			off(item(tr("在文件管理器中显示"), "CmdOrCtrl+Alt+R", a.revealSelectionInFinder), !hasNote),
			off(item(tr("笔记历史…"), "", a.showHistory), !hasNote),
			off(item(tr("移入废纸篓"), "", a.trash), !hasNote),
			mygo.Separator(),
			{Label: tr("文件夹"), Submenu: folderItems},
			{Label: tr("更多"), Submenu: moreItems},
			mygo.Separator(),
			item(tr("关闭窗口"), "CmdOrCtrl+W", func() {
				if a.win != nil {
					a.win.Close()
				}
			}),
		}},
		// The stock Edit menu plus the original's AI and Find commands.
		{Label: tr("编辑"), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo},
			{Role: mygo.RoleRedo},
			mygo.Separator(),
			{Role: mygo.RoleCut},
			{Role: mygo.RoleCopy},
			{Role: mygo.RolePaste},
			mygo.Separator(),
			{Role: mygo.RoleSelectAll},
			mygo.Separator(),
			off(item(tr("查找…"), "CmdOrCtrl+F", a.openFind), !hasNote),
			off(item(tr("查找下一个"), "CmdOrCtrl+G", func() { a.findNext(true) }), !hasNote),
			off(item(tr("查找上一个"), "CmdOrCtrl+Shift+G", func() { a.findNext(false) }), !hasNote),
			mygo.Separator(),
			{Label: "AI", Submenu: aiItems},
		}},
		{Label: tr("格式"), Submenu: []*mygo.MenuItem{
			off(item(tr("加粗"), "CmdOrCtrl+B", func() {
				a.formatShortcut(func(n *editorSession) { n.doc.ToggleBold() })
			}), !canFormat),
			off(item(tr("斜体"), "CmdOrCtrl+I", func() {
				a.formatShortcut(func(n *editorSession) { n.doc.ToggleItalic() })
			}), !canFormat),
			off(item(tr("下划线"), "CmdOrCtrl+U", func() {
				a.formatShortcut(func(n *editorSession) { n.doc.ToggleUnderline() })
			}), !canFormat),
			off(item(tr("删除线"), "CmdOrCtrl+Shift+X", func() {
				a.formatShortcut(func(n *editorSession) { n.doc.ToggleStrikethrough() })
			}), !canFormat),
			off(item(tr("行内代码"), "CmdOrCtrl+E", func() {
				a.formatShortcut(func(n *editorSession) { n.doc.ToggleCode() })
			}), !canFormat),
			off(item(tr("代码块"), "CmdOrCtrl+Shift+E", func() {
				a.formatShortcut(func(n *editorSession) { n.doc.ToggleCodeBlock() })
			}), !canFormat),
			off(item(tr("清单"), "CmdOrCtrl+T", func() {
				a.formatShortcut(func(n *editorSession) { n.doc.ToggleList(richtext.Tasks) })
			}), !canFormat),
			mygo.Separator(),
			off(item(tr("格式化 Markdown"), "", a.formatMarkdown), !hasNote),
		}},
		{Label: tr("视图"), Submenu: []*mygo.MenuItem{
			checked(item(tr("显示或隐藏侧栏"), "CmdOrCtrl+1", func() { a.sidebarVisible.Set(!a.sidebarVisible.Peek()) }), a.sidebarShown()),
			checked(item(tr("显示或隐藏笔记列表"), "CmdOrCtrl+2", a.toggleNoteList), a.noteListShown()),
			off(checked(item(tr("切换所见即所得 / 源码"), "CmdOrCtrl+3", a.toggleMode), hasNote && !a.current.Peek().source), !hasNote),
			checked(item(tr("演示"), "CmdOrCtrl+4", a.togglePresentation), a.presentingNote()),
			off(checked(item(tr("分栏预览"), "CmdOrCtrl+\\", a.toggleSplit), a.splitShown()), !hasNote),
			off(checked(item(tr("预览"), "", a.togglePreview), a.previewOnly()), !hasNote),
			off(checked(item(tr("大纲目录"), "CmdOrCtrl+5", a.toggleTOC), a.tocOpen != nil && a.tocOpen.Peek()), !hasNote || a.presenting.Peek()),
			mygo.Separator(),
			item(tr("放大"), "CmdOrCtrl+Plus", func() { a.zoomFont(1) }),
			item(tr("缩小"), "CmdOrCtrl+-", func() { a.zoomFont(-1) }),
			item(tr("实际大小"), "CmdOrCtrl+0", func() { a.zoomFont(0) }),
			mygo.Separator(),
			{Label: tr("排序方式"), Submenu: a.sortMenuItems(item, checked)},
			checked(item(tr("始终置顶"), "CmdOrCtrl+T", a.toggleAlwaysOnTop), a.alwaysOnTopShown()),
			off(checked(item(tr("幻灯片大纲"), "CmdOrCtrl+Shift+O", func() {
				if a.presentingNote() {
					a.outlineOpen.Set(true)
				}
			}), a.outlineOpen != nil && a.outlineOpen.Peek()), !a.presentingNote()),
			item(tr("返回卡片墙"), "", func() { a.browse(a.folder.Peek()) }),
		}},
		// 窗口, in the bar's own words: the stock role menu brings the
		// system's label and the open windows under it.
		{Label: tr("窗口"), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize},
			{Role: mygo.RoleZoom},
			mygo.Separator(),
			{Role: mygo.RoleFront},
		}},
	})
}

// activateAccelerator is the accelerator 全局唤起雅记 shows: whatever the
// settings recorded for 唤起快捷键, and nothing until one is recorded.
func (a *notebookApp) activateAccelerator() string {
	if a.workspace == nil || a.workspace.activateShortcut == nil {
		return ""
	}
	return a.workspace.activateShortcut.Peek().Accelerator()
}

// pinLabel is the original's Pin Note / Unpin Note title.
func (a *notebookApp) pinLabel() string {
	if a.pinnedCurrent() {
		return tr("取消固定笔记")
	}
	return tr("固定笔记")
}

// sortMenuItems is 视图 ▸ 排序方式: the original's three keys (Modification
// date, Creation date, Title) with a check on the one in use, and Ascending /
// Descending below them, as its storyboard lists them.
func (a *notebookApp) sortMenuItems(item func(string, string, func()) *mygo.MenuItem, checked func(*mygo.MenuItem, bool) *mygo.MenuItem) []*mygo.MenuItem {
	by, descending := sortCreation, true
	if a.workspace != nil && a.workspace.prefs != nil {
		p := a.workspace.prefs.Peek()
		by, descending = normalizeSortKey(p.SortBy), p.SortDescending
	}
	items := make([]*mygo.MenuItem, 0, len(sortKeys)+3)
	for _, key := range sortKeys {
		key := key
		items = append(items, checked(item(tr(key), "", func() { a.setSort(key, descending) }), by == key))
	}
	items = append(items,
		checked(item(tr("升序"), "", func() { a.toggleSortDirection(false) }), !descending),
		checked(item(tr("降序"), "", func() { a.toggleSortDirection(true) }), descending),
	)
	return items
}

// alwaysOnTopShown is the 始终置顶 check mark, nil-safe for the menu the tests
// build before a window exists.
func (a *notebookApp) alwaysOnTopShown() bool {
	return a.workspace != nil && a.workspace.prefs != nil && a.workspace.prefs.Peek().AlwaysOnTop
}

// The original's Zoom In / Zoom Out / Actual Size step the editor's font size
// and the preview's together, inside 12…28, and reset both to 16 (ShellModel
// adjustFontSize).
const (
	zoomMinSize     = 12
	zoomMaxSize     = 28
	zoomDefaultSize = 16
)

func zoomClamp(size int) int {
	if size < zoomMinSize {
		return zoomMinSize
	}
	if size > zoomMaxSize {
		return zoomMaxSize
	}
	return size
}

// zoomFont is 视图 ▸ 放大／缩小／实际大小. delta 0 restores the default pair.
func (a *notebookApp) zoomFont(delta int) {
	w := a.workspace
	p := w.prefs.Peek()
	editor := int(p.FontSize + 0.5)
	preview := int(p.PreviewSize + 0.5)
	if preview <= 0 {
		preview = editor
	}
	if delta == 0 {
		editor, preview = zoomDefaultSize, zoomDefaultSize
	} else {
		editor, preview = zoomClamp(editor+delta), zoomClamp(preview+delta)
	}
	p.FontSize, p.PreviewSize = float64(editor), float64(preview)
	if err := savePreferences(w.prefsPath, p); err != nil {
		a.report(err)
		return
	}
	w.prefs.Set(p)
	// The settings panel edits the same pair; it reads these.
	w.fontSize.Set(p.FontSize)
	w.previewSize.Set(p.PreviewSize)
	a.status.Set(trf("字号：%d", editor))
}

// toggleAlwaysOnTop is 视图 ▸ 始终置顶 (⌘T): it saves the choice, lifts or drops
// the window and keeps the settings page's switch in step.
func (a *notebookApp) toggleAlwaysOnTop() {
	p := a.workspace.prefs.Peek()
	p.AlwaysOnTop = !p.AlwaysOnTop
	if err := savePreferences(a.workspace.prefsPath, p); err != nil {
		a.report(err)
		return
	}
	a.workspace.prefs.Set(p)
	a.workspace.alwaysOnTop.Set(p.AlwaysOnTop)
	if a.win != nil {
		a.win.SetAlwaysOnTop(p.AlwaysOnTop)
	}
}
