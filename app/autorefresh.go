package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const autoRefreshInterval = 1200 * time.Millisecond

var errUnstableScan = errors.New("扫描期间文件发生变化，将在下一轮重试")

type watchedNote struct {
	info     os.FileInfo
	note     entry
	valid    bool
	revision string
}
type libraryWatch struct {
	lib     *library
	notes   map[string]watchedNote
	folders []string
}
type refreshOwner struct {
	session    *editorSession
	generation uint64
}
type refreshRequest struct {
	lib              *library
	serial, lifetime uint64
	owners           map[string]refreshOwner
}
type autoRefreshState struct {
	enabled, running, inFlight bool
	lifetime                   uint64
	cancel                     func()
	cache                      *libraryWatch
	errorText                  string
	warnings                   map[*editorSession]string
}

// Metadata includes identity, nanosecond mtime, size and mode. An unchanged
// fingerprint reuses the full-text index; metadata-preserving writes require
// manual refresh (the watcher deliberately does not hash every file each tick).
func sameWatchedFile(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.Mode() == b.Mode() && a.ModTime().Equal(b.ModTime())
}

func (l *library) watchMetadata() (map[string]os.FileInfo, []string, error) {
	if err := requireFolder(l.root); err != nil {
		return nil, nil, err
	}
	files := map[string]os.FileInfo{}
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
		if d.IsDir() && (attachmentDirNames[d.Name()] || d.Name() == "assets") {
			// The attachment folders are not browsing folders.
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(l.root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			folders = append(folders, rel)
			return nil
		}
		if !isNotePath(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			files[rel] = info
		}
		return nil
	})
	sort.Strings(folders)
	return files, folders, err
}

// All cached data is immutable once returned. Two metadata passes reject a
// partially observed tree; a failed scan never replaces the last good index.
func (l *library) pollLibrary(previous *libraryWatch) (*libraryWatch, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	before, folders, err := l.watchMetadata()
	if err != nil {
		return nil, err
	}
	next := &libraryWatch{lib: l, notes: map[string]watchedNote{}, folders: folders}
	for path, info := range before {
		if previous != nil && previous.lib == l {
			if cached, ok := previous.notes[path]; ok && sameWatchedFile(cached.info, info) {
				// A pin is an extended attribute: it changes neither size nor
				// mtime, so the cached content stays valid but the flag must be
				// re-read, or a poll would undo a pin made a moment ago.
				if abs, err := l.path(path); err == nil {
					cached.note.Pinned = readPin(abs)
				}
				next.notes[path] = cached
				continue
			}
		}
		abs, err := l.path(path)
		if err != nil {
			return nil, err
		}
		f, err := os.Open(abs)
		if err != nil {
			return nil, err
		}
		opened, statErr := f.Stat()
		if statErr != nil || !sameWatchedFile(info, opened) {
			f.Close()
			return nil, errUnstableScan
		}
		// Verify the opened inode before reading any bytes.
		body, readErr := io.ReadAll(f)
		closeErr := f.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		raw := string(body)
		valid := utf8.ValidString(raw)
		indexed := raw
		if !valid {
			indexed = ""
		}
		folder := filepath.Dir(path)
		if folder == "." {
			folder = ""
		}
		title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		next.notes[path] = watchedNote{info: info, valid: valid, revision: digest([]byte(raw)), note: entry{Path: path, Title: title, Folder: folder, Date: info.ModTime().Format("2006/01/02 15:04"), SearchText: indexed, Lines: previewLines(indexed, title), Pinned: readPin(abs), Created: createdTime(info), Modified: info.ModTime()}}
	}
	after, finalFolders, err := l.watchMetadata()
	if err != nil {
		return nil, err
	}
	if len(before) != len(after) || !reflect.DeepEqual(folders, finalFolders) {
		return nil, errUnstableScan
	}
	for path, info := range before {
		if !sameWatchedFile(info, after[path]) {
			return nil, errUnstableScan
		}
	}
	return next, nil
}

func (w *libraryWatch) entries() []entry {
	notes := make([]entry, 0, len(w.notes))
	for _, n := range w.notes {
		notes = append(notes, n.note)
	}
	// Pinned notes first, then the order 视图 ▸ 排序方式 asks for — the same
	// rule library.scan uses, so a refresh never reshuffles the list.
	by, descending := w.lib.sortOrder()
	sort.SliceStable(notes, func(i, j int) bool {
		if notes[i].Pinned != notes[j].Pinned {
			return notes[i].Pinned
		}
		return entryBefore(notes[i], notes[j], by, descending)
	})
	return notes
}

func (a *notebookApp) startAutoRefresh() {
	if a.auto.running {
		return
	}
	a.auto.running = true
	a.auto.lifetime++
	a.auto.warnings = map[*editorSession]string{}
	a.scheduleAutoRefresh()
}
func (a *notebookApp) stopAutoRefresh() {
	a.auto.running = false
	a.auto.lifetime++
	if a.auto.cancel != nil {
		a.auto.cancel()
		a.auto.cancel = nil
	}
}
func (a *notebookApp) scheduleAutoRefresh() {
	if a.auto.running {
		a.auto.cancel = a.ctx.After(autoRefreshInterval, a.pollAutoRefresh)
	}
}
func (a *notebookApp) refreshRequest() refreshRequest {
	r := refreshRequest{lib: a.lib, serial: a.ioSerial, lifetime: a.auto.lifetime, owners: map[string]refreshOwner{}}
	for path, n := range a.sessions {
		n.observe()
		r.owners[path] = refreshOwner{n, n.generation}
	}
	return r
}
func (a *notebookApp) pollAutoRefresh() {
	if !a.auto.running {
		return
	}
	if a.busy.Peek() || a.auto.inFlight {
		a.scheduleAutoRefresh()
		return
	}
	r, previous, ctx := a.refreshRequest(), a.auto.cache, a.ctx
	a.auto.inFlight = true
	go func() {
		next, err := r.lib.pollLibrary(previous)
		ctx.Post(func() {
			a.auto.inFlight = false
			a.applyAutoRefresh(r, next, err)
			a.scheduleAutoRefresh()
		})
	}()
}

func (a *notebookApp) applyAutoRefresh(r refreshRequest, next *libraryWatch, err error) bool {
	if !a.auto.running || r.lifetime != a.auto.lifetime || r.lib != a.lib || r.serial != a.ioSerial || a.busy.Peek() {
		return false
	}
	if err != nil {
		if errors.Is(err, errUnstableScan) {
			return false
		}
		message := "自动刷新暂停，已保留当前内容：" + err.Error()
		if message != a.auto.errorText {
			a.status.Set(message)
		}
		a.auto.errorText = message
		return false
	}
	if next == nil || next.lib != a.lib {
		return false
	}
	reconnected := a.auto.errorText != ""
	a.auto.errorText = ""
	a.auto.cache = next
	notes := next.entries()
	changed := !reflect.DeepEqual(notes, a.notes.Peek()) || !reflect.DeepEqual(next.folders, a.folders.Peek())
	if changed {
		a.notes.Set(notes)
		a.folders.Set(next.folders)
	}
	message := ""
	warnings := map[*editorSession]string{}
	for path, n := range a.sessions {
		n.observe()
		owner, ok := r.owners[path]
		if !ok || owner.session != n || owner.generation != n.generation {
			continue
		}
		disk, exists := next.notes[path]
		warning := ""
		switch {
		case !exists:
			warning = "笔记已在外部移动或删除；编辑内容已保留，可另存为本地副本"
		case !disk.valid:
			warning = "外部文件不是有效 UTF-8；已保留编辑内容，未重新载入"
		case disk.revision == n.revision:
			continue
		case n.dirty || n.pending != nil:
			warning = "笔记已在外部修改；本地编辑已保留，请另存为本地副本"
		case n.focused:
			warning = "笔记已在外部修改；正在输入的内容已保留，离开正文后自动载入"
		case a.workspace.folderOpen.Peek() && a.workspace.folderLib == a.lib && a.workspace.folderAction == "move" && pathInFolder(path, a.workspace.folderTarget):
			warning = "笔记已在外部修改；关闭文件夹移动面板后自动载入，保存仍会校验版本"
		case a.management.owner == n && (a.management.transferOpen.Peek() || a.management.historyOpen.Peek()):
			warning = "笔记已在外部修改；关闭操作面板后自动载入，当前操作仍会校验版本"
		default:
			anchor, caret := n.doc.Selection()
			fresh := newSession(path, snapshot{Body: disk.note.SearchText, Revision: disk.revision})
			// Preserve source mode, but never force new unsupported Markdown
			// through the rich-text codec merely because the old note used it.
			requiresSource := fresh.source
			if n.source && !fresh.source {
				fresh.toggleMode()
			}
			n.source = fresh.source
			if requiresSource && a.current.Peek() == n && a.splitMode.Peek() {
				a.splitWasSource = true
			}
			fresh.doc.SetSelection(anchor, caret)
			n.doc, n.prefix, n.original, n.revision = fresh.doc, fresh.prefix, fresh.original, fresh.revision
			n.observed = n.doc.Version()
			n.plain = n.doc.Text().PlainText()
			if a.current.Peek() == n {
				a.epoch.Update(func(v int) int { return v + 1 })
				a.previewEpoch.Update(func(v int) int { return v + 1 })
				message = "已自动载入外部修改 · 未改写磁盘"
				if requiresSource {
					message += " · 新内容使用安全源码模式"
				}
			}
		}
		if warning != "" {
			warnings[n] = warning
			if a.current.Peek() == n && a.auto.warnings[n] != warning {
				message = warning
			}
		}
	}
	a.auto.warnings = warnings
	if message != "" {
		a.status.Set(message)
	} else if reconnected {
		a.status.Set("笔记库已重新连接 · 自动刷新已恢复")
	} else if changed && a.current.Peek() == nil {
		a.status.Set("笔记库已自动刷新")
	}
	return true
}
