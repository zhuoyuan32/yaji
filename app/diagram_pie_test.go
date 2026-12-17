package main

import (
	"strings"
	"testing"
)

// A Mermaid pie chart is read into slices with their shares of the whole, and
// laid out as a circle with a legend beside it.
func TestAPieChartIsReadAndLaidOut(t *testing.T) {
	src := strings.Join([]string{
		"pie title 各渠道占比",
		`  "直接访问" : 40`,
		`  "搜索引擎" : 30`,
		`  "推荐" : 30`,
	}, "\n")
	c := parsePie(src)
	if c == nil {
		t.Fatal("a pie chart was not read")
	}
	if c.title != "各渠道占比" {
		t.Fatalf("the title is %q", c.title)
	}
	if len(c.slices) != 3 || c.total != 100 {
		t.Fatalf("the chart has %d slices adding to %v", len(c.slices), c.total)
	}
	if c.slices[0].label != "直接访问" || c.slices[0].share != 0.4 {
		t.Fatalf("the first slice is %+v", c.slices[0])
	}
	// The slices are drawn one after another, all the way round.
	span := 0.0
	for _, slice := range c.slices {
		span += slice.to - slice.from
	}
	if span < 6.283 || span > 6.284 {
		t.Fatalf("the slices span %v radians", span)
	}
	c.layout()
	if c.width <= 0 || c.height <= 0 {
		t.Fatalf("the chart is %v×%v", c.width, c.height)
	}
	if c.legendX <= c.x {
		t.Fatalf("the legend at %.1f is not beside the circle at %.1f", c.legendX, c.x)
	}
	if shareText(0.4) != "40%" || shareText(0.045) != "4.5%" {
		t.Fatalf("the shares read %q and %q", shareText(0.4), shareText(0.045))
	}
}

// A fence that is no pie chart is left to the code block.
func TestAFenceThatIsNoPieIsLeftAlone(t *testing.T) {
	for _, src := range []string{
		"graph TD\n  A --> B\n",
		"pie title 空\n",
		"pie\n  \"没有数值\" : 0\n",
	} {
		if c := parsePie(src); c != nil {
			t.Fatalf("%q was read as a pie chart", src)
		}
	}
}
