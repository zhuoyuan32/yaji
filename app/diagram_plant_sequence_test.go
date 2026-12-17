package main

import (
	"strings"
	"testing"
)

// PlantUML's sequence diagrams are read into the chart Mermaid's are drawn from:
// the same participants, arrows, notes and blocks, so one layout serves both.
func TestAPlantUMLSequenceIsRead(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"skinparam monochrome true",
		"participant \"顾客端\" as C",
		"participant 服务端 as S",
		"C -> S : 下单",
		"S --> C : 返回订单号",
		"C -> C : 记下",
		"note over S, C : 要复核",
		"alt 通过",
		"  S --> C : 已发货",
		"else 驳回",
		"  S --> C : 已退款",
		"end",
		"@enduml",
	}, "\n")
	c := plantUMLSequence(src)
	if c == nil {
		t.Fatal("a PlantUML sequence diagram was not read")
	}
	if len(c.participants) != 2 {
		t.Fatalf("the chart has %d participants", len(c.participants))
	}
	if c.participants[0].label != "顾客端" || c.participants[1].label != "服务端" {
		t.Fatalf("the labels are %q and %q", c.participants[0].label, c.participants[1].label)
	}
	// 下单, 返回订单号, 记下, and the two inside the alt.
	if len(c.messages) != 5 {
		t.Fatalf("the chart has %d messages", len(c.messages))
	}
	if c.messages[0].arrow != seqSolid || c.messages[1].arrow != seqDashed {
		t.Fatalf("the arrows are %v and %v", c.messages[0].arrow, c.messages[1].arrow)
	}
	if c.messages[2].from != c.messages[2].to {
		t.Fatal("a message to oneself is not to itself")
	}
	if len(c.notes) != 1 || !c.notes[0].over {
		t.Fatalf("the notes are %+v", c.notes)
	}
	if len(c.frames) != 1 || len(c.frames[0].dividers) != 1 {
		t.Fatalf("the blocks are %+v", c.frames)
	}
	c.layout()
	if c.width <= 0 || c.height <= c.header {
		t.Fatalf("the chart is %v×%v", c.width, c.height)
	}
}

// A PlantUML source that is not a sequence diagram — a class diagram, or text
// with no arrow — is left to whatever else reads it.
func TestAPlantUMLThatIsNoSequenceIsLeftAlone(t *testing.T) {
	class := strings.Join([]string{
		"@startuml",
		"class 订单 {",
		"  +编号: string",
		"}",
		"@enduml",
	}, "\n")
	if c := plantUMLSequence(class); c != nil {
		t.Fatalf("a class diagram was read as a sequence diagram: %+v", c)
	}
	if c := plantUMLSequence("@startuml\n@enduml\n"); c != nil {
		t.Fatal("an empty source was read as a sequence diagram")
	}
}
