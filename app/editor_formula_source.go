package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A formula's TeX is edited where the formula is, as a drawing's source is: a
// press on a display formula opens its TeX under it, in the same block, and
// 应用到笔记 writes it back through the note's own text — the rest of the note
// stays as it was written. A formula within a line opens the same area from a
// press on its box (EditorOptions.OnAttachment).

// mathEditing is the state of the formula being edited, which the package-level
// MathInline hook draws with; main sets it at start.
var mathEditing *mathState

// openFormulaSource opens the TeX of the formula a press landed on.
var openFormulaSource func(mt *richtext.MathText)

// mathState is what the card shows: the formula it edits, the text typed into
// it, whether it is open, and the app that applies it.
type mathState struct {
	math  *ui.Signal[*richtext.MathText]
	draft *ui.Signal[string]
	open  *ui.Signal[bool]
	app   *notebookApp
	prefs *ui.Signal[preferences]
}

func newMathState() *mathState {
	return &mathState{math: ui.NewSignal[*richtext.MathText](nil), open: ui.NewSignal(false)}
}

// openMathSource opens the source of the formula a press landed on.
func (a *notebookApp) openMathSource(mt *richtext.MathText) {
	n := a.current.Peek()
	if mt == nil || n == nil || n.source || a.busy.Peek() || a.presenting.Peek() {
		return
	}
	if a.math == nil {
		a.math = newMathState()
	}
	// A signal of its own per opening: the area types into it, and one kept
	// from the last opening would show the formula before.
	a.math.draft = ui.NewSignal(mt.TeX)
	a.math.math.Set(mt)
	a.math.open.Set(true)
}

// closeMathSource shuts the card.
func (a *notebookApp) closeMathSource() {
	if a.math != nil && a.math.open.Peek() {
		a.math.open.Set(false)
	}
}

// applyMathSource writes what the area holds into the note.
func (a *notebookApp) applyMathSource() {
	mt, draft := a.math.math.Peek(), a.math.draft
	a.closeMathSource()
	if mt == nil || draft == nil {
		return
	}
	a.editMath(mt, draft.Peek())
}

// editMath writes TeX into the formula and lays the note out again. It replaces
// the formula in the note's own text, not the document's Markdown, which
// normalises what the note wrote by hand.
func (a *notebookApp) editMath(mt *richtext.MathText, tex string) bool {
	n := a.current.Peek()
	if mt == nil || n == nil || n.source || n.doc == nil {
		return false
	}
	tex = strings.TrimRight(tex, "\n")
	if tex == mt.TeX {
		return true
	}
	ordinal := mathOrdinal(n.doc.Text(), mt)
	old := mt.Markdown()
	mt.TeX = tex
	fresh := mt.Markdown()
	body := n.body()
	if next, ok := replaceOccurrence(body, old, fresh, ordinal); ok {
		body = next
	} else {
		body = n.doc.Text().Markdown()
		if strings.HasSuffix(n.original, "\n") && !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
	}
	// The note's own trailing newline is the session's to keep (body()): a
	// newline inserted here as well came out twice.
	n.doc = richtext.NewDocument(richtext.ParseMarkdown(body))
	n.observed = n.doc.Version() + 1
	a.edited(n)
	a.epoch.Update(func(v int) int { return v + 1 })
	return true
}

// mathParagraph is the paragraph index of a formula in the text of a note.
func mathParagraph(t richtext.Text, mt *richtext.MathText) (int, bool) {
	for i, p := range t.Paragraphs() {
		if at := paragraphAttachment(p); at != nil && at.Data == any(mt) {
			return i, true
		}
	}
	return 0, false
}

// mathOrdinal is which of the document's formulas, among those written the same
// way, mt is: the first the note's text holds is 0.
func mathOrdinal(t richtext.Text, mt *richtext.MathText) int {
	old := mt.Markdown()
	n := 0
	for _, p := range t.Paragraphs() {
		at := paragraphAttachment(p)
		if at == nil {
			continue
		}
		if at.Data == any(mt) {
			return n
		}
		if g, ok := at.Data.(*richtext.MathText); ok && g.Markdown() == old {
			n++
		}
	}
	return n
}

// mathPanel draws the formula's TeX in a card over the note, under the formula
// pressed: the block keeps its height, and a formula within a line — which has
// no block of its own — opens the same card.
func (a *notebookApp) mathPanel(n *editorSession) {
	st := a.math
	if st == nil || !st.open.Get() || st.draft == nil || n == nil || n.doc == nil {
		return
	}
	// Without a caret rect yet (a note whose layout has not run), the card
	// opens at the top of the text rather than not at all.
	caret, _ := n.doc.CaretRect()
	origin := n.ed.Bounds()
	p := preferences{}
	if st.prefs != nil {
		p = st.prefs.Peek()
	}
	width := float32(380)
	left := origin.X + caret.X
	if room := origin.X + n.ed.Bounds().W - width - 12; left > room {
		left = max(room, origin.X+12)
	}
	top := origin.Y + caret.Y + caret.H + 6
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(left), s.Top(top), s.Width(width), s.Gap(8),
		s.Padding(10, 12), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.10)),
		s.Background(panelFill),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(tr("公式源码")).Style(muted, s.FontSize(12))
			ui.Box().Style(s.Grow(1))
			ui.Button(tr("取消")).OnClick(st.close)
			ui.Button(tr("应用到笔记")).OnClick(st.apply).Disabled(st.busy())
		})
		ui.TextArea(st.draft).Label(tr("公式源码")).
			Style(s.Height(110), s.Width(s.Fill), s.Radius(6),
				s.Font(codeFaceOf(p)), s.FontSize(13),
				s.Background(white), s.TextColor(ink))
	})
}

func (st *mathState) close() {
	if st.app != nil {
		st.app.closeMathSource()
	}
}

func (st *mathState) apply() {
	if st.app != nil {
		st.app.applyMathSource()
	}
}

func (st *mathState) busy() *ui.Signal[bool] {
	if st.app == nil {
		return ui.NewSignal(false)
	}
	return st.app.busy
}
