package main

import (
	"os/exec"
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

// The sidebar's own menus, as the original's storyboard gives them: the Folder
// submenu on a folder (New Folder, Rename Folder, Show in Finder, Open in
// Terminal) and the trash row's restore. Before 0.10.19 a right-click there did
// nothing at all.

// sidebarItem is one item of a sidebar menu, apart from the menu itself, so the
// items can be read without a window.
type sidebarItem struct {
	title   string
	enabled bool
	run     func()
}

// folderMenuItems lists what a right-click on a sidebar row offers: the library
// itself for 全部, a folder's own directory for a folder under it.
func (a *notebookApp) folderMenuItems(key string) []sidebarItem {
	if a.lib == nil || key == "" {
		return nil
	}
	busy := a.busy.Peek()
	items := []sidebarItem{
		{title: tr("新建文件夹"), enabled: !busy, run: func() { a.showFolderDialog("create") }},
	}
	if key == "*" {
		return append(items,
			sidebarItem{title: tr("刷新笔记库"), enabled: true, run: a.reload},
			sidebarItem{title: tr("在文件管理器中显示"), enabled: true, run: func() { a.revealSidebarFolder("*") }},
			sidebarItem{title: tr("在终端中打开"), enabled: true, run: func() { a.terminalAt("*") }},
		)
	}
	return append(items,
		sidebarItem{title: tr("重命名文件夹"), enabled: !busy, run: func() {
			a.folder.Set(key)
			a.showFolderDialog("rename")
		}},
		sidebarItem{title: tr("移动文件夹…"), enabled: !busy, run: func() {
			a.folder.Set(key)
			a.showFolderDialog("move")
		}},
		sidebarItem{title: tr("移入废纸篓…"), enabled: !busy, run: func() {
			a.folder.Set(key)
			a.showFolderDialog("remove")
		}},
		sidebarItem{title: tr("在文件管理器中显示"), enabled: true, run: func() { a.revealSidebarFolder(key) }},
		sidebarItem{title: tr("在终端中打开"), enabled: true, run: func() { a.terminalAt(key) }},
	)
}

// trashMenuItems lists what a right-click on the trash row offers.
func (a *notebookApp) trashMenuItems() []sidebarItem {
	return []sidebarItem{
		{title: tr("恢复最近删除"), enabled: a.lastTrash != "", run: a.restore},
		{title: tr("清空废纸篓…"), enabled: !a.busy.Peek(), run: func() {
			a.folder.Set("@trash")
			a.showFolderDialog("remove")
		}},
	}
}

// folderMenu builds the menu of a sidebar row from its items.
func (a *notebookApp) folderMenu(m *ui.Menu, key string) {
	a.fillMenu(m, a.folderMenuItems(key))
}

// trashMenu builds the menu of the trash row.
func (a *notebookApp) trashMenu(m *ui.Menu) { a.fillMenu(m, a.trashMenuItems()) }

// fillMenu adds items to a menu, a separator before the two that act on the
// folder itself rather than making one.
func (a *notebookApp) fillMenu(m *ui.Menu, items []sidebarItem) {
	for i, item := range items {
		// A line between the groups a menu falls into: 打开 and 妙言 PPT apart
		// from what changes the note, and the Trash at the end of it.
		switch {
		case i > 0 && (item.title == tr("重命名") || item.title == tr("固定笔记") || item.title == tr("取消固定笔记") ||
			item.title == tr("在文件管理器中显示") || item.title == tr("刷新笔记库") || item.title == tr("移入废纸篓") ||
			item.title == tr("恢复最近删除")):
			m.Separator()
		case i > 0 && (item.title == tr("导出 Markdown…")):
			m.Separator()
		}
		it := m.Item(item.title).Disabled(!item.enabled)
		if run := item.run; run != nil {
			it.OnClick(run)
		}
	}
}

// revealSidebarFolder shows a folder of the sidebar in the Finder: the library
// itself for 全部.
func (a *notebookApp) revealSidebarFolder(key string) {
	path, ok := a.sidebarFolderPath(key)
	if !ok {
		return
	}
	if err := revealPathInFileManager(path); err != nil {
		a.report(err)
	}
}

// terminalAt opens a terminal in the folder of the sidebar, as the original's
// Open in Terminal does.
func (a *notebookApp) terminalAt(key string) {
	path, ok := a.sidebarFolderPath(key)
	if !ok {
		return
	}
	cmd := exec.Command("/usr/bin/open", "-a", "Terminal", path)
	if err := cmd.Start(); err != nil {
		a.report(err)
		return
	}
	go func() { _ = cmd.Wait() }()
}

// sidebarFolderPath is the directory a sidebar row stands for.
func (a *notebookApp) sidebarFolderPath(key string) (string, bool) {
	if a.lib == nil {
		return "", false
	}
	if key == "" || key == "*" {
		return a.lib.root, true
	}
	return filepath.Join(a.lib.root, key), true
}
