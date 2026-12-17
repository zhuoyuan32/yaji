package main

import (
	"strings"
	"testing"
)

// A component diagram is read into its components, its interfaces, the
// relations between them and the package box they sit in.
func TestAPlantComponentIsReadAndLaidOut(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"package 客户端 {",
		"  component 应用 as App",
		"  interface 界面 as UI",
		"}",
		"component 服务端 as Srv",
		"App --> Srv : HTTPS",
		"Srv --> (界面) : 提供",
		"@enduml",
	}, "\n")
	if !looksLikePlantComponent(src) {
		t.Fatal("a component diagram was not recognised")
	}
	g := plantComponentGraph(src)
	if len(g.nodes) == 0 {
		t.Fatal("the chart was not read")
	}
	var components, circles int
	for _, n := range g.nodes {
		if n.circle {
			circles++
			continue
		}
		if n.component {
			components++
		}
	}
	// 应用 and 服务端 are the components; 界面 is the one circle, because the
	// `(界面)` written inline finds the interface declared as `as UI`.
	if components != 2 || circles != 1 {
		t.Fatalf("the chart has %d components and %d circles", components, circles)
	}
	if len(g.edges) != 2 || g.edges[0].label != "HTTPS" {
		t.Fatalf("the relations are %+v", g.edges)
	}
	if len(g.groups) != 1 || g.groups[0].title != "客户端" || len(g.groups[0].nodes) != 2 {
		t.Fatalf("the package is %+v", g.groups)
	}
	chart := plantComponentChart(src)
	if chart == nil || chart.width <= 0 || chart.height <= 0 {
		t.Fatalf("the chart was not laid out: %+v", chart)
	}
	// The group's title is placed over its box, not only painted as a box.
	if len(chart.groups[0].nodes) != 2 || chart.groups[0].title != "客户端" {
		t.Fatalf("the group is %+v", chart.groups[0])
	}
	// The package is drawn as a group box around the two parts inside it.
	if len(chart.groups) != 1 || chart.groups[0].w <= 0 || chart.groups[0].h <= 0 {
		t.Fatalf("the group box is %+v", chart.groups)
	}
	// A component's box is wider than its text by the tabs' room.
	for _, n := range chart.nodes {
		if n.component && n.w <= n.h/2 {
			t.Fatalf("the component %q is %.0f×%.0f", n.label, n.w, n.h)
		}
	}
}

// A use case diagram writes `(名)` too, but it declares `usecase`; a component
// diagram writes `component`/`interface` or a bare `[名]`.
func TestAComponentIsNotTakenForAUseCase(t *testing.T) {
	useCase := "@startuml\nactor 顾客\n顾客 --> (下单)\n@enduml"
	if looksLikePlantComponent(useCase) {
		t.Fatal("a use case diagram was taken for a component diagram")
	}
	component := "@startuml\ncomponent 应用\n应用 --> (界面)\n@enduml"
	if !looksLikePlantComponent(component) {
		t.Fatal("a component diagram was not recognised")
	}
	// Its `(界面)` end satisfies the use case reader too: the component reader
	// has to win, or the components are drawn as actors and ellipses (0.9.21).
	if looksLikePlantUseCase(component) {
		t.Fatal("a component diagram is still being read as a use case diagram")
	}
}

// A state, activity, use case or sequence diagram, and a plain code block, are
// not component diagrams.
func TestAFenceThatIsNoComponentIsLeftAlone(t *testing.T) {
	for _, src := range []string{
		"@startuml\n[*] --> 待付款\n@enduml",
		"@startuml\nstart\n:提交订单;\nstop\n@enduml",
		"@startuml\nactor 顾客\n顾客 --> (下单)\n@enduml",
		"@startuml\nparticipant 用户\n用户 -> 网关 : 登录\n@enduml",
		"@startuml\nclass 笔记 {\n  +标题\n}\n@enduml",
		"```mermaid\ngraph TD\n  A --> B\n```",
		"@startuml\n@enduml",
	} {
		if chart := plantComponentChart(src); chart != nil {
			t.Fatalf("%q was read as a component diagram", src)
		}
	}
}
