package main

import (
	"strings"
	"testing"
)

// A gantt chart is read into its sections and its tasks, and laid out on a day
// grid: a task's bar starts where its date says and is as long as its length.
func TestAGanttChartIsReadAndLaidOut(t *testing.T) {
	src := strings.Join([]string{
		"gantt",
		"    title 发布计划",
		"    dateFormat YYYY-MM-DD",
		"    section 设计",
		"    需求梳理 :a1, 2026-01-01, 5d",
		"    原型 :a2, after a1, 3d",
		"    section 开发",
		"    编码 :2026-01-12, 2w",
	}, "\n")
	c := ganttChartOf(src)
	if c == nil {
		t.Fatal("a gantt chart was not read")
	}
	if c.title != "发布计划" {
		t.Fatalf("the title is %q", c.title)
	}
	if len(c.sections) != 2 || c.sections[0] != "设计" || c.sections[1] != "开发" {
		t.Fatalf("the sections are %q", c.sections)
	}
	if len(c.tasks) != 3 {
		t.Fatalf("the chart has %d tasks", len(c.tasks))
	}
	// The first task starts the chart; the second follows it; the third is a
	// week and a half later, by its own date.
	if c.tasks[0].start != 0 || c.tasks[0].days != 5 {
		t.Fatalf("the first task is %+v", c.tasks[0])
	}
	if c.tasks[1].start != 5 || c.tasks[1].days != 3 {
		t.Fatalf("the second task is %+v", c.tasks[1])
	}
	if c.tasks[2].start != 11 || c.tasks[2].days != 14 {
		t.Fatalf("the third task is %+v", c.tasks[2])
	}
	if c.days != 25 {
		t.Fatalf("the chart spans %d days", c.days)
	}
	// The bars line up with the tasks, and the second one is right after the
	// first, not on the same day.
	if len(c.bars) != 3 {
		t.Fatalf("the chart has %d bars", len(c.bars))
	}
	if c.bars[0].rect.X >= c.bars[1].rect.X {
		t.Fatalf("the bars start at %.0f and %.0f", c.bars[0].rect.X, c.bars[1].rect.X)
	}
	if c.bars[0].rect.W <= 0 || c.bars[0].rect.Y >= c.bars[1].rect.Y {
		t.Fatalf("the bars are %+v", c.bars)
	}
	if c.width <= 0 || c.height <= 0 {
		t.Fatalf("the chart is %v×%v", c.width, c.height)
	}
}

// `dateFormat YYYY/MM/DD` is read too, and an unknown format leaves the chart to
// the code block rather than drawing it wrong.
func TestAGanttReadsItsDateFormat(t *testing.T) {
	ok := "gantt\n  dateFormat YYYY/MM/DD\n  A :2026/02/01, 3d\n"
	if c := ganttChartOf(ok); c == nil {
		t.Fatal("a slashed date was not read")
	}
	bad := "gantt\n  dateFormat DD.MM.YYYY\n  A :01.02.2026, 3d\n"
	if c := ganttChartOf(bad); c != nil {
		t.Fatal("an unknown date format was drawn")
	}
}

// A flow chart, a sequence diagram, a pie chart and a plain code block are not
// gantt charts.
func TestAFenceThatIsNoGanttIsLeftAlone(t *testing.T) {
	for _, src := range []string{
		"graph TD\n  A --> B\n",
		"sequenceDiagram\n  A->>B: 一\n",
		"pie title 份额\n  \"甲\" : 40\n",
		"```mermaid\ngraph TD\n  A --> B\n```",
		"gantt\n  section 空\n",
		"gantt\n  A :2026-01-01\n",
	} {
		if c := ganttChartOf(src); c != nil {
			t.Fatalf("%q was read as a gantt chart", src)
		}
	}
}

// `axisFormat %m/%d` writes the axis dates that way; without it the chart keeps
// its own full date.
func TestAGanttAxisFormat(t *testing.T) {
	plain := ganttChartOf("gantt\n  A :2026-03-01, 5d\n")
	if plain == nil {
		t.Fatal("the chart was not read")
	}
	if got := plain.labels[0].text; got != "2026-03-01" {
		t.Fatalf("the axis starts at %q", got)
	}
	short := ganttChartOf("gantt\n  axisFormat %m/%d\n  A :2026-03-01, 5d\n")
	if short == nil {
		t.Fatal("the chart with axisFormat was not read")
	}
	if got := short.labels[0].text; got != "03/01" {
		t.Fatalf("the axis with %%m/%%d starts at %q", got)
	}
}
