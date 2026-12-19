package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const welcome = "# 欢迎来到雅记\n\n让思绪，有处安放。\n\n这是雅记的纯 Go 原生版本。窗口、编辑器和文件保存均由 Go 实现。\n\n## 开始写作\n\n- 选择左侧笔记，开始编辑\n- 按 ⌘N 新建笔记，⌘S 保存\n- 使用工具栏或 ⌘B 设置加粗\n\n## 今日清单\n\n- [x] 给灵感一个位置\n- [ ] 写下今天最重要的一件事\n\n> 写作，是和自己保持联系的方式。\n"

func defaultLibrary() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	root := filepath.Join(base, "雅记", "示例笔记库")
	if err = os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	// Only seed a newly created library, never repopulate a user's empty library.
	marker := filepath.Join(root, ".initialized")
	if _, err = os.Stat(marker); os.IsNotExist(err) {
		if err = writeExclusive(filepath.Join(root, "欢迎来到雅记.md"), []byte(welcome), 0644); err != nil && !os.IsExist(err) {
			return "", err
		}
		if err = writeExclusive(marker, []byte("1\n"), 0600); err != nil && !os.IsExist(err) {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	return root, nil
}

func main() {
	root := flag.String("library", "", "独立测试笔记库路径；省略时恢复上次选择或使用示例库")
	settings := flag.String("settings", "", "独立设置文件路径；默认保存到应用配置目录")
	flag.Parse()
	registerMathFonts()
	if *settings == "" {
		if base, e := os.UserConfigDir(); e == nil {
			*settings = filepath.Join(base, "雅记", "preferences.json")
		}
	}
	p, prefsErr := loadPreferences(*settings)
	// The words of the shell come from t(); the file decides which language.
	setLanguage(p.Language)
	// 文件 ▸ 独立编辑模式 survives a relaunch: the stored file (or folder)
	// replaces the library for this session, as the original reopens it.
	start := *root
	singleNote := ""
	if start == "" && p.SingleModePath != "" {
		if singleRoot, note, ok := resumeSingleMode(p.SingleModePath); ok {
			start, singleNote = singleRoot, note
		} else {
			// The file is gone: open the library and forget the mode.
			p.SingleModePath = ""
		}
	}
	lib, notes, folders, warning, err := startupLibrary(start, p, defaultLibrary)
	if err != nil {
		log.Fatal(err)
	}
	a := newNotebook(lib, notes, folders)
	// A drawing's block opens its fence under the drawing, in its own row
	// (editor_diagram_source.go).
	openDiagramSource = a.openDiagramSource
	diagramEditing = a.diagram
	a.diagram.app, a.diagram.prefs = a, a.workspace.prefs
	// A formula's block opens its TeX under the formula (editor_formula_source.go).
	openFormulaSource = a.openMathSource
	a.math = newMathState()
	a.math.app, a.math.prefs = a, a.workspace.prefs
	mathEditing = a.math
	// A formula is laid out in the body's face at the size the settings chose.
	setMathFace(p.Font, float32(p.FontSize))
	a.auto.enabled = true
	a.workspace.prefsPath = *settings
	a.workspace.prefs.Set(p)
	a.loadPaneWidths(p)
	// The settings panel edits these signals, so startup has to seed them
	// from the file too, or the window would open on the defaults.
	a.syncSettingsDrafts(p)
	if p.SingleModePath != "" {
		// The library to return to is the remembered one, not this folder.
		a.single = &singleState{path: p.SingleModePath, libraryRoot: p.LastLibrary}
		a.singleNote = singleNote
		a.singlePending.Set(true)
		a.status.Set("独立编辑模式 · " + lib.root)
	}
	if warning != "" {
		a.status.Set(warning)
	}
	if prefsErr != nil {
		a.report(prefsErr)
	}
	a.initDraftStore(*settings)
	// A block the page has painted a picture of draws that picture from then on
	// (editor_block_image.go): the faces and inks it is drawn with are the
	// page's own, which the app is the only one to know.
	blockPictureCSS = func() string {
		dark := a.pageIsDark()
		return overlayPageCSS(a.workspace.prefs.Peek(), dark, paperCSS(a.pageFill(), dark))
	}
	// The block overlay's page is looked at on this goroutine, started here
	// rather than from a frame (see editor_overlay.go).
	a.startOverlayWorker()
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(a.nativeMenu())
		// TitleBarHidden, not TitleBarHiddenInset: the inset style hangs an
		// empty NSToolbar on the window to seat the traffic lights, and that
		// toolbar comes back as a 52pt band over the window after the deck
		// leaves full screen. The lights are placed by TrafficLightPosition
		// either way, and the app draws its own top row.
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "雅记", Width: 1200, Height: 800, MinWidth: 960, MinHeight: 640, StateKey: "yaji-native-main", TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: &mygo.Point{X: 14, Y: 14}, HideWindowButtons: appDrawsWindowButtons, BackgroundColor: "light-dark(#FFFFFF, #1E1D1B)", Content: ui.View(a.view)})
		a.win.SetAlwaysOnTop(p.AlwaysOnTop)
		// A resize lays the editor out again: where the blocks stand is only read
		// when a frame runs, so the overlays have to be told (editor_overlay.go).
		// The AI pane's window stands against this one's right edge: it follows
		// the window as it moves and resizes (see paneMovedNoteWindow).
		a.win.OnMove(a.paneMovedNoteWindow)
		a.win.OnResize(func() {
			a.wakeOverlay()
			a.placeAIChatWindow()
		})
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.drafts.quit {
				return
			}
			if a.busy.Peek() || !a.flush() {
				e.PreventDefault()
				return
			}
			// The AI pane is a window of its own: it goes with the note window.
			a.destroyAIChatWindow()
		})
		// Leaving full screen by any other means ends the deck with it, as the
		// original's windowDidExitFullScreen does, so the window never comes
		// back to a slide that is not showing.
		a.win.OnLeaveFullScreen(func() {
			if a.presenting.Peek() {
				a.presenting.Set(false)
				a.deckFullScreen = false
			}
		})
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		// The settings window must not keep the app from quitting: its close
		// handler normally just hides it.
		a.appQuitting = true
		if a.drafts.quit {
			return
		}
		if a.busy.Peek() || !a.flush() {
			e.PreventDefault()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
