package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// pathInFolder compares whole path components, never sibling name prefixes.
func pathInFolder(path, folder string) bool {
	return path == folder || strings.HasPrefix(path, folder+string(os.PathSeparator))
}

func (l *library) folderIdentity(rel string) (os.FileInfo, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	path, err := l.folderPath(rel, false)
	if err != nil {
		return nil, err
	}
	if err := requireFolder(path); err != nil {
		return nil, err
	}
	return os.Lstat(path)
}

// moveFolder moves a whole tree without merging or replacing a destination.
// expected pins the source shown in the dialog. Other applications' changes
// to descendants are not a transaction; ordinary note revision checks remain.
func (l *library) moveFolder(rel, destination string, expected os.FileInfo) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if expected == nil || !expected.IsDir() {
		return "", errors.New("请重新打开文件夹移动面板")
	}
	src, err := l.folderPath(rel, false)
	if err != nil {
		return "", err
	}
	checkSource := func() error {
		if err := requireFolder(src); err != nil {
			return err
		}
		info, err := os.Lstat(src)
		if err == nil && !os.SameFile(info, expected) {
			return errors.New("源文件夹已被替换；请关闭面板后重新选择")
		}
		return err
	}
	if err := checkSource(); err != nil {
		return "", err
	}
	parent, err := l.destinationFolderLocked(destination)
	if err != nil {
		return "", err
	}
	canonical, err := filepath.Rel(l.root, src)
	if err != nil {
		return "", err
	}
	parentRel, err := filepath.Rel(l.root, parent)
	if err != nil {
		return "", err
	}
	if pathInFolder(parentRel, canonical) {
		return "", errors.New("不能将文件夹移入自身或子文件夹")
	}
	dst := filepath.Join(parent, filepath.Base(src))
	target, err := filepath.Rel(l.root, dst)
	if err != nil {
		return "", err
	}
	if target == canonical {
		return target, nil
	}
	if err := folderMoveAvailability(); err != nil {
		return "", err
	}
	// Check before carrying history so an already occupied path does not gain
	// unrelated history. The final syscall also rejects a late collision.
	if _, err := os.Lstat(dst); err == nil {
		return "", &os.PathError{Op: "move", Path: dst, Err: os.ErrExist}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := l.carryFolderHistoryLocked(canonical, target); err != nil {
		return "", err
	}
	if err := checkSource(); err != nil {
		return "", err
	}
	if _, err := l.destinationFolderLocked(destination); err != nil {
		return "", err
	}
	if err := renameDirectoryExclusive(src, dst); err != nil {
		return "", err
	}
	return target, nil
}

func (a *notebookApp) checkFolderMoveSessions(source, destination string) error {
	target := filepath.Join(destination, filepath.Base(source))
	if target == source {
		return nil
	}
	for path := range a.sessions {
		if pathInFolder(path, target) && !pathInFolder(path, source) {
			return errors.New("目标路径仍有缓存笔记，已保留正文；请先另存需要保留的内容并重新打开笔记库")
		}
	}
	return nil
}

func (a *notebookApp) commitFolderMove(oldPath, newPath string, notes []entry, folders []string, scanErr error) {
	moved := map[string]*editorSession{}
	for path, n := range a.sessions {
		if pathInFolder(path, oldPath) {
			delete(a.sessions, path)
			n.path = newPath + strings.TrimPrefix(path, oldPath)
			moved[n.path] = n
		}
	}
	for path, n := range moved {
		a.sessions[path] = n
	}
	if folder := a.folder.Peek(); pathInFolder(folder, oldPath) {
		a.folder.Set(newPath + strings.TrimPrefix(folder, oldPath))
	}
	// Keep the last valid index if refreshing an unrelated directory failed.
	// Session ownership must still commit after the successful move.
	if scanErr == nil {
		a.notes.Set(notes)
		a.folders.Set(folders)
	}
	a.auto.cache = nil
	a.workspace.folderOpen.Set(false)
	a.epoch.Update(func(v int) int { return v + 1 })
	a.previewEpoch.Update(func(v int) int { return v + 1 })
	a.status.Set("已移动文件夹：" + newPath)
	if scanErr != nil {
		a.status.Set(a.status.Peek() + " · 刷新失败：" + scanErr.Error())
	}
}
