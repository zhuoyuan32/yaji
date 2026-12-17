package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A footnote's mark is pressed to read what it stands for, as the reading
// view's popover does: the card shows the definition under the number the
// reader pressed, and closes on Escape or on the next edit.

// footnoteCard is the card open over the note: the label pressed, its text, and
// the point of the press in the window.
type footnoteCard struct {
	label string
	text  string
	at    ui.Point
	open  *ui.Signal[bool]
}

// footnoteCardOf is the app's one card, open or not.
func (a *notebookApp) footnoteCardOf() *footnoteCard {
	if a.foot == nil {
		a.foot = &footnoteCard{open: ui.NewSignal(false)}
	}
	return a.foot
}

// footnoteText finds the definition of a label in the note's own markdown: the
// card shows what the note says, so an edit is what it shows next time.
func footnoteText(body, label string) string {
	lines := strings.Split(body, "\n")
	want := "[^" + label + "]:"
	for i, raw := range lines {
		if !strings.HasPrefix(strings.TrimLeft(raw, " "), want) {
			continue
		}
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimLeft(raw, " "), want))
		// A definition's text runs on over the indented lines under it.
		for j := i + 1; j < len(lines); j++ {
			next := lines[j]
			if strings.TrimSpace(next) == "" || !(strings.HasPrefix(next, " ") || strings.HasPrefix(next, "\t")) {
				break
			}
			text += "\n" + strings.TrimSpace(next)
		}
		return text
	}
	return ""
}

// footnotePressed opens the card for a mark, and takes the press.
func (a *notebookApp) footnotePressed(n *editorSession, mark *richtext.Attachment, p ui.Point) bool {
	// A formula within a line is opened for editing the same way a footnote's
	// mark is opened for reading.
	if mt, ok := mark.Data.(*richtext.MathText); ok {
		if !mt.Display && openFormulaSource != nil {
			openFormulaSource(mt)
			return true
		}
	}
	ft, ok := mark.Data.(*richtext.FootnoteText)
	if !ok || n == nil {
		return false
	}
	text := footnoteText(n.body(), ft.Label)
	if strings.TrimSpace(text) == "" {
		return false
	}
	card := a.footnoteCardOf()
	card.label, card.text, card.at = ft.Label, text, p
	card.open.Set(true)
	return true
}

// closeFootnote shuts the card, as a note change or Escape does.
func (a *notebookApp) closeFootnote() {
	if a.foot != nil && a.foot.open.Peek() {
		a.foot.open.Set(false)
	}
}

// footnoteCardView draws the card under the mark pressed: the number it is,
// and the definition, on the paper's own colour with a hairline around it.
func (a *notebookApp) footnoteCardView(n *editorSession) {
	if a.foot == nil {
		return
	}
	card := a.foot
	if card == nil || !card.open.Get() || n == nil || n.doc == nil {
		return
	}
	// The card hangs under the mark, its left edge at the number pressed; it
	// stays inside the editor when the mark is near its right edge.
	caret, _ := n.doc.CaretRect()
	origin := n.ed.Bounds()
	width := float32(300)
	left := origin.X + caret.X
	if room := origin.X + n.ed.Bounds().W - width - 12; left > room {
		left = max(room, origin.X+12)
	}
	top := origin.Y + caret.Y + caret.H + 6
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(left), s.Top(top), s.Width(width),
		s.Padding(10, 14), s.Radius(10), s.Background(a.pageFill()),
		s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.10)),
	).Children(func() {
		ui.Text(card.text).Style(s.FontSize(13), s.LineHeight(1.55), s.TextColor(bodyInk))
	})
}
