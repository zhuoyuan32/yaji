package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The reference faces a formula is measured against: the same sizes the reading
// view and the editor lay formulas out in.
const (
	mathTestFont = "TsangerJinKai02"
	mathTestSize = float32(16)
)

func laid(t *testing.T, tex string, display bool) *mbox {
	t.Helper()
	b := laidOutTex(tex, mathTestFont, mathTestSize, display)
	if b == nil || b.empty() {
		t.Fatalf("%q was laid out as nothing", tex)
	}
	return b
}

// textHeight is how a line of the same face measures: what a formula drawn in a
// row would take.
func textHeight(s string) float32 {
	_, _, h := ui.MeasureText(mathTestFont, mathTestSize, 400, true, s)
	return h
}

func textWidth(s string) float32 {
	_, w, _ := ui.MeasureText(mathTestFont, mathTestSize, 400, true, s)
	return w
}

// A fraction is stacked: the numerator over a rule, the denominator under it, as
// KaTeX sets it — not a quotient written in a row. So it is taller than the row
// it would take, and narrower than that row's text.
func TestAFractionIsStacked(t *testing.T) {
	b := laid(t, `\frac{a+b}{c}`, true)
	row := textHeight("a+b/c")
	if b.h+b.d <= row {
		t.Fatalf("a fraction is %v high, no taller than the row it would take (%v)", b.h+b.d, row)
	}
	if b.w >= textWidth("(a+b)/c") {
		t.Fatalf("a fraction is %v wide, no narrower than the quotient written in a row (%v)", b.w, textWidth("(a+b)/c"))
	}
	// A fraction of a fraction is taller again: the box grows with what it
	// stacks, rather than setting the parts in a row.
	nested := laid(t, `\frac{\frac{a}{b}}{c}`, true)
	if nested.h+nested.d <= (b.h+b.d)*1.35 {
		t.Fatalf("a stacked fraction is %v high, not much taller than one fraction (%v)", nested.h+nested.d, b.h+b.d)
	}
}

// A radical covers its body: it is taller than the body alone and wider than it,
// and a body of two lines makes a taller radical than a body of one.
func TestARadicalCoversItsBody(t *testing.T) {
	body := laid(t, `x^2+y^2`, true)
	root := laid(t, `\sqrt{x^2+y^2}`, true)
	if root.h+root.d <= body.h+body.d {
		t.Fatalf("the radical is %v high, no taller than its body (%v)", root.h+root.d, body.h+body.d)
	}
	if root.w <= body.w {
		t.Fatalf("the radical is %v wide, no wider than its body (%v): nothing covers it", root.w, body.w)
	}
	tall := laid(t, `\sqrt{\frac{a}{b}}`, true)
	if tall.h+tall.d <= root.h+root.d {
		t.Fatalf("a radical over a fraction is %v high, no taller than one over a line (%v)", tall.h+tall.d, root.h+root.d)
	}
}

// A display sets a sum's limits over and under it, so the formula is taller than
// the same limits written beside it, and narrower.
func TestASumCarriesItsLimits(t *testing.T) {
	display := laid(t, `\sum_{i=1}^{n} i`, true)
	inline := laid(t, `\sum_{i=1}^{n} i`, false)
	if display.h+display.d <= inline.h+inline.d {
		t.Fatalf("a display sum is %v high, no taller than a line's (%v)", display.h+display.d, inline.h+inline.d)
	}
	row := textHeight("∑(i=1)(n)i")
	if display.h+display.d <= row {
		t.Fatalf("the limits are %v high in all, no taller than the row of glyphs (%v)", display.h+display.d, row)
	}
}

// A matrix is a block of rows: two lines where one cell is one, and as wide as
// its widest row.
func TestAMatrixHasItsRows(t *testing.T) {
	one := laid(t, `a`, true)
	two := laid(t, `\begin{pmatrix}a&b\\c&d\end{pmatrix}`, true)
	if two.h+two.d <= (one.h+one.d)*1.7 {
		t.Fatalf("a 2×2 matrix is %v high, no taller than one line (%v)", two.h+two.d, one.h+one.d)
	}
	if two.w <= one.w*2 {
		t.Fatalf("a 2×2 matrix is %v wide, no wider than one column (%v): the cells share it", two.w, one.w)
	}
	// The delimiters enclose it: wider than the cells alone.
	cells := laid(t, `\begin{matrix}a&b\\c&d\end{matrix}`, true)
	if two.w <= cells.w {
		t.Fatalf("the braced matrix is %v wide and the bare one %v: the brackets take no room", two.w, cells.w)
	}
}

// TeX leaves room around the glyphs it joins: a+b is not ab.
func TestARelationIsSpaced(t *testing.T) {
	joined := laid(t, `a+b`, true)
	tight := laid(t, `ab`, true)
	if joined.w <= tight.w+mathTestSize*0.3 {
		t.Fatalf("a+b is %v wide and ab %v: the + is set against what it joins", joined.w, tight.w)
	}
	start := laid(t, `=a`, true)
	both := laid(t, `a=a`, true)
	if start.w >= both.w-both.w/8 {
		t.Logf("a leading relation keeps its own side: %v", start.w)
	}
}

// The commands this version does not know still read as what is written, and a
// formula of nothing is nothing.
func TestWhatTheLayoutDoesNotKnowStillReads(t *testing.T) {
	b := laid(t, `\foo{x}`, true)
	if b.w <= 0 {
		t.Fatal("an unknown command vanished from the formula")
	}
	if laidOutTex("   ", mathTestFont, mathTestSize, true) != nil {
		t.Fatal("a formula of spaces was laid out")
	}
	// The dollars around a formula are not part of it.
	double := laid(t, `$$x+1$$`, true)
	bare := laid(t, `x+1`, true)
	if double.w != bare.w || double.h != bare.h {
		t.Fatalf("the dollars changed the formula: %v/%v against %v/%v", double.w, double.h, bare.w, bare.h)
	}
}

// whatPaints records what a box draws, in the order it draws it: the kind of
// what, where it goes, and how wide a rule is.
type whatPaint struct {
	kind    string
	x, y, w float32
}

func whatPaints(b *mbox) []whatPaint {
	var out []whatPaint
	mathTestPaint = func(kind string, x, y float32) {
		out = append(out, whatPaint{kind: kind, x: x, y: y})
	}
	defer func() { mathTestPaint = nil }()
	b.paint(nil, 0, 0, s.Color{})
	return out
}

// A fraction's bar lies between the numerator and the denominator: the bar above
// both parts is a bar with nothing under it — what 0.9.5 first drew, with the
// denominator on the numerator's side of the rule.
func TestAFractionsBarLiesBetweenItsParts(t *testing.T) {
	b := laid(t, `\frac{a}{b}`, true)
	marks := whatPaints(b)
	var texts, bars []whatPaint
	for _, m := range marks {
		switch m.kind {
		case "text":
			texts = append(texts, m)
		case "rule":
			bars = append(bars, m)
		}
	}
	if len(texts) != 2 || len(bars) != 1 {
		t.Fatalf("a fraction painted %d lines and %d rules: %v", len(texts), len(bars), marks)
	}
	if !(texts[0].y < bars[0].y && bars[0].y < texts[1].y) {
		t.Fatalf("the bar is not between the parts: numerator y=%v, bar y=%v, denominator y=%v",
			texts[0].y, bars[0].y, texts[1].y)
	}
	if texts[0].y >= 0 || texts[1].y <= 0 {
		t.Fatalf("the numerator is not above the baseline and the denominator below it: %v / %v",
			texts[0].y, texts[1].y)
	}
}

// A fraction's parts are set by the ink they show, so the two gaps about its bar
// are the same. A numerator with a subscript was measured by the subscript's
// whole line: its descent asked for the room a line takes, and the numerator sat
// a third of the size clear of the bar while the denominator nearly touched it.
func TestAFractionsPartsSitLevelAboutItsBar(t *testing.T) {
	const tex = `\frac{element_n}{time^n}`
	b := laid(t, tex, true)
	// Neither part reaches much past the size: a box's top is the axis, half a
	// rule, a gap and the part's ink, and a subscript's descent adds a fifth of
	// the size — not the whole line's room, which set the numerator a whole
	// size clear of the bar while the denominator nearly touched it.
	if limit := mathTestSize * 1.5; b.h > limit || b.d > limit {
		t.Fatalf("the fraction is %v above the baseline and %v under it, past %v either way: a part is set by its line, not its ink",
			b.h, b.d, limit)
	}
	// A numerator with a subscript and a denominator with a superscript reach
	// about as far from the bar, so the two halves of the box match: the
	// fraction reads level instead of hanging from the numerator.
	if diff := b.h - b.d; diff > mathTestSize*0.35 || diff < -mathTestSize*0.35 {
		t.Fatalf("the fraction reaches %v above the baseline and %v under it: its bar sits off centre", b.h, b.d)
	}
}

// A formula ignores the spaces it is written with, as TeX does: set as a space
// glyph they sat on top of the room a relation already gets, and the arrow of
// `\lim_{time \to \infty}` floated between two gaps a note would not write.
func TestAFormulaIgnoresItsSpaces(t *testing.T) {
	spaced := laid(t, `a = b`, false)
	tight := laid(t, `a=b`, false)
	if spaced.w != tight.w {
		t.Fatalf("`a = b` is %v wide and `a=b` %v: the spaces are set as glyphs", spaced.w, tight.w)
	}
	// The room a formula asks for by hand is not a glyph either: `\,` is a
	// third of the size and `\quad` a whole one.
	plain := laid(t, `ab`, false)
	thin := laid(t, `a\,b`, false)
	quad := laid(t, `a\quad b`, false)
	if got, want := thin.w-plain.w, mathTestSize*0.167; got < want-0.2 || got > want+0.2 {
		t.Fatalf("`a\\,b` is %v wider than `ab`, not %v: the thin space is not a thin space", got, want)
	}
	if got, want := quad.w-plain.w, mathTestSize*1; got < want-0.2 || got > want+0.2 {
		t.Fatalf("`a\\quad b` is %v wider than `ab`, not %v", got, want)
	}
}

// A radical's roof lies above its body, not through it.
func TestARadicalsRoofLiesAboveItsBody(t *testing.T) {
	b := laid(t, `\sqrt{ab}`, true)
	marks := whatPaints(b)
	var body, roof *whatPaint
	for i := range marks {
		switch marks[i].kind {
		case "rule":
			roof = &marks[i]
		case "text":
			if marks[i].y == 0 {
				body = &marks[i]
			}
		}
	}
	if roof == nil {
		t.Fatal("the radical drew no rule: nothing roofs its body")
	}
	if body != nil && roof.y >= body.y {
		t.Fatalf("the roof is at %v, not above the body at %v", roof.y, body.y)
	}
}

// A sum's limits go over and under it in a display, and beside it on a line.
func TestASumsLimitsGoOverAndUnder(t *testing.T) {
	display := whatPaints(laid(t, `\sum_{i=1}^{n}`, true))
	inline := whatPaints(laid(t, `\sum_{i=1}^{n}`, false))
	if len(display) == 0 || len(inline) == 0 {
		t.Fatal("a sum painted nothing")
	}
	// In a display something is above the operator and something below it: the
	// operator is the glyph whose y is 0.
	above, below := false, false
	for _, m := range display {
		if m.y < -1 {
			above = true
		}
		if m.y > 1 {
			below = true
		}
	}
	if !above || !below {
		t.Fatalf("a display sum has nothing over or under it: %v", display)
	}
	// On a line the limits sit beside it, the subscript only as low as a
	// subscript goes, not stacked under the operator.
	for _, m := range inline {
		if m.y > mathTestSize*0.3 {
			t.Fatalf("a line's sum put a limit over or under it: %v", m)
		}
	}
}

// A formula within a line is an object of the line, as tall as the box above the
// baseline and as deep as the box below it: a stacked fraction hangs under the
// line, which grows by its depth (ui/markdown's InlineObject).
func TestInlineMathIsAnObjectOfTheLine(t *testing.T) {
	a, _ := newUITest(t)
	obj, ok := a.mathInline(`\frac{1}{2}`, 16)
	if !ok {
		t.Fatal("a line's fraction was not made an object of the line")
	}
	if obj.Width <= 0 || obj.Height <= 0 || obj.Depth <= 0 {
		t.Fatalf("the object has no box: %v × %v, %v deep", obj.Width, obj.Height, obj.Depth)
	}
	plain, ok := a.mathInline(`x`, 16)
	if !ok {
		t.Fatal("a letter was not made an object of the line")
	}
	if obj.Height+obj.Depth <= plain.Height+plain.Depth {
		t.Fatalf("a fraction (%v) is no taller than a letter (%v): nothing is stacked",
			obj.Height+obj.Depth, plain.Height+plain.Depth)
	}
}

// A formula within a line reaches below the baseline as far as its box does, and
// the editor's line grows by that depth (Attachment.Depth): text under a line
// with a fraction in it is not run over.
func TestAnInlineFormulaReachesBelowTheBaseline(t *testing.T) {
	frac := mathAttachment(`\frac{1}{2}`, false)
	if frac == nil {
		t.Fatal("a line's fraction made no attachment")
	}
	if frac.Depth <= 0 {
		t.Fatalf("the attachment is %v deep: the fraction would be cut off by the line below", frac.Depth)
	}
	if frac.Height <= 0 || frac.Width <= 0 {
		t.Fatalf("the attachment has no box: %v × %v", frac.Width, frac.Height)
	}
	// A letter's box already reaches the font's descent; a fraction reaches
	// further, which is what the line has to hold.
	letter := mathAttachment(`x`, false)
	if frac.Depth <= letter.Depth {
		t.Fatalf("a fraction reaches %v below the baseline and a letter %v: nothing hangs under the line",
			frac.Depth, letter.Depth)
	}
}

// `lim`, `max` and their like are set upright, as TeX sets them: a variable is
// italic, an operator name is not.
func TestALimitIsSetUpright(t *testing.T) {
	st := mstyle{font: "", size: 12}
	if got := st.runItalic(&mnode{text: "lim", delim: "v"}); got {
		t.Fatal("lim was set italic")
	}
	if got := st.runItalic(&mnode{text: "x", delim: "v"}); !got {
		t.Fatal("a variable was set upright")
	}
}

// The radical is KaTeX_Main's surd, drawn on the body's own baseline: the face
// a formula asks for first, KaTeX_Math, has no `√` in it, and the text engine
// measures a glyph a face lacks with another face's — a tick without the arm a
// roof joins, which is what a root read as. Drawn a box's height above the
// body's baseline, the hook floated over the body instead of hanging under the
// roof.
func TestTheRadicalIsTheFacesSurdOnTheBodysBaseline(t *testing.T) {
	registerMathFonts()
	if got := mathSetFace(mathTestFont); got != katexMainFamily {
		t.Fatalf("the radical is taken from %q, not %q", got, katexMainFamily)
	}
	// KaTeX_Main's surd is 0.833 em across; a face without one measures
	// another face's, which this engine puts at 0.55 to 0.59.
	if _, w, _ := ui.MeasureText(katexMainFamily, 100, 400, false, "√"); w < 80 || w > 87 {
		t.Fatalf("`√` measures %v in %s: not that face's own surd", w, katexMainFamily)
	}
	marks := whatPaints(laid(t, `\sqrt{5}`, true))
	if len(marks) == 0 || marks[0].kind != "text" {
		t.Fatalf("the radical drew no glyph first: %v", marks)
	}
	if marks[0].y != 0 {
		t.Fatalf("the radical's baseline is %v off the body's: it does not hang from the roof", marks[0].y)
	}
}

// A lowercase Greek letter is a variable to TeX, set slanted: `\varphi` is an
// italic φ. Set upright, a formula of Greek letters read as a text face's.
func TestGreekLettersAreSetItalic(t *testing.T) {
	st := mstyle{font: mathTestFont, size: mathTestSize, display: true}
	p := &mparser{}
	if phi := p.command("varphi"); !st.runItalic(phi) {
		t.Fatal("\\varphi is set upright")
	}
	if gamma := p.command("Gamma"); st.runItalic(gamma) {
		t.Fatal("\\Gamma is set italic")
	}
}

// A display sum's limits sit clear of the operator: its box reaches past both
// ends of the glyph for them, where a sum set from the operator's own box put
// the upper limit on its top bar and the lower one a line below.
func TestASumsLimitsSitClearOfIt(t *testing.T) {
	registerMathFonts()
	size := float32(16)
	// The operator's own ink is centred on the formula's axis, 0.26 of the size
	// above the baseline: set by its own shift the other way, the whole sum
	// hangs below the bar it should straddle.
	st := mstyle{font: mathTestFont, size: size, display: true}
	op := st.limits(&mnode{kind: mLimits, kids: []*mnode{{kind: mRun, text: "∑"}, nil, nil}})
	if got, want := op.h-op.d, size*0.52; got < want-size*0.04 || got > want+size*0.04 {
		t.Fatalf("a sum's ink sits %v above the baseline, not %v: not centred on the axis", (op.h-op.d)/2, size*0.26)
	}
	b := laidOutTex(`\sum_{n=1}^{\infty}`, mathTestFont, size, true)
	// Its limits reach past both ends of that ink: a box that stopped at the
	// ink has no room for them.
	if b.h <= size*0.6 {
		t.Fatalf("a sum is %v high: no room over its upper limit", b.h)
	}
	if b.d <= size*1.0 {
		t.Fatalf("a sum is %v deep: no room under its lower limit", b.d)
	}
}
