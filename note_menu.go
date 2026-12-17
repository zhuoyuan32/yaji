package main

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

// The note row's own menu: a right-click on a note offers what that note can do,
// as the original's list does — its File menu on the selected note, in that
// order (Duplicate, Rename, Pin, Reveal, Reload, Move to Trash, Export), with
// 妙言 PPT beside 打开.

// noteRowMenu is the menu of one note of the list or of the sidebar.
func (a *notebookApp) noteRowMenu(m *ui.Menu, e entry) {
	a.fillMenu(m, a.noteRowItems(e))
}

// noteRowItems lists what a note's menu offers, apart from the menu itself, so
// the items can be read without a window.
func (a *notebookApp) noteRowItems(e entry) []sidebarItem {
	busy := a.busy.Peek()
	pin := tr("固定笔记")
	if e.Pinned {
		pin = tr("取消固定笔记")
	}
	return []sidebarItem{
		{title: tr("打开"), enabled: true, run: func() { a.open(e.Path) }},
		{title: presentMenuLabel(), enabled: true, run: func() { a.openAndPresent(e.Path) }},
		{title: tr("重命名"), enabled: !busy, run: func() { a.withNote(e.Path, a.rename) }},
		{title: tr("另存副本"), enabled: !busy, run: func() { a.withNote(e.Path, func() { a.create(true) }) }},
		{title: tr("移动笔记…"), enabled: !busy, run: func() { a.withNote(e.Path, func() { a.showTransfer(false) }) }},
		{title: tr("复制笔记到…"), enabled: !busy, run: func() { a.withNote(e.Path, func() { a.showTransfer(true) }) }},
		{title: tr("笔记历史…"), enabled: !busy, run: func() { a.withNote(e.Path, a.showHistory) }},
		{title: tr("重新载入当前笔记"), enabled: !busy, run: func() { a.withNote(e.Path, a.reloadCurrentNote) }},
		{title: pin, enabled: !busy, run: func() { a.togglePinOf(e.Path) }},
		{title: tr("在文件管理器中显示"), enabled: true, run: func() {
			if err := revealPathInFileManager(filepath.Join(a.lib.root, e.Path)); err != nil {
				a.report(err)
			}
		}},
		{title: tr("导出 Markdown…"), enabled: !busy, run: func() { a.withNote(e.Path, func() { a.exportNote(false) }) }},
		{title: tr("导出纯文本…"), enabled: !busy, run: func() { a.withNote(e.Path, func() { a.exportNote(true) }) }},
		{title: tr("移入废纸篓"), enabled: !busy, run: func() { a.trashPath(e.Path) }},
	}
}

// presentMenuLabel is what the deck is called in the menus: the original's own
// word for it.
func presentMenuLabel() string { return tr("妙言 PPT") }
