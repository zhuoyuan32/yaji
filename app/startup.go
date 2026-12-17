package main

import (
	"fmt"
	"path/filepath"
)

// Explicit CLI libraries fail visibly and never fall back to another library.
// A disconnected remembered volume falls back without creating its old path.
func startupLibrary(explicit string, p preferences, fallback func() (string, error)) (*library, []entry, []string, string, error) {
	warning := ""
	root := explicit
	if root == "" && p.LastLibrary != "" {
		if filepath.IsAbs(p.LastLibrary) {
			lib, err := openLibrary(p.LastLibrary)
			if err == nil {
				// The list's order comes from the settings (视图 ▸ 排序方式)
				// before the first scan, as the original reads sortBy first.
				lib.setSort(p.SortBy, p.SortDescending)
				notes, folders, err := lib.scan()
				if err == nil {
					return lib, notes, folders, "", nil
				}
			}
		}
		warning = "上次的笔记库暂不可用，已打开示例库；原目录未改动，请重新连接后打开"
	}
	if root == "" {
		var err error
		root, err = fallback()
		if err != nil {
			return nil, nil, nil, warning, err
		}
	}
	lib, err := openLibrary(root)
	if err != nil {
		return nil, nil, nil, warning, err
	}
	lib.setSort(p.SortBy, p.SortDescending)
	notes, folders, err := lib.scan()
	return lib, notes, folders, warning, err
}

// Called only after the directory dialog's chosen library has scanned fully.
func (a *notebookApp) rememberLibrary(root string) error {
	p := a.workspace.prefs.Peek()
	if !filepath.IsAbs(root) {
		return fmt.Errorf("笔记库路径必须是绝对路径")
	}
	p.LastLibrary = root
	if err := savePreferences(a.workspace.prefsPath, p); err != nil {
		return err
	}
	a.workspace.prefs.Set(p)
	return nil
}
