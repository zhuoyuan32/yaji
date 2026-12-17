package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A drawing's source is edited where the drawing is: a press on the block opens
// the fence's text under it, in the same block, and the row grows by it — the
// block's height is what the editor measures, so the source is part of the
// note's text rather than a window over it (editor_diagram.go). 应用到笔记
// writes it back through editFence, which keeps the rest of the note as it was
// written.

// sourceHeight is how high a source area is; a long source scrolls within it.
const sourceHeight = 220

// diagramEditing is the app's state of the blocks, which the package-level
// FenceBlock hook draws with; main sets it at start.
var diagramEditing *diagramState

// diagramState is what the source area shows: the fence it edits, the text
// typed into it, its language, and the app that applies it.
type diagramState struct {
	open  *ui.Signal[bool]
	fence *ui.Signal[*richtext.FenceText]
	draft *ui.Signal[string]
	info  *ui.Signal[string]
	prefs *ui.Signal[preferences]
	app   *notebookApp
}

func newDiagramState() *diagramState {
	return &diagramState{open: ui.NewSignal(false), fence: ui.NewSignal[*richtext.FenceText](nil), info: ui.NewSignal("")}
}

// openDiagramSource opens the source of the drawing a press landed on.
func (a *notebookApp) openDiagramSource(f *richtext.FenceText) {
	n := a.current.Peek()
	if f == nil || n == nil || n.source || a.busy.Peek() || a.presenting.Peek() {
		return
	}
	a.diagram.info.Set(fenceLanguage(f.Info))
	// A signal of its own per opening: the area types into it, and one kept
	// from the last opening would show the text of the block before.
	a.diagram.draft = ui.NewSignal(f.Text)
	a.diagram.fence.Set(f)
	a.diagram.open.Set(true)
	// No scroll: the source opens under the drawing the press landed on, and
	// scrolling the note to make room for it twice moved the text under the
	// reader's hand — aligned by its end it ran to the note's last line.
}

// closeDiagramSource removes the area from the block.
func (a *notebookApp) closeDiagramSource() {
	a.diagram.open.Set(false)
	a.diagram.fence.Set(nil)
}

// applyDiagramSource writes what the area holds into the fence.
func (a *notebookApp) applyDiagramSource() {
	f, draft := a.diagram.fence.Peek(), a.diagram.draft
	a.closeDiagramSource()
	if f == nil || draft == nil {
		return
	}
	a.editFence(f, draft.Peek())
}

// diagramPanel draws the fence's text in a card over the note, under the
// drawing pressed: the block keeps its height, so nothing the editor follows
// moves, and the source is where the press landed. The card's own signal is
// read first, or the frame that draws it would not depend on anything.
func (a *notebookApp) diagramPanel(n *editorSession) {
	st := a.diagram
	if st == nil || !st.open.Get() {
		return
	}
	if st.draft == nil || n == nil || n.doc == nil {
		return
	}
	caret, _ := n.doc.CaretRect()
	origin := n.ed.Bounds()
	p := preferences{}
	if st.prefs != nil {
		p = st.prefs.Peek()
	}
	width := float32(520)
	left := origin.X + caret.X
	if room := origin.X + n.ed.Bounds().W - width - 12; left > room {
		left = max(room, origin.X+12)
	}
	top := origin.Y + caret.Y + 24
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(left), s.Top(top), s.Width(width), s.Gap(8),
		s.Padding(10, 12), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.10)),
		s.Background(panelFill),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(tr("图源码")).Style(muted, s.FontSize(12))
			ui.Text(st.info).Style(muted, s.FontSize(12))
			ui.Box().Style(s.Grow(1))
			ui.Button(tr("取消")).OnClick(st.close)
			ui.Button(tr("应用到笔记")).OnClick(st.apply).Disabled(st.busy())
		})
		ui.TextArea(st.draft).Label(tr("图源码")).
			Style(s.Height(180), s.Width(s.Fill), s.Radius(6),
				s.Font(codeFaceOf(p)), s.FontSize(13),
				s.Background(white), s.TextColor(ink))
	})
}

// close and apply are what the area's buttons do, for the block to reach the app
// that holds it.
func (st *diagramState) close() {
	if st.app != nil {
		st.app.closeDiagramSource()
	}
}

func (st *diagramState) apply() {
	if st.app != nil {
		st.app.applyDiagramSource()
	}
}

// busy is whether the app is writing the note, which the button follows.
func (st *diagramState) busy() *ui.Signal[bool] {
	if st.app == nil {
		return ui.NewSignal(false)
	}
	return st.app.busy
}
