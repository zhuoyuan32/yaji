package main

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// A fence may name the lines a presenter walks through, as Reveal's
// ```swift [1|2-4|5]``` does. The reading view shows those lines on a soft
// band; stepping through the groups with the slides is not done yet.

// revealLineGroups reads the groups a fence's info string names, as Reveal's
// ```swift [1|2-4|5]``` does: one group per step, its lines and ranges apart by
// "|", lines within a group by ",". It returns nil when the fence names none.
func revealLineGroups(info string) [][]int {
	open := strings.IndexByte(info, '[')
	closeAt := strings.IndexByte(info, ']')
	if open < 0 || closeAt < open {
		return nil
	}
	spec := info[open+1 : closeAt]
	if strings.TrimSpace(spec) == "" {
		return nil
	}
	var groups [][]int
	for _, group := range strings.Split(spec, "|") {
		var lines []int
		seen := map[int]bool{}
		add := func(n int) {
			if n > 0 && !seen[n] {
				seen[n] = true
				lines = append(lines, n)
			}
		}
		for _, part := range strings.Split(group, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if from, to, ok := strings.Cut(part, "-"); ok {
				start, errA := strconv.Atoi(strings.TrimSpace(from))
				end, errB := strconv.Atoi(strings.TrimSpace(to))
				if errA != nil || errB != nil || end < start {
					continue
				}
				for n := start; n <= end && n-start < 400; n++ {
					add(n)
				}
				continue
			}
			if n, err := strconv.Atoi(part); err == nil {
				add(n)
			}
		}
		groups = append(groups, lines)
	}
	if len(groups) == 0 {
		return nil
	}
	return groups
}

// revealLineSpec reads the line numbers a fence's info string names, all the
// groups together: what the reading view shows on its soft band.
func revealLineSpec(info string) []int {
	var lines []int
	seen := map[int]bool{}
	for _, group := range revealLineGroups(info) {
		for _, n := range group {
			if !seen[n] {
				seen[n] = true
				lines = append(lines, n)
			}
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return lines
}

// codeBlock draws a fence: its language, a copy button, and every line with the
// colours its tokens have — the same table the reading view and the deck use —
// on a soft band where the fence names the lines of a step.
func (a *notebookApp) codeBlock(b *markdown.CodeBlockView) {
	marked := map[int]bool{}
	for _, n := range revealLineSpec(b.Info) {
		marked[n] = true
	}
	code := strings.TrimSuffix(b.Code(), "\n")
	rows := strings.Split(code, "\n")
	// The colours GitHub gives code are drawn for a light page: a dark editor
	// takes the dark ones, so a keyword is not near-black on near-black.
	spans := codeSpansOf(rows, b.Language, a.pageIsDark())
	face := codeFaceOf(a.workspace.prefs.Peek())
	ui.Column().Style(s.Background(settingsFillColor), s.BorderWidth(1), s.BorderColor(lineColor),
		s.Radius(8), s.Overflow(s.Clip)).Role(ui.RoleGroup).Label("代码块").Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Padding(6, 12, 0, 12), s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(b.Language).Style(s.FontSize(11), s.TextColor(settingsNoteColor))
			b.CopyButton()
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0, 8, 0)).Children(func() {
			for i := range rows {
				background := s.Transparent
				if marked[i+1] {
					background = s.RGBA(40, 120, 90, 0.12)
				}
				line := spans[i]
				ui.Row().Style(s.Width(s.Fill), s.Background(background), s.Padding(1, 12)).Children(func() {
					if len(line) == 0 {
						// An empty line still takes the row's height.
						ui.Text("").Style(s.Font(face), s.FontSize(12.5), s.NoWrap(true))
						return
					}
					for _, span := range line {
						colour := bodyInk
						if span.ink.IsSet() {
							colour = span.ink
						}
						ui.Text(nbsp(span.text)).Style(s.Font(face), s.FontSize(12.5), s.TextColor(colour), s.NoWrap(true))
					}
				})
			}
		})
	})
}

// codeFaceOf is the face code blocks use: the one the settings name, or the
// system's monospaced face.
func codeFaceOf(p preferences) string {
	if p.CodeFont != "" && p.CodeFont != "跟随正文" {
		return p.CodeFont
	}
	return ""
}
