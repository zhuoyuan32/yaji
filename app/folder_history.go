package main

import (
	"io/fs"
	"path/filepath"
	"strings"
)

// Caller holds l.mu. Prepare new path keys before the directory rename so a
// history failure cannot leave a successfully renamed folder without history.
func (l *library) carryFolderHistoryLocked(rel, target string) error {
	src, err := l.folderPath(rel, false)
	if err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == src {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if d.Name() == "i" || d.Name() == "assets" {
				return filepath.SkipDir
			}
			return nil
		}
		if !isNotePath(path) {
			return nil
		}
		tail, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		return l.carryHistoryLocked(filepath.Join(rel, tail), filepath.Join(target, tail))
	})
}
