package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// singleState is the original's isSingleMode (ShellModel): the window browses
// the folder that holds one picked file — or the picked folder itself — until
// ⌘⇧W, and the real library waits in libraryRoot for the way back.
type singleState struct {
	// path is what the user picked, as the original keeps singleModeURL.
	path string
	// libraryRoot and libraryNote are the library that was on screen when the
	// single file was opened; closeSingle goes back to them (the original's
	// librarySelection).
	libraryRoot string
	libraryNote string
}

// singleModeScope is what a picked path means: a file browses the notes beside
// it, a folder browses itself. The original roots the whole project at the
// file's parent directory in reconfigureForSingleMode.
func singleModeScope(path string) (root, note string, err error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", "", err
	}
	if info.IsDir() {
		return path, "", nil
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("不是普通文件")
	}
	return filepath.Dir(path), filepath.Base(path), nil
}

// resumeSingleMode is the launch path: the original reopens the single file
// while UserDefaultsManagement.isSingleMode is still set. A vanished file ends
// the mode instead of failing the launch.
func resumeSingleMode(path string) (root, note string, ok bool) {
	if path == "" || !filepath.IsAbs(path) {
		return "", "", false
	}
	root, note, err := singleModeScope(path)
	if err != nil {
		return "", "", false
	}
	if _, err := openLibrary(root); err != nil {
		return "", "", false
	}
	return root, note, true
}

// enterSingle records the library to come back to and the file being opened.
// It never touches LastLibrary: that stays the real library, as the original's
// singleModeURL sits beside storageUrl rather than replacing it.
func (a *notebookApp) enterSingle(path string) {
	a.single = &singleState{path: path, libraryRoot: a.lib.root}
	if n := a.current.Peek(); n != nil {
		a.single.libraryNote = n.path
	}
	if err := a.rememberSingleMode(path); err != nil {
		a.report(err)
	}
}

// openSingle is 文件 ▸ 独立编辑模式 (⌘O): one file or folder on its own, as the
// original's singleOpen does through NSOpenPanel and openSingle(_:siblingFiles:).
func (a *notebookApp) openSingle() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	a.runIO(func() (func(), error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: tr("独立编辑模式：选择一个文件或文件夹"), DefaultPath: a.lib.root})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		picked := paths[0]
		root, note, err := singleModeScope(picked)
		if err != nil {
			return nil, err
		}
		lib, err := openLibrary(root)
		if err != nil {
			return nil, err
		}
		// The sort order is a setting, not a property of the folder.
		p := a.workspace.prefs.Peek()
		lib.setSort(p.SortBy, p.SortDescending)
		notes, folders, err := lib.scan()
		if err != nil {
			return nil, err
		}
		return func() {
			a.enterSingle(picked)
			a.switchLibrary(lib, notes, folders, note, "独立编辑模式 · "+lib.root)
			a.showToast(tr("按 ⌘⇧W 退出独立编辑模式"))
		}, nil
	})
}

// closeSingle is ⌘⇧W: back to the library, on the note that was open before.
// The original's closeSingle does the same through clearSingleMode and
// reconfigureForLibrary.
func (a *notebookApp) closeSingle() {
	single := a.single
	if single == nil || a.busy.Peek() || !a.flush() {
		return
	}
	root := single.libraryRoot
	if root == "" {
		root = a.workspace.prefs.Peek().LastLibrary
	}
	a.runIO(func() (func(), error) {
		lib, err := openLibrary(root)
		if err != nil {
			return nil, err
		}
		p := a.workspace.prefs.Peek()
		lib.setSort(p.SortBy, p.SortDescending)
		notes, folders, err := lib.scan()
		if err != nil {
			return nil, err
		}
		return func() {
			a.single = nil
			a.switchLibrary(lib, notes, folders, single.libraryNote, "已连接 · "+lib.root)
			if err := a.clearSingleMode(); err != nil {
				a.report(err)
			}
		}, nil
	})
}

// singleModeActive reports whether the window is browsing one file's folder.
func (a *notebookApp) singleModeActive() bool { return a.single != nil }

// rememberSingleMode and clearSingleMode keep the mode across launches, as the
// original does with UserDefaultsManagement.beginSingleMode/clearSingleMode.
func (a *notebookApp) rememberSingleMode(path string) error {
	p := a.workspace.prefs.Peek()
	p.SingleModePath = path
	return a.savePreferencesNow(p)
}

func (a *notebookApp) clearSingleMode() error {
	p := a.workspace.prefs.Peek()
	if p.SingleModePath == "" {
		return nil
	}
	p.SingleModePath = ""
	return a.savePreferencesNow(p)
}

// savePreferencesNow writes the settings file and publishes the new value, the
// same way rememberLibrary does.
func (a *notebookApp) savePreferencesNow(p preferences) error {
	if a.workspace.prefsPath == "" {
		a.workspace.prefs.Set(p)
		return nil
	}
	if err := savePreferences(a.workspace.prefsPath, p); err != nil {
		return err
	}
	a.workspace.prefs.Set(p)
	return nil
}
