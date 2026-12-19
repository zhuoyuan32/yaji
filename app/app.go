package main

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// appDrawsWindowButtons says the app draws the window's three buttons itself, at
// the window's top left where macOS keeps its traffic lights: Windows and Linux
// would draw theirs at the window's top right, over the editor's own header
// buttons. The window system's are hidden there (see main.go).
var appDrawsWindowButtons = runtime.GOOS != "darwin"

var (
	// white is the page surface and green the brand ink; both follow the
	// window's appearance (see theme.go).
	white       = paper
	green       = brandInk
	muted       = s.Of(s.FontSize(12), s.TextColor(inkQuiet))
	buttonStyle = s.Of(s.Radius(5), s.MinHeight(28), s.Padding(4, 8), s.FontSize(12), s.NoShrink(true), s.TextColor(ink), s.Background(s.Transparent), s.BorderWidth(0), s.Hover(s.Background(selection)))
)

type notebookApp struct {
	drafts    *draftState
	auto      autoRefreshState
	ioSerial  uint64
	workspace *workspaceState
	// single is 文件 ▸ 独立编辑模式: the folder holding the picked file is what
	// the window browses until ⌘⇧W (see single_mode.go); singleNote is the note
	// a resumed session opens once the window exists.
	single                       *singleState
	singleNote                   string
	singlePending                *ui.Signal[bool]
	diagram                      *diagramState
	management                   *managementState
	lib                          *library
	notes                        *ui.Signal[[]entry]
	folders                      *ui.Signal[[]string]
	folder, query, status, title *ui.Signal[string]
	current                      *ui.Signal[*editorSession]
	// listSel is the note the list's own keys (Up, Down, Home, End) landed
	// on: the row chosen there opens, as the original's list does.
	listSel *ui.Signal[string]
	// foot is the card a footnote's mark opens over the note.
	foot *footnoteCard
	// math is the formula whose TeX is open under it (editor_formula_source.go).
	math *mathState
	// slideRects and slideHeights are what the last slide laid out, block by
	// block: where each block stood and how tall it was. An auto-animated slide
	// slides its blocks in from there.
	slideRects   map[uint64]slideRect
	slideHeights map[uint64]float32
	// slideKey is the slide those two describe.
	slideKey string
	// slideShifts is what this frame moved its blocks by: the entrance of an
	// auto-animated slide. slideStepback bumps once the frame has painted, so
	// the blocks settle by a transition instead of staying where they came in.
	slideShifts   map[uint64]float32
	slideStepback *ui.Signal[int]
	// measuringSlide guards the measuring done inside the page's own Draw, so a
	// nested repaint cannot re-enter it.
	measuringSlide bool
	// slideMeasuredW and slideMeasuredH are the size the recorded boxes were
	// read at.
	slideMeasuredW, slideMeasuredH float32
	titleInput, searchInput        ui.Element
	epoch                          *ui.Signal[int]
	busy                           *ui.Signal[bool]
	sessions                       map[string]*editorSession
	ctx                            *ui.Context
	// The appearance each window already shows (see appliedTheme).
	mainTheme, settingsTheme              appliedTheme
	cancelSave                            func()
	sidebarVisible, splitMode, presenting *ui.Signal[bool]
	// presentSlide is which slide the presentation shows: the original's deck
	// pages through the note's `---` sections.
	presentSlide *ui.Signal[int]
	// deckFullScreen says the deck itself took the window full screen, so
	// leaving it hands the window back; a window already full screen before
	// the deck started stays that way, as the original's sessionFullScreenMode
	// does.
	deckFullScreen bool
	// The widths the two dividers leave (the original's realSidebarSize and
	// defaultNotelistWidth until the user drags them).
	sidebarW, noteListW *ui.Signal[float32]
	expandedFolders     map[string]bool
	previewEpoch        *ui.Signal[int]
	splitPosition       *ui.Signal[float32]
	splitWasSource      bool
	trashItems          *ui.Signal[[]trashItem]
	lastTrash           string
	win                 *mygo.Window
	// deckSlideScroll is the box the slide on screen scrolls in, so a slide
	// taller than the window can be read (see slides.go).
	deckSlideScroll ui.Element
	// deckFrame is the page a slide names as its own background, behind the
	// deck's blocks (see slides.go), and deckFrameURL the address it shows.
	deckFrame    *mygo.WebView
	deckFrameURL string
	// The reading view is the original's web view (see render_mount.go).
	// It is made on first use; when it cannot be, the app draws notes itself.
	renderOnce      sync.Once
	renderView      *renderView
	renderErr       error
	renderMu        sync.Mutex
	renderKey       string
	renderShown     bool
	renderLast      renderPayload
	renderPolling   bool
	renderSession   *editorSession
	renderTaskClick int
	// presentAfterOpen is the note whose deck starts as soon as it opens, as
	// 妙言 PPT on the note list asks (see openAndPresent).
	presentAfterOpen string
	// afterOpenPath and afterOpenAct are the note whose action waits for it to
	// open, and the action: the note menus rename, export or trash a note that
	// is not on screen yet, and opening reads it from the disk first.
	afterOpenPath string
	afterOpenAct  func()
	// splitSeen and splitSeenY are the editor's place as the last look found
	// it, and splitPlaced and splitPageFrac the reading view's: the side that
	// moved since is the one the reader dragged, and the other follows
	// (split_scroll.go).
	splitSeen     bool
	splitSeenY    float32
	splitPlaced   bool
	splitPageFrac float32
	// splitTick stops 分栏's polling of the editor's place (split_scroll.go).
	splitTick chan struct{}
	// The one block overlay the editor lays over the formula or diagram the
	// caret is in (see editor_overlay.go).
	overlay overlayState
	// aiWin is the AI chat's own window, docked to the right of the main one:
	// made on first use and hidden rather than destroyed afterwards, as the
	// settings window is.
	aiWin   *mygo.Window
	aiTheme appliedTheme
	// aiChild says the pane window is attached to the note window as its child
	// window, which moves it with the note window by itself (see ai_chat.go).
	aiChild bool
	// aiPlaceGen numbers the pending placements of the pane, so that only the
	// last one after a drag places it (see paneMovedNoteWindow).
	aiPlaceGen int
	// aiPaneWidth is the pane's panel width when its divider was dragged; 0 is
	// the default of aiChatWidth.
	aiPaneWidth int
	// aiPaneWidthTick carries the width a divider drag gave the pane, so that
	// the window lays its columns out again (aiChatPaneColumn).
	aiPaneWidthTick *ui.Signal[int]
	// aiPaneColumnPress is the press dragging the pane's divider where the pane
	// is a column of the note window rather than a window of its own.
	aiPaneColumnPress aiPaneColumnDrag
	// The presses dragging the pane by its header, its divider or its edge.
	aiHeaderDrag  aiPaneHeaderPress
	aiDividerDrag aiDividerDrag
	aiEdgeDrag    aiEdgeDrag
	// settingsWin is the original's separate, fixed-size Preferences window;
	// it is created on first use and hidden rather than destroyed on close.
	settingsWin     *mygo.Window
	settingsSyncing bool
	appQuitting     bool
	searchPending   *ui.Signal[bool]
	// The find bar's state: shown or not, its query and where it landed.
	findOpen, findPending *ui.Signal[bool]
	// headerHover is whether the pointer is over the editor header's buttons.
	headerHover *ui.Signal[bool]
	// registeredShortcut is the accelerator the system holds for 唤起快捷键,
	// "" while none is registered (see shortcut.go).
	registeredShortcut   string
	findQuery, findCount *ui.Signal[string]
	findInput            ui.Element
	// galleryHover is the card the pointer is over, by its place in the wall
	// (-1 for none): a card lifts and deepens its shadow as it is pointed at.
	galleryHover *ui.Signal[int]
	// galleryMenus is whether the menu of each folder card is open, by slot.
	galleryMenus map[int]*ui.Signal[bool]
	// gallerySwallow is slot+1 of the card whose buttons took the last press: the
	// click that follows belongs to them, not to the card underneath.
	gallerySwallow int
	// gallerySpread runs 0 to 1 as a folder card is pointed at and left: the
	// sheets inside it fan out and settle back (see visual.go). gallerySpreadSlot
	// is the card it is fanning, kept as the pointer leaves so the sheets settle
	// over the same time.
	gallerySpread     *ui.Animated
	gallerySpreadSlot int
	// galleryOpen runs 0 to 1 as a folder card is taken: the mouth of the folder
	// drops and the papers lift out of it, and the folder opens when it lands.
	// galleryOpenPath names the folder on its way, so only that card draws it.
	galleryOpen     *ui.Animated
	galleryOpenPath string
	galleryOpenSlot int
	// galleryMode shows the card wall inside the content column; the original
	// opens with its empty state instead, and the wall is a view you ask for.
	galleryMode *ui.Signal[bool]
	// aiKeys remembers which providers have a key on file (see ai_ui.go).
	aiKeys map[string]bool
	// The editor's AI result card (see ai_card.go): what it shows, which note
	// and range it belongs to, and how to cancel the request.
	aiOpen, aiStream  *ui.Signal[bool]
	aiTitle           *ui.Signal[string]
	aiText            *ui.Signal[string]
	aiNote            *ui.Signal[string]
	aiTarget          *editorSession
	aiAnchor, aiCaret int
	aiCancel          context.CancelFunc
	// aiPost is how a running AI request reaches the UI thread; nil means the
	// window's context, or a direct call when there is none (tests).
	aiPost func(func())
	// tocOpen shows the note's headings over the editor (see toc.go).
	tocOpen *ui.Signal[bool]
	// lightbox shows one preview picture as large as the window allows, with the
	// note's alternative text under it (see preview_extra.go).
	lightbox      *ui.Signal[bool]
	lightboxImage lightboxImage
	// outlineOpen shows the deck's table of contents while presenting (Enter).
	outlineOpen *ui.Signal[bool]
	// deckProgress is how far through the deck the progress bar has reached; a
	// width binding animates it, as Reveal's scaleX does.
	deckProgress *ui.Signal[float32]
	// sortedNotes caches the note list in the order the sidebar shows it: the
	// list is read on every frame, and sorting a library of thousands on each
	// one is what made a big library crawl.
	sortedSort  string
	sortedSrc   []entry
	sortedCache []entry
	// listedSrc is the sorted list the shown rows were filtered from, and
	// listedKey the folder and query: a frame with the same ones shows the same
	// rows without matching every note again.
	listedSrc   []entry
	listedKey   string
	listedCache []entry
	// autoSizes is what each block of the last slide was drawn at, for
	// Reveal's data-auto-animate: a block that is on both slides comes in at
	// the size it had, and settles at the size it has now.
	autoSizes map[uint64]float32
	// deckPaused is Reveal's B key: the deck goes black and stays on its slide
	// until it is pressed again.
	deckPaused *ui.Signal[bool]
	// presentStep walks a slide's fragments before the deck moves on, and the
	// slide's own motion (deckShift, deckAlpha) glides it in from the side the
	// arrows came from.
	presentStep *ui.Signal[int]
	deckShift   *ui.Signal[s.Transform]
	deckAlpha   *ui.Signal[float32]
	// toast is the message shown for a moment at the bottom of the window; the
	// save cycle ("待保存…"/"已保存") never reaches it.
	toast     *ui.Signal[string]
	lastToast string
	// The AI chat pane (see ai_chat.go): whether it shows, the conversation,
	// the field, its state, and which note it belongs to.
	aiChatOpen   *ui.Signal[bool]
	aiChatBusy   *ui.Signal[bool]
	aiChatTurns  *ui.Signal[[]aiChatTurn]
	aiChatDraft  *ui.Signal[string]
	aiChatNote   *ui.Signal[string]
	aiChatPath   string
	aiChatCancel context.CancelFunc
	// previewImages caches decoded preview images by path, mtime and size.
	previewImages map[string]previewImage
	// aboutOpen, licensesOpen and updatesOpen are the panels the app menu
	// opens: 关于雅记, 开源许可 and 检查更新 (about.go).
	aboutOpen, licensesOpen, updatesOpen *ui.Signal[bool]
}

func initialExpandedFolders(folders []string) map[string]bool {
	expanded := make(map[string]bool)
	for _, folder := range folders {
		if folder != "" && filepath.Dir(folder) == "." {
			expanded[folder] = true
		}
	}
	return expanded
}

func newNotebook(l *library, notes []entry, folders []string) *notebookApp {
	trash, _ := l.trashList()
	return &notebookApp{
		foot:   &footnoteCard{open: ui.NewSignal(false)},
		drafts: newDraftState(), management: newManagementState(), workspace: newWorkspaceState(), diagram: newDiagramState(),
		sidebarVisible: ui.NewSignal(true), splitMode: ui.NewSignal(false), presenting: ui.NewSignal(false),
		presentSlide: ui.NewSignal(0),
		// The deck's step within a slide (Reveal's fragments) and the slide's
		// own enter pose: a slide glides in from the side it came from.
		presentStep:  ui.NewSignal(0),
		deckShift:    ui.NewSignal(s.Transform{}),
		deckAlpha:    ui.NewSignal[float32](1),
		deckProgress: ui.NewSignal[float32](0),
		deckPaused:   ui.NewSignal(false),
		autoSizes:    map[uint64]float32{},
		sidebarW:     ui.NewSignal(sidebarWidth), noteListW: ui.NewSignal(noteListWidth),
		expandedFolders: initialExpandedFolders(folders), previewEpoch: ui.NewSignal(0), splitPosition: ui.NewSignal(float32(50)), galleryMode: ui.NewSignal(false), galleryHover: ui.NewSignal(-1), searchPending: ui.NewSignal(false), previewImages: map[string]previewImage{},
		findOpen: ui.NewSignal(false), findPending: ui.NewSignal(false), findQuery: ui.NewSignal(""), findCount: ui.NewSignal(""),
		aiOpen: ui.NewSignal(false), aiTitle: ui.NewSignal(""), aiText: ui.NewSignal(""), aiNote: ui.NewSignal(""),
		toast: ui.NewSignal(""),
		// The overlay's page wakes the frame that places it through this.
		overlay:    overlayState{epoch: ui.NewSignal(0)},
		aiChatOpen: ui.NewSignal(false), aiChatBusy: ui.NewSignal(false), aiPaneWidthTick: ui.NewSignal(0),
		aiChatTurns: ui.NewSignalFunc[[]aiChatTurn](nil, nil),
		aiChatDraft: ui.NewSignal(""), aiChatNote: ui.NewSignal(""),
		tocOpen:       ui.NewSignal(false),
		singlePending: ui.NewSignal(false),
		lightbox:      ui.NewSignal(false),
		aboutOpen:     ui.NewSignal(false), licensesOpen: ui.NewSignal(false), updatesOpen: ui.NewSignal(false),
		outlineOpen: ui.NewSignal(false),
		// headerHover is the pointer being over the editor header's button row,
		// for the original's buttonShow "Hover" (see headerButtonOpacity).
		headerHover: ui.NewSignal(false),
		trashItems:  ui.NewSignalFunc(trash, nil), lib: l, notes: ui.NewSignalFunc(notes, nil), folders: ui.NewSignalFunc(folders, nil),
		folder: ui.NewSignal("*"), query: ui.NewSignal(""), status: ui.NewSignal("选择笔记开始写作"), title: ui.NewSignal(""),
		current: ui.NewSignal[*editorSession](nil), epoch: ui.NewSignal(0), busy: ui.NewSignal(false), sessions: map[string]*editorSession{}, listSel: ui.NewSignal(""),
		slideRects: map[uint64]slideRect{}, slideHeights: map[uint64]float32{}, slideKey: "", slideStepback: ui.NewSignal(0),
	}
}

func (a *notebookApp) report(err error) {
	if err != nil {
		a.status.Set("操作失败：" + err.Error())
	}
}

func (a *notebookApp) edited(n *editorSession) {
	if !n.observe() {
		return
	}
	a.status.Set("待保存…")
	a.journal(n)
	a.previewEpoch.Update(func(v int) int { return v + 1 })
	if a.cancelSave != nil {
		a.cancelSave()
	}
	a.cancelSave = a.ctx.After(750*time.Millisecond, func() { a.startSave(n) })
}

func (a *notebookApp) applySave(n *editorSession, job *saveJob) bool {
	if job.applied {
		return job.err == nil
	}
	job.applied = true
	a.ioSerial++
	if n.pending == job {
		n.pending = nil
	}
	n.observe()
	if job.err != nil {
		a.report(job.err)
		a.journal(n)
		return false
	}
	n.revision, n.original = job.result.Revision, job.result.Body
	a.refreshSavedMetadata(n.path, job.result.Body)
	n.dirty = n.generation != job.generation
	a.clearSavedDraft(n, job.result.Body)
	if n.dirty {
		a.journal(n)
		a.status.Set("待保存…")
		a.cancelSave = a.ctx.After(500*time.Millisecond, func() { a.startSave(n) })
	} else {
		a.status.Set("已保存 · " + time.Now().Format("15:04"))
	}
	return true
}

func (a *notebookApp) startSave(n *editorSession) {
	if a.sessions[n.path] != n {
		return
	}
	n.observe()
	if !n.dirty || n.pending != nil {
		return
	}
	a.ioSerial++
	job := &saveJob{done: make(chan struct{}), generation: n.generation}
	n.pending = job
	body, path, revision, lib := n.body(), n.path, n.revision, a.lib
	checkpoint := a.journal(n)
	a.status.Set("正在保存…")
	go func() {
		if checkpoint != nil {
			<-checkpoint.done
		}
		job.result, job.err = lib.save(path, revision, body)
		close(job.done)
		a.ctx.Post(func() { a.applySave(n, job) })
	}()
}

// The UI thread waits only at explicit switch/close boundaries. Normal typing
// saves immutable snapshots on a worker; results never touch another note.
func (a *notebookApp) flush() bool {
	defer a.waitDrafts()
	if a.cancelSave != nil {
		a.cancelSave()
		a.cancelSave = nil
	}
	for _, n := range a.sessions {
		n.observe()
		if n.dirty {
			a.journal(n)
		}
		if n.pending != nil {
			job := n.pending
			<-job.done
			if !a.applySave(n, job) {
				return false
			}
		}
		if n.dirty {
			a.startSave(n)
			if n.pending != nil {
				job := n.pending
				<-job.done
				if !a.applySave(n, job) {
					return false
				}
			}
		}
	}
	return true
}

func (a *notebookApp) runIO(work func() (func(), error)) {
	if a.busy.Peek() {
		return
	}
	a.ioSerial++
	a.busy.Set(true)
	go func() {
		finish, err := work()
		a.ctx.Post(func() {
			a.ioSerial++
			a.busy.Set(false)
			if err != nil {
				a.report(err)
				return
			}
			if finish != nil {
				finish()
			}
			trash, err := a.lib.trashList()
			if err != nil {
				a.report(err)
			} else {
				a.trashItems.Set(trash)
			}
		})
	}()
}

func (a *notebookApp) open(path string) {
	if a.busy.Peek() || !a.flush() {
		return
	}
	// Always reread on selection: external changes must not leave a stale cache.
	lib := a.lib
	a.runIO(func() (func(), error) {
		snap, err := lib.read(path)
		if err != nil {
			return nil, err
		}
		return func() {
			a.resetReading()
			n := newSession(path, snap)
			a.sessions[path] = n
			a.current.Set(n)
			a.galleryMode.Set(false)
			// The settings' default mode decides how a note opens: alone, or
			// with the preview beside it.
			a.splitMode.Set(a.workspace.prefs.Peek().DefaultMode == "分栏")
			a.workspace.previewOnly.Set(false)
			a.title.Set(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
			// A deck asked for from the note list starts as soon as its note is
			// on screen.
			if a.presentAfterOpen == path {
				a.presentAfterOpen = ""
				a.togglePresentation()
			}
			// A menu item of a note that was not open runs now, on it.
			if a.afterOpenPath == path {
				act := a.afterOpenAct
				a.afterOpenPath, a.afterOpenAct = "", nil
				if act != nil {
					act()
				}
			}
			if n.source {
				a.status.Set("源码模式 · 保留原始 Markdown；切换富文本后编辑将规范化格式")
			} else {
				a.status.Set("已载入 · 打开文件未改写")
			}
		}, nil
	})
}

// openAndPresent opens a note and starts its deck as soon as it is on screen, as
// 妙言 PPT on the note list does.
func (a *notebookApp) openAndPresent(path string) {
	a.withNote(path, a.togglePresentation)
}

// withNote runs act on the note of a row: at once when it is the note on screen,
// and once it has opened when it is not — every menu of a row acts on the note
// the row stands for, not on whichever note happened to be open.
func (a *notebookApp) withNote(path string, act func()) {
	if n := a.current.Peek(); n != nil && n.path == path {
		act()
		return
	}
	a.afterOpenPath, a.afterOpenAct = path, act
	a.open(path)
}

func (a *notebookApp) reload() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	lib := a.lib
	a.runIO(func() (func(), error) {
		notes, folders, err := lib.scan()
		return func() {
			a.auto.cache = nil
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.status.Set("笔记库已刷新")
		}, err
	})
}

func (a *notebookApp) reloadCurrentNote() {
	if n := a.current.Peek(); n != nil {
		a.open(n.path)
		return
	}
	a.reload()
}

func (a *notebookApp) chooseLibrary() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	a.runIO(func() (func(), error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择笔记库（建议先使用副本）", DefaultPath: a.lib.root, Directory: true})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		lib, err := openLibrary(paths[0])
		if err != nil {
			return nil, err
		}
		notes, folders, err := lib.scan()
		if err != nil {
			return nil, err
		}
		return func() {
			// Choosing a library ends a single-file session: the original's
			// picker in Settings does the same by leaving single mode first.
			a.single = nil
			a.switchLibrary(lib, notes, folders, "", "已连接 · "+lib.root)
			if err := a.rememberLibrary(lib.root); err != nil {
				a.status.Set("已连接，但无法记住笔记库：" + err.Error())
			}
			if err := a.clearSingleMode(); err != nil {
				a.report(err)
			}
		}, nil
	})
}

// switchLibrary points the window at a freshly scanned library and, when a
// note is named, opens it — the original's switchStorage(selecting:).
func (a *notebookApp) switchLibrary(lib *library, notes []entry, folders []string, note, status string) {
	a.resetReading()
	a.lib = lib
	a.sessions = map[string]*editorSession{}
	a.current.Set(nil)
	a.notes.Set(notes)
	a.folders.Set(folders)
	a.expandedFolders = initialExpandedFolders(folders)
	a.expandedFolders["*"] = true
	a.epoch.Update(func(v int) int { return v + 1 })
	a.folder.Set("*")
	a.query.Set("")
	a.lastTrash = ""
	a.title.Set("")
	a.status.Set(status)
	if note != "" {
		// open() sets its own status; the caller's line stays for folders.
		a.open(note)
	}
}

func (a *notebookApp) create(copyCurrent bool) {
	if a.busy.Peek() {
		return
	}
	if !copyCurrent && !a.flush() {
		return
	}
	folder := a.folder.Peek()
	if folder == "*" || folder == "@trash" {
		folder = ""
	}
	title := tr("新笔记") + " " + time.Now().Format("0102-150405.000")
	body := "# " + title + "\n\n" + tr("从这里开始写作。") + "\n"
	copied := a.current.Peek()
	if copyCurrent {
		if a.cancelSave != nil {
			a.cancelSave()
			a.cancelSave = nil
		}
		if copied != nil && copied.pending != nil {
			job := copied.pending
			<-job.done
			a.applySave(copied, job)
			// applySave may schedule the newer generation; copy owns that buffer.
			if a.cancelSave != nil {
				a.cancelSave()
				a.cancelSave = nil
			}
		}
	}
	if copyCurrent {
		n := a.current.Peek()
		if n == nil {
			return
		}
		n.observe()
		body = n.body()
		title = "本地副本 " + time.Now().Format("0102-150405.000")
	}
	lib := a.lib
	a.runIO(func() (func(), error) {
		path, err := lib.create(folder, title, body)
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
			if copyCurrent && copied != nil {
				a.clearSavedDraft(copied, body)
				delete(a.sessions, copied.path)
			}
			a.resetReading()
			n := newSession(path, snap)
			a.sessions[path] = n
			a.current.Set(n)
			a.title.Set(title)
			if copyCurrent {
				a.status.Set("本地编辑已保存为独立副本；原文件未覆盖")
			} else {
				a.status.Set("新笔记已创建")
			}
		}, err), nil
	})
}

func (a *notebookApp) rename() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	lib, path, revision, title := a.lib, n.path, n.revision, a.title.Peek()
	a.runIO(func() (func(), error) {
		next, err := lib.rename(path, title, revision)
		if err != nil {
			return nil, err
		}
		notes, folders, err := lib.scan()
		return a.afterRefresh(func() {
			delete(a.sessions, path)
			n.path = next
			a.sessions[next] = n
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.epoch.Update(func(v int) int { return v + 1 })
			a.status.Set("已重命名")
		}, err), nil
	})
}

func (a *notebookApp) trash() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	lib, path, revision := a.lib, n.path, n.revision
	a.runIO(func() (func(), error) {
		id, err := lib.trash(path, revision)
		if err != nil {
			return nil, err
		}
		notes, folders, err := lib.scan()
		return a.afterRefresh(func() {
			a.resetReading()
			delete(a.sessions, path)
			a.current.Set(nil)
			a.lastTrash = id
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.status.Set("已移入废纸篓 · 可点击恢复最近删除")
		}, err), nil
	})
}

func (a *notebookApp) restore() {
	if a.busy.Peek() || a.lastTrash == "" {
		return
	}
	lib, id := a.lib, a.lastTrash
	a.runIO(func() (func(), error) {
		path, err := lib.restore(id)
		if err != nil {
			return nil, err
		}
		notes, folders, err := lib.scan()
		return a.afterRefresh(func() {
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.lastTrash = ""
			a.status.Set("已恢复：" + path)
		}, err), nil
	})
}

// A completed filesystem mutation must update its owning session even when
// rescanning another directory fails. Refresh errors are reported separately.
func (a *notebookApp) afterRefresh(commit func(), refreshErr error) func() {
	return func() {
		commit()
		if refreshErr != nil {
			a.status.Set(a.status.Peek() + " · 刷新失败：" + refreshErr.Error())
		}
	}
}

func (a *notebookApp) view() {
	a.ctx = ui.Current()
	// The appearance is a setting: applying it once per change keeps the window
	// from being marked dirty on every frame, which draws text in fragments.
	a.mainTheme.apply(a.ctx, a.workspace.appearance.Peek())
	ui.Effect(func() {
		a.mainTheme.apply(a.ctx, a.workspace.appearance.Get())
	})
	// The skin decides whether the window is opaque paper or a material behind
	// a transparent one, so it is applied to the window, not to a style.
	ui.Effect(func() {
		a.workspace.skin.Get()
		a.applySkin()
	})
	// The activate shortcut belongs to the system, not to a window: it is
	// registered once and rebound when the setting changes.
	ui.Effect(func() {
		a.useActivateShortcut(a.workspace.activateShortcut.Get())
	})
	// The language is a package-level lookup the whole window reads, so it is
	// set first and the columns below rebuild on the signal's change.
	ui.Effect(func() {
		setLanguage(a.workspace.language.Get())
		// An effect only reads: the rebuild it wants happens once the frame is
		// done, not while the columns are being built.
		a.ctx.Post(func() { a.epoch.Update(func(v int) int { return v + 1 }) })
	})
	// A single-file session survives a relaunch: the note the stored path names
	// opens once the window exists, as the original restores it at launch.
	ui.Effect(func() {
		if a.singlePending.Get() {
			note := a.singleNote
			// Opening runs IO and writes signals, so it waits for the frame to end.
			a.ctx.Post(func() {
				a.singlePending.Set(false)
				if note != "" {
					a.singleNote = ""
					a.open(note)
				}
			})
		}
	})
	ui.OnCleanup(a.releaseActivateShortcut)
	ui.Shortcut(ui.Cmd, ui.KeyS, func() { a.flush() })
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { a.create(false) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyR, a.reloadCurrentNote)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyN, func() { a.showFolderDialog("create") })
	ui.Shortcut(ui.Cmd, ui.KeyD, func() { a.create(true) })
	ui.Shortcut(ui.Cmd, ui.KeyR, func() { a.titleInput.Focus() })
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyR, a.revealSelectionInFinder)
	ui.Shortcut(ui.Cmd, ui.Key1, func() { a.sidebarVisible.Set(!a.sidebarVisible.Peek()) })
	ui.Shortcut(ui.Cmd, ui.Key2, a.toggleNoteList)
	ui.Shortcut(ui.Cmd, ui.Key3, a.toggleMode)
	ui.Shortcut(ui.Cmd, ui.Key4, a.togglePresentation)
	ui.Shortcut(ui.Cmd, ui.Key5, a.toggleTOC)
	ui.Shortcut(ui.Cmd, ui.KeyBackslash, a.toggleSplit)
	if a.auto.enabled {
		a.startAutoRefresh()
		ui.OnCleanup(a.stopAutoRefresh)
	}
	ui.Shortcut(ui.Cmd, ui.KeyO, a.chooseLibrary)
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.findOpen.Peek() {
			a.closeFind()
			return
		}
		a.exitPresentation()
	})
	ui.Shortcut(ui.Cmd, ui.KeyF, a.openFind)
	ui.Shortcut(ui.Cmd, ui.KeyG, func() { a.findNext(true) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyG, func() { a.findNext(false) })
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.openSettings)
	ui.Shortcut(ui.Cmd, ui.KeySlash, a.focusSearch)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyP, a.togglePin)
	// The original starts a deck with Command-Option-P, and Enter shows its
	// outline while presenting.
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyP, a.togglePresentation)
	// ⌘⇧O is the outline too: Enter is taken by the slide's read-only text
	// whenever it holds the keyboard.
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyO, func() {
		if a.presenting.Peek() && a.current.Peek() != nil {
			a.outlineOpen.Set(true)
		}
	})
	ui.Shortcut(0, ui.KeyEnter, func() {
		if a.presenting.Peek() && a.current.Peek() != nil {
			a.outlineOpen.Set(true)
		}
	})
	// B and . black the deck out, as Reveal's pause does; any other key or a
	// press of B again brings the slide back.
	for _, key := range []ui.Key{ui.KeyB, ui.KeyPeriod} {
		ui.Shortcut(0, key, func() {
			if a.presenting.Peek() {
				a.deckPaused.Set(!a.deckPaused.Peek())
			}
		})
	}
	// A deck pages with the arrow keys, as the original's Reveal deck does.
	for _, key := range []ui.Key{ui.KeyRight, ui.KeyPageDown, ui.KeySpace} {
		ui.Shortcut(0, key, func() { a.deckPage(1) })
	}
	for _, key := range []ui.Key{ui.KeyLeft, ui.KeyPageUp} {
		ui.Shortcut(0, key, func() { a.deckPage(-1) })
	}
	// Reveal's other deck keys: Shift with an arrow jumps to the end the arrow
	// points at, Home and End jump there directly, Alt with an arrow passes the
	// fragments by and moves a whole slide, and F toggles the screen.
	for _, chord := range []struct {
		mods ui.Modifiers
		key  ui.Key
		last bool
	}{
		{ui.Shift, ui.KeyRight, true}, {ui.Shift, ui.KeyLeft, false},
		{0, ui.KeyEnd, true}, {0, ui.KeyHome, false},
	} {
		chord := chord
		ui.Shortcut(chord.mods, chord.key, func() { a.deckEdge(chord.last) })
	}
	for _, chord := range []struct {
		key  ui.Key
		next bool
	}{
		{ui.KeyRight, true}, {ui.KeyLeft, false},
	} {
		chord := chord
		ui.Shortcut(ui.Alt, chord.key, func() { a.deckSlide(chord.next) })
	}
	ui.Shortcut(0, ui.KeyF, func() {
		if a.presenting.Peek() && a.win != nil {
			a.win.ToggleFullScreen()
		}
	})
	// The menu bar follows the window: commands with nothing to act on gray
	// out, and the on/off views carry a check mark, as the original's do.
	ui.Effect(func() { a.watchStatus() })
	// The two dividers write their position back to the settings.
	ui.Effect(func() { a.savePaneWidths() })
	ui.Effect(func() {
		a.sidebarVisible.Get()
		a.presenting.Get()
		a.splitMode.Get()
		a.workspace.previewOnly.Get()
		a.workspace.prefs.Get()
		a.current.Get()
		a.busy.Get()
		a.folder.Get()
		// 全局唤起雅记 shows the recorded 唤起快捷键, so the menu follows it.
		a.workspace.activateShortcut.Get()
		mygo.App.SetMenu(a.nativeMenu())
	})
	// The original's interface face defaults to the system font
	// (FontConfiguration.defaultInterfaceFont), not a bundled display face.
	// The original has no toolbar of buttons: an empty 52pt title band, the
	// search in the note list's own header, and the title in a header inside
	// the editor column. Each column carries its own top row.
	ui.Column().Draw(a.drawShellBackdrop).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(func() s.Color { return a.shellFill() }), s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Peek()))).Children(func() {
		// The original's three columns are separated by dividers you can drag to
		// resize them: the sidebar's width, then the note list's.
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Dynamic(func() {
				// The language rebuilds every column so its labels come from t().
				a.workspace.language.Get()
				a.columns()
			})
		})
	})
	// The window's own three buttons, at its top left where macOS keeps its
	// traffic lights (appDrawsWindowButtons).
	if appDrawsWindowButtons {
		ui.Dynamic(func() {
			if a.presenting.Get() {
				return
			}
			if w := a.win; w != nil && !w.IsDestroyed() && w.IsFullScreen() {
				return
			}
			a.windowButtons()
		})
	}
	// The original has no status bar; what the app has to say appears for a
	// moment at the bottom of the window and goes.
	ui.Dynamic(func() {
		message := a.toast.Get()
		if message == "" {
			return
		}
		ui.Row().Style(s.Position(s.Absolute), s.Bottom(28), s.Left(0), s.Right(0), s.Justify(s.Center)).Children(func() {
			ui.Text(message).Label("提示").Style(
				s.Padding(8, 16), s.Radius(10), s.MaxWidth(560), s.MaxLines(2),
				s.Background(toastFill), s.TextColor(toastInk), s.FontSize(12.5),
				s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.18)}),
			)
		})
	})
	// The cards a note's marks open — a footnote's text, a formula's TeX, a
	// drawing's source — stand over the window, not inside the editor: a card
	// in the text would grow the row it hangs over and take the view with it.
	ui.Dynamic(func() {
		n := a.current.Peek()
		if n == nil || n.source || n.doc == nil {
			return
		}
		a.footnoteCardView(n)
		a.mathPanel(n)
		a.diagramPanel(n)
	})
	// The cards a note's marks open — a footnote's text, a formula's TeX, a
	// drawing's source — stand over the window, not in the editor: a card laid
	// out with the text grows the row it hangs over, and the editor scrolls to
	// the top to show it. Their switches are read here, or a frame that has
	// nothing to draw depends on nothing and would not run again.
	ui.Dynamic(func() {
		openFoot := a.foot != nil && a.foot.open.Get()
		openMath := a.math != nil && a.math.open.Get()
		openDiagram := a.diagram != nil && a.diagram.open.Get()
		if !openFoot && !openMath && !openDiagram {
			return
		}
		n := a.current.Peek()
		if n == nil || n.source || n.doc == nil {
			return
		}
		a.footnoteCardView(n)
		a.mathPanel(n)
		a.diagramPanel(n)
	})
	a.settingsDialog()
	a.folderDialog()
	a.transferDialog()
	a.historyDialog()
	a.draftDialog()
	a.lightboxDialog()
	a.aboutDialog()
	a.licensesDialog()
	a.updatesDialog()
}

func displayFolder(folder string) string {
	if folder == "" {
		return tr("根目录")
	}
	return folder
}

func (a *notebookApp) editor(n *editorSession) {
	// The original editor starts immediately below the unified toolbar.
	p := a.workspace.prefs.Peek()
	// The editor fills this box, and the block overlay (editor_overlay.go) is
	// placed over it from the same box: the paragraphs' rectangles are measured
	// from the editor's own element, so the two must share an origin. The box
	// clips, so a block half scrolled out of view takes only the part of its page
	// that is in the editor: a diagram's page is taller than the fence it
	// replaces.
	//
	// The box hears the wheel the editor scrolls with, and leaves it to the
	// editor: the overlay's rectangle is only read when the frame runs, so a
	// scroll has to ask for one, or the block's page would stay where it was.
	ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Clip)).
		OnScroll(func(ui.ScrollEvent) bool { a.wakeOverlay(); return false }).Children(func() {
		ed := richtext.EditorBase(n.doc, richtext.EditorOptions{
			Label: tr("笔记正文"), Placeholder: tr("开始写作…"), Font: p.Font, FontSize: float32(p.FontSize), LineHeight: float32(p.LineHeight), NoMarkdown: n.source,
			// No scroll bar stands beside the note, in 所见即所得 and 源码 alike:
			// the wheel, the trackpad and the caret still scroll it, as the
			// reading view does without its bar.
			NoScrollbar: true,
			OnChange:    func() { a.closeFootnote(); a.edited(n) }, Theme: textTheme(richtext.Theme{Text: bodyInk, Link: linkInk, Checkbox: green, Highlight: markFill, ParagraphSpacing: 0.65}),
			// A footnote's mark pressed shows what it stands for, as the
			// reading view's popover does.
			OnAttachment: func(mark *richtext.Attachment, p ui.Point) bool {
				return a.footnotePressed(n, mark, p)
			},

			// A press anywhere else closes the card, as a page's popover does.
			OnPress: func(ui.Point) { a.closeFootnote() },
			OnKey: func(key ui.Key, mods ui.Modifiers) bool {
				if key == ui.KeyEscape {
					if a.foot != nil && a.foot.open.Peek() {
						a.closeFootnote()
						return true
					}
				}
				return false
			},
			// Code is coloured by its language, as the reading view colours it:
			// the editor draws a fence in one ink, its runs are what this app
			// can colour (code_highlight.go).
			Spans: a.codeSpans,
		}).Disabled(a.busy).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(func() s.Color { return a.pageFill() }), s.TextColor(bodyInk))
		n.ed, n.edLive = ed, true
		// The editor's own focus handler is what draws the caret, keeps the
		// selection dimmed when it leaves and finishes an IME composition;
		// observing the focus must not replace it.
		ed.Style(s.Dynamic(func() s.Attr {
			n.focused = ed.Focused()
			return s.Attr{}
		}))
		// The reading page draws every formula and diagram block in view: the
		// editor keeps drawing the text, and what this app does not hand over.
		ui.Dynamic(func() { a.editorOverlays(n) })
	})
	ui.Dynamic(func() {
		if a.aiOpen.Get() && a.aiTarget == n {
			a.aiResultCard()
		}
	})
	ui.Dynamic(func() {
		if a.tocOpen.Get() {
			a.tocPanel(n)
		}
	})
}

// quietStatus are the messages the save cycle produces: they belong to the
// note, not to the user's attention, so they never raise a toast.
func quietStatus(text string) bool {
	for _, prefix := range []string{"待保存", "正在保存", "已保存", "已载入", "源码模式", "选择笔记开始写作", "所见即所得编辑"} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

// watchStatus turns a status message worth reading into a short toast. It runs
// as an effect, so the status signal is read on the UI thread.
func (a *notebookApp) watchStatus() {
	text := a.status.Get()
	if text == "" || quietStatus(text) || text == a.lastToast {
		return
	}
	a.lastToast = text
	a.showToast(trStatus(text))
}

// showToast shows text for a moment, then takes it away. A newer message
// replaces the one on screen.
func (a *notebookApp) showToast(text string) {
	a.toast.Set(text)
	ctx := a.ctx
	time.AfterFunc(2600*time.Millisecond, func() {
		clear := func() {
			if a.toast.Peek() == text {
				a.toast.Set("")
			}
		}
		if ctx != nil {
			ctx.Post(clear)
			return
		}
		clear()
	})
}

// columns lays the original's three panes out: the sidebar, the note list and
// the editor, with a divider between them that the user drags to resize.
// windowButtons draws the window's close, minimize and zoom buttons at its top
// left, in the place and the order macOS puts its traffic lights, for the
// platforms whose window system would draw them at the top right
// (appDrawsWindowButtons). They ride the band the sidebar keeps clear of them at
// its top, so a press there is theirs and the band around them still drags the
// window.
func (a *notebookApp) windowButtons() {
	buttons := []struct {
		label, tip string
		fill       s.Color
		act        func()
		// max marks the zoom button as the window's maximize button, for the
		// snap layouts Windows 11 lays out over it.
		max bool
	}{
		{label: tr("关闭窗口"), tip: tr("关闭窗口"), fill: s.Hex("#FF5F57"), act: func() { a.closeNoteWindow() }},
		{label: tr("最小化窗口"), tip: tr("最小化窗口"), fill: s.Hex("#FEBC2E"), act: func() { a.minimizeNoteWindow() }},
		{label: tr("最大化窗口"), tip: tr("最大化窗口"), fill: s.Hex("#28C840"), act: func() { a.zoomNoteWindow() }, max: true},
	}
	ui.Row().Label(tr("窗口按钮")).Style(s.Position(s.Absolute), s.Top(15), s.Left(12), s.Height(12), s.Gap(8)).Children(func() {
		for _, b := range buttons {
			el := ui.ButtonBase().Label(b.label).Tooltip(b.tip).OnClick(b.act).Style(
				s.Width(12), s.Height(12), s.NoShrink(true), s.Radius(6), s.Padding(0),
				s.Background(b.fill), s.BorderWidth(.5), s.BorderColor(s.RGBA(0, 0, 0, .14)),
				s.Pressed(s.Scale(.9)),
			)
			if b.max {
				el.MaximizeButton()
			}
		}
	})
}

func (a *notebookApp) closeNoteWindow() {
	if w := a.win; w != nil && !w.IsDestroyed() {
		w.Close()
	}
}

func (a *notebookApp) minimizeNoteWindow() {
	if w := a.win; w != nil && !w.IsDestroyed() {
		w.Minimize()
	}
}

func (a *notebookApp) zoomNoteWindow() {
	if w := a.win; w != nil && !w.IsDestroyed() {
		w.ToggleMaximize()
	}
}

// columns is the note window's columns: the sidebar, the note list and the
// editor, and where the pane is a column of the window (aiPaneDocked) the pane
// after them, at the window's right edge.
func (a *notebookApp) columns() {
	if !a.aiPaneDockedOpen() {
		a.columnsBody()
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(a.columnsBody)
		a.aiChatPaneColumn()
	})
}

// columnsBody is the three columns the note window always has, in the skin's
// own treatment: plain columns in paper, a card each in the frosted skin.
func (a *notebookApp) columnsBody() {
	editor := func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(func() s.Color { return a.pageFill() })).Children(func() {
			ui.Dynamic(func() {
				n := a.current.Get()
				a.epoch.Get()
				finding := a.findOpen.Get()
				if n != nil && !a.presenting.Get() {
					a.editorHeader(n)
					if finding {
						a.findBar()
					}
				} else if a.presenting.Get() {
					ui.Box().Style(s.Height(0))
				} else if a.galleryMode.Get() {
					a.galleryHeader()
				} else {
					// The original keeps its editor title bar over the empty state.
					a.editorHeaderEmpty()
				}
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Height(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					n := a.current.Get()
					a.epoch.Get()
					// Read outside Untrack so the wall appears when asked for.
					gallery := a.galleryMode.Get()
					split, presentation := a.splitMode.Get(), a.presenting.Get()
					// The sides start level each time the split opens or the
					// note changes: where the old note stood says nothing of
					// the new one. The editor's place is read while it shows.
					if !split {
						a.splitScrollReset()
						a.stopSplitTicker()
					} else {
						a.startSplitTicker()
					}
					previewOnly := a.workspace.previewOnly.Get()
					ui.Untrack(func() struct{} {
						if n == nil && gallery {
							a.gallery()
						} else if n == nil {
							// The original opens on its empty editor state; the card
							// wall is a view you ask for with 返回卡片墙.
							a.editorEmpty()
						} else if presentation {
							a.slideDeck(n)
						} else if previewOnly {
							// The reading view fills the pane to its edges, so no
							// scroll bar stands inside the margin; the page caps
							// and centres the reading column at the width the
							// settings choose.
							ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Height(s.Fill), s.Width(s.Fill)).Children(func() { a.preview(n, false) })
						} else if split {
							ui.SplitPercent(a.splitPosition, func() {
								ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 24), s.Gap(8)).Children(func() { a.editor(n) })
							}, func() {
								ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill)).Children(func() { a.preview(n, false) })
							}).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
						} else {
							ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(12, 32), s.Gap(10)).Children(func() { a.editor(n) })
						}
						return struct{}{}
					})
				})
			})
		})

	}
	if !a.frosted() || a.presenting.Get() {
		list := func() {
			if a.workspace.prefs.Get().NoteList && !a.presenting.Get() {
				ui.Split(a.noteListW, a.noteList, editor).
					Limits(ui.SplitLimits{FirstMin: 180, FirstMax: 600}).
					Reset(noteListWidth).
					Style(s.Height(s.Fill), s.Grow(1), s.MinWidth(0))
				return
			}
			editor()
		}
		if a.sidebarVisible.Get() && !a.presenting.Get() {
			ui.Split(a.sidebarW, a.sidebar, list).
				Limits(ui.SplitLimits{FirstMin: 100, FirstMax: 400}).
				Reset(sidebarWidth).
				Style(s.Height(s.Fill), s.Grow(1), s.MinWidth(0))
			return
		}
		list()
		return
	}
	// Frosted skin: each pane is its own rounded panel. The gap around and
	// between the panels shows the sidebar gradient; a pane flush against the
	// sidebar has no left border line, while a pane separated by a gap does.
	pane := func(inner func(), fill func() s.Color, left, right float32) func() {
		border := float32(.5)
		if left == 0 {
			border = 0
		}
		return func() {
			ui.Column().Style(
				s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Gap(0),
				s.Padding(frostedCardInset, right, frostedCardInset, left),
			).Children(func() {
				ui.Column().Style(
					s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
					s.Background(fill),
					s.Radius(frostedCardRadius), s.Overflow(s.Clip),
					s.BorderWidth(.5, .5, .5, border), s.BorderColor(frostedCardEdge),
				).Children(func() { inner() })
			})
		}
	}
	sidebarShown := a.sidebarVisible.Get()
	noteListShown := a.workspace.prefs.Get().NoteList
	editorLeft := float32(0)
	if noteListShown || !sidebarShown {
		editorLeft = frostedCardInset
	}
	editorPane := pane(editor, func() s.Color { return a.pageFill() }, editorLeft, frostedCardInset)
	if noteListShown {
		noteLeft := float32(0)
		if !sidebarShown {
			noteLeft = frostedCardInset
		}
		notePane := pane(a.noteList, func() s.Color { return a.noteListFill() }, noteLeft, 0)
		panes := func() {
			ui.Split(a.noteListW, notePane, editorPane).
				Limits(ui.SplitLimits{FirstMin: 180, FirstMax: 600}).
				Reset(noteListWidth).
				Gap(0).
				Style(s.Height(s.Fill), s.Grow(1), s.MinWidth(0))
		}
		if sidebarShown {
			ui.Split(a.sidebarW, a.sidebar, panes).
				Limits(ui.SplitLimits{FirstMin: 100, FirstMax: 400}).
				Reset(sidebarWidth).
				Gap(0).
				Style(s.Height(s.Fill), s.Grow(1), s.MinWidth(0))
			return
		}
		panes()
		return
	}
	if sidebarShown {
		ui.Split(a.sidebarW, a.sidebar, editorPane).
			Limits(ui.SplitLimits{FirstMin: 100, FirstMax: 400}).
			Reset(sidebarWidth).
			Gap(0).
			Style(s.Height(s.Fill), s.Grow(1), s.MinWidth(0))
		return
	}
	editorPane()
}
