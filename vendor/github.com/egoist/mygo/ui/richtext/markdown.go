package richtext

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Markdown returns t as CommonMark with GitHub's extensions: headings,
// lists and task lists, quotations, fenced blocks of code, **bold**,
// *italic*, ~~strikethrough~~, `code`, links and images; underlines are
// HTML's <u>, which Markdown keeps. Body paragraphs are apart by a blank
// line, so that they stay paragraphs; alignment, fonts and colors have no
// Markdown and are left out.
func (t Text) Markdown() string {
	var b strings.Builder
	var paras []Paragraph
	for _, p := range t.Paragraphs() {
		paras = append(paras, p)
	}
	// numbers counts the items of the numbered lists open, by level, and
	// cols has the columns where the text of their latest items starts,
	// in the quotation listQuote.
	var numbers, cols []int
	listQuote := ""
	prevList, prevEmpty, prevQuote, prevFoot, prevCommentTight := false, false, 0, false, false
	for i := 0; i < len(paras); i++ {
		p := paras[i]
		st := p.Style
		quote := ""
		if st.Quote {
			// Nested quotations are written as the note writes them, `>>` and
			// not `> > `, and a line of a quotation alone as `>`.
			quote = strings.Repeat(">", st.quoteDepth()) + " "
			if len(p.Runs) == 0 || strings.TrimSpace(plainOf(p)) == "" {
				quote = strings.TrimRight(quote, " ")
			}
		}
		under := ""
		if st.List == NoList {
			// Indented under an item, at the column of its text, which
			// keeps it in the item, a quotation in it too; not under one,
			// not at all: four spaces would make it code.
			k := 0
			if strings.HasPrefix(quote, listQuote) {
				k = min(st.Indent, len(cols))
			}
			numbers, cols = numbers[:min(k, len(numbers))], cols[:k]
			if k > 0 {
				under = strings.Repeat(" ", cols[k-1])
			}
		}
		switch {
		case i > 0 && st.Footnote != "" && prevFoot:
			// One definition under the one before it, as the note wrote them.
			b.WriteByte('\n')
		case i > 0 && st.Tight && isDisplayMath(p):
			// TeX on its own lines follows the line before it.
			b.WriteByte('\n')
		case i > 0 && st.Tight:
			// A line break of the note's own: the two spaces Markdown reads
			// as one, then the ending.
			b.WriteString("  \n")
		case i > 0 && under != "" && (st.CodeBlock || st.Row != NoRow || len(quote) > len(listQuote)) && prevList && prevEmpty:
			// An item that starts with code, a table or a quotation: a blank
			// line would end the empty item before it.
			b.WriteByte('\n')
		case i > 0 && under != "" && listQuote != "":
			// The line between goes on with the item's quotation, which a
			// blank line would end, and the item with it.
			b.WriteString("\n" + strings.TrimRight(listQuote, " ") + "\n")
		case i > 0 && st.Quote && prevQuote > 0 && prevQuote != st.quoteDepth():
			// A quotation inside another starts right under the line of the
			// one it is in: a blank line there would end it.
			b.WriteByte('\n')
		case i > 0 && st.Quote && prevQuote == st.quoteDepth():
			// The blank line between two paragraphs of one quotation is
			// written as `>`, as the note had it: an empty line would end
			// the quotation there.
			b.WriteString("\n" + strings.Repeat(">", st.quoteDepth()) + "\n")
		case i > 0 && prevCommentTight:
			// A comment written right above what follows it — a `.slide:`
			// directive over its slide — keeps the note's single line break.
			b.WriteByte('\n')
		case i > 0 && !(st.List != NoList && prevList):
			b.WriteString("\n\n")
		case i > 0:
			b.WriteByte('\n')
		}
		prevList, prevEmpty = st.List != NoList, len(p.Runs) == 0
		prevCommentTight = tightComment(p)
		prevQuote = 0
		if st.Quote {
			prevQuote = st.quoteDepth()
		}
		prevFoot = st.Footnote != ""
		if under != "" {
			quote = listQuote + under + quote[len(listQuote):]
		}
		switch {
		case st.Row != NoRow:
			end := tableEnd(paras, i)
			// quote holds the item's column when it is under one.
			writeMarkdownTable(&b, paras[i:end], quote)
			i = end - 1
			prevList = false
			continue
		case st.CodeBlock:
			// One fence: the code paragraphs of this fence alone, which the
			// source's ordinal tells apart from the fence after it.
			code := func(k int) bool {
				return paras[k].Style.CodeBlock && paras[k].Style.CodeFence == st.CodeFence
			}
			fence := "```"
			for k := i; k < len(paras) && code(k); k++ {
				for strings.Contains(plainOf(paras[k]), fence) {
					fence += "`"
				}
			}
			b.WriteString(quote + fence + st.CodeInfo + "\n")
			for ; i < len(paras) && code(i); i++ {
				b.WriteString(quote + plainOf(paras[i]) + "\n")
			}
			i--
			b.WriteString(quote + fence)
			continue
		case st.Rule:
			b.WriteString(quote + "---")
			continue
		case st.Heading > 0:
			b.WriteString(quote + strings.Repeat("#", min(st.Heading, 6)) + " ")
		case st.List != NoList:
			level := st.Indent
			// The note's own indent, a level: two spaces a level for a note
			// written that way, four for this package's own.
			step := 4
			if level > 0 && st.IndentWidth > 0 {
				if per := int(st.IndentWidth) / level; per >= 1 && per <= 8 {
					step = per
				}
			}
			for len(numbers) <= level {
				numbers = append(numbers, 0)
			}
			if quote != listQuote {
				cols, listQuote = cols[:0], quote
			}
			for cols = cols[:min(level, len(cols))]; len(cols) < level; {
				cols = append(cols, step*(len(cols)+1))
			}
			cols = append(cols, step*level+2) // "- ", whose [ ] of a task is text
			numbers = numbers[:level+1]
			b.WriteString(quote + strings.Repeat(" ", step*level))
			switch st.List {
			case Numbers:
				numbers[level]++
				n := strconv.Itoa(numbers[level])
				b.WriteString(n + ". ")
				cols[level] += len(n)
			case Tasks:
				if st.Checked {
					b.WriteString("- [x] ")
				} else {
					b.WriteString("- [ ] ")
				}
				numbers[level] = 0
			default:
				b.WriteString("- ")
				numbers[level] = 0
			}
		default:
			b.WriteString(quote)
			if st.Footnote != "" {
				// A definition starts with its label: `[^1]: `, which the
				// paragraph itself shows as `[1] `.
				b.WriteString("[^" + st.Footnote + "]: ")
			}
		}
		if st.Heading > 0 {
			// A heading's closing #s are not its text: escape them, unless
			// a backslash already does, as before a heading of #s alone.
			var h strings.Builder
			writeMarkdownRuns(&h, p.Runs)
			s := h.String()
			if k := len(strings.TrimRight(s, "#")); k < len(s) && (k-len(strings.TrimRight(s[:k], "\\")))%2 == 0 {
				s = s[:k] + "\\" + s[k:]
			}
			b.WriteString(s)
			continue
		}
		var body strings.Builder
		writeMarkdownRuns(&body, p.Runs)
		text := body.String()
		if st.Footnote != "" {
			// The `[1] ` the paragraph shows is the label just written, its
			// brackets escaped by the run before this.
			text = strings.TrimPrefix(text, "["+st.Footnote+"] ")
			text = strings.TrimPrefix(text, "\\["+st.Footnote+"\\] ")
		}
		if st.Quote && strings.Contains(text, "\n") {
			// Every line of a quotation starts with its `>`, as the note's
			// did: a line ending inside one is not a lazy line here.
			text = strings.ReplaceAll(text, "\n", "\n"+quote)
		}
		if st.Trailing > 0 {
			// The spaces the note ended the line with, which Markdown reads
			// as nothing at the end of a paragraph, are still its bytes.
			text = strings.TrimRight(text, " ") + strings.Repeat(" ", st.Trailing)
		}
		b.WriteString(text)
	}
	return b.String()
}

// plainOf returns the text of a paragraph.
func plainOf(p Paragraph) string {
	var b strings.Builder
	for _, r := range p.Runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

// mark is a Markdown mark around runs: a link (by its URL), bold, italic,
// strikethrough or underline, from the outside in. Code is a span of each
// run, fenced as its backticks need.
type mark struct {
	kind byte // 'a', 'b', 'i', 's', 'u'
	url  string
}

func marksOf(a Attributes) []mark {
	var m []mark
	if a.Link != "" {
		m = append(m, mark{kind: 'a', url: a.Link})
	}
	if a.Bold() {
		m = append(m, mark{kind: 'b'})
	}
	if a.Italic {
		m = append(m, mark{kind: 'i'})
	}
	if a.Strikethrough {
		m = append(m, mark{kind: 's'})
	}
	if a.Underline {
		m = append(m, mark{kind: 'u'})
	}
	if a.Highlight {
		m = append(m, mark{kind: 'h'})
	}
	return m
}

// open returns the mark's opening, as HTML when html: what Markdown
// cannot open or close where it is, as bold "foo." before "bar".
func (m mark) open(html bool) string {
	switch m.kind {
	case 'a':
		return "["
	case 'b':
		if html {
			return "<strong>"
		}
		return "**"
	case 'i':
		if html {
			return "<em>"
		}
		return "*"
	case 's':
		if html {
			return "<del>"
		}
		return "~~"
	case 'u':
		return "<u>"
	case 'h':
		if html {
			return "<mark>"
		}
		return "=="
	}
	return ""
}

func (m mark) close(html bool) string {
	switch m.kind {
	case 'a':
		return "](" + markdownURL(m.url) + ")"
	case 'u':
		return "</u>"
	}
	if html {
		return "</" + m.open(true)[1:]
	}
	return m.open(false)
}

// writeMarkdownRuns writes runs with their marks, opening and closing
// them as they change, whitespace outside them so that they flank words
// as CommonMark wants. Where a delimiter cannot open or close (bold
// "foo." right before "bar" is not **foo.**bar), its mark is written as
// HTML, which Markdown keeps: the runs written are read back to check,
// and those still read otherwise are written in HTML whole. What would
// start a block at the start of the paragraph is escaped, as the text
// of an item or a heading too.
func writeMarkdownRuns(b *strings.Builder, runs []Run) {
	s, delims := renderRuns(runs, nil)
	// A paragraph whose line endings are written as newlines reads as the
	// same paragraph: the endings are the spaces Markdown reads them as, and
	// no mark of it needs to fall back to HTML for them.
	reads := func(text string) bool { return readsAs(text, runs) || readsAsSoft(text, runs) }
	if len(delims) > 0 && !reads(s) {
		html := map[delimKey]bool{}
		for _, d := range delims {
			if !d.flanks(s) {
				html[d.key] = true
			}
		}
		if len(html) > 0 {
			s2, _ := renderRuns(runs, html)
			if reads(s2) {
				b.WriteString(s2)
				return
			}
		}
		for _, d := range delims {
			html[d.key] = true
		}
		s, _ = renderRuns(runs, html)
	}
	b.WriteString(s)
}

// delimKey names a mark written in Markdown: the run it opens at and its
// kind.
type delimKey struct {
	run  int
	kind byte
}

// delim is where a mark's delimiters are in what renderRuns wrote.
type delim struct {
	key                 delimKey
	char                byte
	open, close, length int
}

// flanks reports whether the delimiters can open and close where they
// are, as CommonMark's rules of flanking say, the runs of the same
// character around them taken together.
func (d delim) flanks(s string) bool {
	return canFlank(s, d.open, d.length, d.char, true) && canFlank(s, d.close, d.length, d.char, false)
}

func canFlank(s string, at, n int, c byte, left bool) bool {
	from, to := at, at+n
	for from > 0 && s[from-1] == c {
		from--
	}
	for to < len(s) && s[to] == c {
		to++
	}
	before, after := ' ', ' '
	if from > 0 {
		before, _ = utf8.DecodeLastRuneInString(s[:from])
	}
	if to < len(s) {
		after, _ = utf8.DecodeRuneInString(s[to:])
	}
	if !left {
		before, after = after, before
	}
	// Left-flanking: not before whitespace, and not before punctuation
	// unless after whitespace or punctuation; right-flanking mirrored.
	return !unicode.IsSpace(after) && (!isMarkdownPunct(after) || unicode.IsSpace(before) || isMarkdownPunct(before))
}

func isMarkdownPunct(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

// renderRuns writes runs, the marks of html in HTML, and returns where
// the delimiters of the others are.
// tightComment reports whether a paragraph is a comment written with no blank
// line under it, which is how a deck's `.slide:` directive stands over the slide
// it names.
func tightComment(p Paragraph) bool {
	for _, r := range p.Runs {
		if at := r.Attributes.Attachment; at != nil {
			if ct, ok := at.Data.(*CommentText); ok {
				return ct.Tight
			}
		}
	}
	return false
}

func renderRuns(runs []Run, html map[delimKey]bool) (string, []delim) {
	var b strings.Builder
	type opened struct {
		mark
		key delimKey
		at  int
	}
	var open []opened
	var delims []delim
	pending := ""
	first := true
	// commentEnd says the run just written was a comment the app draws as
	// nothing: the blank run after it is the line's ending, which the comment
	// already carries, and writing it again adds a line to the note.
	commentEnd := false
	closeTo := func(n int) {
		for len(open) > n {
			o := open[len(open)-1]
			h := html[o.key]
			if c := o.close(h); !h && (o.kind == 'b' || o.kind == 'i' || o.kind == 's') {
				delims = append(delims, delim{key: o.key, char: c[0], open: o.at, close: b.Len(), length: len(c)})
			}
			b.WriteString(o.close(h))
			open = open[:len(open)-1]
		}
	}
	for i, r := range runs {
		if r.Attributes.Note != "" {
			// A footnote reference is written as the Markdown for one.
			closeTo(0)
			b.WriteString(pending)
			pending = ""
			b.WriteString("[^" + r.Attributes.Note + "]")
			first = false
			continue
		}
		if r.Attributes.Math {
			// TeX is written as it is, its dollars too: no mark closes
			// across it, and nothing in it is escaped.
			closeTo(0)
			b.WriteString(pending)
			pending = ""
			b.WriteString(mathFence(r))
			b.WriteString(r.Text)
			b.WriteString(mathFence(r))
			first = false
			continue
		}
		if at := r.Attributes.Attachment; at != nil {
			closeTo(0)
			b.WriteString(pending)
			pending = ""
			if mt, ok := at.Data.(*MathText); ok {
				// A formula the app drew: written back as the TeX it was.
				b.WriteString(mt.Markdown())
				first = false
				continue
			}
			if st, ok := at.Data.(*ScriptText); ok {
				// A sub- or superscript the app drew: written back as the tags
				// it was written with.
				b.WriteString(st.Markdown())
				first = false
				continue
			}
			if ft, ok := at.Data.(*FootnoteText); ok {
				// A footnote reference the app drew: written back as `[^1]`,
				// not as the mark it shows.
				b.WriteString(ft.Markdown())
				first = false
				continue
			}
			if ct, ok := at.Data.(*CommentText); ok {
				commentEnd = true
				// A comment the app drew as nothing: written back as the
				// comment the note wrote, which a deck reads as a directive.
				b.WriteString(ct.Text)
				first = false
				continue
			}
			if rh, ok := at.Data.(*RawHTMLText); ok {
				// A block of raw HTML the app laid out itself — a Reveal flex
				// row of columns — is written back as the HTML it was.
				b.WriteString(rh.Text)
				first = false
				continue
			}
			if at.HTML != "" {
				// An image the note wrote as HTML is written back as that
				// tag: `![](url)` would drop its width.
				b.WriteString(at.HTML)
			} else if f, ok := at.Data.(*FenceText); ok {
				// A fence the app drew as a block: written back as the
				// fence it was, so the note keeps its bytes.
				b.WriteString(f.Markdown())
			} else {
				b.WriteString("![" + escapeMarkdown(at.Name) + "](" + markdownURL(at.URL) + ")")
			}
			first = false
			continue
		}
		if r.Attributes.SoftBreak && strings.TrimSpace(r.Text) == "" {
			if commentEnd {
				// The comment's own line ended there.
				commentEnd = false
				continue
			}
			// The note ended a line here: written back as the ending, though
			// it shows as the space Markdown reads it as. The marks of the
			// line close before it, or `**` would sit at the start of the
			// next one and read as a mark that cannot open there.
			closeTo(0)
			b.WriteString(pending)
			pending = ""
			b.WriteByte('\n')
			first = false
			continue
		}
		core := strings.TrimFunc(r.Text, unicode.IsSpace)
		lead, trail := "", ""
		switch {
		case r.Attributes.Code && r.Text != "":
			// A code span keeps its spaces, at its ends too, and one of
			// spaces alone.
			core = r.Text
		case core == "":
			pending += r.Text
			continue
		default:
			lead = r.Text[:strings.Index(r.Text, core)]
			trail = r.Text[len(lead)+len(core):]
		}
		want := marksOf(r.Attributes)
		k := 0
		for k < len(open) && k < len(want) && open[k].mark == want[k] {
			k++
		}
		closeTo(k)
		if first {
			// Spaces at the start would make a block of code.
			lead = strings.NewReplacer(" ", "&#32;", "\t", "&#9;").Replace(pending + lead)
			pending = ""
		}
		b.WriteString(pending + lead)
		for _, m := range want[k:] {
			key := delimKey{i, m.kind}
			open = append(open, opened{m, key, b.Len()})
			b.WriteString(m.open(html[key]))
		}
		if r.Attributes.Code {
			b.WriteString(codeSpan(core))
		} else {
			s := escapeMarkdown(core)
			if first {
				s = escapeBlockStart(s)
			}
			if strings.HasSuffix(s, "!") {
				// Not an image with a link after it.
				s = s[:len(s)-1] + "\\!"
			}
			b.WriteString(s)
		}
		first = false
		pending = trail
	}
	closeTo(0)
	b.WriteString(pending)
	return b.String(), delims
}

// readsAs reports whether s reads back as runs, as far as Markdown keeps
// them: their text, and the marks of all but whitespace.
// readsAsSoft is readsAs for the line endings a paragraph writes as newlines:
// they read as the spaces they show as.
func readsAsSoft(s string, runs []Run) bool {
	return readsAs(strings.ReplaceAll(s, "\n", " "), runs)
}

func readsAs(s string, runs []Run) bool {
	var got []Run
	for _, p := range ParseMarkdown(s).Paragraphs() {
		if got != nil {
			return false
		}
		got = append(p.Runs, Run{})[:len(p.Runs)]
	}
	return sameMarkRuns(got, runs)
}

// runMarks are the marks of a character that Markdown keeps.
type runMarks struct {
	bold, italic, strike, under, code bool
	// mark is the highlight a note wrote with `==`, drawn as <mark>.
	mark                bool
	link, atName, atURL string
}

// markScanner walks the runes of runs and the marks Markdown keeps for
// each, skipping trailing spaces and tabs outside code.
type markScanner struct {
	runs []Run
	ri   int
	bi   int
	rem  int
	cur  runMarks
}

// newMarkScanner counts the bytes of runs, less the trailing spaces and
// tabs outside code that Markdown does not keep.
func newMarkScanner(runs []Run) markScanner {
	rem := 0
	for _, r := range runs {
		rem += len(r.Text)
	}
	for i := len(runs) - 1; i >= 0; i-- {
		text := runs[i].Text
		if text == "" {
			continue
		}
		if runs[i].Attributes.Code {
			break
		}
		j := len(text)
		for j > 0 && (text[j-1] == ' ' || text[j-1] == '\t') {
			j--
			rem--
		}
		if j > 0 {
			break
		}
	}
	return markScanner{runs: runs, rem: rem}
}

// next returns the next rune and its effective Markdown marks, or false at
// the end of the scanned prefix.
func (s *markScanner) next() (rune, runMarks, bool) {
	for s.rem > 0 && s.ri < len(s.runs) {
		r := &s.runs[s.ri]
		if s.bi >= len(r.Text) {
			s.ri++
			s.bi = 0
			continue
		}
		if s.bi == 0 {
			a := r.Attributes
			s.cur = runMarks{bold: a.Bold(), italic: a.Italic, strike: a.Strikethrough, under: a.Underline, code: a.Code, mark: a.Highlight, link: a.Link}
			if a.Attachment != nil {
				s.cur.atName, s.cur.atURL = a.Attachment.Name, a.Attachment.URL
			}
		}
		c, size := utf8.DecodeRuneInString(r.Text[s.bi:])
		s.bi += size
		s.rem -= size
		m := s.cur
		if unicode.IsSpace(c) && !m.code {
			m = runMarks{}
		}
		return c, m, true
	}
	return 0, runMarks{}, false
}

// sameMarkRuns reports whether a and b have the same runes and Markdown
// marks, without allocating per-rune slices.
func sameMarkRuns(a, b []Run) bool {
	sa, sb := newMarkScanner(a), newMarkScanner(b)
	for {
		ca, ma, oka := sa.next()
		cb, mb, okb := sb.next()
		if oka != okb {
			return false
		}
		if !oka {
			return true
		}
		if ca != cb || ma != mb {
			return false
		}
	}
}

// codeSpan returns s as a code span, fenced by more backticks than any
// run of them in it.
func codeSpan(s string) string {
	longest, n := 0, 0
	for _, r := range s {
		if r == '`' {
			n++
			longest = max(longest, n)
		} else {
			n = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	// A space on each side, which Markdown takes off: beside a backtick,
	// and around a span that has its own on both sides, but for one of
	// spaces alone, which it keeps.
	spaced := strings.HasPrefix(s, " ") && strings.HasSuffix(s, " ") && strings.Trim(s, " ") != ""
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") || spaced {
		s = " " + s + " "
	}
	return fence + s + fence
}

// escapeMarkdown escapes what Markdown would read as marks.
func escapeMarkdown(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			// A backslash stands for Markdown only before punctuation, where
			// the text already escaped that punctuation: written again, a
			// formula's \_ came back as \\_ and the note changed.
			if i+1 < len(s) && isASCIIPunctuation(s[i+1]) {
				b.WriteByte('\\')
				b.WriteByte(s[i+1])
				i++
				continue
			}
		case '\n':
			// A line ending the note forced, by two spaces or a backslash
			// before it: written as the spaces, which Markdown reads as one.
			b.WriteString("  \n")
			continue
		case '<':
			// A tag the editor kept as text stays a tag: `<sub>` is not escaped,
			// since escaping it would leave the note showing a backslash.
			if i+1 >= len(s) || !(s[i+1] == '/' || unicode.IsLetter(rune(s[i+1]))) {
				b.WriteByte('\\')
			}
		case '*', '_', '`', '[', ']', '~':
			b.WriteByte('\\')
		case '&':
			// Not the start of an entity, as &amp; or &#38;.
			if i+1 < len(s) && (s[i+1] == '#' || unicode.IsLetter(rune(s[i+1]))) {
				b.WriteByte('\\')
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

// isASCIIPunctuation reports whether c is one of Markdown's escapable ASCII
// punctuation characters.
func isASCIIPunctuation(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// escapeBlockStart escapes the start of a body paragraph that Markdown
// would read as a heading, a list, a quotation or a rule.
func escapeBlockStart(s string) string {
	switch {
	case strings.HasPrefix(s, "#"), strings.HasPrefix(s, ">"), strings.HasPrefix(s, "-"), strings.HasPrefix(s, "+"), strings.HasPrefix(s, "="):
		return "\\" + s
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	// An ordered item is a number, a dot or a paren, and a space: `1. 前尘`
	// starts a list, `9.5 分` starts nothing, and escaping its dot left a
	// backslash in every table cell that held a decimal (2026-12-09).
	if i > 0 && i < len(s) && (s[i] == '.' || s[i] == ')') {
		if i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t' {
			return s[:i] + "\\" + s[i:]
		}
	}
	return s
}

// markdownURL returns a URL as the destination of a link.
func markdownURL(u string) string {
	if strings.ContainsAny(u, " ()<>") {
		return "<" + strings.NewReplacer("<", "%3C", ">", "%3E").Replace(u) + ">"
	}
	return u
}

// mathFence is the dollars around a run's TeX: two for display math.
func mathFence(r Run) string {
	if r.Attributes.MathDisplay {
		return "$$"
	}
	return "$"
}

// isDisplayMath reports whether the paragraph is TeX between $$ or \[ \], on
// its own lines.
func isDisplayMath(p Paragraph) bool {
	for _, r := range p.Runs {
		if r.Attributes.MathDisplay {
			return true
		}
		// A formula the app drew is an attachment: its data says it is one
		// on its own lines.
		if at := r.Attributes.Attachment; at != nil {
			if mt, ok := at.Data.(*MathText); ok && mt.Display {
				return true
			}
		}
	}
	return false
}
