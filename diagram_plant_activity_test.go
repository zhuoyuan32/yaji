package main

import (
	"strings"
	"testing"
)

// An activity diagram is read into actions, its start and stop marks, and the
// branch its `if` opens; the branches join again at the action after `endif`.
func TestAPlantActivityIsReadAndLaidOut(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"start",
		":提交订单;",
		"if (库存够吗) then (够)",
		"  :锁定库存;",
		"else (不够)",
		"  :通知缺货;",
		"endif",
		":回复客户;",
		"stop",
		"@enduml",
	}, "\n")
	if !looksLikePlantActivity(src) {
		t.Fatal("an activity diagram was not recognised")
	}
	g := plantActivityGraph(src)
	if len(g.nodes) == 0 {
		t.Fatal("the chart was not read")
	}
	dots := 0
	var labels []string
	for _, n := range g.nodes {
		if n.dot {
			dots++
		}
		if n.label != "" {
			labels = append(labels, n.label)
		}
	}
	if dots != 2 {
		t.Fatalf("the chart has %d marks", dots)
	}
	// 提交订单, 库存够吗 (the diamond), 锁定库存, 通知缺货, 回复客户.
	if strings.Join(labels, "|") != "提交订单|库存够吗|锁定库存|通知缺货|回复客户" {
		t.Fatalf("the labels are %q", labels)
	}
	// The two branches join at 回复客户: it is reached from both of them.
	joined := 0
	for _, e := range g.edges {
		if g.nodes[indexOfNode(g, e.to)].label == "回复客户" {
			joined++
		}
	}
	if joined != 2 {
		t.Fatalf("the join has %d incoming arrows", joined)
	}
	// The branch labels ride on the arrows out of the diamond.
	var branchLabels []string
	for _, e := range g.edges {
		if g.nodes[indexOfNode(g, e.from)].label == "库存够吗" && e.label != "" {
			branchLabels = append(branchLabels, e.label)
		}
	}
	if strings.Join(branchLabels, "|") != "够|不够" {
		t.Fatalf("the branch labels are %q", branchLabels)
	}
	chart := plantActivityChart(src)
	if chart == nil || chart.width <= 0 || chart.height <= 0 {
		t.Fatalf("the chart was not laid out: %+v", chart)
	}
}

// indexOfNode finds the node an edge names, so a test can look at its label.
func indexOfNode(g mermaidGraph, id string) int {
	for i, n := range g.nodes {
		if n.id == id {
			return i
		}
	}
	return 0
}

// A multi-line action keeps its line breaks, and the `;` is not part of it.
func TestAPlantActivityKeepsAMultiLineAction(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"start",
		":第一行",
		"第二行;",
		"stop",
		"@enduml",
	}, "\n")
	g := plantActivityGraph(src)
	var action string
	for _, n := range g.nodes {
		if n.label != "" {
			action = n.label
		}
	}
	if action != "第一行\n第二行" {
		t.Fatalf("the action reads %q", action)
	}
}

// A state diagram, a sequence diagram, a class diagram and a plain code block
// are not activity diagrams.
func TestAFenceThatIsNoActivityIsLeftAlone(t *testing.T) {
	for _, src := range []string{
		"@startuml\n[*] --> 待付款\n待付款 --> 已付款 : 支付\n@enduml",
		"@startuml\nparticipant 用户\n用户 -> 网关 : 登录\n@enduml",
		"@startuml\nclass 笔记 {\n  +标题\n}\n笔记 --> 标签\n@enduml",
		"```mermaid\ngraph TD\n  A --> B\n```",
		"@startuml\n@enduml",
	} {
		if looksLikePlantActivity(src) && plantActivityChart(src) != nil {
			t.Fatalf("%q was read as an activity diagram", src)
		}
	}
}

// An `if` is drawn as the diamond its condition is written in, not as another
// rounded action: 0.9.17 got that wrong and every condition looked like an
// action.
func TestAPlantActivityDrawsItsConditionAsADiamond(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"start",
		":提交订单;",
		"if (库存够吗) then (够)",
		"  :锁定库存;",
		"endif",
		"stop",
		"@enduml",
	}, "\n")
	chart := plantActivityChart(src)
	if chart == nil {
		t.Fatal("the chart was not laid out")
	}
	for _, n := range chart.nodes {
		switch n.label {
		case "库存够吗":
			if n.shape != flowDiamond {
				t.Fatalf("the condition is drawn as %v, not a diamond", n.shape)
			}
		case "提交订单", "锁定库存":
			if n.shape != flowRound {
				t.Fatalf("the action %q is drawn as %v", n.label, n.shape)
			}
		}
	}
}
