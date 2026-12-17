package main

import (
	"strings"
	"testing"
)

// A sequence diagram is read into its participants and messages, and laid out
// with its columns across the top and its messages down the chart.
func TestASequenceDiagramIsReadAndLaidOut(t *testing.T) {
	src := strings.Join([]string{
		"sequenceDiagram",
		"  participant C as 客户端",
		"  participant S as 服务端",
		"  C->>S: 请求下单",
		"  S-->>C: 返回订单号",
		"  C->>C: 记下号码",
	}, "\n")
	c := parseSequence(src)
	if c == nil {
		t.Fatal("a sequence diagram was not read")
	}
	if len(c.participants) != 2 {
		t.Fatalf("the chart has %d participants", len(c.participants))
	}
	if c.participants[0].label != "客户端" || c.participants[1].label != "服务端" {
		t.Fatalf("the participants are %q and %q", c.participants[0].label, c.participants[1].label)
	}
	if len(c.messages) != 3 {
		t.Fatalf("the chart has %d messages", len(c.messages))
	}
	if c.messages[0].arrow != seqSolid || c.messages[1].arrow != seqDashed {
		t.Fatalf("the arrows are %v and %v", c.messages[0].arrow, c.messages[1].arrow)
	}
	if c.messages[2].from != c.messages[2].to {
		t.Fatal("a message to oneself is not to itself")
	}
	c.layout()
	if c.width <= 0 || c.height <= c.bottom-1 {
		t.Fatalf("the chart is %v×%v", c.width, c.height)
	}
	// The columns are side by side, in the order they were declared.
	first, second := c.participants[0], c.participants[1]
	if first.x >= second.x {
		t.Fatalf("the columns are at %.1f and %.1f", first.x, second.x)
	}
	if first.x+first.w > second.x {
		t.Fatalf("the columns overlap: %.1f + %.1f > %.1f", first.x, first.w, second.x)
	}
	// The messages go down the chart in the order they are written.
	if !(c.messages[0].y < c.messages[1].y && c.messages[1].y < c.messages[2].y) {
		t.Fatalf("the rows are at %.1f, %.1f, %.1f", c.messages[0].y, c.messages[1].y, c.messages[2].y)
	}
	// A message's text is over its arrow, between the two lifelines.
	m := c.messages[0]
	w := flowTextWidth(m.text, seqTextSize) + 12
	x := c.labelX(m, w)
	middle := (first.x + first.w/2 + second.x + second.w/2) / 2
	if x > middle || x+w < middle {
		t.Fatalf("the label at %.1f..%.1f is not over the arrow's middle %.1f", x, x+w, middle)
	}
}

// Notes and blocks are read too: a note over two lifelines reaches them, and a
// frame holds the rows written between its start and its `end`.
func TestASequenceDiagramReadsNotesAndBlocks(t *testing.T) {
	src := strings.Join([]string{
		"sequenceDiagram",
		"  participant A as 甲",
		"  participant B as 乙",
		"  A->>B: 一",
		"  Note over A,B: 这一单要复核",
		"  loop 每笔订单",
		"    A->>B: 二",
		"  end",
		"  alt 通过",
		"    B-->>A: 三",
		"  else 驳回",
		"    B-->>A: 四",
		"  end",
	}, "\n")
	c := parseSequence(src)
	if c == nil {
		t.Fatal("the chart was not read")
	}
	if len(c.notes) != 1 {
		t.Fatalf("the chart has %d notes", len(c.notes))
	}
	if n := c.notes[0]; !n.over || n.a != 0 || n.b != 1 {
		t.Fatalf("the note is %+v", n)
	}
	if len(c.frames) != 2 {
		t.Fatalf("the chart has %d blocks", len(c.frames))
	}
	if loop := c.frames[0]; !strings.HasPrefix(loop.label, "loop") || loop.from != 1 || loop.to != 1 {
		t.Fatalf("the loop holds %d..%d: %q", loop.from, loop.to, loop.label)
	}
	if alt := c.frames[1]; len(alt.dividers) != 1 || !strings.HasPrefix(alt.dividers[0].label, "else") {
		t.Fatalf("the alt's dividers are %+v", alt.dividers)
	}
	c.layout()
	// The note is over the two lifelines, above the messages under it. The
	// notes are read again after the layout: layout writes into the chart's
	// own slice, and a copy taken before it holds the zeros it was made with.
	n := c.notes[0]
	if n.x0 >= c.participants[0].x+c.participants[0].w/2 || n.x1 <= c.participants[1].x+c.participants[1].w/2 {
		t.Fatalf("the note spans %.1f..%.1f, not over both lifelines", n.x0, n.x1)
	}
	// A frame holds its rows: it starts above the first, ends below the last.
	for _, f := range c.frames {
		if f.from >= 0 && f.from < len(c.messages) {
			if f.y > c.messages[f.from].y-seqLineH {
				t.Fatalf("%q starts at %.1f, under its first row at %.1f", f.label, f.y, c.messages[f.from].y)
			}
		}
		if f.to >= 0 && f.to < len(c.messages) {
			if f.y+f.h < c.messages[f.to].y {
				t.Fatalf("%q ends at %.1f, over its last row at %.1f", f.label, f.y+f.h, c.messages[f.to].y)
			}
		}
	}
	if c.width <= 0 || c.height <= 0 {
		t.Fatalf("the chart is %v×%v", c.width, c.height)
	}
}

// A fence that is not a sequence diagram is left to the code block, and a
// sequence diagram without participants is nothing to draw.
func TestAFenceThatIsNoSequenceIsLeftAlone(t *testing.T) {
	for _, src := range []string{
		"graph TD\n  A --> B\n",
		"sequenceDiagram\n",
		"```mermaid\nsequenceDiagram\n```\n",
	} {
		if c := parseSequence(src); c != nil {
			t.Fatalf("%q was read as a sequence diagram", src)
		}
	}
}

// `autonumber` numbers the messages, from the number and by the step it names.
func TestASequenceNumbersItsMessages(t *testing.T) {
	src := strings.Join([]string{
		"sequenceDiagram",
		"  autonumber 10 5",
		"  A->>B: 一",
		"  B-->>A: 二",
	}, "\n")
	c := parseSequence(src)
	if c == nil || len(c.messages) != 2 {
		t.Fatalf("the chart read %+v", c)
	}
	if c.messages[0].text != "10. 一" || c.messages[1].text != "15. 二" {
		t.Fatalf("the messages read %q and %q", c.messages[0].text, c.messages[1].text)
	}
}
