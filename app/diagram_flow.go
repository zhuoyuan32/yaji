package main

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// The original draws a Mermaid flow chart with JavaScript, which lays it out in
// layers: every node in the layer its edges reach it from, the layers stacked
// the way `graph TD` says, and the nodes of a layer spread across it. This file
// does the same in Go — ranks, an order that keeps the edges short, positions,
// then the arrows as lines with arrowheads — instead of the rows of boxes with
// arrow characters it drew before.

// flowShape is the outline a node is drawn in.
type flowShape int

const (
	flowRect flowShape = iota
	flowRound
	flowDiamond
	flowCircle
)

// flowNode is one node of a laid-out chart.
type flowNode struct {
	id    string
	label string
	lines []string
	shape flowShape

	// w and h are the node's size, x and y its top left corner.
	w, h  float32
	x, y  float32
	layer int
	order int
	// group is the innermost subgraph the node is in, or -1: the layout keeps
	// a group's nodes together so its box has room of its own.
	group int
	// dot is a state diagram's `[*]`: a small filled mark with no label.
	dot bool
	// component is a component diagram's box: a rectangle with two tabs on its
	// left edge, painted by the chart itself.
	component bool
	// fill and ink are the colours a `classDef` gave the node; zero for the
	// chart's own white and hairline. text is its `color`, border its
	// `stroke-width`.
	fill, ink s.Color
	text      s.Color
	border    float32
}

// flowEdge is one arrow, by the index of its ends in the chart's nodes.
type flowEdge struct {
	from, to int
	label    string
}

// flowLabel is an arrow's label, over the middle of its elbow.
type flowLabel struct {
	text string
	x, y float32
	w, h float32
}

// flowChart is a flow chart laid out: what to draw, and how big it is.
type flowChart struct {
	right  bool
	nodes  []*flowNode
	edges  []flowEdge
	labels []flowLabel
	// groups are the subgraphs' boxes, filled in after the nodes are placed.
	groups []flowGroup
	// edgeInk is the colour a `linkStyle` gave an arrow, by its index; edgeW its
	// width. inkAll and widthAll are what `linkStyle default …` gave them all.
	edgeInk  map[int]s.Color
	inkAll   s.Color
	edgeW    map[int]float32
	widthAll float32
	width    float32
	height   float32
}

// flowGroup is a subgraph drawn around its nodes: a box behind them, with its
// title at the top left inside it.
type flowGroup struct {
	title string
	nodes []*flowNode
	x, y  float32
	w, h  float32
}

const (
	flowFontSize   = 12.5
	flowLabelSize  = 11
	flowLineHeight = flowFontSize * 1.35
	// flowPadX and flowPadY are the room inside a node's outline.
	flowPadX = 11
	flowPadY = 7
	// flowAcrossGap is the room between two nodes of a layer, flowDownGap the
	// room between two layers.
	flowAcrossGap = 26
	flowDownGap   = 42
	// flowMargin keeps the chart off the edges it is drawn inside.
	flowMargin = 6
	// flowGroupPad is the room a subgraph leaves around the nodes it holds,
	// and flowGroupTitle the line its title takes over them.
	flowGroupPad = 12
	// flowComponentTab is the room a component's two tabs take on its left edge.
	flowComponentTab = 12
	flowGroupTitle   = 16
	flowGroupSize    = 11
	// flowGroupGap is the room two subgraphs leave between them.
	flowGroupGap = 26
)

// regexpFlowBR matches the line breaks Mermaid writes inside a label.
var regexpFlowBR = regexp.MustCompile(`(?i)<br\s*/?>`)

// flowTextWidth is how wide a label is in the chart's font, close enough to
// size its box: a CJK character is square, a Latin one about half.
func flowTextWidth(text string, size float32) float32 {
	var w float32
	for _, r := range text {
		switch {
		case r >= 0x2E80:
			w += size
		case r == ' ':
			w += size * 0.3
		case r >= 'A' && r <= 'Z':
			w += size * 0.64
		case strings.ContainsRune("iljtfrI.,:;'!|()[]", r):
			w += size * 0.32
		default:
			w += size * 0.55
		}
	}
	return w
}

// layoutFlowChart lays a parsed flow chart out: node sizes from their labels,
// layers from the edges, the order within a layer from its neighbours, and the
// positions from both.
func layoutFlowChart(g mermaidGraph) *flowChart {
	chart := &flowChart{right: g.right}
	if len(g.nodes) == 0 {
		return chart
	}
	index := make(map[string]int, len(g.nodes))
	for i, n := range g.nodes {
		index[n.id] = i
		node := &flowNode{
			id: n.id, label: n.label, shape: flowShapeOf(n), group: -1,
			dot: n.dot, component: n.component,
		}
		if st, ok := g.styles[n.styleClass]; ok {
			if strings.HasPrefix(st.fill, "#") {
				node.fill = s.Hex(st.fill)
			}
			if strings.HasPrefix(st.stroke, "#") {
				node.ink = s.Hex(st.stroke)
			}
			if strings.HasPrefix(st.text, "#") {
				node.text = s.Hex(st.text)
			}
			if w, err := strconv.ParseFloat(st.width, 32); err == nil && w > 0 {
				node.border = float32(w)
			}
		}
		if n.dot {
			// A `[*]` is a filled mark: the chart's ink all the way through.
			node.fill = flowInk
		} else if strings.TrimSpace(node.label) == "" {
			node.label = n.id
		}
		node.lines = flowLabelLines(node.label)
		chart.nodes = append(chart.nodes, node)
	}
	for gi, pg := range g.groups {
		for _, id := range pg.nodes {
			if i, ok := index[id]; ok {
				chart.nodes[i].group = gi
			}
		}
	}
	for i, e := range g.edges {
		from, okFrom := index[e.from]
		to, okTo := index[e.to]
		if !okFrom || !okTo || from == to {
			continue
		}
		chart.edges = append(chart.edges, flowEdge{from: from, to: to, label: e.label})
		idx := len(chart.edges) - 1
		if hex, ok := g.edgeInk[i]; ok && strings.HasPrefix(hex, "#") {
			if chart.edgeInk == nil {
				chart.edgeInk = map[int]s.Color{}
			}
			chart.edgeInk[idx] = s.Hex(hex)
		}
		if w, ok := g.edgeWidth[i]; ok {
			if f, err := strconv.ParseFloat(w, 32); err == nil && f > 0 {
				if chart.edgeW == nil {
					chart.edgeW = map[int]float32{}
				}
				chart.edgeW[idx] = float32(f)
			}
		}
	}
	if strings.HasPrefix(g.edgeInkAll, "#") {
		chart.inkAll = s.Hex(g.edgeInkAll)
	}
	if f, err := strconv.ParseFloat(g.edgeWidthAll, 32); err == nil && f > 0 {
		chart.widthAll = float32(f)
	}
	chart.measure()
	chart.assignLayers()
	chart.orderLayers()
	chart.groupLayers()
	// The subgraphs are known before the nodes are placed: a chart with them
	// is laid out by group (one column for each), not by layer alone.
	chart.buildGroups(g.groups, index)
	chart.place()
	chart.placeGroups()
	chart.placeLabels()
	chart.fit()
	return chart
}

// buildGroups takes the parsed subgraphs, with their nodes as the chart holds
// them: a subgraph of no nodes draws nothing.
func (c *flowChart) buildGroups(parsed []mermaidGroup, index map[string]int) {
	for _, pg := range parsed {
		g := flowGroup{title: pg.title}
		for _, id := range pg.nodes {
			if i, ok := index[id]; ok && i < len(c.nodes) {
				g.nodes = append(g.nodes, c.nodes[i])
			}
		}
		if len(g.nodes) > 0 {
			c.groups = append(c.groups, g)
		}
	}
}

// placeGroups puts a box around each subgraph's nodes, with room for the title,
// and moves the whole chart right and down when a box reaches past the margin:
// a subgraph's box is part of the chart, not a thing over it.
func (c *flowChart) placeGroups() {
	for i := range c.groups {
		g := &c.groups[i]
		minX, minY := float32(1e9), float32(1e9)
		maxX, maxY := float32(-1e9), float32(-1e9)
		for _, n := range g.nodes {
			minX = min(minX, n.x)
			minY = min(minY, n.y)
			maxX = max(maxX, n.x+n.w)
			maxY = max(maxY, n.y+n.h)
		}
		g.x, g.y = minX-flowGroupPad, minY-flowGroupPad-flowGroupTitle
		g.w, g.h = maxX-minX+2*flowGroupPad, maxY-minY+2*flowGroupPad+flowGroupTitle
	}
	// A box above or left of the chart's margin takes the chart with it.
	dx, dy := float32(0), float32(0)
	for _, g := range c.groups {
		dx = max(dx, flowMargin-g.x)
		dy = max(dy, flowMargin-g.y)
	}
	if dx == 0 && dy == 0 {
		return
	}
	for _, n := range c.nodes {
		n.x, n.y = n.x+dx, n.y+dy
	}
	for i := range c.groups {
		c.groups[i].x, c.groups[i].y = c.groups[i].x+dx, c.groups[i].y+dy
	}
}

// fit sizes the chart to what it draws: its nodes, its subgraphs' boxes and its
// arrows' labels.
func (c *flowChart) fit() {
	maxX, maxY := float32(0), float32(0)
	for _, n := range c.nodes {
		maxX, maxY = max(maxX, n.x+n.w), max(maxY, n.y+n.h)
	}
	for _, g := range c.groups {
		maxX, maxY = max(maxX, g.x+g.w), max(maxY, g.y+g.h)
	}
	for _, l := range c.labels {
		maxX, maxY = max(maxX, l.x+l.w), max(maxY, l.y+l.h)
	}
	c.width, c.height = maxX+flowMargin, maxY+flowMargin+flowDownGap/2
}

// flowShapeOf is the outline a parsed node asks for.
func flowShapeOf(n mermaidNode) flowShape {
	switch {
	case n.diamond:
		return flowDiamond
	case n.circle:
		return flowCircle
	case n.round:
		return flowRound
	}
	return flowRect
}

// flowLabelLines cuts a label at the line breaks Mermaid writes.
func flowLabelLines(label string) []string {
	lines := strings.Split(regexpFlowBR.ReplaceAllString(label, "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

// measure gives every node the size its label needs.
func (c *flowChart) measure() {
	for _, n := range c.nodes {
		if n.dot {
			// A state's `[*]`: a small mark, not a circle around a label.
			n.w, n.h = 14, 14
			n.lines = []string{""}
			continue
		}
		var widest float32
		for _, line := range n.lines {
			if w := flowTextWidth(line, flowFontSize); w > widest {
				widest = w
			}
		}
		n.w = max(widest+2*flowPadX, 58)
		if n.component {
			// The two tabs take room on the left edge.
			n.w += flowComponentTab
		}
		n.h = float32(len(n.lines))*flowLineHeight + 2*flowPadY
		switch n.shape {
		case flowDiamond:
			// A diamond has four sloped sides: give its text room.
			n.w += flowPadX * 2
			n.h += flowPadY * 2
		case flowCircle:
			side := max(n.w, n.h) + flowPadX
			n.w, n.h = side, side
		}
	}
}

// assignLayers puts every node one layer below the furthest node an edge
// reaches it from, and the nodes of a cycle below the nodes before them.
func (c *flowChart) assignLayers() {
	incoming := make([]int, len(c.nodes))
	out := make([][]int, len(c.nodes))
	from := make([][]int, len(c.nodes))
	for _, e := range c.edges {
		out[e.from] = append(out[e.from], e.to)
		from[e.to] = append(from[e.to], e.from)
		incoming[e.to]++
	}
	layer := make([]int, len(c.nodes))
	var queue []int
	for i, n := range incoming {
		if n == 0 {
			queue = append(queue, i)
		}
	}
	if len(queue) == 0 {
		queue = append(queue, 0)
	}
	placed := make([]bool, len(c.nodes))
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if placed[at] {
			continue
		}
		placed[at] = true
		for _, to := range out[at] {
			if layer[at]+1 > layer[to] {
				layer[to] = layer[at] + 1
			}
			incoming[to]--
			if incoming[to] <= 0 {
				queue = append(queue, to)
			}
		}
	}
	// Whatever a cycle kept out of the queue goes below the furthest node that
	// reaches it, in passes that always end.
	for pass := 0; pass < len(c.nodes); pass++ {
		changed := false
		for i := range c.nodes {
			if placed[i] {
				continue
			}
			best := -1
			for _, f := range from[i] {
				if placed[f] && layer[f] >= best {
					best = layer[f]
				}
			}
			if best >= 0 {
				layer[i] = best + 1
				placed[i] = true
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	last := 0
	for _, l := range layer {
		if l > last {
			last = l
		}
	}
	for i := range c.nodes {
		if !placed[i] {
			layer[i] = last + 1
		}
		c.nodes[i].layer = layer[i]
	}
}

// orderLayers numbers the nodes of every layer, then reorders each layer by the
// middle of its neighbours' places so that the edges cross as little as the
// chart allows.
func (c *flowChart) orderLayers() {
	layers := c.byLayer()
	for _, layer := range layers {
		for i, n := range layer {
			n.order = i
		}
	}
	out := make([][]int, len(c.nodes))
	in := make([][]int, len(c.nodes))
	for _, e := range c.edges {
		out[e.from] = append(out[e.from], e.to)
		in[e.to] = append(in[e.to], e.from)
	}
	place := func(layer []*flowNode) map[int]float32 {
		at := make(map[int]float32, len(layer))
		for i, n := range layer {
			at[c.index(n)] = float32(i)
		}
		return at
	}
	barycentre := func(n *flowNode, neighbours [][]int, at map[int]float32) (float32, bool) {
		var sum float32
		var count int
		for _, k := range neighbours[c.index(n)] {
			if p, ok := at[k]; ok {
				sum += p
				count++
			}
		}
		if count == 0 {
			return 0, false
		}
		return sum / float32(count), true
	}
	// Down the layers and up again, twice: enough for a guide's chart, and
	// bounded so that a tangled one cannot spin.
	for sweep := 0; sweep < 4; sweep++ {
		if sweep%2 == 0 {
			for i := 1; i < len(layers); i++ {
				sortLayerByBarycentre(layers[i], in, place(layers[i-1]), barycentre)
			}
			continue
		}
		for i := len(layers) - 2; i >= 0; i-- {
			sortLayerByBarycentre(layers[i], out, place(layers[i+1]), barycentre)
		}
	}
	for _, layer := range layers {
		for i, n := range layer {
			n.order = i
		}
	}
}

// sortLayerByBarycentre orders one layer by where its neighbours sit, keeping
// nodes without neighbours where they were.
func sortLayerByBarycentre(layer []*flowNode, neighbours [][]int, at map[int]float32,
	barycentre func(*flowNode, [][]int, map[int]float32) (float32, bool)) {
	keys := make(map[*flowNode]float32, len(layer))
	for _, n := range layer {
		if b, ok := barycentre(n, neighbours, at); ok {
			keys[n] = b
			continue
		}
		keys[n] = float32(n.order)
	}
	for i := 1; i < len(layer); i++ {
		for j := i; j > 0 && keys[layer[j-1]] > keys[layer[j]]; j-- {
			layer[j-1], layer[j] = layer[j], layer[j-1]
		}
	}
}

// byLayer groups the nodes by layer, each layer in its own order.
func (c *flowChart) byLayer() [][]*flowNode {
	last := 0
	for _, n := range c.nodes {
		if n.layer > last {
			last = n.layer
		}
	}
	layers := make([][]*flowNode, last+1)
	for _, n := range c.nodes {
		layers[n.layer] = append(layers[n.layer], n)
	}
	for _, layer := range layers {
		for i := 1; i < len(layer); i++ {
			for j := i; j > 0 && layer[j-1].order > layer[j].order; j-- {
				layer[j-1], layer[j] = layer[j], layer[j-1]
			}
		}
	}
	return layers
}

// groupLayers puts the nodes of one subgraph side by side in their layers: a
// layer's nodes keep their order, and the groups of a layer are gathered, so a
// subgraph's box has room and the boxes of two side by side do not overlap.
func (c *flowChart) groupLayers() {
	for _, layer := range c.byLayer() {
		sort.SliceStable(layer, func(i, j int) bool { return layer[i].group < layer[j].group })
		for i, n := range layer {
			n.order = i
		}
	}
}

// index returns the node's place in the chart.
func (c *flowChart) index(n *flowNode) int {
	for i, node := range c.nodes {
		if node == n {
			return i
		}
	}
	return 0
}

// acrossOf is a node's size across the layers, alongOf its size along them.
func (c *flowChart) acrossOf(n *flowNode) float32 {
	if c.right {
		return n.h
	}
	return n.w
}

func (c *flowChart) alongOf(n *flowNode) float32 {
	if c.right {
		return n.w
	}
	return n.h
}

// place puts the layers one after another and the nodes of a layer side by
// side, each layer centred on the chart's middle.
func (c *flowChart) place() {
	if len(c.groups) > 0 {
		c.placeByGroup()
		return
	}
	layers := c.byLayer()
	// spanOf is what a layer takes across the chart: its nodes, the room
	// between them, and the room two subgraphs leave between their boxes.
	spanOf := func(layer []*flowNode) float32 {
		var span float32
		for i, n := range layer {
			if i > 0 {
				span += flowAcrossGap
				if n.group != layer[i-1].group {
					span += flowGroupGap
				}
			}
			span += c.acrossOf(n)
		}
		return span
	}
	var across float32
	for _, layer := range layers {
		if span := spanOf(layer); span > across {
			across = span
		}
	}
	var along float32
	for _, layer := range layers {
		var thickness float32
		for _, n := range layer {
			if t := c.alongOf(n); t > thickness {
				thickness = t
			}
		}
		at := (across - spanOf(layer)) / 2
		for i, n := range layer {
			if i > 0 && n.group != layer[i-1].group {
				at += flowGroupGap
			}
			a := c.acrossOf(n)
			centreAcross, centreAlong := at+a/2, along+thickness/2
			if c.right {
				n.y, n.x = centreAcross-a/2, centreAlong-c.alongOf(n)/2
			} else {
				n.x, n.y = centreAcross-a/2, centreAlong-c.alongOf(n)/2
			}
			at += a + flowAcrossGap
		}
		along += thickness + flowDownGap
	}
	depth := max(along-flowDownGap, 0)
	for _, n := range c.nodes {
		n.x += flowMargin
		n.y += flowMargin
	}
	if c.right {
		c.width, c.height = depth+2*flowMargin+flowDownGap/2, across+2*flowMargin
		return
	}
	c.width, c.height = across+2*flowMargin, depth+2*flowMargin+flowDownGap/2
}

// placeByGroup lays a chart with subgraphs out as a grid: one column for each
// group, in the order the groups appear, and one row for each layer. A group's
// nodes share a column, so the boxes of two groups never overlap — which is what
// a plain layer layout cannot promise, as a group reaches over the layers of
// another.
func (c *flowChart) placeByGroup() {
	// The columns: each group's widest node, and the gaps between them.
	width := map[int]float32{}
	seen := []int{}
	for _, n := range c.nodes {
		if _, ok := width[n.group]; !ok {
			seen = append(seen, n.group)
		}
		width[n.group] = max(width[n.group], n.w)
	}
	// A group's column is as wide as its box: its widest node and its padding.
	centre := map[int]float32{}
	at := float32(flowMargin)
	for _, g := range seen {
		w := width[g] + 2*flowGroupPad
		centre[g] = at + w/2
		at += w + flowGroupGap
	}
	cross := at

	// The rows: one layer at a time, its nodes as thick as the tallest.
	layers := c.byLayer()
	along := float32(flowMargin)
	for _, layer := range layers {
		var thickness float32
		for _, n := range layer {
			thickness = max(thickness, c.alongOf(n))
		}
		for _, n := range layer {
			a := c.acrossOf(n)
			middle, midAlong := centre[n.group], along+thickness/2
			if c.right {
				n.y, n.x = middle-a/2, midAlong-c.alongOf(n)/2
			} else {
				n.x, n.y = middle-a/2, midAlong-c.alongOf(n)/2
			}
		}
		along += thickness + flowDownGap
	}
	depth := max(along-flowDownGap, 0)
	if c.right {
		c.width, c.height = depth+2*flowMargin, cross
		return
	}
	c.width, c.height = cross, depth+2*flowMargin
}

// placeLabels puts every arrow's label over the middle of its elbow, where
// Mermaid puts it, so the line reads as broken by its own label.
func (c *flowChart) placeLabels() {
	for _, e := range c.edges {
		if strings.TrimSpace(e.label) == "" {
			continue
		}
		points := c.edgePoints(c.nodes[e.from], c.nodes[e.to])
		if len(points) < 3 {
			continue
		}
		// The label sits on the middle of the bend, which the two arrows of a
		// fork take to opposite sides of the chart.
		a, b := points[1], points[2]
		label := flowLabel{text: e.label}
		label.w = flowTextWidth(e.label, flowLabelSize) + 10
		label.h = flowLabelSize*1.35 + 2
		const towards = 0.5
		label.x = a.X + (b.X-a.X)*towards - label.w/2
		label.y = a.Y + (b.Y-a.Y)*towards - label.h/2
		c.labels = append(c.labels, label)
	}
}

// paint draws what a node's own box cannot: the arrows, and the diamonds and
// circles, which are paths rather than boxes.
// paint draws the chart inside box, which is where its own element sits in the
// window: the chart's coordinates are its own, the painter's are the window's.
// flowEdgeColor is the green of Mermaid's arrows, flowInk the near-black of a
// box's hairline.
var (
	flowEdgeColor = s.Hex("#3E8E5A")
	flowInk       = s.RGBA(50, 50, 50, 0.85)
	// A subgraph's box is a quiet plate under its nodes, as Mermaid's is.
	flowGroupFill = s.LightDark(s.Hex("#F6F5F0"), s.Hex("#FFFFFF").Alpha(.05))
	flowGroupLine = s.LightDark(s.Hex("#1F1E1C").Alpha(.12), s.Hex("#FFFFFF").Alpha(.12))
)

func (c *flowChart) paint(p *ui.Painter, box ui.Rect) {
	border, fill := flowEdgeColor, white
	ox, oy := box.X, box.Y
	// The subgraphs' boxes first, the outer before the ones inside it, so the
	// nodes and arrows read over them.
	for _, g := range c.groupsByArea() {
		r := ui.Rect{X: ox + g.x, Y: oy + g.y, W: g.w, H: g.h}
		p.Fill(r, flowGroupFill, 8)
		p.Border(r, flowGroupLine, 1, 8)
	}
	for i, e := range c.edges {
		ink := border
		if c.inkAll.IsSet() {
			ink = c.inkAll
		}
		if set, ok := c.edgeInk[i]; ok && set.IsSet() {
			ink = set
		}
		w := float32(1.4)
		if c.widthAll > 0 {
			w = c.widthAll
		}
		if set, ok := c.edgeW[i]; ok && set > 0 {
			w = set
		}
		c.paintEdge(p, e, ink, w, ox, oy)
	}
	for _, n := range c.nodes {
		if n.component {
			// A component's box and the two tabs its left edge carries: the
			// chart paints them so the label can sit clear of the tabs.
			r := ui.Rect{X: ox + n.x, Y: oy + n.y, W: n.w, H: n.h}
			tabFill := white
			if n.fill.IsSet() {
				tabFill = n.fill
			}
			p.Fill(r, tabFill, 2)
			p.Border(r, flowInk, 1, 2)
			tabW, tabH := float32(8), float32(12)
			for _, ty := range []float32{n.y + 8, n.y + n.h - 8 - tabH} {
				tab := ui.Rect{X: ox + n.x + 4, Y: oy + ty, W: tabW, H: tabH}
				p.Fill(tab, tabFill, 1)
				p.Border(tab, flowInk, 1, 1)
			}
			continue
		}
		switch n.shape {
		case flowDiamond:
			var path ui.Path
			path.MoveTo(ox+n.x+n.w/2, oy+n.y)
			path.LineTo(ox+n.x+n.w, oy+n.y+n.h/2)
			path.LineTo(ox+n.x+n.w/2, oy+n.y+n.h)
			path.LineTo(ox+n.x, oy+n.y+n.h/2)
			path.Close()
			p.FillPath(&path, fill)
			p.StrokePath(&path, 1, flowInk)
		case flowCircle:
			var path ui.Path
			path.Circle(ox+n.x+n.w/2, oy+n.y+n.h/2, min(n.w, n.h)/2)
			// A `[*]` of a state diagram is a filled mark with no outline.
			dotFill := fill
			if n.fill.IsSet() {
				dotFill = n.fill
			}
			p.FillPath(&path, dotFill)
			if !n.dot {
				p.StrokePath(&path, 1, flowInk)
			}
		}
	}
}

// groupsByArea returns the subgraphs' boxes, the largest first: an outer
// subgraph is painted under the ones nested in it.
func (c *flowChart) groupsByArea() []flowGroup {
	out := append([]flowGroup(nil), c.groups...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].w*out[i].h > out[j].w*out[j].h })
	return out
}

// flowGroupTitleText draws a subgraph's title at the top left inside its box.
func flowGroupTitleText(g flowGroup) {
	ui.Text(g.title).Style(
		s.Position(s.Absolute), s.Left(g.x+flowGroupPad), s.Top(g.y+flowGroupPad/2),
		s.Width(max(g.w-2*flowGroupPad, 1)), s.Height(flowGroupTitle),
		s.FontSize(flowGroupSize), s.TextColor(settingsNoteColor), s.Padding(0, 0))
}

// paintEdge draws one arrow: from the side of its source that faces the target
// to the side of the target that faces back, with its head at that end.
func (c *flowChart) paintEdge(p *ui.Painter, e flowEdge, border s.Color, width float32, ox, oy float32) {
	points := c.edgePoints(c.nodes[e.from], c.nodes[e.to])
	if len(points) < 2 {
		return
	}
	var path ui.Path
	path.MoveTo(ox+points[0].X, oy+points[0].Y)
	for _, pt := range points[1:] {
		path.LineTo(ox+pt.X, oy+pt.Y)
	}
	p.StrokePath(&path, width, border)
	c.paintArrowHead(p, points, border, ox, oy)
}

// arrowSize is how long and how wide an arrow's head is.
const arrowSize = 6

// paintArrowHead draws the head at the end of an arrow, pointing the way its
// last length runs.
func (c *flowChart) paintArrowHead(p *ui.Painter, points []ui.Point, border s.Color, ox, oy float32) {
	tip := points[len(points)-1]
	back := points[len(points)-2]
	dx, dy := tip.X-back.X, tip.Y-back.Y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length == 0 {
		return
	}
	dx, dy = dx/length, dy/length
	// The two corners behind the tip, either side of the line.
	left := ui.Point{X: tip.X - dx*arrowSize + dy*arrowSize*0.6, Y: tip.Y - dy*arrowSize - dx*arrowSize*0.6}
	right := ui.Point{X: tip.X - dx*arrowSize - dy*arrowSize*0.6, Y: tip.Y - dy*arrowSize + dx*arrowSize*0.6}
	var head ui.Path
	head.MoveTo(ox+tip.X, oy+tip.Y)
	head.LineTo(ox+left.X, oy+left.Y)
	head.LineTo(ox+right.X, oy+right.Y)
	head.Close()
	p.FillPath(&head, border)
}

// edgePoints are the corner points of an arrow, from its source to its target.
// An arrow between neighbouring layers elbows across in the middle, so a fan of
// them reads as a tree rather than as a fan of straight lines.
func (c *flowChart) edgePoints(from, to *flowNode) []ui.Point {
	if c.right {
		switch {
		case to.layer > from.layer:
			return []ui.Point{
				{X: from.x + from.w, Y: from.y + from.h/2},
				{X: (from.x + from.w + to.x) / 2, Y: from.y + from.h/2},
				{X: (from.x + from.w + to.x) / 2, Y: to.y + to.h/2},
				{X: to.x, Y: to.y + to.h/2},
			}
		case to.layer < from.layer:
			return c.backward(from, to)
		default:
			return c.sideways(from, to)
		}
	}
	switch {
	case to.layer > from.layer:
		// Down out of the source, then a diagonal into the target: the bend
		// Mermaid draws between two layers.
		midY := (from.y + from.h + to.y) / 2
		return []ui.Point{
			{X: from.x + from.w/2, Y: from.y + from.h},
			{X: from.x + from.w/2, Y: midY},
			{X: to.x + to.w/2, Y: to.y},
		}
	case to.layer < from.layer:
		return c.backward(from, to)
	default:
		return c.sideways(from, to)
	}
}

// backward routes an arrow that points up the chart: out of the side, around,
// and in from the side it comes at.
func (c *flowChart) backward(from, to *flowNode) []ui.Point {
	if c.right {
		return []ui.Point{
			{X: from.x, Y: from.y + from.h/2},
			{X: from.x - flowDownGap/2, Y: from.y + from.h/2},
			{X: from.x - flowDownGap/2, Y: to.y + to.h/2},
			{X: to.x + to.w, Y: to.y + to.h/2},
		}
	}
	return []ui.Point{
		{X: from.x + from.w/2, Y: from.y},
		{X: from.x + from.w/2, Y: from.y - flowDownGap/2},
		{X: to.x + to.w/2, Y: from.y - flowDownGap/2},
		{X: to.x + to.w/2, Y: to.y + to.h},
	}
}

// sideways routes an arrow between two nodes of one layer: out of the side and
// into the other's side.
func (c *flowChart) sideways(from, to *flowNode) []ui.Point {
	if c.right {
		if to.y >= from.y {
			return []ui.Point{
				{X: from.x + from.w/2, Y: from.y + from.h},
				{X: from.x + from.w/2, Y: to.y},
			}
		}
		return []ui.Point{
			{X: from.x + from.w/2, Y: from.y},
			{X: from.x + from.w/2, Y: to.y + to.h},
		}
	}
	if to.x >= from.x {
		return []ui.Point{
			{X: from.x + from.w, Y: from.y + from.h/2},
			{X: to.x, Y: to.y + to.h/2},
		}
	}
	return []ui.Point{
		{X: from.x, Y: from.y + from.h/2},
		{X: to.x + to.w, Y: to.y + to.h/2},
	}
}

// mermaidDiagram draws a flow chart: the arrows on a painted canvas, the nodes
// as boxes over them, and the chart centred in the reading column.
func (a *notebookApp) mermaidDiagram(b *markdown.CodeBlockView) {
	// A sequence diagram first: it is a chart of its own, and its source has
	// no node for a flow chart to find.
	if a.sequenceBlock(b) {
		return
	}
	if a.pieBlock(b) {
		return
	}
	if a.ganttBlock(b) {
		return
	}
	g := parseMermaid(b.Code())
	if len(g.nodes) == 0 {
		markdown.DefaultCodeBlock(b)
		return
	}
	chart := layoutFlowChart(g)
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 0)).Children(func() {
		ui.Text(tr("流程图")).Style(s.FontSize(11), s.TextColor(settingsNoteColor))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			// The chart's own box draws the arrows first, then the nodes paint
			// over them: a box in the row's flow, so its paint has a rect.
			ui.Box().Style(s.Width(chart.width), s.Height(chart.height), s.MinWidth(chart.width), s.NoShrink(true)).
				Draw(func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }).
				Children(func() {
					for _, n := range chart.nodes {
						flowNodeBox(n)
					}
					for _, g := range chart.groups {
						flowGroupTitleText(g)
					}
					for _, l := range chart.labels {
						flowLabelChip(l)
					}
				})
		})
	})
}

// flowNodeBox draws one node's label in its outline: a box for the shapes a box
// can be, a bare label over the path a diamond or a circle is painted as.
func flowNodeBox(n *flowNode) {
	if n.dot {
		// A `[*]` is painted by the chart itself: no box, no label.
		return
	}
	attrs := []s.Attr{
		s.Position(s.Absolute), s.Left(n.x), s.Top(n.y), s.Width(n.w), s.Height(n.h),
		s.Justify(s.Center), s.Align(s.Center), s.Padding(0, 0),
	}
	switch n.shape {
	case flowRect, flowRound:
		if n.component {
			// The box and its tabs are painted by the chart; only the label is
			// an element here, kept clear of the tabs.
			ui.Box().Style(attrs...).Children(func() {
				ui.Text(strings.Join(n.lines, "\n")).Style(
					s.FontSize(flowFontSize), s.TextColor(bodyInk), s.TextAlign(s.Center))
			})
			return
		}
		radius := float32(0)
		if n.shape == flowRound {
			radius = min(n.w, n.h) / 2
		}
		fill, ink := white, flowInk
		if n.fill.IsSet() {
			fill = n.fill
		}
		if n.ink.IsSet() {
			ink = n.ink
		}
		width := float32(1)
		if n.border > 0 {
			width = n.border
		}
		attrs = append(attrs, s.Background(fill), s.BorderWidth(width),
			s.BorderColor(ink), s.Radius(radius))
	}
	label := bodyInk
	if n.text.IsSet() {
		label = n.text
	}
	ui.Box().Style(attrs...).Children(func() {
		ui.Text(strings.Join(n.lines, "\n")).Style(
			s.FontSize(flowFontSize), s.TextColor(label), s.TextAlign(s.Center))
	})
}

// flowLabelChip draws an arrow's label on the paper, so that it reads over the
// line it lies on.
func flowLabelChip(l flowLabel) {
	ui.Text(l.text).Style(
		s.Position(s.Absolute), s.Left(l.x), s.Top(l.y), s.Width(l.w), s.Height(l.h),
		s.FontSize(flowLabelSize), s.TextColor(settingsNoteColor), s.TextAlign(s.Center),
		s.Background(white), s.Padding(0, 0))
}
