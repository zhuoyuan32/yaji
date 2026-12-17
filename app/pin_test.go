package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The pin lives in the file's extended attribute under the original's key, as
// the Swift app stores it, and the list puts pinned notes first.
func TestPinUsesExtendedAttributeAndSortsFirst(t *testing.T) {
	if _, ok := os.LookupEnv("YAJI_NO_XATTR"); ok {
		t.Skip("filesystem without extended attributes")
	}
	a, tt := newUITest(t)
	n := a.current.Peek()
	abs, err := a.lib.path(n.path)
	if err != nil {
		t.Fatal(err)
	}
	body := read(t, a.lib, n.path).Body

	a.togglePin()
	settleIO(t, a, tt)
	if !readPin(abs) {
		t.Fatal("pin attribute not written")
	}
	if got := read(t, a.lib, n.path).Body; got != body {
		t.Fatalf("pin changed the note body: %q", got)
	}
	notes := a.notes.Peek()
	if len(notes) < 2 || notes[0].Path != n.path || !notes[0].Pinned {
		t.Fatalf("pinned note is not first: %+v", notes)
	}
	if label := a.pinLabel(); label != "取消固定笔记" {
		t.Fatalf("menu label = %q", label)
	}

	a.togglePin()
	settleIO(t, a, tt)
	if readPin(abs) {
		t.Fatal("pin attribute not cleared")
	}
	if label := a.pinLabel(); label != "固定笔记" {
		t.Fatalf("menu label after unpin = %q", label)
	}

	// A note carrying the legacy key reads as pinned, as the original does.
	other := filepath.Join(a.lib.root, "工作", "乙.md")
	if err := setxattr(other, legacyPinKey, []byte{1}); err != nil {
		t.Skipf("cannot write extended attributes: %v", err)
	}
	if !readPin(other) {
		t.Fatal("legacy pin key ignored")
	}
}

// Pinning must survive the metadata cache: the attribute changes neither size
// nor mtime, so a cached scan would report the old flag.
func TestPinSurvivesAutoRefreshCache(t *testing.T) {
	a, tt := newUITest(t)
	a.auto.enabled = false
	n := a.current.Peek()
	a.togglePin()
	settleIO(t, a, tt)
	for _, e := range a.notes.Peek() {
		if e.Path == n.path && !e.Pinned {
			t.Fatalf("pin lost after the scan: %+v", a.notes.Peek())
		}
	}
	if a.auto.cache != nil {
		t.Fatal("pin left the metadata cache in place")
	}
}

// The watcher rebuilds entries from metadata; it must carry the pin and keep
// pinned notes first, or the 1.2s poll would undo a pin.
func TestWatchedEntriesKeepPinsFirst(t *testing.T) {
	a, tt := newUITest(t)
	a.togglePin()
	settleIO(t, a, tt)
	w, err := a.lib.pollLibrary(nil)
	if err != nil {
		t.Fatal(err)
	}
	entries := w.entries()
	pinnedFirst := true
	seenUnpinned := false
	carried := false
	for _, e := range entries {
		if e.Pinned {
			carried = true
			if seenUnpinned {
				pinnedFirst = false
			}
		} else {
			seenUnpinned = true
		}
	}
	if !carried || !pinnedFirst {
		t.Fatalf("watcher entries lost the pin order: %+v", entries)
	}
}
