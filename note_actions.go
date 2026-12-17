package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"path/filepath"
	"strings"
)

type managementState struct {
	transferOpen, historyOpen, confirmRestore *ui.Signal[bool]
	destination, name, revision, historyBody  *ui.Signal[string]
	versions                                  *ui.Signal[[]historyEntry]
	copy                                      bool
	owner                                     *editorSession
	lib                                       *library
}

func newManagementState() *managementState {
	return &managementState{transferOpen: ui.NewSignal(false), historyOpen: ui.NewSignal(false), confirmRestore: ui.NewSignal(false), destination: ui.NewSignal("/"), name: ui.NewSignal(""), revision: ui.NewSignal(""), historyBody: ui.NewSignal(""), versions: ui.NewSignalFunc([]historyEntry{}, nil)}
}
func (m *managementState) close() {
	m.transferOpen.Set(false)
	m.historyOpen.Set(false)
	m.confirmRestore.Set(false)
	m.owner = nil
	m.lib = nil
}

func (a *notebookApp) showTransfer(copyNote bool) {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	m := a.management
	m.close()
	m.owner = n
	m.lib = a.lib
	m.copy = copyNote
	folder := filepath.Dir(n.path)
	if folder == "." {
		folder = ""
	}
	m.destination.Set("/" + folder)
	name := strings.TrimSuffix(filepath.Base(n.path), filepath.Ext(n.path))
	if copyNote {
		name += " 副本"
	}
	m.name.Set(name)
	a.status.Set(tr("选择目标文件夹；同名笔记不会被覆盖"))
	m.transferOpen.Set(true)
}
func (a *notebookApp) submitTransfer() {
	m := a.management
	if a.busy.Peek() || !m.transferOpen.Peek() || m.owner == nil || a.current.Peek() != m.owner || a.lib != m.lib || !a.flush() {
		return
	}
	n, lib, copyNote := m.owner, m.lib, m.copy
	path, expected, destination, name := n.path, n.revision, strings.TrimPrefix(m.destination.Peek(), "/"), m.name.Peek()
	a.runIO(func() (func(), error) {
		var next string
		var err error
		if copyNote {
			next, err = lib.copyNote(path, destination, name, expected)
		} else {
			next, err = lib.moveNote(path, destination, expected)
		}
		if err != nil {
			return nil, err
		}
		notes, folders, scanErr := lib.scan()
		// The filesystem mutation has completed. Commit its new ownership even if
		// reading the destination later fails, never keep a stale source path.
		snap, readErr := lib.read(next)
		return a.afterRefresh(func() {
			a.resetReading()
			if !copyNote {
				delete(a.sessions, path)
				n.path = next
				a.sessions[next] = n
			}
			if readErr == nil {
				selected := newSession(next, snap)
				a.sessions[next] = selected
				a.current.Set(selected)
			} else {
				a.current.Set(n)
			}
			a.notes.Set(notes)
			a.folders.Set(folders)
			if !copyNote || readErr == nil {
				a.folder.Set(destination)
				a.title.Set(strings.TrimSuffix(filepath.Base(next), filepath.Ext(next)))
			}
			a.query.Set("")
			a.epoch.Update(func(v int) int { return v + 1 })
			verb := "已移动笔记"
			if copyNote {
				verb = "已复制笔记"
			}
			a.status.Set(verb + "：" + next)
			if readErr != nil {
				a.status.Set(a.status.Peek() + " · 重新载入失败：" + readErr.Error())
			}
		}, scanErr), nil
	})
}
func (a *notebookApp) transferDialog() {
	m := a.management
	ui.Dialog(m.transferOpen, func(panel ui.Element) {
		panel.Label(tr("笔记移动复制面板")).Style(s.Width(520), s.Padding(26), s.Gap(18), s.Background(white), s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Get())))
		title := tr("移动笔记")
		if m.copy {
			title = tr("复制笔记")
		}
		ui.Text(title).Style(s.FontSize(22))
		if m.owner != nil {
			ui.Text(m.owner.path).Style(muted)
		}
		ui.Text(tr("目标文件夹（/ 为笔记库根目录）")).Style(muted)
		ui.Select(m.destination, func() []string {
			result := []string{"/"}
			for _, f := range a.folders.Peek() {
				if f != "" {
					result = append(result, "/"+f)
				}
			}
			return result
		}).Label(tr("目标文件夹")).Disabled(a.busy).Style(s.Width(s.Fill))
		if m.copy {
			ui.TextInput(m.name).OnSubmit(a.submitTransfer).Placeholder(tr("副本名称")).Label(tr("副本名称")).Disabled(a.busy).Style(s.Width(s.Fill))
		}
		ui.Text(a.status).Label("笔记操作状态").Style(muted, s.Width(s.Fill))
		ui.Row().Style(s.Gap(12)).Children(func() {
			ui.Button(tr("取消笔记操作")).OnClick(m.close).Disabled(a.busy)
			ui.Button(tr("确定笔记操作")).OnClick(a.submitTransfer).Disabled(a.busy)
		})
	})
}

func (a *notebookApp) showHistory() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	if a.current == nil {
		return
	}
	n := a.current.Peek()
	if n == nil || a.lib == nil {
		return
	}
	lib, path := a.lib, n.path
	a.runIO(func() (func(), error) {
		versions, err := lib.history(path)
		if err != nil {
			return nil, err
		}
		return func() {
			m := a.management
			m.close()
			m.owner = n
			m.lib = lib
			m.versions.Set(versions)
			m.revision.Set("")
			m.historyBody.Set("")
			a.status.Set(tr("选择历史版本预览；恢复前会备份当前内容"))
			m.historyOpen.Set(true)
		}, nil
	})
}
func (a *notebookApp) selectHistory(revision string) {
	m := a.management
	if a.busy.Peek() || m.owner == nil || a.current.Peek() != m.owner || a.lib != m.lib {
		return
	}
	lib, path := m.lib, m.owner.path
	a.runIO(func() (func(), error) {
		snap, err := lib.readHistory(path, revision)
		if err != nil {
			return nil, err
		}
		return func() { m.revision.Set(revision); m.historyBody.Set(snap.Body); m.confirmRestore.Set(false) }, nil
	})
}
func (a *notebookApp) restoreHistory() {
	m := a.management
	if a.busy.Peek() || !m.historyOpen.Peek() || !m.confirmRestore.Peek() || m.owner == nil || a.current.Peek() != m.owner || a.lib != m.lib || !a.flush() {
		return
	}
	n, lib, revision := m.owner, m.lib, m.revision.Peek()
	if revision == "" {
		return
	}
	path, expected := n.path, n.revision
	a.runIO(func() (func(), error) {
		historical, err := lib.readHistory(path, revision)
		if err != nil {
			return nil, err
		}
		saved, err := lib.save(path, expected, historical.Body)
		if err != nil {
			return nil, err
		}
		versions, historyErr := lib.history(path)
		notes, folders, scanErr := lib.scan()
		if historyErr == nil {
			historyErr = scanErr
		}
		return a.afterRefresh(func() {
			restored := newSession(path, saved)
			a.sessions[path] = restored
			a.current.Set(restored)
			m.owner = restored
			m.versions.Set(versions)
			m.revision.Set("")
			m.historyBody.Set("")
			m.confirmRestore.Set(false)
			a.epoch.Update(func(v int) int { return v + 1 })
			a.previewEpoch.Update(func(v int) int { return v + 1 })
			a.status.Set("已恢复历史版本；恢复前内容已备份")
			a.notes.Set(notes)
			a.folders.Set(folders)
		}, historyErr), nil
	})
}
func (a *notebookApp) historyDialog() {
	m := a.management
	ui.Dialog(m.historyOpen, func(panel ui.Element) {
		panel.Label("笔记历史面板").Style(s.Width(800), s.Height(550), s.Padding(24), s.Gap(14), s.Background(white), s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Get())))
		ui.Text(tr("笔记历史")).Style(s.FontSize(22))
		if m.owner != nil {
			ui.Text(m.owner.path).Style(muted)
		}
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(18)).Children(func() {
			ui.ScrollView().Label(tr("历史版本列表")).Style(s.Width(240), s.Height(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
				ui.Dynamic(func() {
					versions := m.versions.Get()
					chosen := m.revision.Get()
					if len(versions) == 0 {
						ui.Text(tr("尚无历史版本；修改并保存后会保留旧内容。")).Style(muted, s.Width(s.Fill))
					}
					for _, v := range versions {
						ui.ButtonBase().Label(tr("历史版本：")+v.Revision).OnClick(func() { a.selectHistory(v.Revision) }).Disabled(a.busy).Style(quietButton, s.Width(s.Fill), s.Padding(10), s.When(chosen == v.Revision, s.Background(selection))).Children(func() {
							ui.Column().Style(s.Gap(6)).Children(func() {
								ui.Text(v.Date.Format("2006/01/02 15:04:05")).Style(s.FontSize(14))
								ui.Text(fmt.Sprintf("%d 字节 · %s", v.Size, v.Revision[:8])).Style(muted)
							})
						})
					}
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					raw := m.historyBody.Get()
					doc := richtext.NewDocument(sourceText(raw))
					richtext.EditorBase(doc, richtext.EditorOptions{Label: tr("历史原文预览"), ReadOnly: true, NoMarkdown: true, Font: appFont, FontSize: 14, LineHeight: 1.4}).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(white), s.TextColor(ink))
				})
			})
		})
		ui.Text(a.status).Label("历史操作状态").Style(muted, s.Width(s.Fill))
		ui.Checkbox(m.confirmRestore, tr("确认将当前笔记恢复为所选版本")).Disabled(func() bool { return a.busy.Get() || m.revision.Get() == "" })
		ui.Row().Style(s.Gap(12)).Children(func() {
			ui.Button(tr("关闭笔记历史")).OnClick(m.close).Disabled(a.busy)
			ui.Button(tr("恢复所选版本")).OnClick(a.restoreHistory).Disabled(func() bool { return a.busy.Get() || m.revision.Get() == "" || !m.confirmRestore.Get() })
		})
	})
}

// togglePin flips the note's pin attribute, as the original's Pin Note does.
// The attribute lives on the file, so the note's bytes and history stay put.
func (a *notebookApp) togglePin() {
	if a.current == nil {
		return
	}
	if n := a.current.Peek(); n != nil {
		a.togglePinOf(n.path)
	}
}

// togglePinOf flips the pin attribute of one note of the library, as the note
// list's own menu does for the note it was opened on.
func (a *notebookApp) togglePinOf(path string) {
	if a.busy.Peek() || a.lib == nil || path == "" {
		return
	}
	lib := a.lib
	abs, err := lib.path(path)
	if err != nil {
		a.report(err)
		return
	}
	next := !readPin(abs)
	a.runIO(func() (func(), error) {
		if err := writePin(abs, next); err != nil {
			return nil, err
		}
		notes, folders, err := lib.scan()
		return a.afterRefresh(func() {
			// A pin lives in an extended attribute, which leaves size and mtime
			// alone: the metadata cache must not hand back the old flag.
			a.auto.cache = nil
			a.notes.Set(notes)
			a.folders.Set(folders)
			if next {
				a.status.Set("已固定：" + path)
			} else {
				a.status.Set("已取消固定：" + path)
			}
		}, err), nil
	})
}

// pinnedCurrent reports whether the open note carries the pin attribute, for
// the menu item's title.
func (a *notebookApp) pinnedCurrent() bool {
	if a.current == nil || a.lib == nil {
		return false
	}
	n := a.current.Peek()
	if n == nil {
		return false
	}
	abs, err := a.lib.path(n.path)
	if err != nil {
		return false
	}
	return readPin(abs)
}
