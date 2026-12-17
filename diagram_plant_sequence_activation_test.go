package main

import (
	"strings"
	"testing"
)

// A PlantUML sequence diagram carries the same bars and title as Mermaid's: both
// readers fill one seqChart, and one painter draws them.
func TestAPlantUMLSequenceHasBarsAndATitle(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"title 支付流程",
		"participant 顾客 as C",
		"participant 支付网关 as G",
		"C -> G : 发起",
		"activate G",
		"G --> C : 受理",
		"deactivate G",
		"@enduml",
	}, "\n")
	c := plantUMLSequence(src)
	if c == nil {
		t.Fatal("the chart was not read")
	}
	if c.title != "支付流程" {
		t.Fatalf("the title is %q", c.title)
	}
	if len(c.activations) != 1 {
		t.Fatalf("the chart has %d bars: %+v", len(c.activations), c.activations)
	}
	a := c.activations[0]
	if a.participant != 1 || a.from != 1 || a.to != 2 {
		t.Fatalf("the bar is %+v", a)
	}
	c.layout()
	if c.titleH <= 0 {
		t.Fatal("the title took no room")
	}
	if c.activations[0].y1 <= c.activations[0].y0 {
		t.Fatalf("the bar runs %.1f..%.1f", c.activations[0].y0, c.activations[0].y1)
	}
}

// A `deactivate` with nothing open, and an `activate` of an unknown name, are
// left alone rather than drawing a bar of nothing.
func TestAPlantUMLSequenceIgnoresStrayActivations(t *testing.T) {
	src := strings.Join([]string{
		"@startuml",
		"participant 甲",
		"participant 乙",
		"deactivate 乙",
		"activate 丙",
		"甲 -> 乙 : 一",
		"@enduml",
	}, "\n")
	c := plantUMLSequence(src)
	if c == nil {
		t.Fatal("the chart was not read")
	}
	if len(c.activations) != 0 {
		t.Fatalf("the chart has bars it should not: %+v", c.activations)
	}
	if len(c.messages) != 1 {
		t.Fatalf("the chart has %d messages", len(c.messages))
	}
}
