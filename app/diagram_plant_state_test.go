package main

import (
	"strings"
	"testing"
)

// A PlantUML state diagram is read as states and transitions, with `[*]` as a
// dot at each end, and laid out by the flow chart's own layers.
func TestAPlantStateIsReadAndLaidOut(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"[*] --> 待付款",
		"待付款 --> 已付款 : 支付成功",
		"待付款 --> 已取消 : 超时",
		"已付款 --> [*]",
		"@enduml",
	}, "\n")
	g := plantStateGraph(src)
	if len(g.nodes) == 0 {
		t.Fatal("a state diagram was not read")
	}
	// Three states, plus one dot for the start and one for the end.
	if len(g.nodes) != 5 {
		t.Fatalf("the chart has %d nodes: %+v", len(g.nodes), g.nodes)
	}
	dots := 0
	for _, n := range g.nodes {
		if n.circle {
			dots++
		}
	}
	if dots != 2 {
		t.Fatalf("the chart has %d dots", dots)
	}
	if len(g.edges) != 4 {
		t.Fatalf("the chart has %d transitions", len(g.edges))
	}
	if g.edges[1].label != "支付成功" {
		t.Fatalf("the transition reads %q", g.edges[1].label)
	}
	chart := plantStateChart(src)
	if chart == nil || chart.width <= 0 || chart.height <= 0 {
		t.Fatalf("the chart was not laid out: %+v", chart)
	}
	byLabel := map[string]*flowNode{}
	for _, n := range chart.nodes {
		byLabel[n.label] = n
	}
	start := chart.nodes[0]
	if start.shape != flowCircle || start.w != 14 || start.h != 14 {
		t.Fatalf("the start dot is %v at %.0f×%.0f", start.shape, start.w, start.h)
	}
	// A start leads into a state, and a state leads down into the end.
	paid, done := byLabel["待付款"], byLabel["已付款"]
	if paid == nil || done == nil {
		t.Fatalf("the states are missing: %+v", byLabel)
	}
	if !(start.y < paid.y && paid.y < done.y) {
		t.Fatalf("the rows are at %.1f, %.1f, %.1f", start.y, paid.y, done.y)
	}
}

// `state` lines name a state of their own, with `as` giving the id.
func TestAPlantStateReadsItsDeclarations(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		`state "等待审核" as W`,
		"state 已归档",
		"W --> 已归档",
		"@enduml",
	}, "\n")
	g := plantStateGraph(src)
	var labels []string
	for _, n := range g.nodes {
		labels = append(labels, n.label)
	}
	if strings.Join(labels, "|") != "等待审核|已归档" {
		t.Fatalf("the states are %q", labels)
	}
	if len(g.edges) != 1 || g.edges[0].from != "W" || g.edges[0].to != "已归档" {
		t.Fatalf("the transition is %+v", g.edges)
	}
}

// A class diagram, a sequence diagram and a plain code block are not state
// diagrams, and are left to their own readers.
func TestAFenceThatIsNoStateIsLeftAlone(t *testing.T) {
	for _, src := range []string{
		"@startuml\nclass 笔记 {\n  +标题\n}\n笔记 --> 标签\n@enduml",
		"@startuml\nparticipant 用户\n用户 -> 网关 : 登录\n@enduml",
		"```mermaid\ngraph TD\n  A --> B\n```",
		"@startuml\n@enduml",
	} {
		if looksLikePlantState(src) && plantStateChart(src) != nil {
			t.Fatalf("%q was read as a state diagram", src)
		}
	}
}

// A state diagram's transitions carry a label after a colon, and that is also
// what makes a PlantUML source read as a sequence diagram. The state reader has
// to come first: 0.9.15 dispatched the sequence one first and drew the states as
// lifelines with `[*]` for participants.
func TestAStateDiagramIsNotTakenForASequence(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"[*] --> 待付款",
		"待付款 --> 已付款 : 支付成功",
		"@enduml",
	}, "\n")
	if !looksLikePlantSequence(src) {
		t.Fatal("the clash this test guards is gone: the sequence reader no longer claims it")
	}
	if plantStateChart(src) == nil {
		t.Fatal("the state chart was not read")
	}
}
