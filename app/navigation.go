package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"runtime"
	"strings"
)

// noteList is the original's SidebarNotesView: a 52pt header with the search
// field and the new-note button, then 52pt note rows.
func (a *notebookApp) noteList() {
	left := float32(13)
	// With the sidebar hidden, the row stands at the window's left where the
	// traffic lights are on macOS; Windows and Linux put theirs at the right.
	if !a.sidebarVisible.Peek() && runtime.GOOS == "darwin" {
		left = 92
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Background(func() s.Color { return a.noteListFill() })).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(chromeHeight), s.NoShrink(true), s.Gap(7), s.Align(s.Center), s.Padding(11, 12, 11, left)).Children(func() {
			// The original's note list leads with the sidebar toggle (its
			// icon_sidebar_left), which is where you reach for it when the
			// folders are hidden and the traffic lights are in the way.
			iconButtonActive("sidebar", tr("显示或隐藏侧栏"), a.sidebarShown(), func() {
				a.sidebarVisible.Set(!a.sidebarVisible.Peek())
			}).Disabled(a.busy)
			// The new-folder and new-note buttons moved to the sidebar's top row
			// beside the traffic lights (the user's call, 2026-12-08), so the
			// search field takes the row's remaining width.
			ui.TextInput(a.query).OnSubmit(a.submitSearch).Placeholder(tr("Search")).Label(tr("搜索笔记")).Tooltip(tr("搜索标题、路径和完整正文；空格分隔多个词，回车查看结果")).Ref(&a.searchInput).Style(
				s.Grow(1), s.MinWidth(0), s.Height(30), s.Radius(6), s.FontSize(13),
				s.Background(findFieldBg), s.BorderWidth(0), s.Padding(4, 8),
			)
			// The two creation buttons live in the sidebar's top row when it can
			// hold them; a narrower sidebar leaves them here, as before.
			ui.Dynamic(func() {
				if !a.sidebarCreateButtons() {
					iconButton("new-folder", tr("新建文件夹"), func() { a.showFolderDialog("create") }).Disabled(a.busy)
					iconButton("new-note", tr("新建笔记"), func() { a.create(false) }).Disabled(a.busy)
				}
			})
		})
		ui.Effect(func() {
			// Read the signal so the effect exists even before anything is
			// pending; then clear it and focus the field.
			if a.searchPending.Get() {
				a.searchPending.Set(false)
				a.searchInput.Focus()
			}
		})
		// The list is virtual: only the rows in view are made, so a library of
		// thousands of notes costs what the window shows. Its items are the
		// notes the folder and the search pick, as they change; a row is the
		// same 52pt row as before (name, date, the match line of a search).
		rows := ui.NewMemoFunc(a.listedItems, sameEntryList)
		list := ui.List(rows, func(e entry) string { return e.Path }, func(e entry, r ui.ListRow) {
			query := strings.ToLower(a.query.Peek())
			row := r.Element()
			row.Style(s.Width(s.Fill), s.Padding(6, 8), s.Radius(8),
				s.Background(func() s.Color {
					if cur := a.current.Get(); cur != nil && cur.path == e.Path {
						return a.selectionFill()
					}
					return s.Transparent
				})).OnClick(func() { a.open(e.Path) }).
				Drag(draggedNote{path: e.Path}).
				// A right-click on a note offers what the note can do, as the
				// original's list does: 妙言 PPT among them, which is the other
				// way the PPT guide names to start a deck.
				ContextMenu(func(m *ui.Menu) { a.noteRowMenu(m, e) }).
				Disabled(a.busy)
			row.Children(func() {
				ui.Column().Style(s.Gap(1), s.Width(s.Fill)).Children(func() {
					ui.Text(e.Title).Style(s.FontSize(14), s.TextColor(ink), s.MaxLines(1))
					if query != "" {
						if lines := searchPreview(e, query); len(lines) > 0 {
							ui.Text(lines[0]).Style(muted, s.Width(s.Fill), s.MaxLines(1))
						}
					}
					ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
						ui.Text(e.Date).Style(s.FontSize(11), s.TextColor(inkQuiet), s.MaxLines(1))
						if e.Pinned {
							ui.Icon(icons["pin"]).Style(s.Width(12), s.Height(12), s.TextColor(green))
						}
					})
				})
			})
		})
		// The list chooses its rows with the keys while it has the focus: the
		// row the keys land on opens. The bridge stays one way on purpose: a
		// mirror back from the open note into the list's selection was tried
		// twice (0.9.26, and again as 0.9.37 with a membership guard) and both
		// times it reopened notes on its own — single-mode, search, reload and
		// the TOC tests all failed. The row's highlight already follows
		// `current`; only the keys' starting row does not, and that is written
		// down as a known gap instead of being forced.
		list.Select(a.listSel)
		ui.Effect(func() {
			p := a.listSel.Get()
			if p == "" || a.busy.Peek() {
				return
			}
			if cur := a.current.Get(); cur != nil && cur.path == p {
				return
			}
			// Only a row this list is showing: a stale key from another folder
			// or library opens nothing.
			for _, e := range a.listedItems() {
				if e.Path == p {
					a.open(p)
					return
				}
			}
		})
		list.RowHeight(52).
			RowLabel(func(e entry) string { return tr("列表笔记：") + e.Path }).
			Label(tr("笔记列表")).
			Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(8), s.Gap(2))
	})
}

func (a *notebookApp) showFolderDialog(action string) {
	if a.busy.Peek() || !a.flush() {
		return
	}
	w := a.workspace
	target := a.folder.Peek()
	if target == "*" || target == "@trash" {
		target = ""
	}
	if action != "create" && target == "" {
		return
	}
	if action != "create" && action != "rename" && action != "remove" && action != "move" {
		return
	}
	w.folderIdentity = nil
	if action == "move" {
		info, err := a.lib.folderIdentity(target)
		if err != nil {
			a.report(err)
			return
		}
		w.folderIdentity = info
		parent := filepath.Dir(target)
		if parent == "." {
			parent = ""
		}
		w.folderDestination.Set("/" + parent)
		a.status.Set("选择目标文件夹；整个目录移动，同名目标不会被覆盖")
	}
	w.folderAction, w.folderTarget, w.folderLib = action, target, a.lib
	name := ""
	if action == "rename" {
		name = filepath.Base(target)
	}
	w.folderName.Set(name)
	w.folderError.Set("")
	w.folderOpen.Set(true)
}
func (a *notebookApp) submitFolder() {
	w := a.workspace
	if a.busy.Peek() || !w.folderOpen.Peek() || w.folderLib != a.lib || !a.flush() {
		return
	}
	action, target, name := w.folderAction, w.folderTarget, w.folderName.Peek()
	lib, identity := w.folderLib, w.folderIdentity
	destination := strings.TrimPrefix(w.folderDestination.Peek(), "/")
	if action == "move" {
		if err := a.checkFolderMoveSessions(target, destination); err != nil {
			a.report(err)
			return
		}
	}
	a.runIO(func() (func(), error) {
		next := ""
		var err error
		switch action {
		case "create":
			next, err = lib.createFolder(target, name)
		case "rename":
			next, err = lib.renameFolder(target, name)
		case "move":
			next, err = lib.moveFolder(target, destination, identity)
		case "remove":
			_, err = lib.trashFolder(target)
			next = filepath.Dir(target)
			if next == "." {
				next = ""
			}
		}
		if err != nil {
			return nil, err
		}
		notes, folders, err := lib.scan()
		if action == "move" {
			return func() { a.commitFolderMove(target, next, notes, folders, err) }, nil
		}
		return func() {
			a.resetReading()
			a.current.Set(nil)
			a.sessions = map[string]*editorSession{}
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.folder.Set(next)
			a.query.Set("")
			w.folderOpen.Set(false)
			a.status.Set("文件夹已更新")
			if err != nil {
				a.status.Set("文件夹已更新，但刷新失败：" + err.Error())
			}
		}, nil
	})
}
func (a *notebookApp) folderDialog() {
	w := a.workspace
	ui.Dialog(w.folderOpen, func(panel ui.Element) {
		panel.Label(tr("文件夹操作")).Style(s.Width(460), s.Padding(24), s.Gap(14), s.Background(white), s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Get())))
		// The original's dialog leads with an illustration; this version shows
		// the app's own icon there instead of the Mac app's bird.
		ui.Image(appIcon).Style(s.Width(64), s.Height(64))
		heading, action := tr("新建文件夹"), tr("添加")
		switch w.folderAction {
		case "rename":
			heading, action = tr("重命名文件夹"), tr("重命名")
		case "remove":
			heading, action = tr("移入废纸篓"), tr("移入废纸篓")
		case "move":
			heading, action = tr("移动文件夹"), tr("移动")
		}
		ui.Text(heading).Style(s.FontSize(20), s.FontWeight(s.Bold))
		if w.folderAction == "move" {
			ui.Select(w.folderDestination, func() []string {
				choices := []string{"/"}
				for _, folder := range a.folders.Peek() {
					if folder != "" && !pathInFolder(folder, w.folderTarget) {
						choices = append(choices, "/"+folder)
					}
				}
				return choices
			}).Label(tr("文件夹移动目标")).Disabled(a.busy).Style(s.Width(s.Fill))
			ui.Text(tr("保留整个目录内容与笔记历史；不合并或覆盖同名文件夹。")).Style(muted, s.Width(s.Fill))
		} else if w.folderAction != "remove" {
			ui.TextInput(w.folderName).OnSubmit(a.submitFolder).Placeholder(tr("文件夹名称")).Label(tr("文件夹名称")).Disabled(a.busy).Style(
				s.Width(s.Fill), s.Height(32), s.Radius(7), s.Padding(5, 10), s.FontSize(13),
				s.BorderWidth(1), s.BorderColor(lineColor), s.Background(white))
		} else {
			// The original's confirmation sentence, with the folder's name.
			ui.Text(trf(tr("将「%s」文件夹连同里面的内容一起移到废纸篓？"), displayFolder(w.folderTarget))).Style(muted, s.Width(s.Fill))
		}
		ui.Text(tr("位置：")+displayFolder(w.folderTarget)).Style(muted, s.Width(s.Fill))
		// The dialog shows what the folder action reports, not the note list's own
		// status ("选择笔记开始写作" read as the dialog's).
		ui.Dynamic(func() {
			text := a.status.Get()
			if !strings.Contains(text, tr("文件夹")) && !strings.Contains(text, "失败") {
				return
			}
			ui.Text(text).Label("文件夹操作状态").Style(muted, s.Width(s.Fill))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Justify(s.End)).Children(func() {
			ui.Button(tr("取消")).OnClick(func() { w.folderOpen.Set(false) }).Disabled(a.busy).Style(
				s.MinWidth(88), s.MinHeight(32), s.Radius(8), s.FontSize(13), s.Background(settingsFillLight), s.BorderWidth(0), s.TextColor(ink))
			ui.Button(action).OnClick(a.submitFolder).Disabled(a.busy).Style(
				s.MinWidth(88), s.MinHeight(32), s.Radius(8), s.FontSize(13), s.FontWeight(s.Semibold),
				s.Background(settingsBlue), s.BorderWidth(0), s.TextColor(white),
				s.Hover(s.Background(settingsBluePress)))
		})
	})
}

// focusSearch shows the note list when it is hidden and then puts the focus in
// its search field, as the original's find does.
func (a *notebookApp) focusSearch() {
	if !a.workspace.prefs.Peek().NoteList {
		a.searchPending.Set(true)
		a.toggleNoteList()
		a.epoch.Update(func(v int) int { return v + 1 })
		return
	}
	a.searchInput.Focus()
}

// listedItems is the notes the note list shows, from the folder, the search
// and the library's version: what the virtual list's rows are made of.
func (a *notebookApp) listedItems() []entry {
	a.epoch.Get()
	return a.listedNotes(a.folder.Get(), strings.ToLower(a.query.Get()))
}

// sameEntryList reports whether two lists of notes are the same rows of the
// same list: the virtual list keeps its rows, and their scroll, when they are.
func sameEntryList(x, y []entry) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i].Path != y[i].Path || x[i].Title != y[i].Title || x[i].Date != y[i].Date ||
			x[i].Pinned != y[i].Pinned || x[i].SearchText != y[i].SearchText {
			return false
		}
	}
	return true
}
