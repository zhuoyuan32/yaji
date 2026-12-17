package main

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// The original sends a PlantUML block to plantuml.com and shows what comes
// back — the note's own text leaving the machine. This version draws the class
// diagram itself, as PlantUML lays it out: a box of three parts per class (its
// name, its fields, its methods), the classes in layers the ways their
// relations reach them, and the relations as curves that say what they mean.

// classBox is one class of a laid-out diagram.
type classBox struct {
	name    string
	fields  []string
	methods []string
	w, h    float32
	headerH float32
	fieldsH float32
	x, y    float32
	layer   int
}

// classRelation is one association, by the index of its ends.
type classRelation struct {
	from, to int
	label    string
	// dashed is `..>`: a dependency rather than an association.
	dashed bool
}

// classChart is a class diagram laid out: what to draw, and how big it is.
type classChart struct {
	boxes     []classBox
	relations []classRelation
	// shifts is the side of its pair each relation runs on: two classes joined
	// both ways take a side each, rather than one curve over the other.
	shifts  []float32
	labels  []flowLabel
	byLayer [][]int
	width   float32
	height  float32
}

const (
	classFontSize  = 12
	classLineH     = classFontSize * 1.45
	classPadX      = 10
	classPadY      = 6
	classAcrossGap = 46
	classDownGap   = 54
	// classPairOffset is how far each of two opposite relations runs from the
	// middle of the edge it shares: enough for two arrow heads side by side.
	classPairOffset = 22
	classMargin     = 8
)

// looksLikePlantClass reports whether a PlantUML source declares classes —
// `class Name {`, `class Name`, `abstract class`, `interface`, `enum`. Such a
// source is a class diagram whatever its relations say: a relation's label
// after a colon reads like a sequence message, and the sequence reader used to
// draw a class diagram as lifelines carrying the classes' names.
func looksLikePlantClass(src string) bool {
	for _, raw := range strings.Split(src, "\n") {
		line := strings.ToLower(strings.TrimSpace(raw))
		for _, prefix := range []string{"class ", "abstract class ", "interface ", "enum ", "entity "} {
			if strings.HasPrefix(line, prefix) {
				return true
			}
		}
	}
	return false
}

// plantumlRelation matches `A --> B : label`, `A <-- B`, `A ..> B` and their
// friends: two names, an arrow of dashes or dots, and the label after a colon.
var plantumlRelation = regexp.MustCompile(`^([^\s<>.-][^\s]*?)\s*([-.<>=]{2,}[->|]*)\s*([^\s:]+)\s*(?::\s*(.*))?$`)

// parseClassDiagram reads the classes and their relations out of a PlantUML
// block: `class Name { … }`, members prefixed with - # + ~, and the relation
// lines between them.
func parseClassDiagram(src string) ([]classBox, []classRelation) {
	var boxes []classBox
	index := map[string]int{}
	var relations []classRelation
	inside := false
	current := -1
	add := func(name string) int {
		name = strings.TrimSpace(name)
		if i, ok := index[name]; ok {
			return i
		}
		index[name] = len(boxes)
		boxes = append(boxes, classBox{name: name})
		return len(boxes) - 1
	}
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "class ") || strings.HasPrefix(lower, "interface ") ||
			strings.HasPrefix(lower, "abstract ") || strings.HasPrefix(lower, "enum ") {
			rest := line[strings.IndexByte(line, ' ')+1:]
			open := strings.Contains(rest, "{")
			name := strings.TrimSpace(strings.TrimSuffix(rest, "{"))
			current = add(name)
			inside = open
			continue
		}
		if inside {
			if line == "}" {
				inside = false
				current = -1
				continue
			}
			if current < 0 {
				continue
			}
			member := strings.TrimSpace(strings.TrimLeft(line, "-+#~. \t"))
			if member == "" {
				continue
			}
			if strings.HasSuffix(member, ")") {
				boxes[current].methods = append(boxes[current].methods, member)
			} else {
				boxes[current].fields = append(boxes[current].fields, member)
			}
			continue
		}
		if m := plantumlRelation.FindStringSubmatch(line); m != nil {
			from, to := strings.TrimSpace(m[1]), strings.TrimSpace(m[3])
			arrow := m[2]
			// `<--` points the other way, and `--|>` toward the second name.
			if strings.HasPrefix(arrow, "<") {
				from, to = to, from
			}
			relations = append(relations, classRelation{
				from: add(from), to: add(to), label: strings.TrimSpace(m[4]),
				dashed: strings.HasPrefix(arrow, "..") || strings.HasSuffix(arrow, ">") && strings.Contains(arrow, "."),
			})
		}
	}
	return boxes, relations
}

// layoutClassChart lays the classes out: their sizes from their members, the
// layers their relations make, and then their places.
func layoutClassChart(boxes []classBox, relations []classRelation) *classChart {
	chart := &classChart{boxes: boxes, relations: relations, shifts: pairShifts(relations)}
	for i := range chart.boxes {
		chart.measure(&chart.boxes[i])
	}
	chart.assignLayers()
	chart.orderLayers()
	chart.place()
	return chart
}

// measure gives a class the size its name and members need.
func (c *classChart) measure(b *classBox) {
	widest := flowTextWidth(b.name, classFontSize+2) + classPadX*2 + 22 // the badge
	for _, line := range append(append([]string{}, b.fields...), b.methods...) {
		if w := flowTextWidth(line, classFontSize) + classPadX*2 + 10; w > widest {
			widest = w
		}
	}
	b.w = max(widest, 120)
	b.headerH = classLineH + classPadY*2
	b.fieldsH = float32(len(b.fields))*classLineH + classPadY*2
	if len(b.fields) == 0 {
		b.fieldsH = classPadY
	}
	methodsH := float32(len(b.methods))*classLineH + classPadY*2
	if len(b.methods) == 0 {
		methodsH = classPadY
	}
	b.h = b.headerH + b.fieldsH + methodsH
}

// layerEdges is the relation pairs a layering reads.
func (c *classChart) layerEdges() [][2]int {
	out := make([][2]int, 0, len(c.relations))
	for _, r := range c.relations {
		out = append(out, [2]int{r.from, r.to})
	}
	return out
}

// assignLayers puts every class one layer below the furthest class a relation
// reaches it from, and the classes of a cycle below the ones before them.
func (c *classChart) assignLayers() {
	layers := layerNodes(len(c.boxes), c.layerEdges())
	for i, l := range layers {
		c.boxes[i].layer = l
	}
}

// orderLayers reorders each layer by where its neighbours sit, so the curves
// cross as little as the diagram allows.
func (c *classChart) orderLayers() {
	order := orderByBarycentre(len(c.boxes), c.layerEdges(), func(i int) int { return c.boxes[i].layer })
	// order is a place per class; the placement below reads it as the index of
	// the class within its layer.
	byLayer := make([][]int, 0, 8)
	for i := range c.boxes {
		l := c.boxes[i].layer
		for len(byLayer) <= l {
			byLayer = append(byLayer, nil)
		}
		byLayer[l] = append(byLayer[l], i)
	}
	for _, layer := range byLayer {
		sortIntsBy(layer, func(a, b int) bool { return order[a] < order[b] })
	}
	c.byLayer = byLayer
}

// place puts the layers one after another and the classes of a layer side by
// side, each layer centred on the diagram's middle.
func (c *classChart) place() {
	var across float32
	for _, layer := range c.byLayer {
		span := float32(0)
		for i, at := range layer {
			if i > 0 {
				span += classAcrossGap
			}
			span += c.boxes[at].w
		}
		if span > across {
			across = span
		}
	}
	var down float32
	for _, layer := range c.byLayer {
		var thickness float32
		for _, at := range layer {
			if h := c.boxes[at].h; h > thickness {
				thickness = h
			}
		}
		span := float32(0)
		for i, at := range layer {
			if i > 0 {
				span += classAcrossGap
			}
			span += c.boxes[at].w
		}
		at := (across - span) / 2
		for _, index := range layer {
			b := &c.boxes[index]
			b.x = at
			b.y = down + (thickness-b.h)/2
			at += b.w + classAcrossGap
		}
		down += thickness + classDownGap
	}
	depth := max(down-classDownGap, 0)
	for i := range c.boxes {
		c.boxes[i].x += classMargin
		c.boxes[i].y += classMargin
	}
	c.width = across + 2*classMargin
	c.height = depth + 2*classMargin
	c.placeLabels()
}

// pairShifts gives each relation the offset across it runs at: where two
// classes are joined both ways — `甲 --> 乙 : 爱慕` and `乙 --> 甲 : 钟情` —
// each curve takes its own side of the edge, as PlantUML draws them, instead of
// the two leaving and landing on the same point and crossing each other.
func pairShifts(relations []classRelation) []float32 {
	shifts := make([]float32, len(relations))
	count := map[[2]int]int{}
	for _, r := range relations {
		count[pairKey(r.from, r.to)]++
	}
	seen := map[[2]int]int{}
	for i, r := range relations {
		key := pairKey(r.from, r.to)
		n := count[key]
		if n < 2 {
			continue
		}
		k := seen[key]
		seen[key]++
		shifts[i] = (float32(k) - float32(n-1)/2) * classPairOffset
	}
	return shifts
}

// shiftOf is the offset across relation i runs at.
func (c *classChart) shiftOf(i int) float32 {
	if i < len(c.shifts) {
		return c.shifts[i]
	}
	return 0
}

// pairKey is the pair of classes a relation joins, whichever way it runs.
func pairKey(a, b int) [2]int {
	if a > b {
		a, b = b, a
	}
	return [2]int{a, b}
}

// placeLabels puts each relation's label where its curve is, between the two
// classes it joins.
func (c *classChart) placeLabels() {
	for i, r := range c.relations {
		if strings.TrimSpace(r.label) == "" {
			continue
		}
		a, b := c.boxes[r.from], c.boxes[r.to]
		label := flowLabel{text: r.label}
		label.w = flowTextWidth(r.label, flowLabelSize) + 10
		label.h = flowLabelSize*1.35 + 2
		midX := (a.x+a.w/2+b.x+b.w/2)/2 + c.shiftOf(i)
		midY := (a.y + a.h + b.y) / 2
		if b.y < a.y {
			midY = (b.y + b.h + a.y) / 2
		}
		// Two classes joined both ways take a step each along the gap, so that
		// their labels do not sit on one another.
		if shift := c.shiftOf(i); shift != 0 {
			if shift < 0 {
				midY -= label.h * 0.95
			} else {
				midY += label.h * 0.95
			}
		}
		label.x = midX - label.w/2
		label.y = midY - label.h/2
		c.labels = append(c.labels, label)
	}
}

// paint draws the relations: a curve from the side of one class that faces the
// other, with a head where it lands, and a dashed line for a dependency.
func (c *classChart) paint(p *ui.Painter, box ui.Rect) {
	ox, oy := box.X, box.Y
	for i, r := range c.relations {
		a, b := c.boxes[r.from], c.boxes[r.to]
		startX, startY := a.x+a.w/2, a.y+a.h
		endX, endY := b.x+b.w/2, b.y
		// Two classes joined both ways take the same route, one on each side of
		// it: routed one from the side and one from the middle, the two crossed.
		if b.layer <= a.layer && c.shiftOf(i) == 0 {
			// Upwards or sideways: leave the side, come in at the side.
			if b.x >= a.x {
				startX, startY = a.x+a.w, a.y+a.h/2
				endX, endY = b.x, b.y+b.h/2
			} else {
				startX, startY = a.x, a.y+a.h/2
				endX, endY = b.x+b.w, b.y+b.h/2
			}
		}
		startX += c.shiftOf(i)
		endX += c.shiftOf(i)
		var path ui.Path
		path.MoveTo(ox+startX, oy+startY)
		midY := (startY + endY) / 2
		path.CubeTo(ox+startX, oy+midY, ox+endX, oy+midY, ox+endX, oy+endY)
		if r.dashed {
			path.Dash(0, 4, 3)
		}
		p.StrokePath(&path, 1.1, flowEdgeColor)
		// The head at the target end, pointing the way the curve arrives.
		dir := ui.Point{X: endX - startX, Y: endY - startY}
		length := float32(1)
		if d := dir.X*dir.X + dir.Y*dir.Y; d > 0 {
			length = float32(1)
			for i := 0; i < 8; i++ {
				length = (length + d/length) / 2
			}
		}
		ux, uy := dir.X/length, dir.Y/length
		head := arrowHeadPath(ox+endX, oy+endY, ux, uy)
		p.FillPath(&head, flowEdgeColor)
	}
}

// arrowHeadPath is a filled triangle whose tip is at x,y, pointing along ux,uy.
func arrowHeadPath(x, y, ux, uy float32) ui.Path {
	const size = 7
	var path ui.Path
	path.MoveTo(x, y)
	path.LineTo(x-ux*size+uy*size*0.6, y-uy*size-ux*size*0.6)
	path.LineTo(x-ux*size-uy*size*0.6, y-uy*size+ux*size*0.6)
	path.Close()
	return path
}

// plantumlDiagram draws a class diagram: the relations painted, then a box of
// three parts per class over them.
func (a *notebookApp) plantumlDiagram(b *markdown.CodeBlockView) {
	// A state diagram first: its `-->` carries a label after a colon, and the
	// sequence reader would take the states for lifelines and its `[*]` ends
	// for participants.
	if chart := plantStateChart(b.Code()); chart != nil {
		a.stateElement(chart)
		return
	}
	// An activity diagram next: also the flow layout, and no class either.
	if chart := plantActivityChart(b.Code()); chart != nil {
		a.flowElement(tr("活动图"), chart)
		return
	}
	// A use case diagram next: its relations carry a label after a colon too,
	// and the sequence reader would take them for messages.
	if chart := plantUseCaseChart(b.Code()); chart != nil {
		a.useCaseElement(chart)
		return
	}
	// A component diagram next: it is the flow layout too, with tabs on the
	// components and a group box for each `package`.
	if chart := plantComponentChart(b.Code()); chart != nil {
		a.flowElement(tr("组件图"), chart)
		return
	}
	// A sequence diagram next: the class reader would take its participants
	// for classes with relations. Both are read into charts of their own, and
	// the sequences are drawn by the layout Mermaid's use.
	// the sequences are drawn by the layout Mermaid's use.
	if looksLikePlantSequence(b.Code()) {
		if seq := plantSequenceChart(b.Code()); seq != nil {
			a.sequenceElement(seq)
			return
		}
	}
	boxes, relations := parseClassDiagram(b.Code())
	if len(boxes) == 0 {
		markdown.DefaultCodeBlock(b)
		return
	}
	chart := layoutClassChart(boxes, relations)
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 0)).Children(func() {
		ui.Text(tr("类图")).Style(s.FontSize(11), s.TextColor(settingsNoteColor))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(chart.width), s.Height(chart.height), s.MinWidth(chart.width), s.NoShrink(true)).
				Draw(func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }).
				Children(func() {
					for _, box := range chart.boxes {
						classCard(box)
					}
					for _, l := range chart.labels {
						flowLabelChip(l)
					}
				})
		})
	})
}

// classCard draws one class: its name over a badge, its fields, its methods,
// each part under the one before, in a box of its own.
func classCard(b classBox) {
	ui.Column().Style(
		s.Position(s.Absolute), s.Left(b.x), s.Top(b.y), s.Width(b.w), s.Height(b.h),
		s.BorderWidth(1), s.BorderColor(s.RGBA(60, 60, 60, 0.85)), s.Radius(3), s.Background(white), s.Padding(0, 0),
	).Children(func() {
		ui.Row().Style(s.Height(b.headerH), s.Padding(classPadY, classPadX), s.Gap(6), s.Align(s.Center),
			s.Background(s.Hex("#F6F4EE")), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.RGBA(60, 60, 60, 0.5))).Children(func() {
			// PlantUML's badge is a filled disc with the letter in it, not a
			// ring: an outlined C read as a stray glyph beside the name. The
			// disc is its own box and the letter sits in it, so the letter can
			// be nudged onto the disc's centre without moving the disc.
			ui.Box().Style(s.Width(16), s.Height(16), s.Background(green), s.Radius(8),
				s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("C").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(white))
			})
			ui.Text(b.name).Style(s.FontSize(classFontSize+2), s.FontWeight(s.Semibold), s.TextColor(bodyInk))
		})
		if len(b.fields) > 0 {
			ui.Column().Style(s.Height(b.fieldsH), s.Padding(classPadY, classPadX), s.Gap(1),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.RGBA(60, 60, 60, 0.5))).Children(func() {
				for _, field := range b.fields {
					classMember(field, "□")
				}
			})
		}
		if len(b.methods) > 0 {
			ui.Column().Style(s.Grow(1), s.Padding(classPadY, classPadX), s.Gap(1)).Children(func() {
				for _, method := range b.methods {
					classMember(method, "●")
				}
			})
		}
	})
}

// classMember draws one member line: PlantUML's square for a field, its dot
// for a method.
func classMember(text, mark string) {
	ink := flowInk
	if mark == "●" {
		ink = green
	}
	ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
		ui.Text(mark).Style(s.FontSize(9), s.TextColor(ink))
		ui.Text(text).Style(s.FontSize(classFontSize), s.TextColor(bodyInk))
	})
}
