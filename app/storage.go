package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

var errConflict = errors.New("文件已被外部修改或删除；未覆盖磁盘内容，请将本地编辑另存为副本")

type entry struct {
	Path, Title, Folder, Date string
	Lines                     []string
	SearchText                string
	// Created and Modified are what 视图 ▸ 排序方式 sorts by, as the
	// original's SortBy.creationDate / modificationDate do.
	Created, Modified time.Time
	// Pinned mirrors the original's pin extended attribute.
	Pinned bool
}
type snapshot struct{ Body, Revision string }
type library struct {
	root string
	mu   sync.Mutex
	// sortBy and sortDescending are the list's order (视图 ▸ 排序方式); the
	// original keeps the same two in UserDefaults (sortBy, sortDirection).
	sortBy         string
	sortDescending bool
}

func openLibrary(root string) (*library, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("请选择笔记库目录")
	}
	return &library{root: abs}, nil
}

func digest(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

// Paths are relative to the explicitly selected library. Symlinks are rejected
// component by component; no write is allowed through an attachment or alias.
func (l *library) path(rel string) (string, error) {
	clean := filepath.Clean(rel)
	if filepath.IsAbs(rel) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", errors.New("无效的笔记路径")
	}
	current := l.root
	for _, part := range strings.Split(clean, string(os.PathSeparator)) {
		if strings.HasPrefix(part, ".") {
			return "", errors.New("不能操作隐藏目录")
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("此版本不编辑符号链接")
		}
	}
	return filepath.Join(l.root, clean), nil
}

// noteExtensions are the files the library reads as notes: the original's
// storage.allowedExtensions. A note is anything with one of these, in any case.
var noteExtensions = map[string]bool{".md": true, ".markdown": true, ".txt": true}

// isNoteExt says whether ext (with its dot, any case) names a note.
func isNoteExt(ext string) bool { return noteExtensions[strings.ToLower(ext)] }

// isNotePath says whether path names a note file.
func isNotePath(path string) bool { return isNoteExt(filepath.Ext(path)) }

func (l *library) scan() ([]entry, []string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	notes := []entry{}
	folders := []string{""}
	err := filepath.WalkDir(l.root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == l.root {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(l.root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			// The attachment folders hold files, not subfolders to browse, and
			// the original leaves them out of the sidebar.
			if attachmentDirNames[d.Name()] || d.Name() == "assets" {
				return filepath.SkipDir
			}
			folders = append(folders, rel)
			return nil
		}
		if !isNotePath(rel) {
			return nil
		}
		folder := filepath.Dir(rel)
		if folder == "." {
			folder = ""
		}
		title := strings.TrimSuffix(d.Name(), filepath.Ext(rel))
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		searchText := ""
		if utf8.Valid(body) {
			searchText = string(body)
		}
		lines := previewLines(searchText, title)
		date := ""
		var created, modified time.Time
		if info, err := d.Info(); err == nil {
			date = info.ModTime().Format("2006/01/02 15:04")
			created, modified = createdTime(info), info.ModTime()
		}
		notes = append(notes, entry{Path: rel, Title: title, Folder: folder, Lines: lines, Date: date, SearchText: searchText, Pinned: readPin(path), Created: created, Modified: modified})
		return nil
	})
	// Already under l.mu: read the order the settings asked for.
	by, descending := l.sortBy, l.sortDescending
	// Pinned notes first, then the order 视图 ▸ 排序方式 asks for, as the
	// original's Storage.sortQuery does; equal keys stay in path order.
	sort.SliceStable(notes, func(i, j int) bool {
		if notes[i].Pinned != notes[j].Pinned {
			return notes[i].Pinned
		}
		return entryBefore(notes[i], notes[j], by, descending)
	})
	sort.Strings(folders)
	return notes, folders, err
}

func (l *library) read(rel string) (snapshot, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	path, err := l.path(rel)
	if err != nil {
		return snapshot{}, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return snapshot{}, err
	}
	if !utf8.Valid(b) {
		return snapshot{}, errors.New("文件不是有效 UTF-8；已拒绝编辑，防止损坏原文")
	}
	return snapshot{string(b), digest(b)}, nil
}

func writeExclusive(path string, b []byte, mode fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(b)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil {
		os.Remove(path)
		return writeErr
	}
	return closeErr
}

func (l *library) privateDir(name string) (string, error) {
	path := filepath.Join(l.root, name)
	if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("备份目录不是普通目录")
	}
	return path, nil
}

func (l *library) save(rel, expected, body string) (snapshot, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	path, err := l.path(rel)
	if err != nil {
		return snapshot{}, err
	}
	old, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return snapshot{}, errConflict
	}
	if err != nil {
		return snapshot{}, err
	}
	if digest(old) != expected {
		return snapshot{}, errConflict
	}
	if string(old) == body {
		return snapshot{body, expected}, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return snapshot{}, err
	}
	history, err := l.privateDir(".yaji-history")
	if err != nil {
		return snapshot{}, err
	}
	backup := filepath.Join(history, digest([]byte(rel))+"-"+expected+".md")
	if err = writeExclusive(backup, old, 0600); err != nil && !os.IsExist(err) {
		return snapshot{}, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".yaji-save-*")
	if err != nil {
		return snapshot{}, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err = tmp.Chmod(info.Mode().Perm()); err == nil {
		_, err = tmp.WriteString(body)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return snapshot{}, err
	}
	if closeErr != nil {
		return snapshot{}, closeErr
	}
	// Recheck after preparing the replacement, reducing the external-writer race.
	check, err := os.ReadFile(path)
	if err != nil || digest(check) != expected {
		return snapshot{}, errConflict
	}
	if err = os.Rename(tmpPath, path); err != nil {
		return snapshot{}, err
	}
	return snapshot{body, digest([]byte(body))}, nil
}

func validTitle(title string) error {
	if strings.TrimSpace(title) != title || title == "" || strings.HasPrefix(title, ".") || strings.ContainsAny(title, "/\\\x00\r\n") {
		return errors.New("名称不能为空，不能以点开头或包含路径分隔符")
	}
	return nil
}

func (l *library) create(folder, title, body string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := validTitle(title); err != nil {
		return "", err
	}
	rel := filepath.Join(folder, title+".md")
	path, err := l.path(rel)
	if err != nil {
		return "", err
	}
	return rel, writeExclusive(path, []byte(body), 0644)
}

// Link+unlink provides no-clobber movement on the same local filesystem.
// Unsupported filesystems return an error and leave the source intact.
func moveExclusive(src, dst string) error {
	// A hard link moves a note without copying it, and leaves the note where it
	// was until the link is made. A volume that has no hard links — an SMB
	// share, a FAT disk — says so, and the note is renamed instead; where even a
	// rename cannot cross, it is copied and the original removed.
	if err := os.Link(src, dst); err != nil {
		if !errors.Is(err, syscall.ENOTSUP) && !errors.Is(err, syscall.EOPNOTSUPP) && !errors.Is(err, syscall.EXDEV) && !errors.Is(err, syscall.EPERM) {
			return err
		}
		return moveByRenameOrCopy(src, dst)
	}
	if err := os.Remove(src); err != nil {
		os.Remove(dst)
		return err
	}
	return nil
}

// moveByRenameOrCopy moves a file without a hard link: a rename, which is the
// same volume's own move, or a copy and a removal where the two are on volumes
// apart.
func moveByRenameOrCopy(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	} else if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := writeExclusive(dst, b, info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		os.Remove(dst)
		return err
	}
	return nil
}

func (l *library) rename(rel, title, expected string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := validTitle(title); err != nil {
		return "", err
	}
	src, err := l.path(rel)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if digest(b) != expected {
		return "", errConflict
	}
	target := filepath.Join(filepath.Dir(rel), title+filepath.Ext(rel))
	if target == rel {
		return rel, nil
	}
	dst, err := l.path(target)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(dst); err == nil {
		return "", &os.PathError{Op: "rename", Path: dst, Err: os.ErrExist}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := l.carryHistoryLocked(rel, target); err != nil {
		return "", err
	}
	check, err := os.ReadFile(src)
	if err != nil || digest(check) != expected {
		return "", errConflict
	}
	return target, moveExclusive(src, dst)
}

func (l *library) trash(rel, expected string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	src, err := l.path(rel)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if digest(b) != expected {
		return "", errConflict
	}
	dir, err := l.privateDir(".yaji-trash")
	if err != nil {
		return "", err
	}
	id := fmt.Sprintf("%d-%s", time.Now().UnixNano(), digest([]byte(rel))[:8])
	box := filepath.Join(dir, id)
	if err = os.Mkdir(box, 0700); err != nil {
		return "", err
	}
	if err = writeExclusive(filepath.Join(box, "original-path"), []byte(rel), 0600); err != nil {
		return "", err
	}
	return id, moveExclusive(src, filepath.Join(box, "note.md"))
}

func (l *library) restore(id string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if filepath.Base(id) != id || strings.HasPrefix(id, ".") {
		return "", errors.New("无效的恢复标识")
	}
	dir, err := l.privateDir(".yaji-trash")
	if err != nil {
		return "", err
	}
	box := filepath.Join(dir, id)
	info, err := os.Lstat(box)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("无效的废纸篓目录")
	}
	meta, err := os.ReadFile(filepath.Join(box, "original-path"))
	if err != nil {
		return "", err
	}
	rel := string(meta)
	dst, err := l.path(rel)
	if err != nil {
		return "", err
	}
	src := filepath.Join(box, "note.md")
	info, err = os.Lstat(src)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("无效的恢复文件")
	}
	if err = moveExclusive(src, dst); err != nil {
		return "", err
	}
	os.Remove(filepath.Join(box, "original-path"))
	os.Remove(box)
	return rel, nil
}
