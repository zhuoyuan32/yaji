package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A fence of mermaid, plantuml or markmap is drawn in the editor as the
// drawing it is, as the original's webview draws it, instead of as the code
// it is written as: the fence becomes one block, laid out and painted by the
// same code the reading view draws with. The note keeps its bytes — Markdown
// writes the fence back as it was — and ⌘3 shows the source to edit it.
//
// The block is a character in the text, as an image is: the caret steps over
// it and Backspace deletes it. Clicking the drawing opens its fence in a panel
// to edit it (editor_diagram_dialog.go).

// openDiagramSource opens the source of the drawing the user clicked; the app
// sets it, and nil leaves the block unclickable.
var openDiagramSource func(f *richtext.FenceText)

func init() {
	richtext.FenceBlock = func(info, text string) *richtext.Attachment {
		fence := &richtext.FenceText{Info: info, Text: text}
		// The reader's HTML is cut at a blank line, and a column layout has
		// blank lines in it: it reaches the editor as a fence of its own
		// (columnsToFences) and is drawn as the columns it means.
		if strings.EqualFold(strings.TrimSpace(fenceLanguage(info)), columnsFence) {
			return columnFenceAttachment(text)
		}
		build, ok := editorDiagram(fence)
		if !ok {
			return nil
		}
		at := &richtext.Attachment{Name: strings.TrimSpace(info), Data: fence}
		at.Element = func(width float32) ui.Element {
			return blockFaceFor(at, width, build, func() {
				if openDiagramSource != nil {
					openDiagramSource(fence)
				}
			})
		}
		return at
	}
}

// looksLikeMermaid reports whether a fence with no language holds a mermaid
// diagram: its first line is the header mermaid itself reads.
func looksLikeMermaid(text string) bool {
	first := strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
	lower := strings.ToLower(first)
	if lower == "graph" || lower == "flowchart" {
		return true
	}
	for _, prefix := range []string{"graph ", "graph\t", "flowchart ", "flowchart\t",
		"sequencediagram", "classdiagram", "statediagram", "erdiagram", "mindmap"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// editorDiagram returns what draws the fence, when this app draws it: a block
// as wide as the editor's text and as high as the drawing.
func editorDiagram(f *richtext.FenceText) (func(width float32) ui.Element, bool) {
	info, text := f.Info, f.Text
	// A fence written without a language is still a diagram when its own text
	// is one: the guide puts mermaid's header under a bare ```.
	if fenceLanguage(info) == "" && looksLikeMermaid(text) {
		info = "mermaid"
	}
	switch strings.ToLower(fenceLanguage(info)) {
	case "mermaid":
		// Only the flowchart this app lays out is drawn; anything else
		// (sequence diagrams, gantt charts) stays the code it is.
		chart := layoutFlowChart(parseMermaid(text))
		if len(chart.nodes) == 0 {
			// A sequence diagram or a pie chart: their sources name no node a
			// flow chart has.
			if seq := seqChartOf(text); seq != nil {
				return seqDiagramBlock(seq), true
			}
			if pie := pieChartOf(text); pie != nil {
				return pieBlockElement(pie), true
			}
			if g := ganttChartOf(text); g != nil {
				return ganttBlockElement(g), true
			}
			return nil, false
		}
		return diagramBlock(f, chart.width, chart.height, func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }, func() {
			for _, n := range chart.nodes {
				flowNodeBox(n)
			}
			for _, g := range chart.groups {
				flowGroupTitleText(g)
			}
			for _, l := range chart.labels {
				flowLabelChip(l)
			}
		}), true
	case "plantuml":
		// A state diagram first: its `-->` carries a label after a colon, and
		// the sequence reader would take the states for lifelines.
		if chart := plantStateChart(text); chart != nil {
			return flowChartBlock(f, chart), true
		}
		// An activity diagram next: it is the flow layout too, with diamonds
		// for the conditions and marks for start and stop.
		if chart := plantActivityChart(text); chart != nil {
			return flowChartBlock(f, chart), true
		}
		// A use case diagram next: its relations also carry a label after a
		// colon, so the sequence reader would take it for messages.
		if chart := plantUseCaseChart(text); chart != nil {
			return diagramBlock(f, chart.width, chart.height, func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) },
				func() { useCaseLabels(chart) }), true
		}
		// A component diagram next: components are rectangles with tabs, and
		// its `package` boxes ride the flow layout's groups.
		if chart := plantComponentChart(text); chart != nil {
			return flowChartBlock(f, chart), true
		}
		if looksLikePlantSequence(text) {
			if seq := plantSequenceChart(text); seq != nil {
				return seqDiagramBlock(seq), true
			}
		}
		boxes, relations := parseClassDiagram(text)
		if len(boxes) == 0 {
			return nil, false
		}
		chart := layoutClassChart(boxes, relations)
		return diagramBlock(f, chart.width, chart.height, func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }, func() {
			for _, box := range chart.boxes {
				classCard(box)
			}
			for _, l := range chart.labels {
				flowLabelChip(l)
			}
		}), true
	case "markmap":
		root := parseMarkmap(text)
		if len(root.children) == 0 {
			return nil, false
		}
		m := layoutMindMap(root)
		if len(m.nodes) == 0 {
			return nil, false
		}
		return diagramBlock(f, m.width, m.height, func(p *ui.Painter, r ui.Rect) { m.paint(p, r) }, func() {
			for _, n := range m.nodes {
				mindLabel(n)
			}
		}), true
	}
	return nil, false
}

// diagramBlock draws a chart at its own size, centered in the editor's text,
// with its labels as the elements they are, over what the chart paints. The
// fence's source comes under it while the user edits it, in the same block, and
// the note is not scrolled to show it: aligned by its end the scroll ran to the
// last line of the note (editor_diagram_source.go).
func diagramBlock(f *richtext.FenceText, w, h float32, paint func(p *ui.Painter, r ui.Rect), labels func()) func(float32) ui.Element {
	return func(float32) ui.Element {
		return ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(2, 0)).Children(func() {
			ui.Box().Style(s.Width(w), s.Height(h), s.MinWidth(w), s.NoShrink(true)).
				Draw(paint).
				Children(labels)
		})
	}
}

// paragraphAttachment is the attachment a paragraph is one of alone, which the
// editor draws as a block (richtext.blockAttachment).
func paragraphAttachment(p richtext.Paragraph) *richtext.Attachment {
	if len(p.Runs) != 1 {
		return nil
	}
	return p.Runs[0].Attributes.Attachment
}

// flowChartBlock draws a chart of the flow layout — a state diagram or an
// activity diagram — in a fence, with its boxes and its arrow labels.
func flowChartBlock(f *richtext.FenceText, chart *flowChart) func(float32) ui.Element {
	return diagramBlock(f, chart.width, chart.height, func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }, func() {
		for _, n := range chart.nodes {
			flowNodeBox(n)
		}
		// A group's title over its box: 0.9.20-0.9.22 left it out here, so a
		// component diagram's `package` box had no name on it.
		for _, g := range chart.groups {
			flowGroupTitleText(g)
		}
		for _, l := range chart.labels {
			flowLabelChip(l)
		}
	})
}
