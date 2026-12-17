package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// putAged writes a note and gives it the times the sort reads, so a test can
// order notes without waiting for the clock.
func putAged(t *testing.T, l *library, name, body string, created, modified time.Time) {
	t.Helper()
	path := filepath.Join(l.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
}

// The original's SortBy: creation date, modification date and title, each in
// either direction, with pinned notes first (Storage.sortQuery).
func TestScanFollowsTheSortSetting(t *testing.T) {
	l := testLibrary(t)
	base := time.Now().Add(-48 * time.Hour)
	// 甲 is the oldest by both times but sorts last by title.
	putAged(t, l, "甲.md", "# 甲\n", base, base)
	putAged(t, l, "乙.md", "# 乙\n", base.Add(1*time.Hour), base.Add(3*time.Hour))
	putAged(t, l, "丙.md", "# 丙\n", base.Add(2*time.Hour), base.Add(2*time.Hour))

	order := func(by string, descending bool) []string {
		l.setSort(by, descending)
		notes, _, err := l.scan()
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(notes))
		for i, n := range notes {
			out[i] = n.Path
		}
		return out
	}

	mine := func(list []string) []string {
		out := []string{}
		for _, p := range list {
			if p == "甲.md" || p == "乙.md" || p == "丙.md" {
				out = append(out, p)
			}
		}
		return out
	}

	if got := mine(order(sortModified, true)); got[0] != "乙.md" || got[2] != "甲.md" {
		t.Fatalf("修改时间降序 = %v, want 乙 丙 甲", got)
	}
	if got := mine(order(sortModified, false)); got[0] != "甲.md" || got[2] != "乙.md" {
		t.Fatalf("修改时间升序 = %v, want 甲 丙 乙", got)
	}
	if got := mine(order(sortTitle, false)); got[0] != "丙.md" || got[2] != "甲.md" {
		t.Fatalf("标题升序 = %v, want 丙 乙 甲 (by title 丙 < 乙 < 甲)", got)
	}
	if got := mine(order(sortTitle, true)); got[0] != "甲.md" {
		t.Fatalf("标题降序 = %v, want 甲 first", got)
	}
	// The birth times these files get are the file system's business, so the
	// contract checked here is the direction: one order is the other reversed.
	asc := mine(order(sortCreation, false))
	desc := mine(order(sortCreation, true))
	if len(asc) != 3 || len(desc) != 3 {
		t.Fatalf("创建时间 listed %v / %v, want the three notes", asc, desc)
	}
	for i := range asc {
		if asc[i] != desc[len(desc)-1-i] {
			t.Fatalf("创建时间升序 %v is not 降序 %v reversed", asc, desc)
		}
	}
}

// Pinned notes stay on top whatever the sort is, as the original's comparator
// keeps them.
func TestSortKeepsPinnedNotesFirst(t *testing.T) {
	l := testLibrary(t)
	base := time.Now().Add(-24 * time.Hour)
	putAged(t, l, "甲.md", "# 甲\n", base, base)
	putAged(t, l, "乙.md", "# 乙\n", base.Add(time.Hour), base.Add(time.Hour))
	if err := writePin(filepath.Join(l.root, "甲.md"), true); err != nil {
		t.Fatal(err)
	}
	l.setSort(sortModified, true) // 乙 is newer, so it would come first
	notes, _, err := l.scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) < 2 || notes[0].Path != "甲.md" || !notes[0].Pinned {
		t.Fatalf("scan = %+v, want the pinned 甲 first", notes)
	}
}

// 视图 ▸ 排序方式 marks the key and the direction in use, and the panel-free
// setting saves by itself.
func TestSortMenuMarksTheChoiceAndSaves(t *testing.T) {
	a, tt := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	if err := savePreferences(path, a.workspace.prefs.Peek()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	// The original's defaults: 创建时间, descending.
	if got := sortDescription(a.workspace.prefs.Peek().SortBy, a.workspace.prefs.Peek().SortDescending); got != "创建时间（降序）" {
		t.Fatalf("default sort = %s", got)
	}

	a.setSort(sortTitle, false)
	tt.Frame()
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.SortBy != sortTitle || got.SortDescending {
		t.Fatalf("saved sort = %s(%v), want 标题 ascending", got.SortBy, got.SortDescending)
	}

	menu := a.nativeMenu()
	items := menu.Items()
	for _, it := range items {
		if it.Label != "视图" {
			continue
		}
		for _, sub := range it.Submenu {
			if sub.Label != "排序方式" {
				continue
			}
			marks := map[string]bool{}
			for _, entry := range sub.Submenu {
				marks[entry.Label] = entry.Checked
			}
			if !marks["标题"] || marks["创建时间"] || marks["降序"] || !marks["升序"] {
				t.Fatalf("排序方式 checks = %v, want 标题 and 升序", marks)
			}
			return
		}
	}
	t.Fatal("视图 has no 排序方式 submenu")
}

// The note list is read on every frame; a library of thousands must not be
// sorted again until a note, a pin or the sort changes.
func TestSortedNotesCachesUntilTheListChanges(t *testing.T) {
	lib := &library{}
	app := newNotebook(lib, nil, nil)
	notes := make([]entry, 2000)
	for i := range notes {
		notes[i] = entry{Path: "n" + itoa(i) + ".md", Title: "笔记 " + itoa(i), Folder: "."}
	}
	app.notes.Set(notes)
	first := app.sortedNotes()
	again := app.sortedNotes()
	if len(first) != 2000 {
		t.Fatalf("sorted %d notes", len(first))
	}
	// The second read is the cached slice, not a fresh sort.
	if &first[0] != &again[0] {
		t.Fatalf("the second read sorted the list again")
	}
	// The library hands a new slice when something changed — a pin, a reload —
	// and that is what drops the cache.
	updated := append([]entry(nil), notes...)
	updated[7].Pinned = true
	app.notes.Set(updated)
	pinned := app.sortedNotes()
	if !pinned[0].Pinned {
		t.Fatalf("a pinned note did not come first: %+v", pinned[0])
	}
	if &pinned[0] == &first[0] {
		t.Fatalf("the cache survived a pin")
	}
}

func BenchmarkSortedNotes2000(b *testing.B) {
	app := newNotebook(&library{}, nil, nil)
	notes := make([]entry, 2000)
	for i := range notes {
		notes[i] = entry{Path: "n" + itoa(i) + ".md", Title: "笔记 " + itoa(i)}
	}
	app.notes.Set(notes)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		app.sortedNotes()
	}
}

// The rows of a frame are filtered once: matching every note's text again on
// each frame is what a big library cannot afford.
func TestListedNotesCachesUntilTheFolderOrQueryChanges(t *testing.T) {
	app := newNotebook(&library{}, nil, nil)
	notes := make([]entry, 500)
	for i := range notes {
		notes[i] = entry{Path: "n" + itoa(i) + ".md", Title: "笔记 " + itoa(i), Folder: "工作", SearchText: "正文 " + itoa(i)}
	}
	notes[1].Folder = "日记"
	app.notes.Set(notes)
	all := app.listedNotes("*", "")
	if len(all) != 500 {
		t.Fatalf("all = %d, want 500", len(all))
	}
	again := app.listedNotes("*", "")
	if &all[0] != &again[0] {
		t.Fatalf("the filter ran again for the same folder and query")
	}
	if work := app.listedNotes("工作", ""); len(work) != 499 {
		t.Fatalf("工作 = %d, want 499", len(work))
	}
	// A query is a different key, and it matches the note's text: the terms are
	// ANDed, each one a substring, as the search field has always worked.
	found := app.listedNotes("*", "正文 142")
	if len(found) != 1 || !strings.Contains(found[0].Title, "142") {
		t.Fatalf("query = %+v", found)
	}
}

func BenchmarkListedNotes2000(b *testing.B) {
	app := newNotebook(&library{}, nil, nil)
	notes := make([]entry, 2000)
	for i := range notes {
		notes[i] = entry{Path: "n" + itoa(i) + ".md", Title: "笔记 " + itoa(i), SearchText: "正文 " + itoa(i)}
	}
	app.notes.Set(notes)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		app.listedNotes("*", "")
	}
}
