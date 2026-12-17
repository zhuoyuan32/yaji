package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

// File ▸ Import, as the original's importNotes: the picked files are copied
// into the current folder, the scan skips what the original skips, and a name
// already taken in the folder gains a number instead of being overwritten.

// importExtensions are the files Import takes: every extension the library reads
// as a note, as the original's storage.getAllowedExtensions.
var importExtensions = map[string]bool{".md": true, ".markdown": true, ".txt": true}

// skippedImportDirs are the folders the original's scan walks past: its own
// trash and the attachment folders, plus anything hidden.
var skippedImportDirs = map[string]bool{".Trash": true, "i": true, "files": true}

// importableFiles expands the picked paths into the note files to import:
// folders are scanned recursively, hidden entries and the folders above are
// skipped, a symlinked folder is not followed (a scan cannot loop), and the
// same file picked twice is taken once.
func importableFiles(paths []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(path string) {
		key := path
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			key = resolved
		}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, path)
	}
	var walk func(string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			full := filepath.Join(dir, name)
			switch {
			case entry.IsDir():
				if skippedImportDirs[name] {
					continue
				}
				walk(full)
			case entry.Type().IsRegular():
				if importExtensions[strings.ToLower(filepath.Ext(name))] {
					add(full)
				}
			}
		}
	}
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			// A picked symlink to a file is imported; one to a folder is not
			// followed, as the original does not follow symlinked directories.
			if target, err := os.Stat(path); err == nil && !target.IsDir() &&
				importExtensions[strings.ToLower(filepath.Ext(path))] {
				add(path)
			}
			continue
		}
		if info.IsDir() {
			walk(path)
			continue
		}
		if info.Mode().IsRegular() && importExtensions[strings.ToLower(filepath.Ext(path))] {
			add(path)
		}
	}
	return out
}

// importCopyName is the note name a copy of src takes in the folder: its own
// name, or its name and a number where that name is taken.
func importCopyName(dir, base, ext string) string {
	name := base
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(dir, name+ext)); errors.Is(err, fs.ErrNotExist) {
			return name + ext
		}
		name = base + " " + itoa(n)
	}
}

// importFile copies one file into the folder and returns its library path.
// The bytes are copied as they are: an imported note is not rewritten.
func (l *library) importFile(folder, src string) (string, error) {
	body, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(body) {
		return "", errors.New("不是有效的 UTF-8 文本：" + filepath.Base(src))
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	rel, err := l.destinationFolderLocked(folder)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(src))
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	name := importCopyName(rel, base, ext)
	path, err := l.path(filepath.Join(folder, name))
	if err != nil {
		return "", err
	}
	if err := writeExclusive(path, body, 0644); err != nil {
		return "", err
	}
	return filepath.Join(folder, name), nil
}

// importNotes is File ▸ Import: pick files (or a folder), copy them into the
// folder in view, and open the last one.
func (a *notebookApp) importNotes(folderOnly bool) {
	if a.busy.Peek() {
		return
	}
	opts := mygo.OpenDialogOptions{
		Parent:  a.win,
		Title:   tr("导入 Markdown"),
		Message: tr("选择要导入的 Markdown 文件；它们会复制到当前文件夹，不会覆盖同名笔记。"),
	}
	if folderOnly {
		opts.Message = tr("选择要导入的文件夹；其中的 Markdown 会复制到当前文件夹，不会覆盖同名笔记。")
		opts.Directory = true
	} else {
		opts.Multiple = true
		opts.Filters = []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md", "markdown"}}}
	}
	folder := a.folder.Peek()
	if folder == "*" || folder == "@trash" {
		folder = ""
	}
	lib := a.lib
	a.runIO(func() (func(), error) {
		picked, err := mygo.Dialog.Open(opts)
		if err != nil || len(picked) == 0 {
			return nil, err
		}
		files := importableFiles(picked)
		if len(files) == 0 {
			return func() { a.status.Set(tr("没有可导入的 Markdown 文件")) }, nil
		}
		var last string
		imported, failed := 0, 0
		var firstErr error
		for _, file := range files {
			rel, err := lib.importFile(folder, file)
			if err != nil {
				// One bad file does not stop the rest; the count says what
				// came in and the message says what did not.
				failed++
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			last, imported = rel, imported+1
		}
		notes, folders, scanErr := lib.scan()
		return a.afterRefresh(func() {
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.folder.Set(folder)
			if imported == 0 {
				if firstErr != nil {
					a.status.Set(tr("没有可导入的 Markdown 文件") + " · " + firstErr.Error())
					return
				}
				a.status.Set(tr("没有可导入的 Markdown 文件"))
				return
			}
			a.epoch.Update(func(v int) int { return v + 1 })
			if snap, err := lib.read(last); err == nil {
				n := newSession(last, snap)
				a.sessions[last] = n
				a.current.Set(n)
				a.title.Set(noteTitleOf(n.path))
			}
			message := trf("已导入 %d 篇", imported)
			if failed > 0 {
				message += " · " + trf("%d 篇失败", failed) + "：" + firstErr.Error()
			}
			a.status.Set(message)
		}, scanErr), nil
	})
}
