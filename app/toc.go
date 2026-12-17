package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The original's table of contents (⌘5): the headings of the note you are in,
// indented by level, that take you to them. The original draws it inside the
// preview's web view; this version shows the same list as a panel over the
// editor's left edge, which works in both editing modes.

// tocEntry is one heading: its level, its text, and where it starts in the note.
type tocEntry struct {
	Level  int
	Title  string
	Offset int // runes into the body
}

// tocEntries reads the ATX headings of a Markdown body, skipping fenced code so
// a `# comment` inside a block is not a heading.
func tocEntries(body string) []tocEntry {
	entries := []tocEntry{}
	offset := 0
	fence := ""
	for _, line := range strings.SplitAfter(body, "\n") {
		text := strings.TrimRight(line, "\r\n")
		trimmed := strings.TrimSpace(text)
		switch {
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			marker := trimmed[:3]
			if fence == "" {
				fence = marker
			} else if fence == marker {
				fence = ""
			}
		case fence == "":
			if level, title := headingOf(trimmed); level > 0 {
				entries = append(entries, tocEntry{Level: level, Title: title, Offset: offset + leadingSpaces(text)})
			}
		}
		offset += len([]rune(line))
	}
	if len(entries) == 0 {
		return nil
	}
	return entries
}

// headingOf splits "# Title" into its level and title.
func headingOf(line string) (int, string) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(line) || line[level] != ' ' {
		return 0, ""
	}
	title := strings.TrimSpace(strings.TrimRight(line[level:], "#"))
	if title == "" {
		return 0, ""
	}
	return level, title
}

func leadingSpaces(line string) int {
	n := 0
	for _, r := range line {
		if r != ' ' && r != '\t' {
			break
		}
		n++
	}
	return n
}

// tocTitle is the heading the caret sits under, for the panel's header.
func tocTitle(entries []tocEntry, caret int) string {
	title := ""
	for _, entry := range entries {
		if entry.Offset <= caret {
			title = entry.Title
		}
	}
	return title
}

// toggleTOC shows or hides the table of contents.
func (a *notebookApp) toggleTOC() {
	if a.current.Peek() == nil {
		a.status.Set("先打开一篇笔记")
		return
	}
	a.tocOpen.Set(!a.tocOpen.Peek())
}

// jumpToHeading puts the caret at a heading, which scrolls the editor to it.
func (a *notebookApp) jumpToHeading(offset int) {
	n := a.current.Peek()
	if n == nil {
		return
	}
	if limit := n.doc.Text().Len(); offset > limit {
		offset = limit
	}
	n.doc.SetSelection(offset, offset)
	if n.edLive {
		n.ed.Focus()
	}
	a.epoch.Update(func(v int) int { return v + 1 })
}

// tocPanel is the list of headings over the editor's left edge.
func (a *notebookApp) tocPanel(n *editorSession) {
	ui.Column().Label("大纲面板").Style(
		s.Position(s.Absolute), s.Top(8), s.Left(8), s.Width(210), s.MaxHeight(420),
		s.Padding(8), s.Gap(2), s.Radius(10), s.ZIndex(9),
		s.Background(white), s.BorderWidth(1), s.BorderColor(lineColor),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.12)}),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Padding(0, 2)).Children(func() {
			ui.Text("大纲").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(ink))
			ui.Text(func() string {
				entries := tocEntries(n.body())
				caret, _ := n.doc.Selection()
				return tocTitle(entries, caret)
			}()).Style(s.FontSize(11), s.TextColor(settingsNoteColor), s.Grow(1), s.MaxLines(1))
			settingsPill("关闭", func() { a.tocOpen.Set(false) })
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(settingsRuleColor), s.NoShrink(true))
		ui.ScrollView().Label("大纲条目").Style(s.Width(s.Fill), s.MaxHeight(360), s.Gap(1)).Children(func() {
			ui.Dynamic(func() {
				entries := tocEntries(n.body())
				if len(entries) == 0 {
					ui.Text("这篇笔记没有标题").Style(s.FontSize(11), s.TextColor(settingsNoteColor), s.Padding(4, 2))
					return
				}
				for _, entry := range entries {
					offset := entry.Offset
					ui.ButtonBase().Label("大纲："+entry.Title).OnClick(func() { a.jumpToHeading(offset) }).Style(
						quietButton, s.Width(s.Fill), s.MinHeight(24), s.Padding(3, 6+float32((entry.Level-1)*10)),
						s.Align(s.Start),
					).Children(func() {
						// A button centres what it holds; the list must start
						// at the left edge, indented by level.
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.Start)).Children(func() {
							ui.Text(entry.Title).Style(
								s.FontSize(func() float64 {
									if entry.Level <= 2 {
										return 12.5
									}
									return 11.5
								}()),
								s.TextColor(func() s.Color {
									if entry.Level <= 2 {
										return ink
									}
									return settingsNoteColor
								}()),
								s.MaxLines(1),
							)
						})
					})
				}
			})
		})
	})
}
