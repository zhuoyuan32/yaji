package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// folderPath must be called with l.mu held. Check the original components before
// path cleans them, so hidden, attachment and symlink paths cannot be disguised
// with a trailing /.. . Only creation may use the library root as its parent.
func (l *library) folderPath(rel string, allowRoot bool) (string, error) {
	if allowRoot && (rel == "" || rel == ".") {
		return l.root, nil
	}
	if rel == "" || filepath.IsAbs(rel) || strings.ContainsAny(rel, "\\\x00\r\n") {
		return "", errors.New("无效的文件夹路径")
	}
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if strings.HasPrefix(part, ".") {
			return "", errors.New("不能操作根目录、隐藏目录或上级目录")
		}
		if part == "i" || part == "assets" {
			return "", errors.New("不能操作附件目录")
		}
	}
	return l.path(rel)
}

func requireFolder(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("路径不是普通文件夹")
	}
	return nil
}

func (l *library) createFolder(parent, name string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := validTitle(name); err != nil {
		return "", err
	}
	parentPath, err := l.folderPath(parent, true)
	if err != nil {
		return "", err
	}
	if err := requireFolder(parentPath); err != nil {
		return "", err
	}
	rel := filepath.Join(parent, name)
	path, err := l.folderPath(rel, false)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(path, 0755); err != nil {
		return "", err
	}
	return rel, nil
}

func (l *library) renameFolder(rel, name string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := validTitle(name); err != nil {
		return "", err
	}
	src, err := l.folderPath(rel, false)
	if err != nil {
		return "", err
	}
	if err := requireFolder(src); err != nil {
		return "", err
	}
	target := filepath.Join(filepath.Dir(filepath.Clean(rel)), name)
	dst, err := l.folderPath(target, false)
	if err != nil {
		return "", err
	}
	// Include empty directories, files and dangling symlinks in the existence
	// check. The library mutex serializes this check and rename with our writes.
	if _, err := os.Lstat(dst); err == nil {
		return "", &os.PathError{Op: "rename", Path: dst, Err: os.ErrExist}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := l.carryFolderHistoryLocked(rel, target); err != nil {
		return "", err
	}
	if err := os.Rename(src, dst); err != nil {
		return "", err
	}
	return target, nil
}

// trashFolder moves the folder and everything in it to the system Trash, as
// the original's confirmDeleteFolder does once its confirmation is answered:
// Storage.trashItem picks the free name, then FileManager moves the directory.
func (l *library) trashFolder(rel string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	path, err := l.folderPath(rel, false)
	if err != nil {
		return "", err
	}
	if err := requireFolder(path); err != nil {
		return "", err
	}
	if err := moveToSystemTrash(path); err != nil {
		return "", err
	}
	return path, nil
}
