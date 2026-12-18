package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func (a *notebookApp) browse(folder string) {
	if a.busy.Peek() || !a.flush() {
		return
	}
	a.resetReading()
	a.current.Set(nil)
	a.galleryMode.Set(true)
	a.folder.Set(folder)
	a.query.Set("")
	a.reload()
}

func (a *notebookApp) sidebarRow(icon, label, key string) {
	row := ui.ButtonBase().Label(label).OnClick(func() { a.browse(key) })
	if key == "@trash" {
		row.ContextMenu(a.trashMenu).
			OnDrop(func(v draggedNote, at ui.Point) { a.dropNoteInTrash(v.path) })
	}
	row.Disabled(a.busy).Style(quietButton, s.Width(s.Fill), s.Height(sidebarRowHeight), s.Padding(6, 10), s.Radius(8), s.Background(func() s.Color {
		if a.folder.Get() == key {
			return a.selectionFill()
		}
		return s.Transparent
	})).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
			ui.Icon(icons[icon]).Style(s.Width(17), s.Height(17), s.TextColor(iconColor))
			ui.Text(label).Style(s.FontSize(14), s.Grow(1), s.MaxLines(1))
		})
	})
}

func (a *notebookApp) toggleSidebarExpanded(path string) {
	if a.expandedFolders == nil {
		a.expandedFolders = make(map[string]bool)
	}
	a.expandedFolders[path] = !a.expandedFolders[path]
	a.epoch.Update(func(v int) int { return v + 1 })
}

func (a *notebookApp) sidebarTreeRow(icon, title, key string, depth int, expandable, expanded bool, toggle, selectRow func()) {
	rowLabel := tr("文件夹：") + key
	if key == "*" {
		// The row's accessibility label stays distinct from the visible 全部.
		rowLabel = tr("全部笔记")
	}
	// The original insets its selection pill 6pt from the row's edges, 3pt
	// vertically, with corners of 8 (Theme.Metrics.selectionInsetH/V and
	// selectionCornerRadius).
	ui.Row().Style(s.Width(s.Fill), s.Height(sidebarRowHeight), s.Gap(0), s.Padding(0, 2, 0, 2+float32(depth*12))).Children(func() {
		if expandable {
			name, disclosure := tr("展开：")+title, "disclosure-right"
			if expanded {
				name, disclosure = tr("收起：")+title, "disclosure-down"
			}
			ui.ButtonBase().Label(name).Tooltip(name).OnClick(toggle).Style(quietButton, s.Width(14), s.Height(sidebarRowHeight-2), s.Padding(0), s.NoShrink(true), s.MinWidth(14)).Children(func() {
				ui.Icon(icons[disclosure]).Style(s.Width(11), s.Height(11), s.TextColor(iconColor))
			})
		} else {
			ui.Box().Style(s.Width(14), s.Height(sidebarRowHeight-2), s.NoShrink(true))
		}
		row := ui.ButtonBase().Label(rowLabel).Tooltip(title).OnClick(selectRow).
			ContextMenu(func(m *ui.Menu) { a.folderMenu(m, key) })
		if key == "*" {
			// 全部 is the library itself: a note or a folder dropped on it
			// moves out to the top of the library.
			row = row.OnDrop(func(v draggedNote, at ui.Point) { a.dropNoteInto(v.path, "") }).
				OnDrop(func(v draggedFolder, at ui.Point) { a.dropFolderInto(v.path, "") })
		} else {
			row = a.dragFolderRow(row, key)
		}
		row.Disabled(a.busy).Style(quietButton, s.Grow(1), s.MinWidth(0), s.Height(sidebarRowHeight-6), s.Radius(8), s.Padding(4, 4), s.Background(func() s.Color {
			if a.folder.Get() == key {
				return a.selectionFill()
			}
			return s.Transparent
		})).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
				ui.Icon(icons[icon]).Style(s.Width(17), s.Height(17), s.TextColor(iconColor))
				ui.Text(title).Style(s.FontSize(14), s.Grow(1), s.MaxLines(1))
			})
		})
	})
}

func (a *notebookApp) sidebarNoteRow(note entry, depth int, current *editorSession) {
	selected := current != nil && current.path == note.Path
	ui.Row().Style(s.Width(s.Fill), s.Height(sidebarRowHeight), s.Padding(0, 2)).Children(func() {
		dragNoteRow(ui.ButtonBase().Label(tr("打开笔记：")+note.Path).Tooltip(note.Title).OnClick(func() { a.open(note.Path) }).
			ContextMenu(func(m *ui.Menu) { a.noteRowMenu(m, note) }), note).Disabled(a.busy).Style(quietButton, s.Grow(1), s.MinWidth(0), s.Height(sidebarRowHeight-6), s.Radius(8), s.Padding(4, 6, 4, 6+float32(depth*12)), s.Background(func() s.Color {
			if selected {
				return a.selectionFill()
			}
			return s.Transparent
		})).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Icon(icons["document"]).Style(s.Width(15), s.Height(15), s.TextColor(iconColor))
				ui.Text(note.Title).Style(s.FontSize(14), s.Grow(1), s.MaxLines(1))
				if note.Pinned {
					ui.Icon(icons["pin"]).Style(s.Width(12), s.Height(12), s.TextColor(green))
				}
			})
		})
	})
}

func (a *notebookApp) sidebarFolderNode(path string, depth int, folders []string, notes []entry, current *editorSession) {
	children, directNotes := false, false
	for _, folder := range folders {
		if folder != path && filepath.Dir(folder) == path {
			children = true
			break
		}
	}
	// Notes hang under a folder only while the note list is hidden, so a folder
	// holding nothing but notes has no disclosure arrow beside a shown list.
	if !a.workspace.prefs.Get().NoteList {
		for _, note := range notes {
			if note.Folder == path {
				directNotes = true
				break
			}
		}
	}
	expandable := children || directNotes
	expanded := a.expandedFolders[path]
	label := folderLabel(path)
	a.sidebarTreeRow("folder", label, path, depth, expandable, expanded, func() { a.toggleSidebarExpanded(path) }, func() { a.browse(path) })
	if !expanded {
		return
	}
	for _, folder := range folders {
		if folder != path && filepath.Dir(folder) == path {
			a.sidebarFolderNode(folder, depth+1, folders, notes, current)
		}
	}
	if !a.workspace.prefs.Get().NoteList {
		for _, note := range notes {
			if note.Folder == path {
				a.sidebarNoteRow(note, depth+1, current)
			}
		}
	}
}

func (a *notebookApp) sidebarTree() {
	notes := a.sortedNotes()
	allExpanded := a.expandedFolders["*"]
	a.sidebarTreeRow("all-notes", tr("全部"), "*", 0, len(notes) > 0, allExpanded, func() { a.toggleSidebarExpanded("*") }, func() { a.browse("*") })
}

func (a *notebookApp) sidebar() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 10), s.Gap(5), s.Background(func() s.Color { return a.sidebarFill() })).Children(func() {
		// The traffic lights sit at the window's top left, over this column, so
		// the first row reserves room for them and stays draggable; the two
		// create buttons ride to their right (the user's call, 2026-12-08) and
		// step aside when the sidebar is too narrow to hold them clear of the
		// lights — the menu's ⇧⌘N / ⌘N stay reachable either way.
		ui.Dynamic(func() {
			// The whole top band drags the window: the column's top padding
			// is folded into this row so the drag reaches the window's edge,
			// and the buttons inside still take their own presses. The traffic
			// lights stand over the band at the left on macOS only; Windows and
			// Linux put their caption buttons at the top right of the window,
			// over the editor header, so nothing of the sidebar keeps clear.
			room := float32(0)
			if runtime.GOOS == "darwin" {
				room = trafficLightsRoom
			}
			ui.Row().Label("侧栏顶部拖动区").DragWindow().Style(s.Height(42), s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.Align(s.Center), s.Padding(14, 0, 0, 0)).Children(func() {
				ui.Box().Label("窗口按钮预留区").DragWindow().Style(s.Grow(1), s.MinWidth(room), s.Height(28), s.NoShrink(true))
				if a.sidebarCreateButtons() {
					iconButton("new-folder", tr("新建文件夹"), func() { a.showFolderDialog("create") }).Disabled(a.busy)
					iconButton("new-note", tr("新建笔记"), func() { a.create(false) }).Disabled(a.busy)
				}
			})
		})
		// The original's brand lockup: a 22pt bird, 3pt from a wordmark two
		// points above the folder labels, in a 52pt row, both starting on the
		// folder icons' leading edge. A press on it opens the settings: the
		// app menu carries 设置… on macOS, while Windows and Linux draw no
		// menu bar the app can hang it on, so the lockup is their way in.
		ui.Row().Label(tr("打开设置")).OnClick(a.openSettings).Tooltip(tr("打开设置")).Style(
			s.Height(brandRowHeight), s.Gap(3), s.Padding(2, 10), s.Radius(8),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(hoverFill)),
		).Children(func() {
			// The bird is the same white silhouette, tinted with the same token
			// as the wordmark so the lockup keeps one colour in both appearances.
			ui.Box().Style(s.Width(22), s.Height(22)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.ImageRegion(brandWhite, ui.Rect{}, r, ui.ImageOptions{Tint: green})
			})
			ui.Text("雅记").Style(s.FontSize(16), s.TextColor(green))
		})
		ui.Dynamic(func() {
			a.folder.Get()
			a.epoch.Get()
			a.sidebarTree()
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(2)).Children(func() {
			ui.Dynamic(func() {
				folders, notes := a.folders.Get(), a.sortedNotes()
				current := a.current.Get()
				a.epoch.Get()
				// The original hangs notes under the folders (the document tree)
				// only while the note list is hidden: with the list shown, the
				// sidebar carries folders alone.
				if a.expandedFolders["*"] && !a.workspace.prefs.Get().NoteList {
					for _, note := range notes {
						a.sidebarNoteRow(note, 1, current)
					}
				}
				for _, folder := range folders {
					if folder != "" && filepath.Dir(folder) == "." {
						a.sidebarFolderNode(folder, 0, folders, notes, current)
					}
				}
			})
		})
		// The original's project sidebar ends with the trash row: no library,
		// restore or version controls of its own.
		a.sidebarRow("trash", tr("废纸篓"), "@trash")
	})
}

// galleryRoomWidth is how wide the card wall is, from the window's width: what
// the sidebar and the note list take as they are now — a divider dragged wider
// leaves less for the wall. The AI pane is a window of its own beside the
// note window, so it takes none of the wall's room.
func (a *notebookApp) galleryRoomWidth(window float32) float32 {
	width := window - 2*cardInset
	if a.sidebarVisible.Peek() && !a.presenting.Peek() {
		width -= a.sidebarW.Peek()
	}
	if a.workspace.prefs.Peek().NoteList && !a.presenting.Peek() {
		width -= a.noteListW.Peek()
	}
	return width
}

// cardMotion is how long a card takes to lift or settle, as the original's
// gallery answers the pointer: short enough to feel immediate, long enough to
// see.
const cardMotion = 180 * time.Millisecond

// folderSpread is how long the sheets of a folder card take to fan out, a
// little longer than the card's own lift so the two read as one motion.
const folderSpread = 240 * time.Millisecond

// folderOpenMotion is how long a folder card takes to open when it is taken:
// the mouth of the folder drops, the papers lift out, and the folder's own
// contents take the wall as it lands.
const folderOpenMotion = 220 * time.Millisecond

// cardHovered reports whether the card of that slot is the one pointed at, read
// so the card that draws it settles again as the pointer leaves.
func (a *notebookApp) cardHovered(slot int) bool {
	return a.galleryHover.Get() == slot
}

func (a *notebookApp) gallery() {
	// The sheets of a folder card fan out as it is pointed at: one value serves
	// the wall, since only one card can be under the pointer.
	if a.gallerySpread == nil {
		a.gallerySpread = ui.NewAnimated(0, ui.Animation{Duration: folderSpread, Ease: ui.EaseOut})
	}
	if a.galleryOpen == nil {
		a.galleryOpen = ui.NewAnimated(0, ui.Animation{Duration: folderOpenMotion, Ease: ui.EaseOut})
		a.galleryOpenSlot = -1
	}
	items := ui.NewMemoFunc(func() []galleryItem {
		return buildGallery(a.sortedNotes(), a.folders.Get(), a.folder.Get(), a.query.Get(), a.trashItems.Get())
	}, nil)
	size := a.ctx.Size()
	ui.ScrollView().Label(tr("笔记卡片墙")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(14, cardInset), s.Gap(cardGap)).Children(func() {
		ui.Dynamic(func() {
			all := items.Get()
			width := a.galleryRoomWidth(size.Get().Width)
			cols := galleryColumns(width + 2*cardInset)
			w := (width - float32(cols-1)*cardGap) / float32(cols)
			if len(all) == 0 {
				message := tr("这里还没有笔记")
				if strings.TrimSpace(a.query.Get()) != "" {
					message = tr("没有找到匹配的笔记")
				}
				ui.Text(message).Style(muted, s.Padding(36, 0))
				return
			}
			for start := 0; start < len(all); start += cols {
				end := min(start+cols, len(all))
				row := append([]galleryItem(nil), all[start:end]...)
				ui.Row().Style(s.Gap(cardGap), s.NoShrink(true)).Children(func() {
					for used, item := range row {
						label := "打开笔记：" + item.Path
						if item.Folder {
							label = tr("打开目录：") + item.Path
						} else if a.folder.Peek() == "@trash" {
							label = "恢复笔记：" + item.Path
						}
						slot := start + used
						// The cell holds the card and the two buttons laid
						// over it: the box answers the pointer, so a button
						// under the pointer does not take the hover away, and
						// the buttons, being siblings, take their own clicks.
						cell := ui.Box().Style(s.Position(s.Relative), s.Width(w), s.Height(w*cardRatio), s.NoShrink(true))
						cell.OnHover(func(in bool) {
							if in {
								a.galleryHover.Set(slot)
								if item.Folder && a.gallerySpread != nil {
									a.gallerySpreadSlot = slot
									a.gallerySpread.Set(1)
								}
							} else if a.galleryHover.Peek() == slot {
								a.galleryHover.Set(-1)
								if item.Folder && a.gallerySpread != nil {
									a.gallerySpread.Set(0)
								}
							}
						})
						cell.Children(func() {
							// The two buttons a pointed-at folder shows are drawn on
							// the card itself, so their presses are told here, by
							// where the pointer landed, and the click the card
							// would otherwise take is swallowed.
							card := ui.ButtonBase().Label(label).Tooltip(item.Title)
							card.OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind != ui.PointerPress || ev.Button != 0 {
									return
								}
								a.gallerySwallow = 0
								if !item.Folder || item.Path == "@trash" {
									return
								}
								box := ui.Rect{W: w, H: w * cardRatio}
								plus, more := cardButtons(box)
								switch {
								case plus.Contains(ui.Point{X: ev.X, Y: ev.Y}):
									a.gallerySwallow = slot + 1
									a.newNoteIn(item.Path)
								case more.Contains(ui.Point{X: ev.X, Y: ev.Y}):
									a.gallerySwallow = slot + 1
									a.galleryMenu(slot).Set(true)
								}
							})
							card.OnClick(func() {
								// A button on the card took the press: its own
								// work is done, and the card does not open.
								if a.gallerySwallow == slot+1 {
									a.gallerySwallow = 0
									return
								}
								if item.Folder {
									a.openFolderCard(slot, item.Path)
								} else if a.folder.Peek() == "@trash" {
									a.lastTrash = item.Path
									a.restore()
								} else {
									a.open(item.Path)
								}
							})
							card.Disabled(a.busy).Style(
								s.Width(s.Fill), s.Height(s.Fill), s.Padding(0),
								s.Background(s.Transparent), s.BorderWidth(0),
								// A card answers the hand with a spring: it rises and
								// opens as it is pointed at, and presses back when it
								// is taken.
								ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: cardMotion, Ease: ui.EaseOut}}),
								s.Hover(s.Pose(s.Transform{Y: -5, Scale: 1.018})),
								s.Pressed(s.Pose(s.Transform{Y: -1, Scale: 0.988})),
							).Draw(func(p *ui.Painter, r ui.Rect) {
								spread := float32(0)
								// Only the card pointed at fans out: the value serves
								// the wall, the card under the pointer reads it.
								if item.Folder && a.gallerySpread != nil &&
									(a.galleryHover.Peek() == slot || a.gallerySpreadSlot == slot) {
									spread = a.gallerySpread.Peek()
									if a.galleryHover.Peek() != slot && spread == 0 {
										// Settled back: the card is a folder at rest again.
										a.gallerySpreadSlot = -1
									}
								}
								open := float32(0)
								if a.galleryOpen != nil && a.galleryOpenPath == item.Path {
									open = a.galleryOpen.Peek()
								}
								drawGalleryCard(p, r, item, a.cardHovered(slot), spread, open)
							})
							if item.Folder && a.gallerySpread != nil {
								// The spread and the opening move as their values do,
								// and nothing else on the card changes: it repaints
								// for each step of either.
								ui.Watch(a.gallerySpread.Get, func(_, _ float32) { card.Repaint() })
								if a.galleryOpen != nil {
									ui.Watch(a.galleryOpen.Get, func(_, _ float32) { card.Repaint() })
								}
							}
							// The menu of the ⋯ button is the folder's own, opened by
							// the signal its trigger holds: the trigger sits where
							// the button is drawn, so the menu lines up with it.
							if item.Folder && item.Path != "@trash" {
								_, more := cardButtons(ui.Rect{W: w, H: w * cardRatio})
								ui.ButtonBase().Label(tr("更多操作")).PopoverMenuButton(func(m *ui.Menu) {
									a.folderMenu(m, item.Path)
								}, ui.PopoverMenuButtonOptions{Open: a.galleryMenu(slot)}).Style(
									s.Position(s.Absolute), s.Left(more.X), s.Top(more.Y),
									s.Width(more.W), s.Height(more.H), s.Radius(more.W/2),
									s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0),
								)
							}
						})
					}
				})
			}
		})
	})
	ui.Text(func() string {
		n := len(items.Get())
		if a.folder.Get() == "@trash" {
			return fmt.Sprintf("%d 篇已删除笔记 · 点击卡片恢复", n)
		}
		if strings.TrimSpace(a.query.Get()) != "" && a.folder.Get() != "@trash" {
			return fmt.Sprintf("%d 篇匹配笔记 · 搜索当前目录及子目录全文", n)
		}
		return fmt.Sprintf("%d 个项目", n)
	}).Style(muted, s.Padding(0, 22))
}

// editorEmpty is the original's placeholder inside the editor column: the brand
// mark over a 30pt 雅记, in a 240pt square. Both are the brand green the
// sidebar's lockup uses — the user asked for it on 2026-12-08 — rather than the
// original's grey, and both follow the appearance (#28785A light, #54C59F dark).
//
// The lockup is blurred and faded so it reads as the page's own background —
// what the user asked for on 2026-12-16 — not as something to click: the text
// of a new note starts over it.
func (a *notebookApp) editorEmpty() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Blur(placeholderBlur).Style(s.Width(240), s.Height(240), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Opacity(placeholderFade)).Children(func() {
			// A white silhouette tinted where it is drawn: a bitmap cannot take
			// the theme's colour otherwise (Tint multiplies the source).
			ui.Box().Style(s.Width(166), s.Height(166)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.ImageRegion(brandWhite, ui.Rect{}, r, ui.ImageOptions{Tint: green})
			})
			// The placeholder wordmark follows the interface font, as the
			// original's does; no synthetic bold, or a face without one is
			// drawn in another family.
			ui.Text("雅记").Style(s.FontSize(30), s.Font(windowFontOf(a.workspace.prefs.Peek())), s.TextColor(green))
		})
	})
}

// placeholderBlur and placeholderFade soften the lockup the empty editor
// shows: the mark and 雅记 are the page's background, 6pt of blur and half
// faded into the paper.
const (
	placeholderBlur = 0.8
	placeholderFade = 0.75
)

// newNoteIn writes a note into the folder a card stands for, and opens it: the
// + button of a folder card, without leaving the wall first.
func (a *notebookApp) newNoteIn(folder string) {
	if a.busy.Peek() || folder == "" || folder == "@trash" || !a.flush() {
		return
	}
	title := tr("新笔记") + " " + time.Now().Format("0102-150405.000")
	body := "# " + title + "\n\n" + tr("从这里开始写作。") + "\n"
	target := folder
	lib := a.lib
	a.runIO(func() (func(), error) {
		path, err := lib.create(target, title, body)
		if err != nil {
			return nil, err
		}
		snap, err := lib.read(path)
		if err != nil {
			return nil, err
		}
		notes, folders, err := lib.scan()
		return a.afterRefresh(func() {
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.resetReading()
			n := newSession(path, snap)
			a.sessions[path] = n
			a.current.Set(n)
			a.title.Set(title)
			a.status.Set("新笔记已创建")
		}, err), nil
	})
}

// openFolderCard opens a folder from the wall: the card's mouth drops and its
// papers lift out for a moment, and then the folder's contents take the wall.
// A second press while it is opening is ignored: there is only one card.
func (a *notebookApp) openFolderCard(slot int, path string) {
	if path == "@trash" || a.galleryOpen == nil || a.busy.Peek() {
		a.browse(path)
		return
	}
	if a.galleryOpenPath != "" {
		return
	}
	a.galleryOpenSlot, a.galleryOpenPath = slot, path
	a.galleryOpen.Set(1)
	a.ctx.After(folderOpenMotion, func() {
		opening := a.galleryOpenPath
		a.galleryOpenSlot, a.galleryOpenPath = -1, ""
		a.galleryOpen.Set(0)
		a.browse(opening)
	})
}

// galleryMenu is the open state of the menu of the folder card at slot: the
// ⋯ button on the card sets it, and the menu closes itself from there.
func (a *notebookApp) galleryMenu(slot int) *ui.Signal[bool] {
	if a.galleryMenus == nil {
		a.galleryMenus = map[int]*ui.Signal[bool]{}
	}
	if a.galleryMenus[slot] == nil {
		a.galleryMenus[slot] = ui.NewSignal(false)
	}
	return a.galleryMenus[slot]
}
