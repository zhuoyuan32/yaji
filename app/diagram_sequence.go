package main

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Mermaid's sequence diagram, drawn in Go: the participants across the top with
// their lifelines under them, and the messages, notes and frames — loop, alt and
// their like — down the chart in the order they are written.
//
// What it reads: `participant`/`actor` with `as`, `A->>B: text` with the dashed,
// crossed and open forms, `A->>A:` for a message to oneself, `Note over/left
// of/right of`, and the blocks `loop`, `alt` (with `else`), `opt`, `par`,
// `critical` and `break`, each closed by `end`. What it leaves out: activation
// bars, `autonumber`, `title`, and `rect`.

// seqArrow is how a message's arrow is drawn.
type seqArrow int

const (
	seqSolid  seqArrow = iota // ->>, ->: a solid line and a filled head
	seqDashed                 // -->>, -->: a dashed line
	seqCross                  // -x, --x: a solid line and a cross
	seqOpen                   // -), --): a solid line and an open head
)

// seqParticipant is one column of the chart.
type seqParticipant struct {
	id, label string
	x, w      float32
}

// seqMessage is one arrow across the chart.
type seqMessage struct {
	from, to int
	text     string
	arrow    seqArrow
	y        float32
}

// seqNote is a note over the lifelines, or beside one of them.
type seqNote struct {
	a, b   int // the participants it reaches
	text   string
	over   bool
	left   bool
	lines  []string
	x0, x1 float32
	y, h   float32
	// before is the message the note comes before, in the order written: a
	// note takes rows of its own, and the messages after it start lower.
	before int
}

// seqDivider is an `else` or an `and` inside a frame.
type seqDivider struct {
	label string
	at    int // the message row it is drawn above
	y     float32
}

// seqFrame is a block of the chart.
type seqFrame struct {
	label    string
	from, to int // the message rows it holds, inclusive; to < from for none
	dividers []seqDivider
	depth    int
	x0, x1   float32
	y, h     float32
}

// seqActivation is a bar on one lifeline, from the message that activated it to
// the one that ended the activation.
type seqActivation struct {
	participant int
	// from and to are message counts: the bar covers the messages written
	// between them, which is how `activate`/`deactivate` bracket them.
	from, to int
	y0, y1   float32
}

// seqChart is a sequence diagram, laid out and ready to draw.
type seqChart struct {
	participants []seqParticipant
	messages     []seqMessage
	notes        []seqNote
	frames       []seqFrame
	// activations are the `activate`/`deactivate` bars on the lifelines.
	activations []seqActivation
	// title is the chart's own `title` line, drawn above the participants.
	title  string
	titleH float32
	header float32
	bottom float32
	width  float32
	height float32
}

const (
	seqFontSize = 12.5
	seqTextSize = 11.5
	seqLineH    = seqTextSize * 1.35
	seqHeader   = 30
	seqRow      = 42
	seqSelfRow  = 46
	seqColGap   = 44
	seqMargin   = 8
	seqFrameTab = 15
	seqFramePad = 10
	seqNotePad  = 7
	// seqRowLabel is how much room a message's text takes over its arrow.
	seqRowLabel = 6
)

// seqNoteFill and seqNoteLine are a note's plate, as Mermaid's own yellow note is
// a plate of its own on this app's paper.
var (
	seqNoteFill = s.LightDark(s.Hex("#FBF3D5"), s.Hex("#3A3524"))
	seqNoteLine = s.LightDark(s.Hex("#1F1E1C").Alpha(.14), s.Hex("#FFFFFF").Alpha(.14))
)

// seqArrowOf finds the arrow of a message line, between its two ends.
func seqArrowOf(line string) (from, to string, arrow seqArrow, ok bool) {
	for _, v := range []struct {
		mark  string
		arrow seqArrow
	}{
		{"-->>", seqDashed}, {"->>", seqSolid}, {"-->", seqDashed}, {"->", seqSolid},
		{"--x", seqCross}, {"-x", seqCross}, {"--)", seqOpen}, {"-)", seqOpen},
	} {
		if at := strings.Index(line, v.mark); at >= 0 {
			return strings.TrimSpace(line[:at]), strings.TrimSpace(line[at+len(v.mark):]), v.arrow, true
		}
	}
	return "", "", seqSolid, false
}

// parseSequence reads a `sequenceDiagram`, or returns nil when the source is not
// one. It reads names as it goes: a participant a message names is one, and the
// first `participant` line that names it gives its label.
func parseSequence(src string) *seqChart {
	chart := &seqChart{header: seqHeader}
	index := map[string]int{}
	label := map[string]string{}
	var order []string
	add := func(id string) int {
		id = strings.TrimSpace(id)
		if id == "" {
			return -1
		}
		if i, ok := index[id]; ok {
			return i
		}
		index[id] = len(order)
		order = append(order, id)
		return index[id]
	}
	var open []int
	// active holds, per participant, the message count each `activate` opened:
	// a `deactivate` closes the innermost one.
	active := map[int][]int{}
	// autonumber numbers the messages from a number, by a step.
	autoNum, numAt, numStep := false, 1, 1
	number := func(text string) string {
		if !autoNum {
			return text
		}
		label := strconv.Itoa(numAt)
		if text != "" {
			label += ". " + text
		}
		numAt += numStep
		return label
	}
	seq := false
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "%%") {
			continue
		}
		lower := strings.ToLower(line)
		if !seq {
			seq = strings.HasPrefix(strings.ReplaceAll(lower, " ", ""), "sequencediagram")
			continue
		}
		switch {
		case strings.HasPrefix(lower, "participant ") || strings.HasPrefix(lower, "actor "):
			rest := strings.TrimSpace(line[strings.IndexByte(line, ' ')+1:])
			id, name := rest, rest
			if at := strings.Index(strings.ToLower(rest), " as "); at >= 0 {
				id, name = strings.TrimSpace(rest[:at]), strings.TrimSpace(rest[at+len(" as "):])
			}
			add(id)
			label[id] = plainLabel(name)
			continue
		case strings.HasPrefix(lower, "note "):
			if n, ok := seqNoteOf(line, add); ok {
				n.before = len(chart.messages)
				chart.notes = append(chart.notes, n)
			}
			continue
		case strings.HasPrefix(lower, "autonumber"):
			// `autonumber`, or `autonumber 10 5`: from ten, by five.
			autoNum, numAt, numStep = true, 1, 1
			if fields := strings.Fields(line); len(fields) > 1 {
				if n, err := strconv.Atoi(fields[1]); err == nil {
					numAt = n
				}
				if len(fields) > 2 {
					if n, err := strconv.Atoi(fields[2]); err == nil && n > 0 {
						numStep = n
					}
				}
			}
			continue
		case strings.HasPrefix(lower, "title "):
			chart.title = strings.TrimSpace(line[len("title "):])
			continue
		case strings.HasPrefix(lower, "activate ") || strings.HasPrefix(lower, "deactivate "):
			verb := "activate"
			id := strings.TrimSpace(line[len("deactivate "):])
			if strings.HasPrefix(lower, "activate ") {
				id = strings.TrimSpace(line[len("activate "):])
			} else {
				verb = "deactivate"
			}
			if i, ok := index[id]; ok {
				if verb == "activate" {
					active[i] = append(active[i], len(chart.messages))
				} else if n := len(active[i]); n > 0 {
					// A `deactivate` closes the innermost bar of that lifeline.
					chart.activations = append(chart.activations, seqActivation{
						participant: i, from: active[i][n-1], to: len(chart.messages),
					})
					active[i] = active[i][:n-1]
				}
			}
			continue
		case strings.HasPrefix(lower, "rect "), strings.HasPrefix(lower, "box "):
			continue
		case seqFrameStart(lower):
			chart.frames = append(chart.frames, seqFrame{label: line, from: len(chart.messages), to: len(chart.messages) - 1, depth: len(open)})
			open = append(open, len(chart.frames)-1)
			continue
		case strings.HasPrefix(lower, "else"), strings.HasPrefix(lower, "and "):
			if n := len(open); n > 0 {
				f := &chart.frames[open[n-1]]
				f.dividers = append(f.dividers, seqDivider{label: line, at: len(chart.messages)})
			}
			continue
		case lower == "end" || strings.HasPrefix(lower, "end "):
			if n := len(open); n > 0 {
				chart.frames[open[n-1]].to = len(chart.messages) - 1
				open = open[:n-1]
			}
			continue
		}
		from, to, arrow, ok := seqArrowOf(line)
		if !ok {
			continue
		}
		text := ""
		if at := strings.Index(to, ":"); at >= 0 {
			text, to = strings.TrimSpace(to[at+1:]), strings.TrimSpace(to[:at])
		} else if at := strings.Index(from, ":"); at >= 0 {
			// A message to oneself writes its colon against its own arrow.
			text, from = strings.TrimSpace(from[at+1:]), strings.TrimSpace(from[:at])
		}
		f, t := add(from), add(to)
		if f < 0 || t < 0 {
			continue
		}
		chart.messages = append(chart.messages, seqMessage{from: f, to: t, text: number(plainLabel(text)), arrow: arrow})
	}
	if !seq || len(order) == 0 {
		return nil
	}
	for _, id := range order {
		name := label[id]
		if name == "" {
			name = id
		}
		chart.participants = append(chart.participants, seqParticipant{id: id, label: name})
	}
	return chart
}

// seqFrameStart reports whether a line opens a block of the chart.
func seqFrameStart(lower string) bool {
	for _, word := range []string{"loop", "alt", "opt", "par", "critical", "break"} {
		if strings.HasPrefix(lower, word+" ") || lower == word {
			return true
		}
	}
	return false
}

// seqNoteOf reads a note's line; the participants it reaches are made ones when
// they were not declared.
func seqNoteOf(line string, add func(string) int) (seqNote, bool) {
	var n seqNote
	rest := strings.TrimSpace(line[len("Note"):])
	switch lower := strings.ToLower(rest); {
	case strings.HasPrefix(lower, "over "):
		n.over = true
		rest = strings.TrimSpace(rest[len("over "):])
	case strings.HasPrefix(lower, "left of "):
		n.left = true
		rest = strings.TrimSpace(rest[len("left of "):])
	case strings.HasPrefix(lower, "right of "):
		rest = strings.TrimSpace(rest[len("right of "):])
	default:
		return n, false
	}
	text := ""
	if at := strings.Index(rest, ":"); at >= 0 {
		text, rest = strings.TrimSpace(rest[at+1:]), strings.TrimSpace(rest[:at])
	}
	names := splitSeqNames(rest)
	if len(names) == 0 {
		return n, false
	}
	n.text = plainLabel(text)
	n.a = add(names[0])
	n.b = n.a
	if len(names) > 1 {
		n.b = add(names[len(names)-1])
	}
	if n.a < 0 || n.b < 0 {
		return n, false
	}
	if n.a > n.b {
		n.a, n.b = n.b, n.a
	}
	return n, true
}

// splitSeqNames splits the participants a note reaches.
func splitSeqNames(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// layout sizes and places everything: the columns, the rows, the notes, then the
// frames around the rows they hold.
func (c *seqChart) layout() {
	if len(c.participants) == 0 {
		return
	}
	// The columns: as wide as a participant's name, and as far apart as the
	// longest message between two neighbours needs.
	for i := range c.participants {
		p := &c.participants[i]
		p.w = max(flowTextWidth(p.label, seqFontSize)+24, 84)
	}
	gap := func(i int) float32 {
		need := float32(seqColGap)
		for _, m := range c.messages {
			if m.from == m.to {
				continue
			}
			if (m.from == i && m.to == i+1) || (m.from == i+1 && m.to == i) {
				need = max(need, flowTextWidth(m.text, seqTextSize)+18)
			}
		}
		return need
	}
	// The chart keeps room at its edges for the deepest frame around its rows,
	// and for a note that reaches out past the first column.
	depth := 0
	for _, f := range c.frames {
		depth = max(depth, f.depth+1)
	}
	if c.title != "" {
		c.titleH = seqTextSize * 1.6
	}
	c.header = seqHeader + c.titleH
	left := float32(seqMargin + seqFramePad + depth*6)
	x := left
	for i := range c.participants {
		if i > 0 {
			x += gap(i - 1)
		}
		c.participants[i].x = x
		x += c.participants[i].w
	}
	width := x
	centre := func(i int) float32 { return c.participants[i].x + c.participants[i].w/2 }

	// The rows, in the order they were written: a note takes its own height,
	// and the messages after it start below it.
	y := c.header + 18
	note := 0
	placeNotes := func(before int) {
		for note < len(c.notes) && c.notes[note].before <= before {
			n := &c.notes[note]
			n.lines = strings.Split(n.text, "\n")
			n.h = float32(len(n.lines))*seqLineH + 2*seqNotePad
			n.y = y
			y += n.h + 10
			note++
		}
	}
	rows := make([]float32, len(c.messages))
	for i, m := range c.messages {
		placeNotes(i)
		y += seqLineH + seqRowLabel
		rows[i] = y
		c.messages[i].y = y
		if m.from == m.to {
			y += seqSelfRow
		} else {
			y += seqRow - seqLineH - seqRowLabel
		}
	}
	placeNotes(len(c.messages))
	c.bottom = y + 12

	// The activation bars: from the message that opened them to the one that
	// closed them. A bar with no room at all still shows as a short block.
	for i := range c.activations {
		a := &c.activations[i]
		switch {
		case a.from <= 0:
			a.y0 = c.header + 6
		default:
			a.y0 = rows[a.from-1]
		}
		switch {
		case a.to > a.from && a.to-1 < len(rows):
			a.y1 = rows[a.to-1] + 8
		default:
			a.y1 = a.y0 + 12
		}
		a.y1 = min(a.y1, c.bottom-4)
	}

	// Where the notes stand across the chart: over the lifelines they reach,
	// or beside one of them.
	for i := range c.notes {
		n := &c.notes[i]
		nw := flowTextWidth(n.text, seqTextSize) + 2*seqNotePad + 6
		switch {
		case n.over:
			// A note over two lifelines spans both, and one over a single
			// lifeline is as wide as its text.
			left, right := centre(n.a), centre(n.b)
			if n.a == n.b {
				n.x0, n.x1 = left-nw/2, left+nw/2
			} else {
				mid := (left + right) / 2
				half := max(nw, right-left+40) / 2
				n.x0, n.x1 = mid-half, mid+half
			}
			// A note over the first or the last lifeline reaches into the
			// chart's own margin: the chart is sized to hold it.
		case n.left:
			n.x0, n.x1 = centre(n.a)-nw-14, centre(n.a)-14
		default:
			n.x0, n.x1 = centre(n.a)+14, centre(n.a)+14+nw
		}
	}

	// The frames wrap the rows they hold, and their own padding: an outer frame
	// is drawn further out than the one inside it.
	for i := range c.frames {
		f := &c.frames[i]
		from, to := f.from, f.to
		if from >= len(rows) {
			from = len(rows) - 1
		}
		if to >= len(rows) {
			to = len(rows) - 1
		}
		top := float32(seqHeader + 6)
		if from >= 0 && from < len(rows) {
			top = rows[from] - seqLineH - seqRowLabel - 8
		}
		bottom := c.bottom
		if to >= 0 && to < len(rows) {
			// A row's own room, and a gap under it: two blocks in a row keep
			// their borders apart, not merged into one region.
			bottom = rows[to] + 8
			if c.messages[to].from == c.messages[to].to {
				bottom = rows[to] + seqSelfRow
			}
		}
		pad := float32(seqFramePad + f.depth*6)
		f.x0 = left - pad
		f.x1 = width + pad
		f.y = top - seqFrameTab - pad
		f.h = bottom + pad - f.y
		for j := range f.dividers {
			d := &f.dividers[j]
			at := d.at
			if at >= len(rows) {
				at = len(rows) - 1
			}
			if at >= 0 && at < len(rows) {
				d.y = rows[at] - seqLineH - seqRowLabel
			} else {
				d.y = bottom - pad/2
			}
		}
	}
	c.width = width + pad0(depth) + seqMargin
	c.height = c.bottom + 2*seqMargin
	for _, f := range c.frames {
		c.width = max(c.width, f.x1+seqMargin)
		c.height = max(c.height, f.y+f.h+seqMargin)
	}

}

// paint draws what the elements beside it cannot: the lifelines, the arrows, the
// notes' plates and the frames' borders.
func (c *seqChart) paint(p *ui.Painter, box ui.Rect) {
	ox, oy := box.X, box.Y
	line := float32(1)
	frames := append([]seqFrame(nil), c.frames...)
	for i := 1; i < len(frames); i++ {
		for j := i; j > 0 && frames[j-1].depth > frames[j].depth; j-- {
			frames[j-1], frames[j] = frames[j], frames[j-1]
		}
	}
	for _, f := range frames {
		r := ui.Rect{X: ox + f.x0, Y: oy + f.y, W: f.x1 - f.x0, H: f.h}
		p.Fill(r, flowGroupFill, 4)
		p.Border(r, flowGroupLine, 1, 4)
		for _, d := range f.dividers {
			p.Line(ox+f.x0, oy+d.y, ox+f.x1, oy+d.y, 1, flowGroupLine)
		}
	}
	for _, part := range c.participants {
		x := ox + part.x + part.w/2
		p.Line(x, oy+c.header, x, oy+c.bottom, line, flowEdgeColor.Alpha(.55))
	}
	for _, a := range c.activations {
		// A bar is a narrow plate on its lifeline, as PlantUML and Mermaid draw
		// one: the messages pass over it.
		x := ox + c.participants[a.participant].x + c.participants[a.participant].w/2
		r := ui.Rect{X: x - 5, Y: oy + a.y0, W: 10, H: max(a.y1-a.y0, 8)}
		p.Fill(r, white, 2)
		p.Border(r, flowInk, 1, 2)
	}
	for _, n := range c.notes {
		r := ui.Rect{X: ox + n.x0, Y: oy + n.y, W: n.x1 - n.x0, H: n.h}
		p.Fill(r, seqNoteFill, 4)
		p.Border(r, seqNoteLine, 1, 4)
	}
	for _, m := range c.messages {
		c.paintMessage(p, m, ox, oy, line)
	}
}

// paintMessage draws one arrow, and the loop of a message to oneself.
func (c *seqChart) paintMessage(p *ui.Painter, m seqMessage, ox, oy, line float32) {
	from, to := c.participants[m.from], c.participants[m.to]
	y := oy + m.y
	if m.from == m.to {
		x := ox + from.x + from.w/2
		var path ui.Path
		path.MoveTo(x, y)
		path.LineTo(x+24, y)
		path.LineTo(x+24, y+18)
		path.LineTo(x+6, y+18)
		if m.arrow == seqDashed {
			p.Line(x, y, x+24, y, line, flowEdgeColor)
			p.Line(x+24, y, x+24, y+18, line, flowEdgeColor)
			p.Line(x+24, y+18, x+6, y+18, line, flowEdgeColor)
		} else {
			p.StrokePath(&path, line, flowEdgeColor)
		}
		c.arrowHead(p, ui.Point{X: x + 6, Y: y + 18}, ui.Point{X: x + 16, Y: y + 18}, m.arrow)
		return
	}
	x0 := ox + from.x + from.w/2
	x1 := ox + to.x + to.w/2
	if m.arrow == seqDashed {
		r := ui.Rect{X: min(x0, x1), Y: y - line/2, W: abs32(x1 - x0), H: line}
		p.StrokeDashed(r, flowEdgeColor, 0, line)
	} else {
		p.Line(x0, y, x1, y, line, flowEdgeColor)
	}
	dir := float32(1)
	if x1 < x0 {
		dir = -1
	}
	c.arrowHead(p, ui.Point{X: x1, Y: y}, ui.Point{X: x1 - dir*9, Y: y}, m.arrow)
}

// arrowHead draws the end of an arrow: a filled head, an open one, or a cross.
func (c *seqChart) arrowHead(p *ui.Painter, at, back ui.Point, arrow seqArrow) {
	switch arrow {
	case seqCross:
		p.Line(at.X-4, at.Y-4, at.X+4, at.Y+4, 1.4, flowEdgeColor)
		p.Line(at.X-4, at.Y+4, at.X+4, at.Y-4, 1.4, flowEdgeColor)
		return
	case seqOpen:
		p.Line(at.X, at.Y, back.X, back.Y-4, 1.2, flowEdgeColor)
		p.Line(at.X, at.Y, back.X, back.Y+4, 1.2, flowEdgeColor)
		return
	}
	var path ui.Path
	path.MoveTo(at.X, at.Y)
	path.LineTo(back.X, back.Y-4)
	path.LineTo(back.X, back.Y+4)
	path.Close()
	p.FillPath(&path, flowEdgeColor)
}

// children makes the chart's text and its participants' boxes, each where the
// paint put its own part.
func (c *seqChart) children() {
	if c.title != "" {
		ui.Text(c.title).Style(
			s.Position(s.Absolute), s.Left(seqMargin), s.Top(0), s.Width(max(c.width-2*seqMargin, 1)),
			s.Height(c.titleH), s.FontSize(seqTextSize+1), s.TextColor(bodyInk), s.TextAlign(s.Center),
		)
	}
	for _, part := range c.participants {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(part.x), s.Top(c.titleH), s.Width(part.w), s.Height(seqHeader),
			s.Background(white), s.BorderWidth(1), s.BorderColor(flowInk), s.Radius(4),
			s.Justify(s.Center), s.Align(s.Center), s.Padding(0, 4),
		).Children(func() {
			ui.Text(part.label).Style(s.FontSize(seqFontSize), s.TextColor(bodyInk), s.TextAlign(s.Center), s.MaxLines(2))
		})
	}
	for _, f := range c.frames {
		ui.Text(f.label).Style(
			s.Position(s.Absolute), s.Left(f.x0+8), s.Top(f.y+2),
			s.FontSize(seqTextSize-0.5), s.TextColor(settingsNoteColor),
		)
		for _, d := range f.dividers {
			ui.Text(d.label).Style(
				s.Position(s.Absolute), s.Left(f.x0+8), s.Top(d.y+1),
				s.FontSize(seqTextSize-0.5), s.TextColor(settingsNoteColor),
			)
		}
	}
	for _, n := range c.notes {
		ui.Text(strings.Join(n.lines, "\n")).Style(
			s.Position(s.Absolute), s.Left(n.x0+seqNotePad), s.Top(n.y+seqNotePad),
			s.Width(max(n.x1-n.x0-2*seqNotePad, 1)), s.Height(max(n.h-2*seqNotePad, 1)),
			s.FontSize(seqTextSize), s.TextColor(bodyInk),
		)
	}
	for _, m := range c.messages {
		if strings.TrimSpace(m.text) == "" {
			continue
		}
		w := flowTextWidth(m.text, seqTextSize) + 12
		x := c.labelX(m, w)
		ui.Text(m.text).Style(
			s.Position(s.Absolute), s.Left(x), s.Top(m.y-seqLineH-2),
			s.Width(w), s.Height(seqLineH), s.FontSize(seqTextSize),
			s.TextColor(settingsNoteColor), s.TextAlign(s.Center),
		)
	}
}

// labelX is where a message's text starts: over the middle of its arrow, and
// beside the loop of a message to oneself.
func (c *seqChart) labelX(m seqMessage, w float32) float32 {
	from, to := c.participants[m.from], c.participants[m.to]
	if m.from == m.to {
		return from.x + from.w/2 + 28
	}
	return (from.x+from.w/2+to.x+to.w/2)/2 - w/2
}

// sequenceElement draws the chart in a block of the reading view.
func (a *notebookApp) sequenceElement(chart *seqChart) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 0)).Children(func() {
		ui.Text(tr("时序图")).Style(s.FontSize(11), s.TextColor(settingsNoteColor))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(chart.width), s.Height(chart.height), s.MinWidth(chart.width), s.NoShrink(true)).
				Draw(func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }).
				Children(chart.children)
		})
	})
}

// sequenceBlock is a fence drawn as a sequence diagram in the reading view, or
// false when the fence is not one.
func (a *notebookApp) sequenceBlock(b *markdown.CodeBlockView) bool {
	chart := parseSequence(b.Code())
	if chart == nil {
		return false
	}
	chart.layout()
	a.sequenceElement(chart)
	return true
}

// seqChartOf is the fence of a note, as a sequence diagram, or nil.
func seqChartOf(text string) *seqChart {
	chart := parseSequence(text)
	if chart == nil {
		return nil
	}
	chart.layout()
	return chart
}

// seqDiagramBlock draws the chart for the editor, as the flow chart's block does.
func seqDiagramBlock(chart *seqChart) func(float32) ui.Element {
	return func(float32) ui.Element {
		return ui.Box().Style(s.Width(chart.width), s.Height(chart.height), s.MinWidth(chart.width), s.NoShrink(true)).
			Draw(func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }).
			Children(chart.children)
	}
}

// pad0 is the room a chart with frames of the given depth keeps on its right.
func pad0(depth int) float32 {
	return float32(seqFramePad + depth*6)
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
