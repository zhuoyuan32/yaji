package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/richtext"
)

// sourceColor paints a source-mode document's Markdown, the way the original's
// editor does (NotesTextProcessor and MarkdownRuleHighlighter): a heading in
// the title purple with its `#` in the quiet grey, emphasis in purple, bold,
// strikethrough and code within a line in gold, links and pictures in teal, a
// list's marker and a quotation's `>` in the grey. It changes the colours of
// runs alone — Document.Recolor is not a step of undo and leaves the text as
// it was — so the note is still written back byte for byte.
func sourceColor(doc *richtext.Document) {
	if doc == nil {
		return
	}
	doc.Recolor(sourceRanges(doc.Text().PlainText()))
}

// sourceText returns raw as the source view shows it: its Markdown coloured
// as sourceColor gives it. It is for a read-only preview — the history, the
// drafts — where the text is drawn once and there is no document to colour
// after the fact (a document's own colouring wakes what follows it, which a
// preview being drawn may not).
func sourceText(raw string) richtext.Text {
	if raw == "" {
		return richtext.NewText(raw)
	}
	rs := []rune(raw)
	ink := make([]s.Color, len(rs))
	for _, r := range sourceRanges(raw) {
		for i := max(0, r.Start); i < min(r.End, len(rs)); i++ {
			ink[i] = r.Color
		}
	}
	var runs []richtext.Run
	start := 0
	for i := 1; i <= len(rs); i++ {
		if i == len(rs) || ink[i] != ink[start] {
			runs = append(runs, richtext.Run{Text: string(rs[start:i]), Attributes: richtext.Attributes{Color: ink[start]}})
			start = i
		}
	}
	return richtext.TextOf(richtext.Paragraph{Runs: runs})
}

// sourceRanges returns the colours sourceColor gives the Markdown of text.
// Offsets are in runes, as the editor counts them, and a later range wins over
// an earlier one where they overlap.
func sourceRanges(text string) []richtext.ColorRange {
	rs := []rune(text)
	var out []richtext.ColorRange
	color := func(a, z int, c s.Color) {
		if z > a {
			out = append(out, richtext.ColorRange{Start: a, End: z, Color: c})
		}
	}
	fence := "" // the runes that opened the block of code being read
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && rs[j] != '\n' {
			j++
		}
		line := string(rs[i:j])
		trimmed := strings.TrimLeft(line, " \t")
		k := i + len([]rune(line)) - len([]rune(trimmed))
		switch {
		case fence != "":
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
				color(k, j, markerInk)
				fence = ""
			}
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			fence = trimmed[:3]
			color(k, j, markerInk)
		default:
			sourceLine(rs, k, j, color)
		}
		i = j + 1
	}
	return out
}

// sourceLine colours one line of Markdown outside a block of code: what opens
// it (a heading's `#`, a quotation's `>`, a list's marker) and then the
// emphasis, code and links within it.
func sourceLine(rs []rune, k, z int, color func(a, z int, c s.Color)) {
	if k >= z {
		return
	}
	line := string(rs[k:z])
	switch {
	case sourceRule(line):
		// A rule, or the underline of a setext heading.
		color(k, z, markerInk)
		return
	case line[0] == '#':
		n := 0
		for n < len(line) && line[n] == '#' && n < 6 {
			n++
		}
		if n == len(line) || line[n] == ' ' || line[n] == '\t' {
			end := k + n
			if end < z && (rs[end] == ' ' || rs[end] == '\t') {
				end++
			}
			color(k, end, markerInk)
			color(end, z, titleInk)
			sourceInline(rs, end, z, color)
			return
		}
	case line[0] == '>':
		end := k
		for end < z && (rs[end] == '>' || rs[end] == ' ' || rs[end] == '\t') {
			end++
		}
		color(k, end, markerInk)
		sourceInline(rs, end, z, color)
		return
	}
	if end, ok := sourceListMarker(rs, k, z); ok {
		color(k, end, markerInk)
		sourceInline(rs, end, z, color)
		return
	}
	sourceInline(rs, k, z, color)
}

// sourceRule reports whether a line is a rule of Markdown's three characters, or
// the underline of a setext heading, which is a rule of `=` or `-`.
func sourceRule(line string) bool {
	var c rune
	n := 0
	for _, r := range line {
		if r == ' ' || r == '\t' {
			continue
		}
		if r != '-' && r != '*' && r != '_' && r != '=' {
			return false
		}
		if c == 0 {
			c = r
		} else if r != c {
			return false
		}
		n++
	}
	return n >= 3 || (c == '=' && n >= 2)
}

// sourceListMarker returns where the marker of a list item ends: its bullet
// (`-`, `*`, `+`) or its number (`1.`, `1)`), the space after it and, for a
// task, its `[ ]` box.
func sourceListMarker(rs []rune, k, z int) (int, bool) {
	i := k
	switch {
	case i < z && (rs[i] == '-' || rs[i] == '*' || rs[i] == '+'):
		i++
	case i < z && rs[i] >= '0' && rs[i] <= '9':
		for i < z && rs[i] >= '0' && rs[i] <= '9' {
			i++
		}
		if i >= z || (rs[i] != '.' && rs[i] != ')') {
			return 0, false
		}
		i++
	default:
		return 0, false
	}
	if i >= z || (rs[i] != ' ' && rs[i] != '\t') {
		return 0, false
	}
	for i < z && (rs[i] == ' ' || rs[i] == '\t') {
		i++
	}
	// A task's box: `[ ]`, `[x]` or `[X]`, as the reading view shows a check.
	if i+2 < z && rs[i] == '[' && rs[i+2] == ']' && (rs[i+1] == ' ' || rs[i+1] == 'x' || rs[i+1] == 'X') {
		i += 3
		for i < z && (rs[i] == ' ' || rs[i] == '\t') {
			i++
		}
	}
	return i, true
}

// sourceInline colours the Markdown within one line: emphasis, code within
// backticks, `==highlight==`, links and pictures, and bare URLs.
func sourceInline(rs []rune, a, z int, color func(a, z int, c s.Color)) {
	for i := a; i < z; {
		c := rs[i]
		switch {
		case c == '\\' && i+1 < z:
			i += 2
		case c == '`':
			j := indexRune(rs, i+1, z, '`')
			if j < 0 {
				i++
				continue
			}
			color(i, i+1, markerInk)
			color(i+1, j, goldInk)
			color(j, j+1, markerInk)
			i = j + 1
		case c == '=' && i+1 < z && rs[i+1] == '=':
			j := indexPair(rs, i+2, z, '=')
			if j < 0 {
				i++
				continue
			}
			color(i, i+2, markerInk)
			color(j, j+2, markerInk)
			sourceInline(rs, i+2, j, color)
			i = j + 2
		case c == '[' || (c == '!' && i+1 < z && rs[i+1] == '['):
			start := i
			open := i
			if c == '!' {
				open = i + 1
			}
			close := indexRune(rs, open+1, z, ']')
			if close < 0 || close+1 >= z || rs[close+1] != '(' {
				i++
				continue
			}
			end := indexRune(rs, close+2, z, ')')
			if end < 0 {
				i++
				continue
			}
			color(start, end+1, linkInk)
			i = end + 1
		case c == '*' || c == '_' || c == '~':
			if c == '_' && i > a && isWordRune(rs[i-1]) {
				i++
				continue
			}
			n := 1
			if i+1 < z && rs[i+1] == c {
				n = 2
			}
			if c == '~' && n == 1 {
				i++
				continue
			}
			j := closingDelimiter(rs, i+n, z, c, n)
			if j < 0 {
				i += n
				continue
			}
			ink := titleInk // emphasis
			if n == 2 {
				ink = goldInk // bold, or a strikethrough
			}
			color(i, i+n, markerInk)
			color(i+n, j, ink)
			color(j, j+n, markerInk)
			sourceInline(rs, i+n, j, color)
			i = j + n
		case c == 'h' && (hasPrefixRunes(rs[i:z], "http://") || hasPrefixRunes(rs[i:z], "https://")) || c == 'w' && hasPrefixRunes(rs[i:z], "www."):
			j := i
			for j < z && rs[j] != ' ' && rs[j] != '\t' && rs[j] != '>' && rs[j] != ')' && rs[j] != ']' {
				j++
			}
			color(i, j, linkInk)
			i = j
		default:
			i++
		}
	}
}

// indexRune returns the index of r in rs[a:z], or -1.
func indexRune(rs []rune, a, z int, r rune) int {
	for i := a; i < z; i++ {
		if rs[i] == r {
			return i
		}
	}
	return -1
}

// indexPair returns the index of the first rr in rs[a:z], or -1.
func indexPair(rs []rune, a, z int, r rune) int {
	for i := a; i+1 < z; i++ {
		if rs[i] == r && rs[i+1] == r {
			return i
		}
	}
	return -1
}

// closingDelimiter returns where a run of n of c ends the one opened before a:
// the first such run in rs[a:z], or -1.
func closingDelimiter(rs []rune, a, z int, c rune, n int) int {
	for i := a; i+n <= z; i++ {
		if rs[i] != c {
			continue
		}
		if n == 2 {
			if i+1 < z && rs[i+1] == c && i > a {
				return i
			}
			continue
		}
		if i > a && (i+1 >= z || rs[i+1] != c) {
			return i
		}
	}
	return -1
}

// hasPrefixRunes reports whether rs starts with s.
func hasPrefixRunes(rs []rune, s string) bool {
	if len(rs) < len(s) {
		return false
	}
	for i, r := range []rune(s) {
		if rs[i] != r {
			return false
		}
	}
	return true
}

// isWordRune reports whether r can be part of a word, which an underscore
// within one (as in snake_case) is no emphasis.
func isWordRune(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f
}
