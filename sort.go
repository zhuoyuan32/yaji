package main

import (
	"fmt"
	"sort"
	"strings"
)

// The original's SortBy (Types.swift) and its menu titles (Main.storyboard's
// Sort by: Modification date, Creation date, Title). Sorting by modification
// date is also what .none does there (Storage.sortQuery).
const (
	sortCreation = "创建时间"
	sortModified = "修改时间"
	sortTitle    = "标题"
)

// sortKeys are the three the menu offers, in the storyboard's order.
var sortKeys = []string{sortModified, sortCreation, sortTitle}

// normalizeSortKey keeps a stored or chosen key among the three the menu shows;
// anything else is the original's default, 创建时间.
func normalizeSortKey(key string) string {
	for _, k := range sortKeys {
		if k == key {
			return k
		}
	}
	return sortCreation
}

// entryBefore orders two notes the way 视图 ▸ 排序方式 asks: by creation time,
// modification time or title, ascending or descending (the original's
// sortDirection true being descending). Pinned notes are handled by the caller.
func entryBefore(x, y entry, by string, descending bool) bool {
	var less, greater bool
	switch normalizeSortKey(by) {
	case sortTitle:
		left, right := strings.ToLower(x.Title), strings.ToLower(y.Title)
		less, greater = left < right, left > right
	case sortModified:
		less, greater = x.Modified.Before(y.Modified), x.Modified.After(y.Modified)
	default:
		less, greater = x.Created.Before(y.Created), x.Created.After(y.Created)
	}
	if descending {
		less, greater = greater, less
	}
	if less != greater {
		return less
	}
	// Equal keys keep the scan's path order, so the list never shuffles.
	return x.Path < y.Path
}

// sortOrder reports the order the list is read in, under the library's lock.
func (l *library) sortOrder() (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sortBy, l.sortDescending
}

// setSort remembers the order the list is read in; the next scan uses it.
func (l *library) setSort(by string, descending bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sortBy, l.sortDescending = normalizeSortKey(by), descending
}

// setSort applies 视图 ▸ 排序方式: it saves the choice, re-reads the list and
// leaves the open note open, as the original's setSort does.
func (a *notebookApp) setSort(by string, descending bool) {
	by = normalizeSortKey(by)
	p := a.workspace.prefs.Peek()
	if p.SortBy == by && p.SortDescending == descending {
		return
	}
	p.SortBy, p.SortDescending = by, descending
	if err := savePreferences(a.workspace.prefsPath, p); err != nil {
		a.report(err)
		return
	}
	a.workspace.prefs.Set(p)
	a.lib.setSort(by, descending)
	a.resortQuietly()
}

// toggleSortDirection flips 升序 / 降序, keeping the key.
func (a *notebookApp) toggleSortDirection(descending bool) {
	a.setSort(a.workspace.prefs.Peek().SortBy, descending)
}

// sortedNotes is the list in 视图 ▸ 排序方式's order, whatever order the last
// scan or refresh handed over: the list, the sidebar's inline notes and the
// card wall all paint from it, so they can never disagree.
func (a *notebookApp) sortedNotes() []entry {
	notes := a.notes.Get()
	by, descending := sortCreation, true
	if a.lib != nil {
		by, descending = a.lib.sortOrder()
	}
	// The list is read on every frame, and the library hands it a new slice
	// whenever anything changed — a reload, an edit, a pin. The slice's own
	// identity is the cache's key, so a body that changed on disk is never
	// served stale; a library of thousands is not sorted per frame.
	if a.sortedCache != nil && a.sortedSort == by+boolWord(descending) && sameEntries(a.sortedSrc, notes) {
		return a.sortedCache
	}
	out := make([]entry, len(notes))
	copy(out, notes)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		return entryBefore(out[i], out[j], by, descending)
	})
	a.sortedSort, a.sortedSrc, a.sortedCache = by+boolWord(descending), notes, out
	return out
}

// boolWord names a direction, for the sort cache's key.
func boolWord(b bool) string {
	if b {
		return " desc"
	}
	return " asc"
}

// sameEntries reports whether two lists are the same slice: its first entry and
// its length, which a replaced list changes.
func sameEntries(a, b []entry) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	return &a[0] == &b[0]
}

// resortQuietly re-reads the list after a sort change: same notes, new order,
// no message, since the menu's check mark is the feedback.
func (a *notebookApp) resortQuietly() {
	lib := a.lib
	a.runIO(func() (func(), error) {
		notes, folders, err := lib.scan()
		return func() {
			a.auto.cache = nil
			a.notes.Set(notes)
			a.folders.Set(folders)
			a.epoch.Update(func(v int) int { return v + 1 })
		}, err
	})
}

// sortDescription names the order for the menu's tool tip and tests:
// 创建时间（降序）.
func sortDescription(by string, descending bool) string {
	order := "升序"
	if descending {
		order = "降序"
	}
	return fmt.Sprintf("%s（%s）", normalizeSortKey(by), order)
}
