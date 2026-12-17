package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The original draws a markmap with JavaScript, as a mind map: the root on the
// left under a heavy bar, its branches fanning right along smooth lengths, a
// small circle where each branch meets its label, and the levels in colours —
// the root dark green, its branches purple, what hangs from them green. This
// file lays a Markdown outline out that way and paints it.

// mindNode is one label of a laid-out mind map.
type mindNode struct {
	text  string
	level int
	x, y  float32
	w, h  float32
	// knot is the circle at the node's leading edge; out is where the lengths
	// to its children leave.
	knotX, knotY float32
	outX         float32
}

// mindLink is one length of the map, from a branch to the node it carries.
type mindLink struct {
	from, to ui.Point
	level    int
}

// mindMap is a mind map laid out: what to draw, and how big it is.
type mindMap struct {
	nodes  []mindNode
	links  []mindLink
	width  float32
	height float32
}

const (
	mindFontSize = 13
	mindLine     = 34 // the room one leaf takes down the page
	mindIndent   = 58 // the room one level takes across it
	mindLabelGap = 11 // between a label and the circle at its edge
	mindKnotR    = 4
	// mindLineWeight is the stroke of every length and rule of the map: markmap
	// draws them all at one weight, whatever their level.
	mindLineWeight = 1.6
)

// mindLevelColours are the colours of the map by depth: the root's dark green,
// its branches' purple, and their children's green.
var (
	mindRootColour = s.Hex("#1F5D45")
	mindBranchInk  = s.Hex("#6B4BD6")
	mindLeafColour = s.Hex("#2F7D5F")
)

// levelColour is the colour a label, its circle and the length above it take.
func levelColour(level int) s.Color {
	switch {
	case level <= 0:
		return mindRootColour
	case level == 1:
		return mindBranchInk
	}
	return mindLeafColour
}

// mindRoot is the node the map hangs from: the outline's own heading, with the
// branches beside it as its children — parseMarkmap makes them siblings under a
// heading-less parent.
func mindRoot(root *markmapNode) *markmapNode {
	if strings.TrimSpace(root.text) != "" {
		return root
	}
	head := &markmapNode{}
	for _, child := range root.children {
		if head.text == "" && child.level == 0 {
			head.text = child.text
			head.children = append(head.children, child.children...)
			continue
		}
		head.children = append(head.children, child)
	}
	if head.text == "" {
		head.text = "思维导图"
	}
	return head
}

// layoutMindMap puts the outline on the page: the leaves take a row each, a
// branch sits in the middle of its children, and each level takes a column.
func layoutMindMap(root *markmapNode) *mindMap {
	m := &mindMap{}
	if root == nil || len(root.children) == 0 {
		return m
	}
	root = mindRoot(root)
	row := float32(0)
	var place func(n *markmapNode, depth int) float32
	place = func(n *markmapNode, depth int) float32 {
		if len(n.children) == 0 {
			y := row*mindLine + mindLine/2
			row++
			m.nodes = append(m.nodes, mindNode{text: n.text, level: depth, y: y})
			return y
		}
		var first, last float32
		for i, child := range n.children {
			// A branch's children come apart from the branch above them: run
			// together, two branches read as one list of leaves.
			if i > 0 && depth == 0 {
				row += 0.55
			}
			y := place(child, depth+1)
			if i == 0 {
				first = y
			}
			last = y
		}
		middle := (first + last) / 2
		m.nodes = append(m.nodes, mindNode{text: n.text, level: depth, y: middle})
		return middle
	}
	place(root, 0)

	// Across: every level starts a column past the widest label before it.
	var columnWidths []float32
	for _, n := range m.nodes {
		for len(columnWidths) <= n.level {
			columnWidths = append(columnWidths, 0)
		}
		if w := flowTextWidth(n.text, mindFontSize); w > columnWidths[n.level] {
			columnWidths[n.level] = w
		}
	}
	var x float32
	columns := make([]float32, len(columnWidths))
	for i, w := range columnWidths {
		columns[i] = x
		x += w + mindIndent
	}
	for i := range m.nodes {
		n := &m.nodes[i]
		n.x = columns[n.level]
		n.w = flowTextWidth(n.text, mindFontSize)
		// The label's box is the room its line takes, not the whole row: set to
		// the row's height the words sat at its top with a third of the row of
		// empty space under them, and the rule beneath them read as a line the
		// text had drifted off.
		n.h = mindFontSize * 1.45
		n.y -= n.h / 2
		// The dot sits just under the words, so the length into it runs beneath
		// the label as a rule, as the original draws it.
		// -4 leaves the rule a hair under the baseline: a descender's tail
		// reaches about that far, and at -1 the rule cut through it.
		n.knotY = n.y + n.h - 4
		// The dot sits after the label, where the node's own branches leave: the
		// length into it runs under the words, as markmap draws it.
		n.knotX = n.x + n.w + mindLabelGap
		n.outX = n.knotX
	}
	m.width = x - mindIndent/2
	m.height = row * mindLine

	// The lengths run from a parent's circle to each child's.
	byText := make(map[string]int, len(m.nodes))
	for i, n := range m.nodes {
		byText[n.text] = i
	}
	var link func(n *markmapNode, self mindNode)
	link = func(n *markmapNode, self mindNode) {
		for _, child := range n.children {
			at, ok := byText[child.text]
			if !ok {
				continue
			}
			to := m.nodes[at]
			// The length arrives at the label's leading edge, under the words:
			// run to the circle past the label instead, it would cross every
			// label of the rows between a branch and a leaf far under it.
			m.links = append(m.links, mindLink{
				from:  ui.Point{X: self.outX, Y: self.knotY},
				to:    ui.Point{X: to.x, Y: to.knotY},
				level: to.level,
			})
			link(child, to)
		}
	}
	link(root, m.nodes[len(m.nodes)-1])
	return m
}

// paintMindMap draws the map: the bar under the root's label, the lengths, and
// the circles where they meet a label.
func (m *mindMap) paint(p *ui.Painter, box ui.Rect) {
	ox, oy := box.X, box.Y
	for _, n := range m.nodes {
		// Each label sits over its own rule, which runs from where the length
		// into it arrives to the circle its children leave from. The root's rule
		// is the same weight as the lengths that leave it: drawn as a bar of its
		// own it read as a heavier line than the map's other ones.
		// One weight for every rule: the root's was a bar of its own, three
		// times the thickness of the lines under the labels it leads to.
		p.Line(ox+n.x, oy+n.knotY, ox+n.knotX, oy+n.knotY, mindLineWeight, levelColour(n.level))
	}
	for _, l := range m.links {
		colour := levelColour(l.level)
		var path ui.Path
		path.MoveTo(ox+l.from.X, oy+l.from.Y)
		midX := (l.from.X + l.to.X) / 2
		path.CubeTo(ox+midX, oy+l.from.Y, ox+midX, oy+l.to.Y, ox+l.to.X, oy+l.to.Y)
		p.StrokePath(&path, mindLineWeight, colour)
	}
	for _, n := range m.nodes {
		// Hollow circles: the paper inside, the level's colour around.
		radius := float32(mindKnotR)
		if n.level == 0 {
			radius = mindKnotR + 1
		}
		var dot ui.Path
		dot.Circle(ox+n.knotX, oy+n.knotY, radius)
		p.FillPath(&dot, white)
		p.StrokePath(&dot, 1.6, levelColour(n.level))
	}
}

// markmapDiagramMap draws a mind map: painted first, then the labels over it.
func (a *notebookApp) markmapDiagramMap(root *markmapNode) {
	m := layoutMindMap(root)
	if len(m.nodes) == 0 {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
		ui.Box().Style(s.Width(m.width), s.Height(m.height), s.MinWidth(m.width), s.NoShrink(true)).
			Draw(func(p *ui.Painter, r ui.Rect) { m.paint(p, r) }).
			Children(func() {
				for _, n := range m.nodes {
					mindLabel(n)
				}
			})
	})
}

// mindLabel draws one label of the map, in the colour of its level.
func mindLabel(n mindNode) {
	weight := s.Regular
	if n.level == 0 {
		weight = s.Bold
	}
	ui.Text(strings.TrimSpace(n.text)).Style(
		s.Position(s.Absolute), s.Left(n.x), s.Top(n.y), s.Width(n.w+2), s.Height(n.h),
		s.FontSize(mindFontSize), s.FontWeight(weight), s.TextColor(levelColour(n.level)), s.Padding(0, 0))
}
