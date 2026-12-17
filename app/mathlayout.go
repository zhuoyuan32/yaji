package main

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// KaTeX typesets TeX in the original's webview. This version has no TeX engine,
// but a formula is not a row of glyphs either: a fraction is stacked over its
// rule, a radical covers its body, a script sits above or below the baseline at
// its own size, and a sum carries its limits over and under it. This file lays
// the TeX out as boxes — a width, a height above the baseline, a depth below it,
// and how to paint them — and the reading view and the editor draw the box.
//
// What it does not do: KaTeX's fonts and metrics, stretchy delimiters, TeX's
// line breaking in a display, and the commands it does not know, which read as
// their names, as they did before (mathrender.go still reads those).

// mbox is a formula laid out: as wide as w, h above the baseline, d below it.
type mbox struct {
	w, h, d float32
	// inkH and inkD are how far the box's ink reaches above and below its
	// baseline. A run's ink is not its face's ascent and descent — the box
	// holds a line gap too — and a fraction sets its parts by the ink they
	// show, not by the room their faces ask for. Zero means the box's own h and
	// d, which a part that is itself a stack reaches to.
	inkH, inkD float32
	paint      func(p *ui.Painter, x, y float32, c s.Color)
}

// ink is how far the box's ink reaches above and below its baseline.
func (b *mbox) ink() (float32, float32) {
	if b == nil {
		return 0, 0
	}
	if b.inkH == 0 && b.inkD == 0 {
		return b.h, b.d
	}
	return b.inkH, b.inkD
}

// mathTestPaint, when a test sets it, takes the rules and the baselines a box
// would paint, instead of a painter: what a formula is drawn with can be told
// apart from where it is drawn, and a test can say a rule lies between the parts
// it separates without a window (mathlayout_test.go).
var mathTestPaint func(kind string, x, y float32)

// paintAt draws a run of glyphs on its baseline, ascent DIPs above where its
// layout starts: MeasureText's drawing puts the layout's top at y rather than
// its baseline (the painter adds the line's own baseline to it), so the run is
// set up by its ascent and y stays the baseline every box's paint takes.
// paintLine draws a stroke. The tests lay a formula out with no painter at all
// and read the hooks instead, so a line is recorded there too.
func paintLine(p *ui.Painter, x0, y0, x1, y1, w float32, c s.Color) {
	if p == nil {
		if mathTestPaint != nil {
			mathTestPaint("line", x0, y0)
		}
		return
	}
	p.Line(x0, y0, x1, y1, w, c)
}

func paintAt(p *ui.Painter, draw func(*ui.Painter, float32, float32, s.Color), x, y, ascent float32, c s.Color) {
	if draw == nil {
		return
	}
	if mathTestPaint != nil {
		mathTestPaint("text", x, y)
		return
	}
	draw(p, x, y-ascent, c)
}

// paintRule draws a rule, as a fraction's bar or a radical's roof.
func paintRule(p *ui.Painter, r ui.Rect, c s.Color) {
	if mathTestPaint != nil {
		mathTestPaint("rule", r.X, r.Y)
		return
	}
	p.Fill(r, c, 0)
}

func (b *mbox) empty() bool { return b == nil || b.w == 0 && b.h == 0 && b.d == 0 }

// element is the box as an element of the size it measures, painting it in c.
// The box is drawn at the element's own place, so its baseline is h down from
// its top.
func (b *mbox) element(c s.Color) ui.Element {
	return ui.Box().
		Style(s.Width(b.w), s.Height(b.h+b.d), s.NoShrink(true)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			b.paint(p, r.X, r.Y+b.h, c)
		})
}

// mkind is what a node of the formula is.
type mkind int

const (
	mEmpty  mkind = iota
	mRun          // a run of glyphs, italic when it is a variable
	mRow          // its kids one after another
	mFrac         // kids[0] over kids[1]
	mSqrt         // kids[0], under its radical; kids[1] is its index
	mScript       // kids[0] with kids[1] above and kids[2] below it
	mLimits       // kids[0] with kids[1] over and kids[2] under it
	mOver         // kids[0] with a rule over it
	mMatrix       // rows of cells, with the delimiters delim names
	mSpace        // room the formula asks for with \,, \quad and the like
)

// mnode is one node of the formula, as it is read from the TeX.
type mnode struct {
	kind  mkind
	text  string
	kids  []*mnode
	rows  [][]*mnode
	delim string
}

// mtok is one token of TeX: a character, a command, or a mark of the syntax.
type mtok struct {
	kind byte   // 'c' char, 'w' command word, ' ' a space, or the mark itself
	text string // the character or the command's name
}

// kid is the nth kid of a node, or nil where it has fewer: an index is there
// only when the TeX wrote one, and a script may be over or under alone.
func kid(n *mnode, i int) *mnode {
	if n == nil || i < 0 || i >= len(n.kids) {
		return nil
	}
	return n.kids[i]
}

// lexTex splits TeX into its tokens: a word after a backslash is a command, a
// single other character after it is that character (\, is a thin space, \_ a
// literal underscore), \\ ends a row, and & separates cells.
func lexTex(src string) []mtok {
	var out []mtok
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\\':
			j := i + 1
			for j < len(src) && isTeXLetter(src[j]) {
				j++
			}
			if j > i+1 {
				out = append(out, mtok{kind: 'w', text: src[i+1 : j]})
				i = j
				continue
			}
			if j < len(src) {
				if src[j] == '\\' {
					out = append(out, mtok{kind: 'n'})
				} else {
					out = append(out, mtok{kind: 'w', text: string(src[j])})
				}
				i = j + 1
				continue
			}
			i = j
		case c == '{', c == '}', c == '^', c == '_', c == '&':
			out = append(out, mtok{kind: c})
			i++
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			out = append(out, mtok{kind: ' ', text: " "})
			i++
		default:
			out = append(out, mtok{kind: 'c', text: string(c)})
			i++
		}
	}
	return out
}

// mparser reads the tokens of a formula.
type mparser struct {
	toks []mtok
	at   int
}

func (p *mparser) peek() mtok {
	if p.at < len(p.toks) {
		return p.toks[p.at]
	}
	return mtok{kind: 0}
}

// groupName reads the {name} that follows \begin or \end.
func (p *mparser) groupName() string {
	for p.peek().kind == ' ' {
		p.at++
	}
	if p.peek().kind != '{' {
		return ""
	}
	p.at++
	var b strings.Builder
	for {
		t := p.peek()
		if t.kind == 0 || t.kind == '}' {
			p.at++
			return b.String()
		}
		b.WriteString(t.text)
		p.at++
	}
}

// list reads atoms until stop takes a token that ends the list.
func (p *mparser) list(stop func(mtok) bool) []*mnode {
	var out []*mnode
	for {
		t := p.peek()
		if t.kind == 0 || stop(t) {
			return out
		}
		n := p.atom()
		// The scripts of what was just read: ^ over it, _ under it.
		for {
			t := p.peek()
			if t.kind != '^' && t.kind != '_' {
				break
			}
			p.at++
			arg := p.atom()
			sup, sub := (*mnode)(nil), (*mnode)(nil)
			if n.kind == mScript {
				sup, sub = n.kids[1], n.kids[2]
				n = n.kids[0]
			}
			if t.kind == '^' {
				sup = arg
			} else {
				sub = arg
			}
			n = &mnode{kind: mScript, kids: []*mnode{n, sup, sub}}
		}
		if n.kind != mEmpty {
			out = append(out, n)
		}
	}
}

// atom reads one node: a group, a command, a character or a space.
func (p *mparser) atom() *mnode {
	t := p.peek()
	switch t.kind {
	case 0:
		return &mnode{kind: mEmpty}
	case '{':
		p.at++
		kids := p.list(func(t mtok) bool { return t.kind == '}' })
		if p.peek().kind == '}' {
			p.at++
		}
		return &mnode{kind: mRow, kids: kids}
	case ' ':
		for p.peek().kind == ' ' {
			p.at++
		}
		return &mnode{kind: mRun, text: " "}
	case 'w':
		p.at++
		return p.command(t.text)
	case 'c':
		p.at++
		return &mnode{kind: mRun, text: t.text, delim: "v"}
	}
	p.at++
	return &mnode{kind: mEmpty}
}

// command reads what a command makes: the node it stands for, and the groups it
// takes.
func (p *mparser) command(name string) *mnode {
	switch name {
	case "frac", "tfrac", "dfrac", "cfrac":
		num := p.atom()
		den := p.atom()
		return &mnode{kind: mFrac, kids: []*mnode{num, den}}
	case "sqrt":
		var index *mnode
		for p.peek().kind == ' ' {
			p.at++
		}
		if p.peek().kind == 'c' && p.peek().text == "[" {
			p.at++
			kids := p.list(func(t mtok) bool { return t.kind == 'c' && t.text == "]" })
			if p.peek().kind == 'c' {
				p.at++
			}
			index = &mnode{kind: mRow, kids: kids}
		}
		body := p.atom()
		if index == nil {
			return &mnode{kind: mSqrt, kids: []*mnode{body}}
		}
		return &mnode{kind: mSqrt, kids: []*mnode{body, index}}
	case "overline", "bar":
		return &mnode{kind: mOver, kids: []*mnode{p.atom()}}
	case "underline":
		// No rule under it: the body reads as it is.
		return p.atom()
	case "text", "mathrm", "operatorname", "mathbf", "mathit", "mathsf", "mathtt":
		return &mnode{kind: mRun, text: p.rawGroup(), delim: "u"}
	case "begin":
		return p.environment(p.groupName())
	case ",":
		return &mnode{kind: mSpace, text: "0.167"} // \thinspace: 3mu
	case ":":
		return &mnode{kind: mSpace, text: "0.222"} // \medspace: 4mu
	case ";", " ":
		return &mnode{kind: mSpace, text: "0.278"} // \thickspace: 5mu
	case "!":
		return &mnode{kind: mEmpty}
	case "quad":
		return &mnode{kind: mSpace, text: "1"}
	case "qquad":
		return &mnode{kind: mSpace, text: "2"}
	case "left", "right", "displaystyle", "textstyle", "limits", "nolimits":
		// Delimiters do not stretch here: the glyph itself is drawn.
		return &mnode{kind: mEmpty}
	}
	if glyph, ok := texSymbols[name]; ok {
		if glyph == "" {
			return &mnode{kind: mEmpty}
		}
		delim := "u"
		if texLimitOps[name] {
			delim = "o"
		}
		// A lowercase Greek letter is a variable to TeX, set slanted: `\varphi`
		// is an italic φ, `\Gamma` an upright Γ.
		if delim == "u" && isGreekLower(glyph) {
			delim = "v"
		}
		return &mnode{kind: mRun, text: glyph, delim: delim}
	}
	// A name this version has no glyph for is set as itself, upright; the
	// operators that carry their limits over and under are marked so.
	if texLimitOps[name] {
		return &mnode{kind: mRun, text: name, delim: "o"}
	}
	if texOperators[name] {
		return &mnode{kind: mRun, text: name, delim: "u"}
	}
	return &mnode{kind: mRun, text: name, delim: "v"}
}

// mathAscent is how far a run's baseline lies under the top of its layout.
// MeasureText's box holds the face's ascent, its descent and its line gap, and
// the painter puts the baseline at the ascent: KaTeX's faces have one of 0.903
// of the size (0.85 for the size faces), where the ui's own convention of 0.22
// for the descent read the ascent a seventh of the size too high — every glyph
// of a formula sat that much low, which is why a sum's limits would not line up
// however they were measured.
func mathAscent(face string, size, h float32) float32 {
	switch face {
	case katexSizeFamily, katexSize2Family:
		return h - size*0.44
	case katexMainFamily, katexMathFamily:
		return h - size*0.362
	}
	return h - size*0.22
}

// isGreekLower says whether a glyph is a lowercase Greek letter, which TeX sets
// italic, as it sets a variable.
func isGreekLower(g string) bool {
	r, _ := utf8.DecodeRuneInString(g)
	switch {
	case r >= 0x03B1 && r <= 0x03C9: // α…ω
		return true
	case r >= 0x1D6FC && r <= 0x1D71B: // the italic forms
		return true
	case r == 0x03F5, r == 0x03D1, r == 0x03F0, r == 0x03D5, r == 0x03F1, r == 0x03D6:
		return true // ϵ ϑ ϰ ϕ ϱ ϖ
	}
	return false
}

// rawGroup reads {…} as its text, for \text and its like: what is written there
// is set as it is, not as TeX.
func (p *mparser) rawGroup() string {
	for p.peek().kind == ' ' {
		p.at++
	}
	if p.peek().kind != '{' {
		t := p.peek()
		p.at++
		return t.text
	}
	p.at++
	depth := 1
	var b strings.Builder
	for {
		t := p.peek()
		if t.kind == 0 {
			return b.String()
		}
		p.at++
		if t.kind == '{' {
			depth++
			b.WriteString("{")
			continue
		}
		if t.kind == '}' {
			depth--
			if depth == 0 {
				return b.String()
			}
			b.WriteString("}")
			continue
		}
		if t.kind == ' ' {
			b.WriteString(" ")
			continue
		}
		b.WriteString(t.text)
	}
}

// environment reads a matrix, which is rows of cells split by & and \\.
func (p *mparser) environment(env string) *mnode {
	var rows [][]*mnode
	var row []*mnode
	cell := func() {
		row = append(row, &mnode{kind: mRow, kids: p.list(func(t mtok) bool {
			return t.kind == '&' || t.kind == 'n' || t.kind == 'w' && t.text == "end"
		})})
	}
	for {
		cell()
		t := p.peek()
		switch {
		case t.kind == '&':
			p.at++
		case t.kind == 'n':
			p.at++
			rows = append(rows, row)
			row = nil
		case t.kind == 'w' && t.text == "end":
			p.at++
			p.groupName()
			if len(row) > 0 {
				rows = append(rows, row)
			}
			return &mnode{kind: mMatrix, rows: rows, delim: env}
		default:
			if len(row) > 0 {
				rows = append(rows, row)
			}
			return &mnode{kind: mMatrix, rows: rows, delim: env}
		}
	}
}

// texLimitOps are the operators that carry their limits over and under them.
var texLimitOps = map[string]bool{
	"sum": true, "prod": true, "coprod": true, "bigcup": true, "bigcap": true,
	"lim": true, "min": true, "max": true, "sup": true, "inf": true,
}

// texSpaced are the glyphs TeX leaves room around: a relation or a binary
// operator is not set against what it joins.
var texSpaced = map[string]bool{
	"+": true, "-": true, "−": true, "=": true, "<": true, ">": true,
	"≤": true, "≥": true, "≈": true, "≠": true, "≡": true, "≪": true, "≫": true,
	"×": true, "÷": true, "·": true, "±": true, "∓": true, "→": true, "←": true,
	"⇒": true, "⇐": true, "↔": true, "∈": true, "∉": true, "⊂": true, "∪": true,
	"∩": true, "∣": true, ":": false,
}

// mstyle is the face a formula is laid out in, and whether it is a display: a
// display sets its limits over and under the operator, a line beside it.
type mstyle struct {
	font    string
	size    float32
	display bool
	// face overrides the face a run is set in. A big operator is not a letter:
	// it comes from KaTeX's size faces, which draw `\sum` as tall as KaTeX
	// does, and a text face has no glyph for it at all.
	face string
}

// laidOutTex lays tex out in the face, as a box, or returns nil when there is
// nothing to lay out. The box is nil where the TeX has no content at all.
func laidOutTex(tex, font string, size float32, display bool) *mbox {
	tex = strings.TrimSpace(tex)
	tex = strings.TrimPrefix(tex, "$$")
	tex = strings.TrimSuffix(tex, "$$")
	tex = strings.TrimSpace(tex)
	tex = strings.TrimPrefix(tex, "$")
	tex = strings.TrimSuffix(tex, "$")
	if tex == "" || size <= 0 {
		return nil
	}
	st := mstyle{font: font, size: size, display: display}
	p := &mparser{toks: lexTex(tex)}
	n := &mnode{kind: mRow, kids: p.list(func(mtok) bool { return false })}
	b := st.box(n)
	if b.empty() {
		return nil
	}
	return b
}

// box lays a node out.
func (st mstyle) box(n *mnode) *mbox {
	if n == nil {
		return &mbox{}
	}
	switch n.kind {
	case mRun:
		return st.run(n)
	case mRow:
		return st.row(n.kids)
	case mFrac:
		return st.frac(n.kids[0], n.kids[1])
	case mSqrt:
		return st.sqrt(n)
	case mScript:
		if st.display && n.kids[0].kind == mRun && n.kids[0].delim == "o" {
			return st.limits(n)
		}
		return st.script(n)
	case mLimits:
		return st.limits(n)
	case mOver:
		return st.over(n.kids[0])
	case mMatrix:
		return st.matrix(n)
	case mSpace:
		// The room a formula asks for by hand, in ems of the size: a space
		// command is not a glyph, and a relation's room is added on top of it.
		ems, err := strconv.ParseFloat(n.text, 32)
		if err != nil || ems < 0 {
			return &mbox{}
		}
		return &mbox{w: st.size * float32(ems)}
	}
	return &mbox{}
}

// runItalic says whether a run is set italic: a variable is, an operator name
// (\lim, \max …) and a symbol are not.
func (st mstyle) runItalic(n *mnode) bool {
	if n.delim != "v" || texLimitOps[n.text] {
		return false
	}
	// A digit or a mark of punctuation is set upright: TeX reads every
	// character as a variable, but a number is not one — a lone `1` came out in
	// the italic face, thinner and smaller than the `6` beside it.
	r, _ := utf8.DecodeRuneInString(n.text)
	if r < 0x80 && !unicode.IsLetter(r) {
		return false
	}
	return true
}

// run lays a run of glyphs out: a variable is set italic, a symbol upright.
func (st mstyle) run(n *mnode) *mbox {
	text := n.text
	if text == "" {
		return &mbox{}
	}
	italic := st.runItalic(n)
	// A formula is set in KaTeX's own faces: a variable in KaTeX_Math, what
	// stands upright in KaTeX_Main. A CJK text face sets `+`, `=`, the digits
	// and the Greek letters at other widths, which is what read wrong beside a
	// radical taken from KaTeX_Main.
	face := st.font
	switch {
	case st.face != "":
		face = st.face
	default:
		if f := mathRunFace(italic); f != "" {
			face = f
		}
	}
	// The run's own baseline, as the text stack sets it: the ascent it gives
	// this run at this size, rounded to the pixel grid. Taken as a fraction of
	// the face's ascent instead, two runs of one formula sat at two different
	// heights, and a fraction placed its parts against a baseline that was not
	// the one they were drawn on.
	draw, w, h, above := ui.MeasureTextBaseline(face, st.size, 400, italic, text)
	if above <= 0 {
		above = mathAscent(face, st.size, h)
	}
	// A run's ink is the glyphs it shows, not the line the face asks for: a
	// lowercase letter reaches its x-height, a capital or an ascender the
	// capital's, a figure a shade under it, and a descender a fifth of the size
	// under the baseline. Set at one height for every run, a superscript `n` was
	// measured to a capital's, and the denominator of a fraction hung below its
	// bar while the numerator touched it.
	inkH, inkD := runInk(text, st.size)
	return &mbox{w: w, h: above, d: h - above, inkH: inkH, inkD: inkD, paint: func(p *ui.Painter, x, y float32, c s.Color) {
		paintAt(p, draw, x, y, above, c)
	}}
}

// runInk is how far above and below its baseline a run's ink reaches. The
// fractions are the ones KaTeX_Main is set at, as parts of the size.
func runInk(text string, size float32) (float32, float32) {
	const (
		xHeight   = 0.44 // n, o, x and the rest of the lowercase
		capHeight = 0.70 // A, b, d, k — a capital or an ascender
		figure    = 0.64 // 0-9
		descent   = 0.20 // g, p, y, a comma, a bracket
	)
	top, bottom := float32(0), float32(0)
	for _, r := range text {
		switch {
		case strings.ContainsRune("bdfhklt", r), unicode.IsUpper(r):
			top = max(top, capHeight)
		case r >= '0' && r <= '9':
			top = max(top, figure)
		case strings.ContainsRune("gjpqy,;()[]{}|", r):
			// A paren, a comma and a descender all reach under the baseline.
			top = max(top, xHeight)
			bottom = max(bottom, descent)
		case unicode.IsLower(r), unicode.Is(unicode.Greek, r):
			top = max(top, xHeight)
		case r == ' ', r == '\u00a0':
		default:
			// A symbol — `+`, `=`, a Greek capital — sits about the figure's
			// height, and is drawn a hair under the baseline.
			top = max(top, figure)
			bottom = max(bottom, 0.05)
		}
	}
	if top == 0 {
		top = xHeight
	}
	return size * top, size * bottom
}

// row lays nodes out one after another, with the room of TeX around the glyphs
// it leaves room around.
func (st mstyle) row(kids []*mnode) *mbox {
	var parts []*mbox
	var gaps []float32
	last := -1
	for i, k := range kids {
		// A formula ignores the spaces it is written with: TeX drops them, and
		// a run of them set a space glyph — a third of the size — on top of the
		// room a relation already gets, which is what left `time → ∞` with its
		// arrow floating between two wide gaps.
		if k.kind == mRun && strings.TrimSpace(k.text) == "" {
			continue
		}
		b := st.box(k)
		if b.empty() {
			continue
		}
		if last >= 0 {
			sp := float32(0)
			if isSpacedNode(kids[last]) || isSpacedNode(k) {
				// TeX's thick space around a relation is wider than the medium
				// one around `+`; 0.22 for both read cramped beside `=`.
				sp = st.size * 0.28
				// An arrow's glyph is set in a box a whole em wide, its ink in
				// the middle: the thick space on top of those side bearings left
				// `time → ∞` with gaps a note would not write.
				if isArrowNode(kids[last]) || isArrowNode(k) {
					sp = st.size * 0.10
				}
			}
			gaps = append(gaps, sp)
		}
		parts = append(parts, b)
		last = i
	}
	return hbox(parts, gaps)
}

// isArrowNode says whether a node is an arrow, set in a box wider than its ink.
func isArrowNode(n *mnode) bool {
	switch n.text {
	case "→", "←", "↔", "⇒", "⇐", "⟶", "⟵", "↦":
		return true
	}
	return false
}

func isSpacedNode(n *mnode) bool {
	return n != nil && n.kind == mRun && texSpaced[n.text]
}

// hbox puts boxes one after another on one baseline, with the gaps between them.
func hbox(parts []*mbox, gaps []float32) *mbox {
	var w, h, d, inkH, inkD float32
	for i, p := range parts {
		if i > 0 && i-1 < len(gaps) {
			w += gaps[i-1]
		}
		w += p.w
		h = max(h, p.h)
		d = max(d, p.d)
		// The row shows the ink of its tallest part, not the room its face
		// asks for: a fraction sets a numerator by the ink it shows.
		ph, pd := p.ink()
		inkH = max(inkH, ph)
		inkD = max(inkD, pd)
	}
	box := &mbox{w: w, h: h, d: d, inkH: inkH, inkD: inkD}
	box.paint = func(p *ui.Painter, x, y float32, c s.Color) {
		at := x
		for i, part := range parts {
			if i > 0 && i-1 < len(gaps) {
				at += gaps[i-1]
			}
			if part != nil && part.paint != nil {
				part.paint(p, at, y, c)
			}
			at += part.w
		}
	}
	return box
}

// frac sets a numerator over a denominator, on a rule at the formula's axis.
func (st mstyle) frac(num, den *mnode) *mbox {
	// A display's parts are nearly the size of the formula; one within a line
	// sets them smaller, as TeX's scriptstyle does, so a fraction in a
	// sentence does not stand taller than the words around it.
	scale := float32(1)
	if !st.display {
		scale = 0.8
	}
	small := mstyle{font: st.font, size: st.size * scale, display: false}
	n, d := small.box(num), small.box(den)
	axis := st.size * 0.26
	rule := max(st.size/16, 1)
	// The parts sit a gap from the bar, measured from their ink, not from the
	// boxes their faces give them: a box carries a descent and a line gap the
	// ink never reaches, and set from it the numerator floated well above the
	// bar while the denominator hugged it — a fraction out of balance. Both
	// gaps are the same by construction, which is what makes it read level.
	gap := st.size * 0.16
	nh, nd := n.ink()
	dh, dd := d.ink()
	pad := st.size * 0.14
	w := max(n.w, d.w) + 2*pad
	box := &mbox{
		w: w,
		h: axis + rule/2 + gap + nh + nd,
		d: axis + rule/2 + gap + dh + dd,
	}
	box.paint = func(p *ui.Painter, x, y float32, c s.Color) {
		if n.paint != nil {
			n.paint(p, x+(w-n.w)/2, y-axis-rule/2-gap-nd, c)
		}
		paintRule(p, ui.Rect{X: x, Y: y - axis - rule/2, W: w, H: rule}, c)
		if d.paint != nil {
			d.paint(p, x+(w-d.w)/2, y-axis+rule/2+gap+dh, c)
		}
	}
	return box
}

// mathSetFace is the face a radical is taken from: KaTeX_Main when the embedded
// faces registered, a system math face otherwise, the body's at the last. It is
// KaTeX_Main that has a surd in it — the arm the roof joins; KaTeX_Math has
// none, and the text engine measures a glyph a face lacks with another face's,
// so asking it for one drew a short tick instead of a radical.
func mathSetFace(body string) string {
	if katexOK {
		return katexMainFamily
	}
	for _, family := range []string{"STIXGeneral", "STIX Two Math", "Latin Modern Math"} {
		if _, w, h := ui.MeasureText(family, 12, 400, false, "√"); w > 0 && h > 0 {
			return family
		}
	}
	return body
}

// sqrt sets a body under its radical, the rule covering it.
func (st mstyle) sqrt(n *mnode) *mbox {
	// The radicand is set at the formula's own size, as TeX sets it: a hair
	// smaller read as a smaller number inside the same fraction.
	small := mstyle{font: st.font, size: st.size, display: false}
	body := small.box(n.kids[0])
	rule := max(st.size/18, 1)
	// The roof sits a hair above the radicand's top, as KaTeX sets it: 0.12 left
	// a bar floating over a single digit.
	gap := st.size * 0.07
	// KaTeX_Main's radical reaches 0.8 of its size above the baseline and dips
	// 0.2 under it, its ink starts 0.103 of its size under the layout's top (the
	// face's ascent is 0.903), and its top corner — where a roof's rule joins it
	// — ends 0.853 of it across. The size that lands its top on the roof line is
	// the cover over the rise it is drawn at: 0.9 rather than the glyph's own
	// 0.8, so the hook does not hang a fifth of the size under the body, which
	// read as a radical too big for a single digit. It is set up so that ink's
	// top sits on that line, over the body's own baseline.
	const radicalRise, radicalTop, radicalAcross = 0.97, 0.103, 0.853
	cover := body.h + gap + rule
	tall := cover / radicalRise
	rf := mathSetFace(st.font)
	// The rule starts at the glyph's top corner, less half a rule, so the two
	// meet with no seam.
	lead := radicalAcross*tall - rule*0.5
	w := lead + body.w + st.size*0.10
	h := cover
	if idx := kid(n, 1); idx != nil {
		index := mstyle{font: st.font, size: st.size * 0.7, display: false}.box(idx)
		w += index.w * 0.8
		h = max(h, body.h+index.h*0.6)
	}
	ascent := cover + radicalTop*tall
	box := &mbox{w: w, h: h, d: max(body.d, tall*(1-radicalRise))}
	_, bd := body.ink()
	box.inkH, box.inkD = h, max(bd, tall*(1-radicalRise))
	box.paint = func(p *ui.Painter, x, y float32, c s.Color) {
		draw, _, _ := ui.MeasureText(rf, tall, 400, false, "√")
		paintAt(p, draw, x, y, ascent, c)
		paintRule(p, ui.Rect{X: x + lead, Y: y - cover + rule*0.5, W: body.w + st.size*0.10, H: rule}, c)
		if body.paint != nil {
			body.paint(p, x+lead, y, c)
		}
		if idx := kid(n, 1); idx != nil {
			index := mstyle{font: st.font, size: st.size * 0.62, display: false}.box(idx)
			if index.paint != nil {
				index.paint(p, x+lead*0.55, y-h+index.h, c)
			}
		}
	}
	return box
}

// script sets a base with its superscript and its subscript.
func (st mstyle) script(n *mnode) *mbox {
	base := st.box(n.kids[0])
	small := mstyle{font: st.font, size: st.size * 0.7, display: false}
	var sup, sub *mbox
	if n.kids[1] != nil {
		sup = small.box(n.kids[1])
	}
	if n.kids[2] != nil {
		sub = small.box(n.kids[2])
	}
	rise := st.size * 0.42
	drop := st.size * 0.18
	kern := st.size * 0.06
	w := base.w + kern
	if sup != nil {
		w += sup.w
	}
	if sub != nil && (sup == nil || sub.w > sup.w) {
		w = base.w + kern + sub.w
	}
	h := base.h
	if sup != nil {
		h = max(h, rise+sup.h)
	}
	d := base.d
	if sub != nil {
		d = max(d, drop+sub.h+sub.d)
	}
	// The ink a script shows is its base's and the room the script takes above
	// or below it — not the whole line the script's own face asks for, which
	// reached a descent the subscript's glyphs never do.
	inkH, inkD := base.ink()
	if sup != nil {
		sh, _ := sup.ink()
		inkH = max(inkH, rise+sh)
	}
	if sub != nil {
		_, sd := sub.ink()
		inkD = max(inkD, drop+sd)
	}
	box := &mbox{w: w, h: h, d: d, inkH: inkH, inkD: inkD}
	box.paint = func(p *ui.Painter, x, y float32, c s.Color) {
		if base.paint != nil {
			base.paint(p, x, y, c)
		}
		if sup != nil && sup.paint != nil {
			sup.paint(p, x+base.w+kern, y-rise, c)
		}
		if sub != nil && sub.paint != nil {
			sub.paint(p, x+base.w+kern, y+drop, c)
		}
	}
	return box
}

// texBigOps are the operators TeX sets larger than the text around them.
var texBigOps = map[string]bool{"∑": true, "∏": true, "∐": true, "⋃": true, "⋂": true, "∫": true, "∬": true}

// limits sets an operator with its limits over and under it, as a display does.
func (st mstyle) limits(n *mnode) *mbox {
	opStyle := st
	if texBigOps[n.kids[0].text] {
		// A `Σ` is not a letter: KaTeX draws it from its size faces, the
		// display one a size and a half tall, and a text face has no glyph for
		// it at all — the formula used to fall back to the system's, thin and
		// too small beside the original's page.
		switch {
		case katexOK && st.display:
			opStyle.face, opStyle.size = katexSize2Family, st.size
		case katexOK:
			opStyle.face = katexSizeFamily
		case st.display:
			opStyle.size = st.size * 1.7
		default:
			opStyle.size = st.size * 1.2
		}
	}
	op := opStyle.box(n.kids[0])
	// The size faces' glyphs are taller than the box their metrics give: a Size2
	// `Σ` reaches 0.95 of the size above the baseline and 0.45 below, where the
	// face's ascent and descent stop at 0.85 and 0.35. Set from the box, the
	// upper limit floated above the glyph and the lower one ran into the line.
	switch opStyle.face {
	case katexSize2Family:
		op.h, op.d = st.size*0.95, st.size*0.45
	case katexSizeFamily:
		op.h, op.d = st.size*0.75, st.size*0.25
	}
	small := mstyle{font: st.font, size: st.size * 0.7, display: false}
	var up, down *mbox
	if n.kids[1] != nil {
		up = small.box(n.kids[1])
	}
	if n.kids[2] != nil {
		down = small.box(n.kids[2])
	}
	// TeX sets a limit's scripts tight against the operator; 0.12 left a visible
	// gap between `lim` and its subscript.
	gap := st.size * 0.06
	// A size face's glyph reaches further than the box its metrics give, and its
	// limits are set against that ink: a limit's box is mostly ascent, so the
	// two are placed by the ink they reach, not by the boxes they are laid out
	// in — anchored to the boxes, the upper limit sat on the operator's own top
	// and the lower one fell a line below it.
	inkTop, inkBottom := op.h, op.d
	// A limit keeps the same distance above and below the operator, as the
	// original's page shows: the two were set apart to different gaps, and the
	// sum looked lopsided.
	upGap, downGap := gap, gap
	if opStyle.face != "" {
		// Both limits sit a gap off the operator's ink: with the ink of each
		// side known, the gap is the same above and below, and the lower one
		// needs no negative offset to make up for a box's line room.
		upGap = st.size * 0.08
		downGap = st.size * 0.08
	}
	// A big operator is centred on the formula's axis, as TeX centres it: the
	// axis is 0.26 of the size above the baseline — where a fraction's bar is —
	// so the glyph's own baseline goes that far under the ink's centre, or the
	// whole sum hung below the bar it should straddle.
	shift := float32(0)
	if opStyle.face != "" {
		shift = (inkTop-inkBottom)/2 - st.size*0.26
	}
	w := op.w
	// The operator's own ink, raised onto the axis: the box holds what the
	// glyph reaches, not the shift it was set at on top of that.
	h := max(inkTop-shift, 0)
	d := shift + inkBottom
	upBase := float32(0)
	downBase := float32(0)
	if up != nil {
		w = max(w, up.w)
		// The upper limit's ink bottom sits a gap above the operator's ink
		// top, and the limit's own ink is what the box holds.
		upH, upD := up.ink()
		upBase = shift - inkTop - upGap - upD
		h = -upBase + upH
	}
	if down != nil {
		w = max(w, down.w)
		downH, downD := down.ink()
		downBase = shift + inkBottom + downGap + downH
		d = downBase + downD
	}
	// The ink the stack shows: the operator's, and the limits set against it.
	inkH, inkD := h, d
	if up != nil {
		upH, _ := up.ink()
		inkH = -upBase + upH
	}
	if down != nil {
		_, downD := down.ink()
		inkD = downBase + downD
	}
	box := &mbox{w: w, h: h, d: d, inkH: inkH, inkD: inkD}
	box.paint = func(p *ui.Painter, x, y float32, c s.Color) {
		if up != nil && up.paint != nil {
			up.paint(p, x+(w-up.w)/2, y+upBase, c)
		}
		if op.paint != nil {
			op.paint(p, x+(w-op.w)/2, y+shift, c)
		}
		if down != nil && down.paint != nil {
			down.paint(p, x+(w-down.w)/2, y+downBase, c)
		}
	}
	return box
}

// over sets a rule over its body, as \overline does.
func (st mstyle) over(n *mnode) *mbox {
	body := st.box(n)
	rule := max(st.size/18, 1)
	gap := st.size * 0.14
	box := &mbox{w: body.w, h: body.h + gap + rule, d: body.d}
	bh, bd := body.ink()
	box.inkH, box.inkD = bh+gap+rule, bd
	box.paint = func(p *ui.Painter, x, y float32, c s.Color) {
		paintRule(p, ui.Rect{X: x, Y: y - box.h, W: box.w, H: rule}, c)
		if body.paint != nil {
			body.paint(p, x, y, c)
		}
	}
	return box
}

// matrix sets rows of cells: the columns as wide as their widest cell, the rows
// as high as their tallest, with the delimiters the environment names.
func (st mstyle) matrix(n *mnode) *mbox {
	cell := mstyle{font: st.font, size: st.size * 0.94, display: false}
	boxes := make([][]*mbox, len(n.rows))
	cols, rows := 0, len(n.rows)
	for r, row := range n.rows {
		boxes[r] = make([]*mbox, len(row))
		cols = max(cols, len(row))
		for c, k := range row {
			boxes[r][c] = cell.box(k)
		}
	}
	if rows == 0 || cols == 0 {
		return &mbox{}
	}
	colW := make([]float32, cols)
	rowH := make([]float32, rows)
	rowD := make([]float32, rows)
	for r := range boxes {
		for c, b := range boxes[r] {
			if b == nil {
				continue
			}
			colW[c] = max(colW[c], b.w)
			rowH[r] = max(rowH[r], b.h)
			rowD[r] = max(rowD[r], b.d)
		}
	}
	colGap := st.size * 0.7
	rowGap := st.size * 0.35
	align := 0.0 // 0 is left; a matrix centres its cells
	if strings.HasPrefix(n.delim, "align") || n.delim == "cases" {
		align = 0
	} else {
		align = 0.5
	}
	width := 0.0
	for _, w := range colW {
		width += float64(w)
	}
	width += float64(colGap) * float64(cols-1)
	total := float64(0)
	for r := 0; r < rows; r++ {
		total += float64(rowH[r] + rowD[r])
		if r > 0 {
			total += float64(rowGap)
		}
	}
	// The formula's axis sits a little above the middle of the block, as TeX
	// sets a matrix around the axis of the line it is in.
	above := float32(total*0.55) + st.size*0.1
	depth := float32(total) - above + st.size*0.1
	pad := st.size * 0.28
	bracketW := st.size * 0.3
	var left, right float32
	switch n.delim {
	case "pmatrix", "bmatrix", "Bmatrix", "vmatrix", "Vmatrix":
		left, right = bracketW, bracketW
	case "cases":
		left = bracketW
	}
	box := &mbox{w: float32(width) + left + right + 2*pad, h: above, d: depth}
	box.paint = func(p *ui.Painter, x, y float32, c s.Color) {
		top := y - box.h
		bottom := y + box.d
		switch n.delim {
		case "matrix", "align", "aligned", "alignat", "gathered", "gather", "split", "array":
			// No delimiters.
		case "vmatrix", "Vmatrix":
			paintLine(p, x+pad/2, top, x+pad/2, bottom, max(st.size/18, 1), c)
			paintLine(p, x+box.w-pad/2, top, x+box.w-pad/2, bottom, max(st.size/18, 1), c)
		case "cases":
			paintLine(p, x+pad/2, top, x+pad/2, bottom, max(st.size/18, 1), c)
		default:
			st.delimiter(p, x+pad/2, top, bottom, c, true)
			st.delimiter(p, x+box.w-pad/2, top, bottom, c, false)
		}
		rowTop := top
		for r := 0; r < rows; r++ {
			baseline := rowTop + rowH[r]
			at := x + left + pad
			for ci := 0; ci < cols; ci++ {
				if ci < len(boxes[r]) && boxes[r][ci] != nil && boxes[r][ci].paint != nil {
					b := boxes[r][ci]
					off := (colW[ci] - b.w) * float32(align)
					b.paint(p, at+off, baseline, c)
				}
				at += colW[ci] + colGap
			}
			rowTop += rowH[r] + rowD[r] + rowGap
		}
	}
	return box
}

// delimiter draws a bracket as tall as the block beside it: parentheses as the
// glyph set tall, square brackets as their three strokes.
func (st mstyle) delimiter(p *ui.Painter, x, top, bottom float32, c s.Color, open bool) {
	h := bottom - top
	if h <= 0 {
		return
	}
	glyph := "("
	if !open {
		glyph = ")"
	}
	_, _, one := ui.MeasureText(st.font, st.size, 400, false, glyph)
	if one <= 0 {
		return
	}
	size := st.size * h / one
	draw, w, _ := ui.MeasureText(st.font, size, 400, false, glyph)
	// The bracket's top at the block's top: its climbing and its descent are
	// what make it as tall as the block.
	paintAt(p, draw, x-w/2, top, 0, c)
}
