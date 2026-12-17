package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PlantUML's state diagram, drawn on the flow chart's own layers: the states as
// rounded boxes, the transitions as arrows that say what sets them off, and
// `[*]` as the small dots a start or an end is drawn as.
//
// What it reads: `[*] --> 待付款`, `待付款 --> 已付款 : 支付`, `已付款 --> [*]`,
// `state 名字`, `state 名字 as X`, `state "长名字" as X`, and transitions written
// with `-`, `->` or `-->`. What it leaves out: composite bodies (`state X { … }`
// reads the states inside as if they were written outside it), `X : 描述` lines,
// notes, `fork`/`join` and `--` separators. A source with no `[*]` and no `state`
// line is not a state diagram: it is left to the class reader, or to the code
// block.

// looksLikePlantState reports whether a PlantUML source is a state diagram: it
// declares a state, or writes a `[*]` transition.
func looksLikePlantState(src string) bool {
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "state ") {
			return true
		}
		if strings.HasPrefix(line, "[*]") || strings.HasSuffix(line, "[*]") {
			return true
		}
	}
	return false
}

// plantStateGraph reads a PlantUML state diagram into the flow chart's graph, so
// the states are laid out and painted by the code the flow charts already use.
// Every `[*]` is a dot of its own: a chart may have one start and several ends.
func plantStateGraph(src string) mermaidGraph {
	g := mermaidGraph{}
	index := map[string]int{}
	dots := 0
	add := func(id, label string) int {
		if i, ok := index["state:"+id]; ok {
			return i
		}
		index["state:"+id] = len(g.nodes)
		g.nodes = append(g.nodes, mermaidNode{id: id, label: label, round: true})
		return index["state:"+id]
	}
	addDot := func() string {
		dots++
		id := fmt.Sprintf("dot%d", dots)
		index["state:"+id] = len(g.nodes)
		g.nodes = append(g.nodes, mermaidNode{id: id, circle: true, dot: true})
		return id
	}
	// name resolves one end of a transition: a dot, or a state with its label.
	name := func(end string) string {
		id, label := plantStateName(end)
		if id == "[*]" {
			return addDot()
		}
		if id == "" {
			return ""
		}
		if label == "" {
			label = id
		}
		add(id, label)
		return id
	}
	state := false
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case lower == "left to right direction":
			g.right = true
			continue
		case strings.HasPrefix(lower, "skinparam"), strings.HasPrefix(lower, "hide "),
			strings.HasPrefix(lower, "title "), strings.HasPrefix(lower, "scale "):
			continue
		case strings.HasPrefix(lower, "state "):
			rest := strings.TrimSpace(line[len("state "):])
			rest = strings.TrimSuffix(strings.TrimSpace(rest), "{")
			if id, label := plantStateName(rest); id != "" {
				if label == "" {
					label = id
				}
				add(id, label)
				state = true
			}
			continue
		case line == "}" || lower == "end":
			continue
		}
		m := plantumlRelation.FindStringSubmatch(line)
		if m == nil {
			// `X : 描述`, notes and the rest of what this reader does not draw.
			continue
		}
		from, to := name(m[1]), name(m[3])
		if from == "" || to == "" {
			continue
		}
		g.edges = append(g.edges, mermaidEdge{from: from, to: to, label: strings.TrimSpace(m[4])})
		state = true
	}
	if !state || len(g.nodes) == 0 {
		return mermaidGraph{}
	}
	return g
}

// plantStateName reads `名字`, `X as 别名` or `"长名字" as X`.
func plantStateName(rest string) (id, label string) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", ""
	}
	if at := strings.Index(strings.ToLower(rest), " as "); at >= 0 {
		alias := strings.TrimSpace(rest[at+len(" as "):])
		name := strings.Trim(strings.TrimSpace(rest[:at]), `"`)
		return alias, name
	}
	name := strings.Trim(rest, `"`)
	return name, name
}

// plantStateChart is a fence's text as a state diagram, or nil when it is not
// one.
func plantStateChart(text string) *flowChart {
	if !looksLikePlantState(text) {
		return nil
	}
	g := plantStateGraph(text)
	if len(g.nodes) == 0 {
		return nil
	}
	return layoutFlowChart(g)
}

// stateElement draws a state diagram in a block of the reading view, with the
// caption the other PlantUML charts carry.
func (a *notebookApp) stateElement(chart *flowChart) {
	a.flowElement(tr("状态图"), chart)
}

// flowElement draws a chart of the flow layout — a state diagram or an activity
// diagram — in a block of the reading view, with its caption.
func (a *notebookApp) flowElement(caption string, chart *flowChart) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 0)).Children(func() {
		ui.Text(caption).Style(s.FontSize(11), s.TextColor(settingsNoteColor))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(chart.width), s.Height(chart.height), s.MinWidth(chart.width), s.NoShrink(true)).
				Draw(func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }).
				Children(func() {
					for _, n := range chart.nodes {
						flowNodeBox(n)
					}
					for _, l := range chart.labels {
						flowLabelChip(l)
					}
				})
		})
	})
}
