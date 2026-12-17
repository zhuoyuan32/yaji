package main

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// This is the Markdown the reading page is fed with. The rich text renderer
// (richtext.ParseMarkdown) draws the note itself and is a drawing model: a table
// and a fenced diagram have no HTML of their own there, and a formula becomes a
// placeholder image (see render_mount_test.go). The page needs a document model
// instead: real <table>, <pre><code class="language-…">, and formulas left as
// the $…$ and $$…$$ KaTeX reads.
//
// What it covers: headings, paragraphs, emphasis, inline code, links, images,
// block quotes, ordered and unordered lists with nesting, task lists, tables
// with alignment, fenced code with a language, rules, and footnotes kept as
// text. What it does not: alerts, footnotes as links, HTML blocks, and the
// original's PlantUML and mindmap fences, which stay code.

// The five GitHub alerts, with the original's class names, titles and icon
// paths (Business/Markdown.swift, githubAlertKinds).
type alertKind struct {
	class string
	title string
	icon  string
}

var alertKinds = map[string]alertKind{
	"NOTE": {"note", "Note",
		"M0 8a8 8 0 1 1 16 0A8 8 0 0 1 0 8Zm8-6.5a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13Z" +
			"M6.5 7.75A.75.75 0 0 1 7.25 7h1a.75.75 0 0 1 .75.75v2.75h.25a.75.75 0 0 1 0 1.5h-2a.75.75 0 0 1 0-1.5h.25v-2h-.25a.75.75 0 0 1-.75-.75Z" +
			"M8 6a1 1 0 1 1 0-2 1 1 0 0 1 0 2Z"},
	"TIP": {"tip", "Tip",
		"M8 1.5c-2.363 0-4 1.69-4 3.75 0 .984.424 1.625.984 2.304l.214.253c.223.264.47.556.673.848.284.411.537.896.621 1.49" +
			"a.75.75 0 0 1-1.484.211c-.04-.282-.163-.547-.37-.847a8.456 8.456 0 0 0-.542-.68c-.084-.1-.173-.205-.268-.32" +
			"C3.201 7.75 2.5 6.766 2.5 5.25 2.5 2.31 4.863 0 8 0s5.5 2.31 5.5 5.25c0 1.516-.701 2.5-1.328 3.259-.095.115-.184.22-.268.319" +
			"-.207.245-.383.453-.541.681-.208.3-.33.565-.37.847a.751.751 0 0 1-1.485-.212c.084-.593.337-1.078.621-1.489" +
			".203-.292.45-.584.673-.848.075-.088.147-.173.213-.253.561-.679.985-1.32.985-2.304 0-2.06-1.637-3.75-4-3.75Z" +
			"M5.75 12h4.5a.75.75 0 0 1 0 1.5h-4.5a.75.75 0 0 1 0-1.5ZM6 15.25a.75.75 0 0 1 .75-.75h2.5a.75.75 0 0 1 0 1.5h-2.5a.75.75 0 0 1-.75-.75Z"},
	"IMPORTANT": {"important", "Important",
		"M0 1.75C0 .784.784 0 1.75 0h12.5C15.216 0 16 .784 16 1.75v9.5A1.75 1.75 0 0 1 14.25 13H8.06l-2.573 2.573" +
			"A1.458 1.458 0 0 1 3 14.543V13H1.75A1.75 1.75 0 0 1 0 11.25Zm1.75-.25a.25.25 0 0 0-.25.25v9.5c0 .138.112.25.25.25h2" +
			"a.75.75 0 0 1 .75.75v2.19l2.72-2.72a.749.749 0 0 1 .53-.22h6.5a.25.25 0 0 0 .25-.25v-9.5a.25.25 0 0 0-.25-.25Z" +
			"m7 2.25v2.5a.75.75 0 0 1-1.5 0v-2.5a.75.75 0 0 1 1.5 0ZM9 9a1 1 0 1 1-2 0 1 1 0 0 1 2 0Z"},
	"WARNING": {"warning", "Warning",
		"M6.457 1.047c.659-1.234 2.427-1.234 3.086 0l6.082 11.378A1.75 1.75 0 0 1 14.082 15H1.918a1.75 1.75 0 0 1-1.543-2.575Z" +
			"m1.763.707a.25.25 0 0 0-.44 0L1.698 13.132a.25.25 0 0 0 .22.368h12.164a.25.25 0 0 0 .22-.368Z" +
			"m.53 3.996v2.5a.75.75 0 0 1-1.5 0v-2.5a.75.75 0 0 1 1.5 0ZM9 11a1 1 0 1 1-2 0 1 1 0 0 1 2 0Z"},
	"CAUTION": {"caution", "Caution",
		"M4.47.22A.749.749 0 0 1 5 0h6c.199 0 .389.079.53.22l4.25 4.25c.141.14.22.331.22.53v6a.749.749 0 0 1-.22.53" +
			"l-4.25 4.25A.749.749 0 0 1 11 16H5a.749.749 0 0 1-.53-.22L.22 11.53A.749.749 0 0 1 0 11V5c0-.199.079-.389.22-.53Z" +
			"m.84 1.28L1.5 5.31v5.38l3.81 3.81h5.38l3.81-3.81V5.31L10.69 1.5ZM8 4a.75.75 0 0 1 .75.75v3.5a.75.75 0 0 1-1.5 0v-3.5" +
			"A.75.75 0 0 1 8 4Zm0 8a1 1 0 1 1 0-2 1 1 0 0 1 0 2Z"},
}

var alertMarker = regexp.MustCompile(`^\[!([A-Za-z]+)\]\s*$`)

// markdownPage renders a note's Markdown as the reading page's HTML.
func markdownPage(raw string) string {
	_, body := splitFrontmatter(raw)
	// A comment is nothing a reader sees, and a deck's directives are comments:
	// the page drops them as an HTML page would.
	body = stripHTMLComments(body)
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	// The note's own line numbers count the frontmatter, which the page does not
	// show: a click maps back to the line of the file.
	base := 1 + strings.Count(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") - strings.Count(body, "\n")
	var b strings.Builder
	blockAt(&b, lines, base)
	return b.String()
}

// block renders every block of lines to b, from the note's first line.
func block(b *strings.Builder, lines []string) { blockAt(b, lines, 1) }

// blockAt renders blocks whose first line is line base of the note. Every block
// carries data-sourcepos, as the original's cmark writes it: the reading page
// uses it to map a click or a scroll to the note's line.
func blockAt(b *strings.Builder, lines []string, base int) {
	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			i++
			continue
		}

		// A Reveal column layout — a flex container with a div per column — is
		// passed through to the page, whose own flexbox lays it out.
		if start, end, ok := flexBlockSpan(lines, i); ok {
			text := strings.Join(lines[start:end], "\n")
			if flex, ok := slideFlexOf(text); ok {
				b.WriteString(columnsHTML(flex, text, base+start))
				i = end
				continue
			}
		}

		// A slide's fragments are written as `<p class="fragment">…</p>` lines:
		// the reading view shows the text they hold, not the tags that make
		// them steps of a deck.
		if m := htmlParagraph.FindStringSubmatch(trimmed); m != nil {
			b.WriteString("<p" + posAttr(base+i, base+i) + ">" + inline(strings.TrimSpace(m[1])) + "</p>\n")
			i++
			continue
		}

		if lang, ok := fenceOpen(trimmed); ok {
			fenceStart := i
			i++
			var code []string
			for i < len(lines) && !fenceClose(strings.TrimSpace(lines[i])) {
				code = append(code, lines[i])
				i++
			}
			i++ // the closing fence
			b.WriteString(fenceHTML(lang, strings.Join(code, "\n"), posAttr(base+fenceStart, base+i-1)))
			continue
		}

		if level, text, ok := heading(trimmed); ok {
			fmt.Fprintf(b, "<h%d%s>%s</h%d>\n", level, posAttr(base+i, base+i), inline(text), level)
			i++
			continue
		}

		if isRule(trimmed) {
			b.WriteString("<hr" + posAttr(base+i, base+i) + ">\n")
			i++
			continue
		}

		if strings.HasPrefix(trimmed, ">") {
			quoteStart := i
			var quoted []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				q := strings.TrimSpace(lines[i])
				q = strings.TrimPrefix(strings.TrimPrefix(q, ">"), " ")
				quoted = append(quoted, q)
				i++
			}
			var inner strings.Builder
			if len(quoted) > 0 {
				if m := alertMarker.FindStringSubmatch(strings.TrimSpace(quoted[0])); m != nil {
					if kind, ok := alertKinds[strings.ToUpper(m[1])]; ok {
						b.WriteString(`<div` + posAttr(base+quoteStart, base+i-1) + ` class="markdown-alert markdown-alert-` + kind.class + `">` + "\n")
						b.WriteString(`<p class="markdown-alert-title"><svg class="markdown-alert-icon" viewBox="0 0 16 16" aria-hidden="true"><path d="` +
							kind.icon + `"/></svg>` + kind.title + `</p>` + "\n")
						blockAt(&inner, quoted[1:], base+quoteStart+1)
						b.WriteString(inner.String() + "</div>\n")
						continue
					}
				}
			}
			blockAt(&inner, quoted, base+quoteStart)
			b.WriteString("<blockquote" + posAttr(base+quoteStart, base+i-1) + ">\n" + inner.String() + "</blockquote>\n")
			continue
		}

		if isTableStart(lines, i) {
			i = table(b, lines, i, base)
			continue
		}

		if _, _, ok := listItem(line); ok {
			i = list(b, lines, i, listIndent(line), base)
			continue
		}

		// A paragraph runs to the next blank line or block start.
		start := i
		var para []string
		for i < len(lines) {
			t := strings.TrimSpace(lines[i])
			if t == "" || startsBlock(lines, i) {
				break
			}
			para = append(para, t)
			i++
		}
		b.WriteString("<p" + posAttr(base+start, base+start+len(para)-1) + ">" +
			inline(strings.Join(para, "\n")) + "</p>\n")
	}
}

// startsBlock reports whether lines[i] begins a block other than a paragraph.
// posAttr is the data-sourcepos of a block that starts on the note's line start
// and ends on its line end.
func posAttr(start, end int) string {
	return fmt.Sprintf(` data-sourcepos="%d:1-%d:1"`, start, end)
}

func startsBlock(lines []string, i int) bool {
	t := strings.TrimSpace(lines[i])
	if _, ok := fenceOpen(t); ok {
		return true
	}
	if _, _, ok := heading(t); ok {
		return true
	}
	if isRule(t) || strings.HasPrefix(t, ">") {
		return true
	}
	if isTableStart(lines, i) {
		return true
	}
	_, _, list := listItem(lines[i])
	return list
}

func fenceOpen(t string) (lang string, ok bool) {
	for _, mark := range []string{"```", "~~~"} {
		if strings.HasPrefix(t, mark) {
			return strings.TrimSpace(strings.TrimPrefix(t, mark)), true
		}
	}
	return "", false
}

func fenceClose(t string) bool {
	return t == "```" || t == "~~~"
}

// fenceHTML keeps a fence's source as it is, naming its language so the page's
// Mermaid finds the diagrams. A fence written without a language is named
// mermaid where its own text is one, as the editor draws it: the guide puts
// mermaid's header under a bare ```.
func fenceHTML(lang, code, attr string) string {
	if lang == "" && looksLikeMermaid(code) {
		lang = "mermaid"
	}
	class := ""
	if lang != "" {
		class = ` class="language-` + html.EscapeString(lang) + `"`
	}
	return "<pre" + attr + "><code" + class + ">" + html.EscapeString(code) + "</code></pre>\n"
}

var headingLine = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)

func heading(t string) (level int, text string, ok bool) {
	m := headingLine.FindStringSubmatch(t)
	if m == nil {
		return 0, "", false
	}
	return len(m[1]), strings.TrimSpace(strings.TrimSuffix(m[2], "#")), true
}

func isRule(t string) bool {
	if len(t) < 3 {
		return false
	}
	for _, r := range t {
		if r != '-' && r != '*' && r != '_' {
			return false
		}
	}
	return true
}

// table renders a header row, its alignment row and the rows under it.
func table(b *strings.Builder, lines []string, i, base int) int {
	cells := tableCells(lines[i])
	align := tableCells(lines[i+1])
	b.WriteString("<table>\n<thead>\n<tr>")
	for n, cell := range cells {
		b.WriteString("<th" + alignAttr(align, n) + ">" + inline(cell) + "</th>")
	}
	b.WriteString("</tr>\n</thead>\n<tbody>\n")
	i += 2
	for i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != "" {
		b.WriteString("<tr>")
		row := tableCells(lines[i])
		for n := range cells {
			cell := ""
			if n < len(row) {
				cell = row[n]
			}
			b.WriteString("<td" + alignAttr(align, n) + ">" + inline(cell) + "</td>")
		}
		b.WriteString("</tr>\n")
		i++
	}
	b.WriteString("</tbody>\n</table>\n")
	return i
}

func isTableStart(lines []string, i int) bool {
	if i+1 >= len(lines) || !strings.Contains(lines[i], "|") {
		return false
	}
	sep := strings.TrimSpace(lines[i+1])
	if sep == "" {
		return false
	}
	for _, r := range sep {
		switch r {
		case '|', '-', ':', ' ', '\t':
		default:
			return false
		}
	}
	return strings.Contains(sep, "-")
}

func tableCells(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for n := range parts {
		parts[n] = strings.TrimSpace(parts[n])
	}
	return parts
}

func alignAttr(align []string, n int) string {
	if n >= len(align) {
		return ""
	}
	a := align[n]
	left, right := strings.HasPrefix(a, ":"), strings.HasSuffix(a, ":")
	switch {
	case left && right:
		return ` style="text-align:center"`
	case right:
		return ` style="text-align:right"`
	}
	return ""
}

// listItem splits a list line into its marker and text.
func listItem(line string) (marker, text string, ok bool) {
	t := strings.TrimLeft(line, " ")
	if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "+ ") {
		return t[:1], strings.TrimSpace(t[2:]), true
	}
	if m := orderedItem.FindStringSubmatch(t); m != nil {
		return m[1], strings.TrimSpace(t[len(m[0]):]), true
	}
	return "", "", false
}

var orderedItem = regexp.MustCompile(`^(\d{1,9})[.)]\s`)

func listIndent(line string) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n / 2
}

// list renders the items at one level, nesting the lines indented under them.
func list(b *strings.Builder, lines []string, i, level, base int) int {
	marker, _, _ := listItem(lines[i])
	ordered := marker != "-" && marker != "*" && marker != "+"
	tag := "ul"
	if ordered {
		tag = "ol"
	}
	b.WriteString("<" + tag + ">\n")
	for i < len(lines) {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		m, text, ok := listItem(lines[i])
		if !ok || listIndent(lines[i]) != level {
			break
		}
		itemOrdered := m != "-" && m != "*" && m != "+"
		if itemOrdered != ordered {
			break
		}
		itemLine := base + i
		checked, task := taskState(text)
		if task {
			if len(text) > 3 {
				text = strings.TrimSpace(text[4:])
			} else {
				text = ""
			}
		}
		i++
		// Lines indented under this item belong to it: a nested list, or the
		// rest of the item's paragraph.
		var nested []string
		for i < len(lines) {
			t := lines[i]
			if strings.TrimSpace(t) == "" {
				if i+1 < len(lines) && listIndent(lines[i+1]) > level {
					nested = append(nested, t)
					i++
					continue
				}
				break
			}
			if listIndent(t) <= level {
				break
			}
			nested = append(nested, t)
			i++
		}
		b.WriteString("<li" + posAttr(itemLine, itemLine) + ">")
		if task {
			if checked {
				b.WriteString(`<input type="checkbox" checked disabled> `)
			} else {
				b.WriteString(`<input type="checkbox" disabled> `)
			}
		}
		b.WriteString(inline(text))
		if len(nested) > 0 {
			var inner strings.Builder
			blockAt(&inner, nested, base+i-len(nested))
			b.WriteString("\n" + inner.String())
		}
		b.WriteString("</li>\n")
	}
	b.WriteString("</" + tag + ">\n")
	return i
}

func taskState(text string) (checked, ok bool) {
	lower := strings.ToLower(strings.TrimSpace(text))
	// An item that is only the box, which GitHub leaves as literal brackets, so
	// a task list can be laid out before its items are written.
	if lower == "[ ]" {
		return false, true
	}
	if lower == "[x]" {
		return true, true
	}
	if strings.HasPrefix(lower, "[ ] ") {
		return false, true
	}
	if strings.HasPrefix(lower, "[x] ") {
		return true, true
	}
	return false, false
}

// The inline pass protects what must reach the page untouched — formulas and
// code spans — then escapes the rest and adds the markup.
var (
	// The tags a note may write for itself, as the original passes raw HTML
	// through: subscripts, superscripts, and the emphasis tags markdown has no
	// syntax for.
	inlineHTML   = regexp.MustCompile(`</?(?:sub|sup|b|i|u|s|mark|kbd|small|br)\b[^>]*>`)
	pageCodeSpan = regexp.MustCompile("`([^`]+)`")
	imageLine    = regexp.MustCompile(`!\[([^\]]*)\]\(\s*([^)\s]+)(?:\s+"[^"]*")?\s*\)`)
	linkLine     = regexp.MustCompile(`\[([^\]]*)\]\(\s*([^)\s]+)(?:\s+"[^"]*")?\s*\)`)
	boldLine     = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	emLine       = regexp.MustCompile(`\*([^*]+)\*|_([^_]+)_`)
	strike       = regexp.MustCompile(`~~([^~]+)~~`)
	// `==巧笑如花==` is the note's own highlight, a pair of equals around it;
	// a single one is text, as in `a = b`.
	markLine = regexp.MustCompile(`==([^=\n]+)==`)
)

func inline(text string) string {
	kept := make([]string, 0, 8)
	keep := func(s string) string {
		kept = append(kept, s)
		return fmt.Sprintf("\x00%d\x00", len(kept)-1)
	}

	// Inline HTML the original lets through (cmark's CMARK_OPT_UNSAFE): a note
	// writes H<sub>2</sub>O and 16<sup>世纪</sup> and the page draws them, so
	// these tags must not be escaped. Anything else stays text.
	text = inlineHTML.ReplaceAllStringFunc(text, func(m string) string { return keep(m) })
	// Formulas next: their TeX must not be escaped or emphasised.
	text = keepMath(text, keep)
	text = pageCodeSpan.ReplaceAllStringFunc(text, func(m string) string {
		return keep("<code>" + html.EscapeString(pageCodeSpan.FindStringSubmatch(m)[1]) + "</code>")
	})

	text = html.EscapeString(text)
	text = imageLine.ReplaceAllStringFunc(text, func(m string) string {
		sub := imageLine.FindStringSubmatch(m)
		return `<img src="` + sub[2] + `" alt="` + sub[1] + `">`
	})
	text = linkLine.ReplaceAllStringFunc(text, func(m string) string {
		sub := linkLine.FindStringSubmatch(m)
		return `<a href="` + sub[2] + `">` + sub[1] + `</a>`
	})
	text = boldLine.ReplaceAllStringFunc(text, func(m string) string {
		sub := boldLine.FindStringSubmatch(m)
		inner := sub[1]
		if inner == "" {
			inner = sub[2]
		}
		return "<b>" + inner + "</b>"
	})
	text = strike.ReplaceAllString(text, "<del>$1</del>")
	text = markLine.ReplaceAllString(text, "<mark>$1</mark>")
	text = emLine.ReplaceAllStringFunc(text, func(m string) string {
		sub := emLine.FindStringSubmatch(m)
		inner := sub[1]
		if inner == "" {
			inner = sub[2]
		}
		if strings.Contains(inner, "\x00") {
			return m
		}
		return "<i>" + inner + "</i>"
	})
	text = strings.ReplaceAll(text, "\n", "<br>")

	for n, s := range kept {
		text = strings.ReplaceAll(text, fmt.Sprintf("\x00%d\x00", n), s)
	}
	return text
}

// keepMath lifts $$…$$ and $…$ out of the text, so KaTeX gets their source.
func keepMath(text string, keep func(string) string) string {
	var b strings.Builder
	for i := 0; i < len(text); {
		if text[i] != '$' {
			b.WriteByte(text[i])
			i++
			continue
		}
		if strings.HasPrefix(text[i:], "$$") {
			if end := strings.Index(text[i+2:], "$$"); end >= 0 {
				b.WriteString(keep(text[i : i+2+end+2]))
				i += 2 + end + 2
				continue
			}
			b.WriteByte(text[i])
			i++
			continue
		}
		if end := strings.IndexByte(text[i+1:], '$'); end > 0 {
			b.WriteString(keep(text[i : i+1+end+1]))
			i += 1 + end + 1
			continue
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}
