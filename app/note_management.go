package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type historyEntry struct {
	Revision string
	Date     time.Time
	Size     int64
}

// Helpers in this file require l.mu to be held by the caller.
func (l *library) notePathLocked(rel string) (string, string, error) {
	path, err := l.folderPath(rel, false)
	if err != nil {
		return "", "", err
	}
	if !isNotePath(path) {
		return "", "", errors.New("路径不是笔记")
	}
	canonical, err := filepath.Rel(l.root, path)
	return path, canonical, err
}

func readRegularNote(path string) ([]byte, os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errors.New("路径不是普通文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, nil, errors.New("文件已改变")
	}
	var body bytes.Buffer
	if _, err := body.ReadFrom(f); err != nil {
		return nil, nil, err
	}
	b := body.Bytes()
	if !utf8.Valid(b) {
		return nil, nil, errors.New("文件不是有效 UTF-8")
	}
	return b, opened, nil
}

func (l *library) sourceNoteLocked(rel, expected string) (string, string, []byte, os.FileInfo, error) {
	path, canonical, err := l.notePathLocked(rel)
	if err != nil {
		return "", "", nil, nil, err
	}
	b, info, err := readRegularNote(path)
	if os.IsNotExist(err) {
		err = errConflict
	}
	if err == nil && digest(b) != expected {
		err = errConflict
	}
	return path, canonical, b, info, err
}

func (l *library) destinationFolderLocked(rel string) (string, error) {
	// Only the empty string denotes the library root for these APIs.
	if rel == "." {
		return "", errors.New("请用空路径表示根目录")
	}
	path, err := l.folderPath(rel, true)
	if err != nil {
		return "", err
	}
	if err := requireFolder(path); err != nil {
		return "", err
	}
	return path, nil
}

func (l *library) moveNote(rel, destinationFolder, expected string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	src, canonical, _, _, err := l.sourceNoteLocked(rel, expected)
	if err != nil {
		return "", err
	}
	folder, err := l.destinationFolderLocked(destinationFolder)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(folder, filepath.Base(src))
	target, err := filepath.Rel(l.root, dst)
	if err != nil {
		return "", err
	}
	if target == canonical {
		return target, nil
	}
	if _, err := os.Lstat(dst); err == nil {
		return "", &os.PathError{Op: "move", Path: dst, Err: os.ErrExist}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := l.carryHistoryLocked(canonical, target); err != nil {
		return "", err
	}
	// Recheck the source after preparing history and before moving it.
	if _, _, _, _, err := l.sourceNoteLocked(canonical, expected); err != nil {
		return "", err
	}
	if err := moveExclusive(src, dst); err != nil {
		return "", err
	}
	return target, nil
}

func (l *library) copyNote(rel, destinationFolder, title, expected string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := validTitle(title); err != nil {
		return "", err
	}
	src, _, b, info, err := l.sourceNoteLocked(rel, expected)
	if err != nil {
		return "", err
	}
	folder, err := l.destinationFolderLocked(destinationFolder)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(folder, title+filepath.Ext(src))
	target, err := filepath.Rel(l.root, dst)
	if err != nil {
		return "", err
	}
	if _, _, err := l.notePathLocked(target); err != nil {
		return "", err
	}
	if err := writeExclusive(dst, b, info.Mode().Perm()); err != nil {
		return "", err
	}
	return target, nil
}

func (l *library) historyDirLocked() (string, error) {
	path := filepath.Join(l.root, ".yaji-history")
	if err := requireFolder(path); err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return path, nil
}

func validHistoryRevision(revision string) bool {
	if len(revision) != 64 || strings.ToLower(revision) != revision {
		return false
	}
	_, err := hex.DecodeString(revision)
	return err == nil
}

func historyFilename(rel, revision string) string {
	return digest([]byte(rel)) + "-" + revision + ".md"
}

func (l *library) historyLocked(rel string) ([]historyEntry, error) {
	_, canonical, err := l.notePathLocked(rel)
	if err != nil {
		return nil, err
	}
	result := []historyEntry{}
	dir, err := l.historyDirLocked()
	if err != nil || dir == "" {
		return result, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	prefix := digest([]byte(canonical)) + "-"
	for _, file := range files {
		name := file.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".md") {
			continue
		}
		revision := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".md")
		if !validHistoryRevision(revision) {
			continue
		}
		b, info, err := readRegularNote(filepath.Join(dir, name))
		if err != nil || digest(b) != revision {
			continue
		}
		result = append(result, historyEntry{Revision: revision, Date: info.ModTime(), Size: int64(len(b))})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Date.Equal(result[j].Date) {
			return result[i].Revision < result[j].Revision
		}
		return result[i].Date.After(result[j].Date)
	})
	return result, nil
}

func (l *library) history(rel string) ([]historyEntry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.historyLocked(rel)
}

func (l *library) readHistory(rel, revision string) (snapshot, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	_, canonical, err := l.notePathLocked(rel)
	if err != nil {
		return snapshot{}, err
	}
	if !validHistoryRevision(revision) {
		return snapshot{}, errors.New("无效的历史版本")
	}
	dir, err := l.historyDirLocked()
	if err != nil {
		return snapshot{}, err
	}
	if dir == "" {
		return snapshot{}, os.ErrNotExist
	}
	b, _, err := readRegularNote(filepath.Join(dir, historyFilename(canonical, revision)))
	if err != nil {
		return snapshot{}, err
	}
	if digest(b) != revision {
		return snapshot{}, errors.New("历史文件校验失败")
	}
	return snapshot{Body: string(b), Revision: revision}, nil
}

// carryHistoryLocked preserves source history and never replaces a destination.
// Invalid source entries are excluded by historyLocked's hash/UTF-8 checks.
func (l *library) carryHistoryLocked(oldRel, newRel string) error {
	_, oldRel, err := l.notePathLocked(oldRel)
	if err != nil {
		return err
	}
	_, newRel, err = l.notePathLocked(newRel)
	if err != nil {
		return err
	}
	if oldRel == newRel {
		return nil
	}
	entries, err := l.historyLocked(oldRel)
	if err != nil || len(entries) == 0 {
		return err
	}
	dir, err := l.historyDirLocked()
	if err != nil {
		return err
	}
	if dir == "" {
		return os.ErrNotExist
	}
	for _, entry := range entries {
		src := filepath.Join(dir, historyFilename(oldRel, entry.Revision))
		dst := filepath.Join(dir, historyFilename(newRel, entry.Revision))
		b, info, err := readRegularNote(src)
		if err != nil {
			return err
		}
		if digest(b) != entry.Revision {
			return errors.New("历史文件校验失败")
		}
		// Copy verified bytes exclusively so later changes to an old history
		// inode cannot change the new path's snapshot. Preserve its mtime.
		if err := writeExclusive(dst, b, 0600); err != nil {
			if !os.IsExist(err) {
				return err
			}
			existing, _, readErr := readRegularNote(dst)
			if readErr != nil {
				return readErr
			}
			if !bytes.Equal(existing, b) {
				return errors.New("目标历史版本已存在且内容不同")
			}
			continue
		}
		if err := os.Chtimes(dst, info.ModTime(), info.ModTime()); err != nil {
			return err
		}
	}
	return nil
}
