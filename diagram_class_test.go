package main

import (
	"strings"
	"testing"
)

// guideClasses is the class diagram the syntax guide writes.
const guideClasses = `@startuml
class 王子服 {
  -姓名: String
  -身份: 书生
  -性格: 痴情
  +游学()
  +求婚()
}
class 婴宁 {
  -真身: 狐仙
  -特点: 善笑
  +化身人形()
}
class 婴宁母亲 {
  -身份: 老狐仙
  +保护女儿()
}
王子服 --> 婴宁 : 爱慕
婴宁 --> 王子服 : 钟情
婴宁母亲 --> 婴宁 : 母女情深
@enduml
`

// The guide's classes keep their fields apart from their methods, and their
// relations keep their labels and directions.
func TestClassDiagramParsesMembersAndRelations(t *testing.T) {
	boxes, relations := parseClassDiagram(guideClasses)
	if len(boxes) != 3 {
		t.Fatalf("classes = %d", len(boxes))
	}
	if len(boxes[0].fields) != 3 || len(boxes[0].methods) != 2 {
		t.Fatalf("王子服 = %+v", boxes[0])
	}
	if boxes[0].fields[1] != "身份: 书生" {
		t.Fatalf("field = %q", boxes[0].fields[1])
	}
	if len(relations) != 3 {
		t.Fatalf("relations = %+v", relations)
	}
	if relations[0].label != "爱慕" || relations[0].from != 0 || relations[0].to != 1 {
		t.Fatalf("first relation = %+v", relations[0])
	}
	// A cycle (爱慕 and 钟情 point both ways) still terminates and layers.
	chart := layoutClassChart(boxes, relations)
	if chart.width <= 0 || chart.height <= 0 {
		t.Fatalf("chart is %.1fx%.1f", chart.width, chart.height)
	}
	if len(chart.labels) != 3 {
		t.Fatalf("labels = %+v", chart.labels)
	}
	for _, b := range chart.boxes {
		if b.x < 0 || b.y < 0 || b.x+b.w > chart.width+0.01 || b.y+b.h > chart.height+0.01 {
			t.Fatalf("%q at %.1f,%.1f is outside the chart", b.name, b.x, b.y)
		}
		if b.headerH <= 0 || b.w < 120 {
			t.Fatalf("%q is %.1fx%.1f", b.name, b.w, b.h)
		}
	}
}

// `..>` is a dependency: a dashed curve, not an association.
func TestClassDiagramDependencyIsDashed(t *testing.T) {
	boxes, relations := parseClassDiagram("class A\nclass B\nA ..> B : 使用\n")
	if len(boxes) != 2 || len(relations) != 1 {
		t.Fatalf("boxes=%d relations=%d", len(boxes), len(relations))
	}
	if !relations[0].dashed {
		t.Fatalf("relation = %+v", relations[0])
	}
	if relations[0].label != "使用" {
		t.Fatalf("label = %q", relations[0].label)
	}
}

// The guide's mind map keeps its tree, and every branch of it gets a place.
func TestMindMapLaysTheOutlineOut(t *testing.T) {
	root := parseMarkmap(`# 聊斋志异·婴宁
- **王子服**
  - 身份：书生
  - 性格：痴情专一
- **婴宁**
  - 真身：狐仙转世
- **鬼仆**
  - 职责：守护主人
`)
	m := layoutMindMap(root)
	if len(m.nodes) == 0 || len(m.links) == 0 {
		t.Fatalf("nodes=%d links=%d", len(m.nodes), len(m.links))
	}
	if m.width <= 0 || m.height <= 0 {
		t.Fatalf("map is %.1fx%.1f", m.width, m.height)
	}
	// The root is the leftmost label and the only one at level 0.
	rootNode := m.nodes[len(m.nodes)-1]
	if rootNode.level != 0 || !strings.Contains(rootNode.text, "聊斋志异") {
		t.Fatalf("root = %+v", rootNode)
	}
	for _, n := range m.nodes {
		if n.level > 0 && n.x <= rootNode.x {
			t.Fatalf("%q is not right of the root", n.text)
		}
	}
	// The levels take the three colours of the original: the root's dark green,
	// the branches' purple, the leaves' green.
	if got := levelColour(0); got != mindRootColour {
		t.Fatalf("level 0 colour = %v", got)
	}
	if got := levelColour(1); got != mindBranchInk {
		t.Fatalf("level 1 colour = %v", got)
	}
	if got := levelColour(2); got != mindLeafColour {
		t.Fatalf("level 2 colour = %v", got)
	}
	levels := map[int]bool{}
	for _, n := range m.nodes {
		levels[n.level] = true
	}
	if !levels[0] || !levels[1] || !levels[2] {
		t.Fatalf("levels = %v", levels)
	}
}

// A source that declares classes is a class diagram, whatever its relations
// say: a relation's label after a colon reads like a sequence message, and the
// guide's class diagram used to be drawn as lifelines carrying the classes.
func TestAClassDiagramIsNotASequence(t *testing.T) {
	src := "@startuml\nclass 王子服 {\n  -姓名: String\n  +游学()\n}\nclass 婴宁 {\n  -真身: 狐仙\n}\n王子服 --> 婴宁 : 爱慕\n@enduml\n"
	if !looksLikePlantClass(src) {
		t.Fatal("a source with classes is not read as a class diagram")
	}
	if looksLikePlantSequence(src) {
		t.Fatal("a class diagram is read as a sequence diagram")
	}
	// A sequence diagram still is one.
	seq := "@startuml\nparticipant 甲\n甲 -> 乙 : 下单\n@enduml\n"
	if !looksLikePlantSequence(seq) {
		t.Fatal("a sequence diagram stopped being one")
	}
}

// Two classes joined both ways take a side each: drawn from the middle of the
// same edge, the two curves crossed over the label between them.
func TestOppositeRelationsRunOnTheirOwnSides(t *testing.T) {
	relations := []classRelation{{from: 0, to: 1, label: "爱慕"}, {from: 1, to: 0, label: "钟情"}}
	shifts := pairShifts(relations)
	if shifts[0] == 0 || shifts[0] == shifts[1] {
		t.Fatalf("the two curves take the same side: %v", shifts)
	}
	if shifts[0] != -shifts[1] {
		t.Fatalf("the two curves are not symmetric about the edge: %v", shifts)
	}
	// A relation no one answers keeps the middle.
	if lone := pairShifts([]classRelation{{from: 0, to: 1}}); lone[0] != 0 {
		t.Fatalf("a lone relation was moved off the middle: %v", lone)
	}
}
