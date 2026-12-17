package main

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Every whitespace-separated term must occur in the path or complete UTF-8
// Markdown body. Indexing happens during scan, never on each input event.
// listedNotes is the notes the list shows: the sorted library cut to the folder
// and the search. Filtering means matching every note's text, so the answer is
// kept until the list, the folder or the query changes.
func (a *notebookApp) listedNotes(folder, query string) []entry {
	sorted := a.sortedNotes()
	key := folder + "\x00" + query
	if a.listedCache != nil && a.listedKey == key && sameEntries(a.listedSrc, sorted) {
		return a.listedCache
	}
	out := make([]entry, 0, len(sorted))
	for _, n := range sorted {
		if !inSearchFolder(n, folder, true) {
			continue
		}
		if !matchesNote(n, query) {
			continue
		}
		out = append(out, n)
	}
	a.listedSrc, a.listedKey, a.listedCache = sorted, key, out
	return out
}

func matchesNote(n entry, query string) bool {
	text := strings.ToLower(n.Path + "\n" + n.Title + "\n" + n.SearchText)
	for _, term := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, term) {
			return false
		}
	}
	return true
}

func inSearchFolder(n entry, folder string, recursive bool) bool {
	if folder == "*" {
		return true
	}
	if folder == "@trash" {
		return false
	}
	if n.Folder == folder {
		return true
	}
	return recursive && (folder == "" || strings.HasPrefix(n.Folder, folder+string(filepath.Separator)))
}

// Snippets are rune-bounded, including when Unicode lowercasing changes byte
// lengths. Keep ordinary card previews when the query only matches the path.
func searchPreview(n entry, query string) []string {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return n.Lines
	}
	body := []rune(n.SearchText)
	lower := strings.ToLower(n.SearchText)
	for _, term := range terms {
		at := strings.Index(lower, term)
		if at < 0 {
			continue
		}
		i, length := utf8.RuneCountInString(lower[:at]), utf8.RuneCountInString(term)
		start, end := max(0, i-8), min(len(body), i+length+96)
		snippet := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return ' '
			}
			return r
		}, string(body[start:end]))
		if start > 0 {
			snippet = "…" + snippet
		}
		if end < len(body) {
			snippet += "…"
		}
		runes := []rune(snippet)
		lines := []string{}
		for len(runes) > 0 {
			take := min(18, len(runes))
			lines = append(lines, string(runes[:take]))
			runes = runes[take:]
		}
		return lines
	}
	return n.Lines
}

func (a *notebookApp) refreshSavedMetadata(path, body string) {
	notes := append([]entry(nil), a.notes.Peek()...)
	for i := range notes {
		if notes[i].Path == path {
			notes[i].SearchText = body
			notes[i].Lines = previewLines(body, notes[i].Title)
			a.notes.Set(notes)
			return
		}
	}
}

func (a *notebookApp) submitSearch() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	a.resetReading()
	a.current.Set(nil)
	// Results show in the card wall, as the original's search panel lists them.
	a.galleryMode.Set(true)
}
