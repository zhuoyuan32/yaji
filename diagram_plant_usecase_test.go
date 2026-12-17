package main

import (
	"strings"
	"testing"
)

// A use case diagram is read into its actors, its use cases, the relations
// between them, and the boundary its use cases sit in.
func TestAPlantUseCaseIsReadAndLaidOut(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"left to right direction",
		"actor 顾客 as C",
		"actor 客服 as S",
		"rectangle 雅记 {",
		"  usecase 下单 as U1",
		"  usecase 查询订单 as U2",
		"}",
		"C --> U1",
		"S --> U2 : 处理",
		"@enduml",
	}, "\n")
	if !looksLikePlantUseCase(src) {
		t.Fatal("a use case diagram was not recognised")
	}
	chart := plantUseCaseChart(src)
	if chart == nil {
		t.Fatal("the chart was not read")
	}
	actors, cases := 0, 0
	for _, it := range chart.items {
		if it.actor {
			actors++
		} else {
			cases++
		}
	}
	if actors != 2 || cases != 2 {
		t.Fatalf("the chart has %d actors and %d use cases", actors, cases)
	}
	if len(chart.links) != 2 {
		t.Fatalf("the chart has %d relations", len(chart.links))
	}
	if chart.links[1].label != "处理" {
		t.Fatalf("the relation reads %q", chart.links[1].label)
	}
	// A relation's label is drawn as text over its line, not only a plate.
	found := false
	for _, l := range chart.labels {
		if l.text == "处理" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the relation's label is missing from the chart: %+v", chart.labels)
	}
	if len(chart.boxes) != 1 || chart.boxes[0].title != "雅记" {
		t.Fatalf("the boundary is %+v", chart.boxes)
	}
	// The actors are left of the use cases, and a use case is inside the box.
	actor, usecase := -1, -1
	for i, it := range chart.items {
		if it.actor && actor < 0 {
			actor = i
		}
		if !it.actor && usecase < 0 {
			usecase = i
		}
	}
	if chart.items[actor].x >= chart.items[usecase].x {
		t.Fatalf("the actor is at %.1f, the use case at %.1f", chart.items[actor].x, chart.items[usecase].x)
	}
	b := chart.boxes[0]
	if b.x > chart.items[usecase].x || b.x+b.w < chart.items[usecase].x+chart.items[usecase].w {
		t.Fatalf("the use case at %.1f..%.1f is not inside the box %.1f..%.1f",
			chart.items[usecase].x, chart.items[usecase].x+chart.items[usecase].w, b.x, b.x+b.w)
	}
	if chart.width <= 0 || chart.height <= 0 {
		t.Fatalf("the chart is %v×%v", chart.width, chart.height)
	}
}

// A use case written inline as `(名)` at the end of a relation is one too.
func TestAPlantUseCaseReadsTheInlineForm(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"actor 顾客",
		"顾客 --> (下单)",
		"@enduml",
	}, "\n")
	chart := plantUseCaseChart(src)
	if chart == nil {
		t.Fatal("the chart was not read")
	}
	var labels []string
	for _, it := range chart.items {
		labels = append(labels, it.label)
	}
	if strings.Join(labels, "|") != "顾客|下单" {
		t.Fatalf("the items are %q", labels)
	}
}

// A state diagram, an activity diagram, a sequence diagram, a class diagram and
// a plain code block are not use case diagrams.
func TestAFenceThatIsNoUseCaseIsLeftAlone(t *testing.T) {
	for _, src := range []string{
		"@startuml\n[*] --> 待付款\n待付款 --> 已付款 : 支付\n@enduml",
		"@startuml\nstart\n:提交订单;\nstop\n@enduml",
		"@startuml\nparticipant 用户\n用户 -> 网关 : 登录\n@enduml",
		"@startuml\nclass 笔记 {\n  +标题\n}\n笔记 --> 标签\n@enduml",
		"```mermaid\ngraph TD\n  A --> B\n```",
		"@startuml\n@enduml",
	} {
		if chart := plantUseCaseChart(src); chart != nil {
			t.Fatalf("%q was read as a use case diagram", src)
		}
	}
}
