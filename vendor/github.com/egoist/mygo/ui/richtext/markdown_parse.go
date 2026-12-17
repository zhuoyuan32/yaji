package richtext

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// ParseMarkdown returns the attributed text of Markdown, CommonMark with
// GitHub's extensions and footnotes, as Markdown writes it: headings,
// lists and task lists, quotations, blocks of code, bold, italic,
// strikethrough, code, links, images, and the HTML tags of these marks
// and of underlines, <u>. A list item's paragraphs after its first are
// indented under it; a table's rows are rows (ParagraphStyle.Row), their
// cells apart by tabs. Math, which the editor does not show, stays
// as written: \[ is an escaped bracket, as everywhere but in math.
func ParseMarkdown(s string) Text {
	// Invalid UTF-8 becomes U+FFFD: the halves of a broken sequence,
	// apart in the source, would meet in the text as one rune, which the
	// runs count as two.
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	d := parser.New(parser.GFM | parser.ExtFootnotes | parser.ExtMath | parser.ExtDollarMath)
	d.Set(s)
	m := mdReader{d: d}
	m.b.buf.Grow(len(s))
	m.blocks(0, ParagraphStyle{}, -1)
	return m.b.text()
}

// mdReader projects the blocks and inlines of a Markdown document
// directly into the text buffer and run slab of a Text.
type mdReader struct {
	d *parser.Document
	b textBuilder
	// html counts the inline HTML tags open, by the attribute they turn
	// on: <u>, <s>, <b> and <i> and their synonyms.
	html [4]int
}

// textBuilder builds the paragraphs of a Text in one byte buffer and
// fixed-size slabs of attrRuns, avoiding intermediate []Paragraph and
// []Run copies.
type textBuilder struct {
	buf   strings.Builder
	paras []richPara
	slab  []attrRun
	from  int // where the open paragraph's runs start in slab
	open  bool
	style ParagraphStyle
	n     int        // runes of the open paragraph
	last  Attributes // attributes of its last text, which its end takes
	// label is a footnote's prefix, prepended to the first paragraph of
	// its definition.
	label string
	// footLabel is the label of the footnote definition whose label is
	// being written, for the paragraph it starts.
	footLabel string
}

// slabRuns caps a run slab's size: each paragraph's runs are a bounded
// subslice of a slab, which is replaced rather than grown so earlier
// paragraphs' runs are never copied.
const slabRuns = 4096

// start opens a paragraph of style st.
func (b *textBuilder) start(st ParagraphStyle) {
	if b.open {
		b.end()
	}
	if len(b.paras) > 0 {
		b.buf.WriteByte('\n')
	}
	b.open, b.style, b.n, b.last = true, st, 0, Attributes{}
	b.from = len(b.slab)
	if b.label != "" {
		// The label the paragraph starts with says which definition it is,
		// so that Markdown writes `[^1]: ` before it again.
		if b.footLabel != "" && b.style.Footnote == "" {
			b.style.Footnote = b.footLabel
			b.footLabel = ""
		}
		b.addLine(b.label, Attributes{})
		b.label = ""
	}
}

// end closes the open paragraph, its end taking the attributes of its
// last run, extending.
func (b *textBuilder) end() {
	b.endWith(b.last.extending())
}

func (b *textBuilder) endWith(a Attributes) {
	b.room(1)
	b.slab = appendRunFrom(b.slab, b.from, attrRun{1, a})
	runs := b.slab[b.from:len(b.slab):len(b.slab)]
	b.paras = append(b.paras, richPara{id: paraIDs.Add(1), style: b.style.normalized(), n: b.n, runs: runs})
	b.open = false
}

// add appends s with attributes a to the open paragraph: a newline in s
// starts another paragraph of the same style, matching TextOf.
func (b *textBuilder) add(s string, a Attributes) {
	b.last = a
	for {
		line, rest, br := strings.Cut(s, "\n")
		b.addLine(line, a)
		if !br {
			return
		}
		b.endWith(a.extending())
		st := b.style
		st.ID = ""
		b.start(st)
		b.last = a
		s = rest
	}
}

// addLine appends line (without newlines) with attributes a to the open
// paragraph.
func (b *textBuilder) addLine(s string, a Attributes) {
	if s == "" {
		return
	}
	b.buf.WriteString(s)
	b.last = a
	if a.Attachment == nil {
		n := rope.CountRunes(s)
		b.n += n
		b.room(1)
		b.slab = appendRunFrom(b.slab, b.from, attrRun{n, a})
		return
	}
	plain := a
	plain.Attachment = nil
	for _, r := range s {
		b.n++
		b.room(1)
		if r == ObjectReplacement {
			b.slab = appendRunFrom(b.slab, b.from, attrRun{1, a})
		} else {
			b.slab = appendRunFrom(b.slab, b.from, attrRun{1, plain})
		}
	}
}

// room ensures space for k more runs in the current slab, moving only
// the open paragraph's runs to a fresh slab when full.
func (b *textBuilder) room(k int) {
	if len(b.slab)+k <= cap(b.slab) {
		return
	}
	open := b.slab[b.from:]
	next := min(max(cap(b.slab)*2, 16), slabRuns)
	slab := make([]attrRun, 0, max(next, 2*(len(open)+k)))
	b.slab = append(slab, open...)
	b.from = 0
}

// appendRunFrom is appendRun scoped to the open paragraph's runs from from.
func appendRunFrom(runs []attrRun, from int, r attrRun) []attrRun {
	if r.n <= 0 {
		return runs
	}
	if k := len(runs) - 1; k >= from && runs[k].a == r.a && r.a.Attachment == nil {
		runs[k].n += r.n
		return runs
	}
	return append(runs, r)
}

func (b *textBuilder) text() Text {
	if b.open {
		b.end()
	}
	if len(b.paras) == 0 {
		return Text{}
	}
	return Text{text: rope.Build(b.buf.String()), paras: seqBuild(b.paras)}
}

// blocks adds the children of block i in style st; depth is the level of
// the list they are in, -1 outside lists.
func (m *mdReader) blocks(i int, st ParagraphStyle, depth int) {
	for k := range m.d.Children(i) {
		m.block(k, st, depth)
	}
}

func (m *mdReader) block(i int, st ParagraphStyle, depth int) {
	b := m.d.Block(i)
	switch b.Kind {
	case parser.ThematicBreak:
		// A rule between two parts of a note: one paragraph of no text, which
		// the editor draws as the line it is and Markdown writes as `---`.
		rule := st
		rule.CodeBlock, rule.Heading, rule.Rule = false, 0, true
		m.b.start(rule)
	case parser.Paragraph:
		if n := m.trailingOf(i); n > 0 {
			st.Trailing = n
		}
		m.inlinePara(st, m.d.Inlines(i))
	case parser.Heading:
		// A heading is no item, as SetHeading and ParseHTML make it.
		st.Heading, st.List, st.Checked = b.Level, NoList, false
		m.inlinePara(st, m.d.Inlines(i))
	case parser.CodeBlock:
		if m.fenceBlock(i, st) {
			return
		}
		st.CodeBlock, st.Heading = true, 0
		st.CodeInfo = b.Info()
		st.CodeFence = uint32(i) + 1
		n := m.d.LineCount(i)
		for k := range n {
			line, _ := m.d.Line(i, k)
			m.b.start(st)
			m.b.add(line, Attributes{})
		}
		if n == 0 {
			m.b.start(st)
		}
	case parser.MathBlock:
		// TeX on its own lines: one paragraph of it, written back between
		// the dollars it was, flush against the line before it.
		math := st
		math.CodeBlock, math.Heading, math.Rule = false, 0, false
		n := m.d.LineCount(i)
		var tex strings.Builder
		for k := range n {
			if k > 0 {
				tex.WriteByte('\n')
			}
			line, _ := m.d.Line(i, k)
			tex.WriteString(line)
		}
		// Written under the line before it, or after a blank line, as the
		// note had it; and its dollars on lines of their own, as the note
		// wrote them, so that Markdown writes it back as it was.
		ownLines := false
		if b0 := m.d.Block(i); b0.Start >= 2 {
			src := m.d.Source()
			math.Tight = src[b0.Start-1] == '\n' && src[b0.Start-2] != '\n'
			ownLines = strings.HasPrefix(src[b0.Start:], "$$\n")
		}
		if MathInline != nil {
			if at := MathInline(tex.String(), true); at != nil {
				at.Data = &MathText{TeX: tex.String(), Display: true, OwnLines: ownLines}
				m.b.start(math)
				m.b.add(string(ObjectReplacement), Attributes{Attachment: at})
				return
			}
		}
		m.b.start(math)
		m.b.add(tex.String(), Attributes{Math: true, MathDisplay: true})
	case parser.HTMLBlock:
		// A block of raw HTML the app lays out itself — a Reveal flex row of
		// columns — is its own attachment; the rest is read as now.
		if HTMLBlock != nil {
			text := m.d.Lines(i)
			if at := HTMLBlock(text); at != nil {
				if at.Data == nil {
					at.Data = &RawHTMLText{Text: text}
				}
				// Whether the note went on without a blank line: a directive
				// written right above the slide it names does.
				if ct, ok := at.Data.(*CommentText); ok {
					src := m.d.Source()
					end := m.d.Block(i).End
					ct.Tight = end >= len(src) || !strings.HasPrefix(src[end:], "\n\n")
				}
				m.b.start(st)
				m.b.add(string(ObjectReplacement), Attributes{Attachment: at})
				return
			}
		}
		for _, p := range ParseHTML(m.d.Lines(i)).Paragraphs() {
			depth := p.Style.quoteDepth() + st.quoteDepth()
			p.Style.Quote = depth > 0
			if depth > 1 {
				p.Style.QuoteDepth = depth
			}
			p.Style.Indent += st.Indent
			m.b.start(p.Style)
			for _, r := range p.Runs {
				m.b.add(r.Text, r.Attributes)
			}
		}
	case parser.Quote:
		if st.Quote {
			st.QuoteDepth = st.quoteDepth() + 1
		}
		st.Quote = true
		m.blocks(i, st, depth)
	case parser.List:
		kind := Bullets
		if b.Ordered {
			kind = Numbers
		}
		for it := range m.d.Children(i) {
			ist := ParagraphStyle{List: kind, Indent: depth + 1, Quote: st.Quote, QuoteDepth: st.QuoteDepth}
			// The width the note indents this item with, kept for Markdown.
			if w := m.indentOf(it); w > 0 && w <= 255 {
				ist.IndentWidth = uint8(w)
			}
			if task := m.d.Block(it).Task; task != parser.NoTask {
				ist.List, ist.Checked = Tasks, task == parser.Checked
			} else if checked, ok := m.bareTask(it); ok {
				ist.List, ist.Checked = Tasks, checked
			}
			m.item(it, ist, depth+1)
		}
	case parser.Table:
		// A row a paragraph, its cells apart by tabs, as many as the
		// header has: GitHub's tables pad short rows and drop what's past.
		cols := columnsOf(b.Align)
		cell := func(s string, a Attributes) { m.b.add(cellText(s), a) }
		rule, tight := m.tableRule(i, st)
		for row := range m.d.Children(i) {
			rs := st
			rs.Heading, rs.Row, rs.Columns = 0, BodyRow, cols
			if m.d.Block(row).Header {
				rs.Row, rs.TableRule, rs.TableTight = HeaderRow, rule, tight
			}
			m.b.start(rs)
			k := 0
			for c := range m.d.Children(row) {
				if k >= len(cols) {
					break
				}
				if k > 0 {
					m.b.add(string(CellSeparator), Attributes{})
				}
				k++
				m.html = [4]int{}
				in := m.d.Inlines(c)
				m.inlines(in, 0, len(in), Attributes{}, cell)
			}
			for ; k < len(cols); k++ {
				if k > 0 {
					m.b.add(string(CellSeparator), Attributes{})
				}
			}
		}
	case parser.FootnoteDefinition:
		// The label goes before the first paragraph, after the labels of
		// the definitions it is in.
		prev := m.b.label
		m.b.label = prev + "[" + b.Label() + "] "
		m.b.footLabel = b.Label()
		m.blocks(i, st, depth)
		m.b.footLabel = ""
		if m.b.label != "" {
			// No paragraph took it: the next one takes the outer labels.
			m.b.label = prev
		}
	}
}

// item adds a list item: its first paragraph in the item's style ist, and
// what follows indented under it.
func (m *mdReader) item(i int, ist ParagraphStyle, depth int) {
	under := ParagraphStyle{Indent: depth + 1, Quote: ist.Quote, QuoteDepth: ist.QuoteDepth}
	first := true
	for k := range m.d.Children(i) {
		b := m.d.Block(k)
		if first {
			first = false
			if _, ok := m.bareTask(i); ok {
				m.b.start(ist)
				continue
			}
			if b.Kind == parser.Paragraph || b.Kind == parser.Heading {
				m.block(k, ist, depth)
				continue
			}
			// An item starting with code or a list has an empty line of
			// its own, as it shows.
			m.b.start(ist)
		}
		m.block(k, under, depth)
	}
	if first {
		m.b.start(ist)
	}
}

// bareTask reports whether list item i is an empty task, [ ] or [x] with
// nothing after, as Markdown writes one: GitHub reads it as text, as it
// asks for text after the check box.
func (m *mdReader) bareTask(i int) (checked, ok bool) {
	if m.d.Block(i).Task != parser.NoTask {
		return false, false
	}
	for k := range m.d.Children(i) {
		if m.d.Block(k).Kind != parser.Paragraph || m.d.LineCount(k) != 1 {
			return false, false
		}
		switch line, _ := m.d.Line(k, 0); strings.TrimSpace(line) {
		case "[ ]":
			return false, true
		case "[x]", "[X]":
			return true, true
		}
		return false, false
	}
	return false, false
}

// inlinePara adds a paragraph of inlines in style st; a hard line break
// starts another, indented under a list item rather than an item of its
// own.
func (m *mdReader) inlinePara(st ParagraphStyle, in []parser.Inline) {
	m.b.start(st)
	m.html = [4]int{}
	m.inlines(in, 0, len(in), Attributes{}, func(s string, a Attributes) {
		for {
			line, rest, br := strings.Cut(s, "\n")
			m.b.addLine(line, a)
			if !br {
				return
			}
			m.b.end()
			// A line break, not a blank line: Markdown writes it with the
			// two spaces before the ending, which it reads as one.
			st.Tight = true
			if st.List != NoList {
				st = ParagraphStyle{Indent: st.Indent + 1, Quote: st.Quote, QuoteDepth: st.QuoteDepth}
			}
			m.b.start(st)
			s = rest
		}
	})
}

func (m *mdReader) inlines(in []parser.Inline, from, to int, a Attributes, emit func(string, Attributes)) {
	add := func(s string, a Attributes) {
		if m.html[0] > 0 {
			a.Underline = true
		}
		if m.html[1] > 0 {
			a.Strikethrough = true
		}
		if m.html[2] > 0 {
			a.Weight = 700
		}
		if m.html[3] > 0 {
			a.Italic = true
		}
		emit(s, a)
	}
	for k := from; k < to; k = in[k].Next {
		n := &in[k]
		x := a
		switch n.Kind {
		case parser.Text:
			add(n.Text, a)
		case parser.SoftBreak:
			x := a
			x.SoftBreak = true
			add(" ", x)
		case parser.LineBreak:
			add("\n", a)
		case parser.Code:
			x.Code = true
			add(n.Text, x)
		case parser.Math:
			if MathInline != nil {
				if at := MathInline(n.Text, n.Display); at != nil {
					// An app draws this formula: one character stands for
					// it, as an image does, and Markdown writes the TeX back.
					at.Data = &MathText{TeX: n.Text, Display: n.Display}
					y := a.extending()
					y.Attachment = at
					emit(string(ObjectReplacement), y)
					continue
				}
			}
			x.Math, x.MathDisplay = true, n.Display
			add(n.Text, x)
		case parser.Emphasis:
			x.Italic = true
			m.inlines(in, k+1, n.Next, x, emit)
		case parser.Strong:
			x.Weight = 700
			m.inlines(in, k+1, n.Next, x, emit)
		case parser.Highlight:
			// `==so==`: the note's own highlight, kept on the way back out.
			x.Highlight = true
			m.inlines(in, k+1, n.Next, x, emit)
		case parser.Strikethrough:
			x.Strikethrough = true
			m.inlines(in, k+1, n.Next, x, emit)
		case parser.Link:
			x.Link = safeLink(n.Dest)
			m.inlines(in, k+1, n.Next, x, emit)
		case parser.Image:
			x = a.extending()
			x.Attachment = &Attachment{Name: parser.PlainText(in[k+1 : n.Next]), URL: safeLink(n.Dest)}
			emit(string(ObjectReplacement), x)
		case parser.HTML:
			// A comment is nothing a reader sees, and the note's Reveal
			// directives are comments: it becomes an attachment that draws
			// nothing and writes the comment back.
			if InlineComment != nil && isComment(n.Text) {
				if at := InlineComment(n.Text); at != nil {
					at.Data = &CommentText{Text: n.Text}
					y := a.extending()
					y.Attachment = at
					emit(string(ObjectReplacement), y)
					continue
				}
			}
			if at, close := m.script(in, k, to); at != nil {
				y := a.extending()
				y.Attachment = at
				emit(string(ObjectReplacement), y)
				k = close
				continue
			}
			if !m.tag(n.Text, a, emit) {
				// Kept as text: the note's own markup, which the reading view
				// renders and the editor shows as written.
				add(n.Text, a)
			}
		case parser.FootnoteRef:
			// A footnote reference is a raised mark, not the brackets of the
			// markup: the app draws it as a superscript (vendor patch 15).
			// Written back, it is the reference the note wrote — brackets with
			// the caret, or a save would turn `[^1]` into `[1]`.
			if InlineFootnote != nil {
				if at := InlineFootnote(n.Text); at != nil {
					at.Data = &FootnoteText{Label: n.Text}
					y := a.extending()
					y.Attachment = at
					emit(string(ObjectReplacement), y)
					continue
				}
			}
			x := a
			x.Note = n.Text
			add("[^"+n.Text+"]", x)
		}
	}
}

// isComment reports whether an HTML token is a comment: `<!-- … -->`.
func isComment(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, "<!--") && strings.HasSuffix(t, "-->")
}

// tag applies an inline HTML tag: the opening and closing tags of// tag applies an inline HTML tag: the opening and closing tags of
// underlines, strikethrough, bold and italic, and line breaks. Other
// tags are left out, as a browser shows none.
func (m *mdReader) tag(s string, a Attributes, emit func(string, Attributes)) bool {
	original := s
	s = strings.ToLower(strings.TrimSpace(s))
	if !strings.HasPrefix(s, "<") || !strings.HasSuffix(s, ">") {
		return false
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, "<"), ">"))
	closing := strings.HasPrefix(s, "/")
	s = strings.TrimPrefix(s, "/")
	s = strings.TrimSuffix(s, "/")
	name, _, _ := strings.Cut(strings.TrimSpace(s), " ")
	which := -1
	switch name {
	case "br":
		emit("\n", a)
		return true
	case "u", "ins":
		which = 0
	case "s", "strike", "del":
		which = 1
	case "b", "strong":
		which = 2
	case "i", "em":
		which = 3
	}

	if which < 0 {
		// A tag the editor cannot show is kept as the text it is, so that the
		// note keeps every byte of its source: <sub>2</sub> would otherwise
		// come back as a bare 2 and the note would change under the editor.
		_ = original
		return false
	}
	if closing {
		m.html[which] = max(m.html[which]-1, 0)
	} else {
		m.html[which]++
	}
	return true
}

// fenceBlock makes the fence at block i one paragraph holding a block of the
// app's alone, when FenceBlock answers for it, and reports whether it did.
// The attachment keeps the fence's Markdown in its Data, so the note is
// written back as it was.
func (m *mdReader) fenceBlock(i int, st ParagraphStyle) bool {
	if FenceBlock == nil {
		return false
	}
	n := m.d.LineCount(i)
	var text strings.Builder
	for k := range n {
		if k > 0 {
			text.WriteByte('\n')
		}
		line, _ := m.d.Line(i, k)
		text.WriteString(line)
	}
	at := FenceBlock(m.d.Block(i).Info(), text.String())
	if at == nil {
		return false
	}
	st.CodeBlock, st.Heading, st.CodeInfo, st.CodeFence = false, 0, "", 0
	m.b.start(st)
	m.b.add(string(ObjectReplacement), Attributes{Attachment: at})
	return true
}

// indentOf is how many spaces the line holding block i starts with, the indent
// the note writes its list item with.
func (m *mdReader) indentOf(i int) int {
	src := m.d.Source()
	at := m.d.Block(i).Start
	if at < 0 || at > len(src) {
		return 0
	}
	from := strings.LastIndexByte(src[:at], '\n') + 1
	n := 0
	for from+n < len(src) && src[from+n] == ' ' {
		n++
	}
	return n
}

// tableRule returns the delimiter row the note wrote for the table at block i,
// without the quotation it was in: `|:-----|:----:|`, which Markdown writes
// back instead of a row of its own.
func (m *mdReader) tableRule(i int, st ParagraphStyle) (string, bool) {
	b := m.d.Block(i)
	src := m.d.Source()
	if b.Start < 0 || b.End > len(src) || b.End <= b.Start {
		return "", false
	}
	lines := strings.Split(src[b.Start:b.End], "\n")
	if len(lines) < 2 {
		return "", false
	}
	// The cells of the first row as the note wrote them: `|名|分|` tight,
	// or `| 名 | 分 |` with a space on each side.
	first := strings.TrimPrefix(lines[0], "> ")
	tight := strings.HasPrefix(first, "|") && !strings.HasPrefix(first, "| ")
	rule := strings.TrimRight(lines[1], "\r")
	if st.Quote {
		rule = strings.TrimLeft(rule, "> ")
	}
	rule = strings.TrimSpace(rule)
	if !strings.Contains(rule, "-") {
		return "", tight
	}
	return rule, tight
}

// trailingOf counts the spaces the block's last line ends with, past its text.
func (m *mdReader) trailingOf(i int) int {
	b := m.d.Block(i)
	src := m.d.Source()
	if b.End <= 0 || b.End > len(src) {
		return 0
	}
	n := 0
	for k := b.End - 1; k >= 0 && src[k] == ' '; k-- {
		n++
	}
	return n
}

// script makes a `<sub>…</sub>` or `<sup>…</sup>` one attachment of the app's,
// when InlineScript answers for it. The editor's runs carry no baseline of
// their own, so a lowered or raised run cannot be one of them; the app draws
// the marked text as an inline object instead, and the note is written back as
// the tags it was written with. It returns the attachment and the index of the
// closing tag, or nil when the tag is not a script or is not closed.
func (m *mdReader) script(in []parser.Inline, k, to int) (*Attachment, int) {
	if InlineScript == nil {
		return nil, 0
	}
	name := scriptTag(in[k].Text)
	if name != "sub" && name != "sup" {
		return nil, 0
	}
	var text strings.Builder
	for j := in[k].Next; j < to; j = in[j].Next {
		n := &in[j]
		if n.Kind == parser.HTML {
			if scriptTag(n.Text) != "/"+name {
				return nil, 0
			}
			if text.Len() == 0 {
				return nil, 0
			}
			at := InlineScript(name, text.String())
			if at == nil {
				return nil, 0
			}
			at.Data = &ScriptText{Tag: name, Text: text.String()}
			return at, j
		}
		if n.Kind != parser.Text {
			// Anything but a run of text — an emphasis inside the script, a
			// formula — stays the markup it is.
			return nil, 0
		}
		text.WriteString(n.Text)
	}
	return nil, 0
}

// scriptTag is the name of an inline HTML tag, lowercased, with the `/` of a
// closing tag kept: `sub`, `sup`, `/sub`, `/sup`.
func scriptTag(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(s, "<") || !strings.HasSuffix(s, ">") {
		return ""
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, "<"), ">"))
	s = strings.TrimSpace(strings.TrimSuffix(s, "/"))
	if name, _, _ := strings.Cut(s, " "); name != s {
		// A tag with attributes: `<sub class="x">` still marks a subscript.
		s = name
	}
	return s
}
