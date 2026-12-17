package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PlantUML's use case diagram, drawn in Go: the actors as stick figures down the
// left, the use cases as ellipses to their right, the relations as lines between
// them, and a `rectangle`/`package` as the box its use cases sit inside.
//
// What it reads: `actor 名`, `actor 名 as A`, `usecase 名`, `usecase 名 as U`,
// the use case written inline as `(名)`, the relation `A --> (登录)` (also `--`,
// `->`, `-`) with a label after a colon, and `rectangle 名 { … }` /
// `package 名 { … }`. What it leaves out: generalisation, `include`/`extend`
// stereotypes, notes, and swimlanes. A source with no actor and no use case is
// not one of these and is left to the other readers.

const (
	useCasePad      = 14
	useCaseFigW     = 40
	useCaseFigH     = 46
	useCaseLabelH   = 18
	useCaseActorGap = 26
	useCaseGapX     = 74 // the room a relation is drawn in
	useCaseCaseGap  = 20
	useCaseBoundPad = 16
	useCaseFont     = 12
)

// useCaseItem is one actor or one use case, placed.
type useCaseItem struct {
	label string
	// actor makes it a stick figure; otherwise it is an ellipse.
	actor bool
	x, y  float32
	w, h  float32
	// box is the boundary it sits in, -1 for none.
	box int
}

// useCaseLink is one relation between an actor and a use case.
type useCaseLink struct {
	from, to int
	label    string
	// arrow is `-->`: a line with a head. A plain `--` association has none.
	arrow bool
}

// useCaseBox is a `rectangle`/`package`: the system a use case belongs to.
type useCaseBox struct {
	title string
	x, y  float32
	w, h  float32
}

// useCaseLabel is a text drawn over the shapes, at its own place.
type useCaseLabel struct {
	text string
	x, y float32
	w, h float32
}

// useCaseChart is a use case diagram laid out: what to draw, and how big it is.
type useCaseChart struct {
	items  []useCaseItem
	links  []useCaseLink
	boxes  []useCaseBox
	labels []useCaseLabel
	width  float32
	height float32
}

// parseUseCase reads a PlantUML use case diagram, or returns nil.
func parseUseCase(src string) *useCaseChart {
	chart := &useCaseChart{}
	index := map[string]int{}
	// declare adds an actor or a use case once, by its id.
	declare := func(id, label string, actor bool) int {
		id = strings.TrimSpace(id)
		if id == "" {
			return -1
		}
		if i, ok := index[id]; ok {
			if label != "" {
				chart.items[i].label = label
			}
			return i
		}
		index[id] = len(chart.items)
		chart.items = append(chart.items, useCaseItem{label: labelValue(label, id), actor: actor, box: -1})
		return index[id]
	}
	var boxStack []int
	context := false
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case lower == "left to right direction", strings.HasPrefix(lower, "skinparam"),
			strings.HasPrefix(lower, "title "), strings.HasPrefix(lower, "scale "),
			strings.HasPrefix(lower, "hide "):
			continue
		case strings.HasPrefix(lower, "actor "):
			id, label := plantUseCaseName(line[len("actor "):])
			if i := declare(id, label, true); i >= 0 && len(boxStack) > 0 {
				chart.items[i].box = boxStack[len(boxStack)-1]
			}
			context = true
			continue
		case strings.HasPrefix(lower, "usecase "):
			id, label := plantUseCaseName(line[len("usecase "):])
			if i := declare(id, label, false); i >= 0 && len(boxStack) > 0 {
				chart.items[i].box = boxStack[len(boxStack)-1]
			}
			context = true
			continue
		case strings.HasPrefix(lower, "rectangle ") || strings.HasPrefix(lower, "package "):
			title := strings.TrimSpace(line[strings.IndexByte(line, ' ')+1:])
			title = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(title), "{"))
			chart.boxes = append(chart.boxes, useCaseBox{title: strings.Trim(title, `"`)})
			boxStack = append(boxStack, len(chart.boxes)-1)
			continue
		case line == "}":
			if n := len(boxStack); n > 0 {
				boxStack = boxStack[:n-1]
			}
			continue
		}
		m := plantumlRelation.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		from, fromLabel, fromNew := plantUseCaseEnd(m[1])
		to, toLabel, toNew := plantUseCaseEnd(m[3])
		if from == "" || to == "" {
			continue
		}
		// `(登录)` written inline names a use case, and so does `用户` an actor
		// only when it was declared; an undeclared bare name is a use case.
		f := declare(from, fromLabel, !fromNew)
		t := declare(to, toLabel, !toNew)
		if f < 0 || t < 0 {
			continue
		}
		for _, i := range []int{f, t} {
			if chart.items[i].box < 0 && len(boxStack) > 0 {
				chart.items[i].box = boxStack[len(boxStack)-1]
			}
		}
		chart.links = append(chart.links, useCaseLink{
			from: f, to: t, label: strings.TrimSpace(m[4]), arrow: strings.Contains(m[2], ">"),
		})
		context = true
	}
	if !context || len(chart.items) == 0 {
		return nil
	}
	chart.layout()
	return chart
}

// plantUseCaseEnd reads one end of a relation: `(登录)` is a use case written
// inline, `用户` is a name that may have been declared before.
func plantUseCaseEnd(end string) (id, label string, paren bool) {
	id = strings.TrimSpace(end)
	if inner, ok := strings.CutPrefix(id, "("); ok {
		return strings.TrimSuffix(inner, ")"), strings.TrimSuffix(inner, ")"), true
	}
	return id, "", false
}

// plantUseCaseName reads `名`, `名 as A` or `"长名" as A`.
func plantUseCaseName(rest string) (id, label string) {
	rest = strings.TrimSpace(rest)
	if at := strings.Index(strings.ToLower(rest), " as "); at >= 0 {
		return strings.TrimSpace(rest[at+len(" as "):]), strings.Trim(strings.TrimSpace(rest[:at]), `"`)
	}
	return strings.Trim(rest, `"`), strings.Trim(rest, `"`)
}

// labelValue keeps a name as its own label when none was written.
func labelValue(label, id string) string {
	if strings.TrimSpace(label) == "" {
		return id
	}
	return label
}

// layout places the actors in a column, the use cases in the next one, and the
// boundary around the use cases it holds. It is a diagram of two columns, which
// is how PlantUML draws the `left to right` case these notes write.
func (c *useCaseChart) layout() {
	var actors, cases []int
	for i, it := range c.items {
		if it.actor {
			actors = append(actors, i)
		} else {
			cases = append(cases, i)
		}
	}
	// Widths first: an actor is its figure, a use case its text.
	for _, i := range actors {
		c.items[i].w = useCaseFigW
		c.items[i].h = useCaseFigH + useCaseLabelH
	}
	var caseW float32
	for _, i := range cases {
		w := flowTextWidth(c.items[i].label, useCaseFont) + 40
		if w < 96 {
			w = 96
		}
		c.items[i].w = w
		c.items[i].h = useCaseFont + 22
		if w > caseW {
			caseW = w
		}
	}
	// Columns: the actors left, then the room a relation is drawn in.
	actorX := float32(useCasePad)
	caseX := actorX + useCaseFigW + useCaseGapX
	var y float32
	for _, i := range actors {
		c.items[i].x = actorX
		c.items[i].y = y
		y += c.items[i].h + useCaseActorGap
	}
	actorsH := y
	y = 0
	for _, i := range cases {
		c.items[i].x = caseX
		c.items[i].y = y
		y += c.items[i].h + useCaseCaseGap
	}
	casesH := y - useCaseCaseGap
	// A boundary is drawn around the use cases inside it, with its title over
	// them: its box grows to hold them, and the column shifts to make room.
	for b := range c.boxes {
		var x0, y0, x1, y1 float32
		first := true
		for _, it := range c.items {
			if it.box != b {
				continue
			}
			if first {
				x0, y0, x1, y1 = it.x, it.y, it.x+it.w, it.y+it.h
				first = false
				continue
			}
			x0, y0 = min(x0, it.x), min(y0, it.y)
			x1, y1 = max(x1, it.x+it.w), max(y1, it.y+it.h)
		}
		if first {
			continue
		}
		c.boxes[b].x = x0 - useCaseBoundPad
		c.boxes[b].y = y0 - useCaseBoundPad - useCaseLabelH
		c.boxes[b].w = x1 - x0 + 2*useCaseBoundPad
		c.boxes[b].h = y1 - y0 + 2*useCaseBoundPad + useCaseLabelH
		c.labels = append(c.labels, useCaseLabel{
			text: c.boxes[b].title,
			x:    c.boxes[b].x + 8,
			y:    c.boxes[b].y + 4,
			w:    c.boxes[b].w - 16,
			h:    useCaseLabelH,
		})
	}
	// A boundary reaches above the first use case it holds, so the whole chart
	// moves down until nothing sits at a negative place.
	top := float32(useCasePad)
	for _, it := range c.items {
		top = min(top, it.y)
	}
	for _, b := range c.boxes {
		top = min(top, b.y)
	}
	if top < useCasePad {
		shift := useCasePad - top
		for i := range c.items {
			c.items[i].y += shift
		}
		for i := range c.boxes {
			c.boxes[i].y += shift
		}
		// The boundaries' titles were placed before the shift.
		for i := range c.labels {
			c.labels[i].y += shift
		}
	}
	// The centre of the column that is shorter, so the relations read across.
	if actorsH < casesH {
		shift := (casesH - actorsH) / 2
		for _, i := range actors {
			c.items[i].y += shift
		}
	} else if casesH < actorsH {
		shift := (actorsH - casesH) / 2
		for _, i := range cases {
			c.items[i].y += shift
		}
	}
	// The labels: an actor's under its figure, a use case's over its ellipse.
	for _, it := range c.items {
		if it.actor {
			c.labels = append(c.labels, useCaseLabel{
				text: it.label, x: it.x - 24, y: it.y + useCaseFigH, w: it.w + 48, h: useCaseLabelH,
			})
			continue
		}
		c.labels = append(c.labels, useCaseLabel{
			text: it.label, x: it.x + 6, y: it.y + it.h/2 - useCaseFont*0.75, w: it.w - 12, h: useCaseFont * 1.5,
		})
	}
	// A relation's label, over the middle of its line: 0.9.19 painted a plate
	// there but wrote no text on it.
	for _, l := range c.links {
		if l.label == "" {
			continue
		}
		from, to := c.items[l.from], c.items[l.to]
		x0, y0 := from.x+from.w, from.y+useCaseFigH/2
		x1, y1 := to.x, to.y+to.h/2
		if !from.actor {
			x0, y0 = from.x, from.y+from.h/2
			x1, y1 = to.x+to.w, to.y+to.h/2
		}
		w := flowTextWidth(l.label, useCaseFont-1) + 10
		h := float32(useCaseFont + 6)
		c.labels = append(c.labels, useCaseLabel{
			text: l.label, x: (x0+x1)/2 - w/2, y: (y0+y1)/2 - h - 2, w: w, h: h,
		})
	}
	// The chart is as big as what it holds.
	var w, h float32
	for _, it := range c.items {
		w = max(w, it.x+it.w)
		h = max(h, it.y+it.h)
	}
	for _, b := range c.boxes {
		w = max(w, b.x+b.w)
		h = max(h, b.y+b.h)
	}
	for _, l := range c.labels {
		w = max(w, l.x+l.w)
	}
	c.width = w + useCasePad
	c.height = h + useCasePad
}

// paint draws what the labels cannot: the boundaries, the relations, the
// ellipses and the actors.
func (c *useCaseChart) paint(p *ui.Painter, box ui.Rect) {
	ox, oy := box.X, box.Y
	for _, b := range c.boxes {
		r := ui.Rect{X: ox + b.x, Y: oy + b.y, W: b.w, H: b.h}
		p.Border(r, flowGroupLine, 1, 4)
	}
	for _, l := range c.links {
		from, to := c.items[l.from], c.items[l.to]
		x0, y0 := ox+from.x+from.w, oy+from.y+useCaseFigH/2
		x1, y1 := ox+to.x, oy+to.y+to.h/2
		if !from.actor {
			// A relation written the other way round runs back to an actor.
			x0, y0 = ox+from.x, oy+from.y+from.h/2
			x1, y1 = ox+to.x+to.w, oy+to.y+to.h/2
		}
		var path ui.Path
		path.MoveTo(x0, y0)
		path.LineTo(x1, y1)
		p.StrokePath(&path, 1, flowEdgeColor)
		if l.arrow {
			dx, dy := x1-x0, y1-y0
			length := float32(1)
			if d := dx*dx + dy*dy; d > 0 {
				length = float32(1)
				for i := 0; i < 8; i++ {
					length = (length + d/length) / 2
				}
			}
			head := arrowHeadPath(x1, y1, dx/length, dy/length)
			p.FillPath(&head, flowEdgeColor)
		}
		if l.label != "" {
			// A label sits over the middle of the relation, on the paper.
			midX, midY := (x0+x1)/2, (y0+y1)/2
			w, h := flowTextWidth(l.label, useCaseFont-1)+8, float32(useCaseFont+4)
			p.Fill(ui.Rect{X: midX - w/2, Y: midY - h - 2, W: w, H: h}, white, 3)
		}
	}
	for _, it := range c.items {
		if it.actor {
			paintActor(p, ox, oy, it)
			continue
		}
		path := ellipsePath(ox+it.x+it.w/2, oy+it.y+it.h/2, it.w/2, it.h/2)
		p.FillPath(&path, white)
		p.StrokePath(&path, 1, flowInk)
	}
}

// paintActor draws one stick figure: a head, a body, the arms and the legs.
func paintActor(p *ui.Painter, ox, oy float32, it useCaseItem) {
	cx := ox + it.x + it.w/2
	top := oy + it.y
	ink := s.RGBA(50, 50, 50, 0.85)
	head := ui.Path{}
	head.Circle(cx, top+9, 8)
	p.StrokePath(&head, 1.2, ink)
	body := ui.Path{}
	body.MoveTo(cx, top+17)
	body.LineTo(cx, top+32)
	p.StrokePath(&body, 1.2, ink)
	arms := ui.Path{}
	arms.MoveTo(cx-10, top+24)
	arms.LineTo(cx+10, top+24)
	p.StrokePath(&arms, 1.2, ink)
	legs := ui.Path{}
	legs.MoveTo(cx-9, top+44)
	legs.LineTo(cx, top+32)
	legs.LineTo(cx+9, top+44)
	p.StrokePath(&legs, 1.2, ink)
}

// ellipsePath is the ellipse inside a box, as four cubics: `Path` has a circle
// and cubics, no arc.
func ellipsePath(cx, cy, rx, ry float32) ui.Path {
	const k = 0.5522847498
	var p ui.Path
	p.MoveTo(cx+rx, cy)
	p.CubeTo(cx+rx, cy+ry*k, cx+rx*k, cy+ry, cx, cy+ry)
	p.CubeTo(cx-rx*k, cy+ry, cx-rx, cy+ry*k, cx-rx, cy)
	p.CubeTo(cx-rx, cy-ry*k, cx-rx*k, cy-ry, cx, cy-ry)
	p.CubeTo(cx+rx*k, cy-ry, cx+rx, cy-ry*k, cx+rx, cy)
	p.Close()
	return p
}

// useCaseLabels draws the text each place of the chart carries.
func useCaseLabels(c *useCaseChart) {
	for _, l := range c.labels {
		ui.Text(l.text).Style(
			s.Position(s.Absolute), s.Left(l.x), s.Top(l.y), s.Width(l.w), s.Height(l.h),
			s.FontSize(useCaseFont), s.TextColor(bodyInk), s.TextAlign(s.Center), s.Padding(0, 0))
	}
}

// useCaseElement draws the chart in the reading view, with its caption.
func (a *notebookApp) useCaseElement(chart *useCaseChart) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 0)).Children(func() {
		ui.Text(tr("用例图")).Style(s.FontSize(11), s.TextColor(settingsNoteColor))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(chart.width), s.Height(chart.height), s.MinWidth(chart.width), s.NoShrink(true)).
				Draw(func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }).
				Children(func() { useCaseLabels(chart) })
		})
	})
}

// looksLikePlantUseCase reports whether a PlantUML source is a use case
// diagram: it declares a `usecase`, or writes one inline as `(名)` at an end of
// a relation. A sequence diagram may also write `actor 名`, so a bare actor is
// not enough on its own.
func looksLikePlantUseCase(src string) bool {
	// A component diagram writes `(界面)` at the end of a relation too, so it
	// is asked first: 0.9.21 drew a component diagram as actors and ellipses.
	if looksLikePlantComponent(src) {
		return false
	}
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "usecase ") {
			return true
		}
		m := plantumlRelation.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(m[1]), "(") || strings.HasPrefix(strings.TrimSpace(m[3]), "(") {
			return true
		}
	}
	return false
}

// plantUseCaseChart is a fence's text as a use case diagram, or nil.
func plantUseCaseChart(text string) *useCaseChart {
	if !looksLikePlantUseCase(text) {
		return nil
	}
	return parseUseCase(text)
}
