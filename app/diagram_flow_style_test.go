package main

import (
	"strings"
	"testing"
)

// `classDef` may give a node a text colour and an outline width as well as its
// fill and stroke; `linkStyle default …` colours every arrow.
func TestAClassCanColourItsTextAndThickenItsOutline(t *testing.T) {
	src := strings.Join([]string{
		"graph TD",
		"  A[甲] --> B[乙]",
		"  classDef warn fill:#FCE8C8,stroke:#B07A2A,color:#7A3E00,stroke-width:3",
		"  class A warn",
		"  linkStyle default stroke:#3E8E5A",
	}, "\n")
	chart := layoutFlowChart(parseMermaid(src))
	if len(chart.nodes) != 2 {
		t.Fatalf("the chart has %d nodes", len(chart.nodes))
	}
	styled := chart.nodes[0]
	if !styled.text.IsSet() {
		t.Fatalf("the classed node has no text colour: %+v", styled)
	}
	if styled.border != 3 {
		t.Fatalf("the classed node's outline is %v wide", styled.border)
	}
	if chart.nodes[1].text.IsSet() || chart.nodes[1].border != 0 {
		t.Fatalf("a node no class names took the colours: %+v", chart.nodes[1])
	}
	if !chart.inkAll.IsSet() {
		t.Fatal("`linkStyle default` gave no colour")
	}
}

// A `linkStyle` line that names neither a colour nor a width changes nothing.
func TestALinkStyleWithNothingIsIgnored(t *testing.T) {
	for _, line := range []string{
		"  linkStyle 0 stroke:red",
		"  linkStyle 0 stroke-width:wide",
		"  linkStyle default",
	} {
		src := "graph TD\n  A --> B\n" + line + "\n"
		chart := layoutFlowChart(parseMermaid(src))
		if len(chart.edgeInk) != 0 || chart.inkAll.IsSet() || chart.widthAll != 0 {
			t.Fatalf("%q changed the arrows", line)
		}
	}
}
