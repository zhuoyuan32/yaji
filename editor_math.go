package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A formula is drawn in the editor where it is written, as the reading view
// draws it: the TeX read as the glyphs it names (texToUnicode), italic, in the
// body's own face and size, inside a box as wide as that text measures
// (ui.MeasureText). The line takes it as the word it is, so the caret steps
// over it and the selection covers it.
//
// The formula is a character in the text, as an image is: it is edited in 源码.
// A display formula, on lines of its own, is a block the editor centres.

// mathFace is the face the editor lays a formula out in: the body's, at the
// size the settings choose. The app sets it before it parses a note.
type mathFace struct {
	font string
	size float32
}

var currentMathFace = mathFace{font: "", size: 16}

// currentMathLeft says whether a display formula sits at the left of its block
// rather than centred: a slide does, the reading view does not.
var currentMathLeft bool

// mathAt lays formulas out at another size for the duration of fn: a slide draws
// its text at the deck's size, and its formulas have to grow with it (they used
// to stay at the editor's 16pt and looked tiny on a slide).
func mathAt(font string, size float32, left bool, fn func()) {
	prevFace, prevLeft := currentMathFace, currentMathLeft
	if size > 0 {
		currentMathFace.size = size
	}
	if font != "" {
		currentMathFace.font = font
	}
	// A slide puts its display formulas at the left of its column, as the
	// original's slide does; the reading view centres them, as KaTeX does.
	currentMathLeft = left
	defer func() { currentMathFace, currentMathLeft = prevFace, prevLeft }()
	fn()
}

// setMathFace is what the app calls as it opens a note.
func setMathFace(font string, size float32) {
	if size <= 0 {
		size = 16
	}
	currentMathFace = mathFace{font: font, size: size}
}

// reflowFormulas lays the open note out again in the face the settings chose:
// a formula's box is as wide as its glyphs measure at that size, so a change
// of font or size lays them out again.
func (a *notebookApp) reflowFormulas() {
	p := a.workspace.prefs.Peek()
	setMathFace(p.Font, float32(p.FontSize))
	n := a.current.Peek()
	if n == nil || n.source || n.doc == nil {
		return
	}
	raw := n.body()
	raw = strings.TrimPrefix(raw, n.prefix)
	n.doc = richtext.NewDocument(richtext.ParseMarkdown(raw))
	n.doc.SetSelection(0, 0)
	n.observed = n.doc.Version()
}

func init() {
	richtext.MathInline = func(tex string, display bool) *richtext.Attachment {
		if strings.TrimSpace(tex) == "" {
			return nil
		}
		return mathAttachment(tex, display)
	}
}

// displayAlign is how a display formula is placed across its block.
// displayAlign is how a display formula is placed across its block: at the
// left, as the original's page sets one — a centered formula puts the same
// formula in the middle of a wide window, far from the sentence that introduces
// it. A slide keeps its own left, set by mathAt.
func displayAlign() s.Alignment {
	return s.Start
}

// mathAttachment is the box a formula takes: a display is laid out as TeX lays
// it out (mathlayout.go) and centred as a block; one within a line is an
// attachment of the line's own size, as high above the baseline and as deep
// below it as the formula is — the line grows by its depth (Attachment.Depth,
// vendor patch 10), so a fraction in a line is stacked as a display's is.
func mathAttachment(tex string, display bool) *richtext.Attachment {
	f := currentMathFace
	if display {
		// A formula is set a size and a fifth up from the text around it: at
		// the text's own size its x-height read a fifth small (mathScale).
		size := f.size * mathScale
		text := texToUnicode(tex)
		// The block shows the page's own picture of the formula once the page has
		// painted one (editor_block_image.go), and this app's layout of the TeX
		// until then.
		at := &richtext.Attachment{Name: tex}
		// A press on the formula opens its TeX under it, as a drawing's press
		// opens its fence (editor_formula_source.go).
		edit := func() {
			if mt, ok := at.Data.(*richtext.MathText); ok && openFormulaSource != nil {
				openFormulaSource(mt)
			}
		}
		if b := laidOutTex(tex, f.font, size, true); b != nil {
			at.Element = func(w float32) ui.Element {
				return blockFaceFor(at, w, func(w float32) ui.Element {
					// The width the block gives is used, so a display formula can
					// sit at the left of the column instead of wherever its own
					// measured box lands.
					return ui.Row().Style(s.Width(w), s.MinWidth(w), s.Justify(displayAlign()), s.Padding(6, 0)).Children(func() {
						b.element(bodyInk)
					})
				}, edit)
			}
			return at
		}
		draw, w, h := ui.MeasureText(f.font, size, 400, true, text)
		at.Element = func(bw float32) ui.Element {
			return blockFaceFor(at, bw, func(bw float32) ui.Element {
				return ui.Row().Style(s.Width(bw), s.MinWidth(bw), s.Justify(displayAlign()), s.Padding(6, 0)).Children(func() {
					ui.Box().Style(s.Width(w), s.Height(h), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
						draw(p, r.X, r.Y+ui.TextBaseline(size, h), bodyInk)
					})
				})
			}, edit)
		}
		return at
	}
	if b := laidOutTex(tex, f.font, f.size*mathScale, false); b != nil {
		return &richtext.Attachment{
			Name:   tex,
			Width:  b.w,
			Height: b.h,
			Depth:  b.d,
			Draw: func(p *ui.Painter, r ui.Rect) {
				b.paint(p, r.X, r.Y+b.h, bodyInk)
			},
		}
	}
	text := texToUnicode(tex)
	draw, w, h := ui.MeasureText(f.font, f.size*mathScale, 400, true, text)
	return &richtext.Attachment{
		Name:   tex,
		Width:  w,
		Height: h,
		Draw: func(p *ui.Painter, r ui.Rect) {
			draw(p, r.X, r.Y+ui.TextBaseline(f.size*mathScale, h), bodyInk)
		},
	}
}
