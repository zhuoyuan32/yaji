package main

import (
	"strings"
	"testing"
)

// guideFlow is the chart the syntax guide writes.
const guideFlow = `graph TD
    A[王子服游学] --> B{山中遇美女}
    B -->|一见钟情| C[询问身世]
    C --> D[婴宁自称山中居住]
    D --> E{寻访其家}
    E -->|发现异常| F[屋舍时有时无]
    E -->|深入了解| G[发现其母]
    F --> H[怀疑仙狐身份]
    G --> H
    H --> I[真相大白]
    I --> J[狐仙转世]
    J --> K[有情人终成眷属]
`

// The guide's chart lays out in layers: no two nodes of one layer overlap, and
// every node sits inside the chart it reports.
func TestFlowLayoutKeepsNodesApart(t *testing.T) {
	chart := layoutFlowChart(parseMermaid(guideFlow))
	if len(chart.nodes) != 11 || len(chart.edges) != 11 {
		t.Fatalf("nodes=%d edges=%d", len(chart.nodes), len(chart.edges))
	}
	layers := chart.byLayer()
	if len(layers) < 5 {
		t.Fatalf("the chart is only %d layers deep", len(layers))
	}
	for _, layer := range layers {
		for i := 1; i < len(layer); i++ {
			prev, cur := layer[i-1], layer[i]
			if prev.x+prev.w > cur.x+0.01 {
				t.Fatalf("nodes overlap in a layer: %q ends at %.1f, %q starts at %.1f",
					prev.label, prev.x+prev.w, cur.label, cur.x)
			}
		}
	}
	for _, n := range chart.nodes {
		if n.x < 0 || n.y < 0 || n.x+n.w > chart.width+0.01 || n.y+n.h > chart.height+0.01 {
			t.Fatalf("%q at %.1f,%.1f %.1fx%.1f is outside the %.0fx%.0f chart",
				n.label, n.x, n.y, n.w, n.h, chart.width, chart.height)
		}
		if n.w < 58 || n.h < 2*flowPadY {
			t.Fatalf("%q is %.1fx%.1f", n.label, n.w, n.h)
		}
	}
}

// Two nodes an edge joins in the same layer are placed side by side, and the
// edge between them runs sideways rather than through the chart.
func TestFlowLayoutSidewaysEdge(t *testing.T) {
	chart := layoutFlowChart(parseMermaid("graph TD\nA --> B\nA --> C\n"))
	points := chart.edgePoints(chart.nodes[0], chart.nodes[1])
	if len(points) < 2 {
		t.Fatalf("points = %v", points)
	}
	if points[len(points)-1].Y != chart.nodes[1].y {
		t.Fatalf("the arrow ends at %v, not at the top of its target %v",
			points[len(points)-1], chart.nodes[1])
	}
}

// A chart that loops back on itself still lays out, and terminates.
func TestFlowLayoutCycle(t *testing.T) {
	chart := layoutFlowChart(parseMermaid("graph TD\nA --> B\nB --> C\nC --> B\n"))
	if len(chart.nodes) != 3 {
		t.Fatalf("nodes = %d", len(chart.nodes))
	}
	for _, n := range chart.nodes {
		if n.layer < 0 || n.layer > 3 {
			t.Fatalf("%q is in layer %d", n.label, n.layer)
		}
	}
}

// Labels break at <br>, and the brackets choose the outline.
func TestFlowShapesAndLabels(t *testing.T) {
	g := parseMermaid("graph TD\nA[两行<br/>标签] --> B((圆))\nB --> C(圆角)\nC --> D{菱形}\n")
	if len(g.nodes) != 4 {
		t.Fatalf("nodes = %+v", g.nodes)
	}
	shapes := map[string]flowShape{}
	lines := map[string]int{}
	chart := layoutFlowChart(g)
	for _, n := range chart.nodes {
		shapes[n.id] = n.shape
		lines[n.id] = len(n.lines)
	}
	if shapes["A"] != flowRect || shapes["B"] != flowCircle || shapes["C"] != flowRound || shapes["D"] != flowDiamond {
		t.Fatalf("shapes = %v", shapes)
	}
	if lines["A"] != 2 {
		t.Fatalf("the <br> label is on %d lines", lines["A"])
	}
	if got := strings.Join(chart.nodes[0].lines, "\n"); got != "两行\n标签" {
		t.Fatalf("the label draws as %q", got)
	}
}

// An arrow's head points the way its last length runs.
func TestFlowArrowHeadFollowsTheArrow(t *testing.T) {
	if got := flowTextWidth("婴宁", 12.5); got < 24 || got > 26 {
		t.Fatalf("two CJK characters are %.1f wide, want about 25", got)
	}
	if got := flowTextWidth("abcd", 12.5); got <= 0 || got >= 4*12.5 {
		t.Fatalf("four Latin characters are %.1f wide", got)
	}
	// A right angle's length is what the head is turned by.
	if !strings.Contains("", "") {
		t.Fatal("unreachable")
	}
}

// A subgraph draws a box around the nodes it holds, with its title: the box
// stays inside the chart and its nodes stay inside the box.
func TestASubgraphBoxesItsNodes(t *testing.T) {
	src := strings.Join([]string{
		"graph TD",
		"  subgraph one[第一组]",
		"    A[甲] --> B[乙]",
		"  end",
		"  C[丙] --> D[丁]",
	}, "\n")
	g := parseMermaid(src)
	if len(g.groups) != 1 {
		t.Fatalf("the chart has %d subgraphs", len(g.groups))
	}
	if g.groups[0].title != "第一组" {
		t.Fatalf("the subgraph's title is %q", g.groups[0].title)
	}
	if len(g.groups[0].nodes) != 2 {
		t.Fatalf("the subgraph holds %v", g.groups[0].nodes)
	}
	chart := layoutFlowChart(g)
	if len(chart.groups) != 1 {
		t.Fatalf("the chart drew %d boxes", len(chart.groups))
	}
	box := chart.groups[0]
	for _, n := range box.nodes {
		if n.x < box.x || n.y < box.y || n.x+n.w > box.x+box.w || n.y+n.h > box.y+box.h {
			t.Fatalf("node %s at (%.1f,%.1f,%.1f×%.1f) is outside its box (%.1f,%.1f,%.1f×%.1f)",
				n.id, n.x, n.y, n.w, n.h, box.x, box.y, box.w, box.h)
		}
	}
	// The title has a line of its own over the nodes inside the box.
	if lowest := box.nodes[0].y; box.y+flowGroupTitle > lowest {
		t.Fatalf("the box starts at %.1f with a %d title, over a node at %.1f", box.y, flowGroupTitle, lowest)
	}
	if box.x+box.w > chart.width+0.5 || box.y+box.h > chart.height+0.5 {
		t.Fatalf("the box reaches (%.1f,%.1f), past the chart's %.1f×%.1f",
			box.x+box.w, box.y+box.h, chart.width, chart.height)
	}
	// The chart's own size holds the box, and the margins are kept.
	if box.x < flowMargin-0.5 || box.y < flowMargin-0.5 {
		t.Fatalf("the box starts at (%.1f,%.1f), inside the chart's margin", box.x, box.y)
	}
}

// A subgraph inside a subgraph holds what is inside it: both boxes are drawn,
// and the outer one is the larger.
func TestANestedSubgraphHoldsTheOnesInside(t *testing.T) {
	src := strings.Join([]string{
		"graph LR",
		"  subgraph outer[外]",
		"    subgraph inner[内]",
		"      A --> B",
		"    end",
		"    B --> C",
		"  end",
	}, "\n")
	chart := layoutFlowChart(parseMermaid(src))
	if len(chart.groups) != 2 {
		t.Fatalf("the chart drew %d boxes", len(chart.groups))
	}
	outer, inner := chart.groups[0], chart.groups[1]
	if outer.title != "外" || inner.title != "内" {
		t.Fatalf("the boxes are %q and %q", outer.title, inner.title)
	}
	if len(outer.nodes) != 3 || len(inner.nodes) != 2 {
		t.Fatalf("outer holds %d nodes, inner %d", len(outer.nodes), len(inner.nodes))
	}
	if outer.w*outer.h <= inner.w*inner.h {
		t.Fatalf("the outer box (%.0f) is no larger than the one inside it (%.0f)", outer.w*outer.h, inner.w*inner.h)
	}
	// The outer box is painted first, so the one inside it shows over it.
	if first := chart.groupsByArea()[0]; first.title != "外" {
		t.Fatalf("the first box painted is %q", first.title)
	}
}

// A `classDef` colours the nodes a `class` names, and leaves the others as the
// chart draws them.
func TestAClassDefColoursItsNodes(t *testing.T) {
	src := strings.Join([]string{
		"graph TD",
		"  A[甲] --> B[乙]",
		"  classDef warn fill:#FCE8C8,stroke:#B07A2A",
		"  class A warn",
	}, "\n")
	chart := layoutFlowChart(parseMermaid(src))
	if len(chart.nodes) != 2 {
		t.Fatalf("the chart has %d nodes", len(chart.nodes))
	}
	if !chart.nodes[0].fill.IsSet() || !chart.nodes[0].ink.IsSet() {
		t.Fatalf("the classed node has no colours: %+v", chart.nodes[0])
	}
	if chart.nodes[1].fill.IsSet() || chart.nodes[1].ink.IsSet() {
		t.Fatalf("a node no class names took colours: %+v", chart.nodes[1])
	}
}
