package main

import "testing"

// The table of contents reads the note's headings, ignoring the ones inside
// fenced code and the hashes of a title that is not a heading.
func TestTOCEntriesReadMarkdownHeadings(t *testing.T) {
	body := "# 一\n\n## 二\n\n文字\n\n### 三 ##\n\n```sh\n# not a heading\n```\n\n#没空格\n"
	entries := tocEntries(body)
	want := []struct {
		level int
		title string
	}{
		{1, "一"}, {2, "二"}, {3, "三"},
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v", entries)
	}
	for i, entry := range entries {
		if entry.Level != want[i].level || entry.Title != want[i].title {
			t.Fatalf("entry %d = %+v, want %+v", i, entry, want[i])
		}
	}
	// The offsets point at the headings themselves.
	for _, entry := range entries {
		text := []rune(body)
		if entry.Offset >= len(text) || text[entry.Offset] != '#' {
			t.Fatalf("%q is not at its heading: offset %d", entry.Title, entry.Offset)
		}
	}
	if tocEntries("没有标题\n只有正文\n") != nil {
		t.Fatal("a note without headings should have no entries")
	}
}

// ⌘5 opens the panel, its rows jump the caret, and the title follows it.
func TestTOCPanelJumpsToHeadings(t *testing.T) {
	a, tt := newUITest(t)
	body := "# 一\n\n正文\n\n## 二\n\n更多\n"
	n := newSession("测试.md", snapshot{body, digest([]byte(body))})
	a.sessions[n.path] = n
	a.current.Set(n)
	tt.Frame()

	a.toggleTOC()
	tt.Frame()
	if !a.tocOpen.Peek() {
		t.Fatalf("the panel did not open: %q", a.status.Peek())
	}
	if _, ok := tt.Find("大纲：二"); !ok {
		t.Fatal("the second heading is missing from the panel")
	}

	entries := tocEntries(body)
	a.jumpToHeading(entries[1].Offset)
	anchor, caret := n.doc.Selection()
	if anchor != entries[1].Offset || caret != entries[1].Offset {
		t.Fatalf("caret = %d/%d, want %d", anchor, caret, entries[1].Offset)
	}
	if got := tocTitle(entries, caret); got != "二" {
		t.Fatalf("title = %q, want 二", got)
	}
	a.toggleTOC()
	tt.Frame()
	if a.tocOpen.Peek() {
		t.Fatal("the panel stayed open")
	}
}

// The menu shows 大纲目录 with ⌘5, disabled when no note is open.
func TestTOCMenuEntry(t *testing.T) {
	a, _ := newUITest(t)
	item := findMenuItem(findMenuItem(a.nativeMenu().Items(), "视图").Submenu, "大纲目录")
	if item == nil || item.Accelerator != "CmdOrCtrl+5" {
		t.Fatalf("menu item = %+v", item)
	}
	if item.Disabled {
		t.Fatal("大纲目录 should be enabled with a note open")
	}
	a.current.Set(nil)
	item = findMenuItem(findMenuItem(a.nativeMenu().Items(), "视图").Submenu, "大纲目录")
	if !item.Disabled {
		t.Fatal("大纲目录 should be disabled without a note")
	}
}
