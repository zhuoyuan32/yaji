package main

import (
	"strings"
	"testing"
)

// `activate`/`deactivate` bracket a stretch of messages with a bar on that
// lifeline, and `title` puts the chart's name above the participants.
func TestASequenceHasBarsAndATitle(t *testing.T) {
	src := strings.Join([]string{
		"sequenceDiagram",
		"  title 下单流程",
		"  participant 用户",
		"  participant 服务",
		"  用户->>服务: 下单",
		"  activate 服务",
		"  服务-->>用户: 已受理",
		"  deactivate 服务",
	}, "\n")
	c := parseSequence(src)
	if c == nil {
		t.Fatal("the chart was not read")
	}
	if c.title != "下单流程" {
		t.Fatalf("the title is %q", c.title)
	}
	if len(c.activations) != 1 {
		t.Fatalf("the chart has %d bars", len(c.activations))
	}
	a := c.activations[0]
	if a.participant != 1 || a.from != 1 || a.to != 2 {
		t.Fatalf("the bar is %+v", a)
	}
	c.layout()
	if c.titleH <= 0 {
		t.Fatal("the title took no room")
	}
	// The bar starts below the message that opened it and reaches past the one
	// that closed it, and it stays inside the chart.
	if c.activations[0].y0 <= c.header {
		t.Fatalf("the bar starts at %.1f, the participants end at %.1f", c.activations[0].y0, c.header)
	}
	if c.activations[0].y1 <= c.activations[0].y0 || c.activations[0].y1 > c.bottom {
		t.Fatalf("the bar runs %.1f..%.1f, the chart to %.1f", c.activations[0].y0, c.activations[0].y1, c.bottom)
	}
	if c.height < c.bottom+10 {
		t.Fatalf("the chart is %.1f high for a chart ending at %.1f", c.height, c.bottom)
	}
}

// `linkStyle 0 stroke:#E0644A` colours that arrow, and only that one.
func TestAFlowChartStylesOneLink(t *testing.T) {
	src := strings.Join([]string{
		"graph TD",
		"  A[甲] --> B[乙]",
		"  B --> C[丙]",
		"  linkStyle 0 stroke:#E0644A",
	}, "\n")
	chart := layoutFlowChart(parseMermaid(src))
	if len(chart.edges) != 2 {
		t.Fatalf("the chart has %d arrows", len(chart.edges))
	}
	if len(chart.edgeInk) != 1 {
		t.Fatalf("the chart has %d link colours", len(chart.edgeInk))
	}
	ink, ok := chart.edgeInk[0]
	if !ok || !ink.IsSet() {
		t.Fatalf("the first arrow's colour is %v", chart.edgeInk)
	}
	if _, ok := chart.edgeInk[1]; ok {
		t.Fatal("the second arrow took a colour it was not given")
	}
}

// Something that is not `stroke:#hex` leaves the arrows alone.
func TestALinkStyleWithoutAColourIsIgnored(t *testing.T) {
	for _, line := range []string{
		"  linkStyle 0 stroke-width:4",
		"  linkStyle 0",
		"  linkStyle default stroke:red",
	} {
		src := "graph TD\n  A --> B\n" + line + "\n"
		chart := layoutFlowChart(parseMermaid(src))
		if len(chart.edgeInk) != 0 {
			t.Fatalf("%q gave the arrows a colour", line)
		}
	}
}
