package main

import (
	"strings"
)

// PlantUML's component diagram, drawn on the flow chart's layers: a component
// is a box with the two little tabs PlantUML draws on its left edge, an
// interface is a circle, and `package`/`node` is the box its parts sit in —
// which the flow layout already knows as a group.
//
// What it reads: `component 名`, `component 名 as C`, a bare `[名]` line,
// `interface 名`, `() 名`, the ends of a relation written as `[名]`, the
// relations `-->`, `..>`, `--` and their like with a label after a colon, and
// `package 名 { … }` / `node 名 { … }`. What it leaves out: ports, `note`,
// stereotypes written as `<<…>>`, and `[名] as X` aliasing. A source with no
// component and no interface is not one of these and is left to the other
// readers.

// looksLikePlantComponent reports whether a PlantUML source is a component
// diagram: it declares a component or an interface, writes a bare `[名]` line,
// or names one end of a relation `[名]`.
func looksLikePlantComponent(src string) bool {
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "component "), strings.HasPrefix(lower, "interface "),
			strings.HasPrefix(lower, "() "), strings.HasPrefix(lower, "[") && strings.HasSuffix(line, "]"):
			return true
		}
		m := plantumlRelation.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		for _, end := range []string{m[1], m[3]} {
			end = strings.TrimSpace(end)
			// `[*]` is a state diagram's mark, not a component.
			if strings.HasPrefix(end, "[") && !strings.HasPrefix(end, "[*]") {
				return true
			}
		}
	}
	return false
}

// plantComponentGraph reads a component diagram into the flow chart's graph.
func plantComponentGraph(src string) mermaidGraph {
	g := mermaidGraph{}
	index := map[string]int{}
	add := func(id, label string, circle bool) int {
		id = strings.TrimSpace(id)
		if id == "" {
			return -1
		}
		if i, ok := index[id]; ok {
			if label != "" {
				g.nodes[i].label = label
			}
			return i
		}
		// `(界面)` written inline after `interface 界面 as UI` is that same
		// part: match it by the name it shows.
		if label == "" {
			for i := range g.nodes {
				if g.nodes[i].label == id {
					return i
				}
			}
		}
		index[id] = len(g.nodes)
		n := mermaidNode{id: id, label: labelValue(label, id)}
		if circle {
			n.circle = true
		} else {
			n.component = true
		}
		g.nodes = append(g.nodes, n)
		return index[id]
	}
	var open []int
	context := false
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
		case strings.HasPrefix(lower, "skinparam"), strings.HasPrefix(lower, "title "),
			strings.HasPrefix(lower, "scale "), strings.HasPrefix(lower, "hide "):
			continue
		case strings.HasPrefix(lower, "component "):
			id, label := plantUseCaseName(line[len("component "):])
			add(id, label, false)
			context = true
			if n := len(open); n > 0 {
				g.groups[open[n-1]].nodes = append(g.groups[open[n-1]].nodes, id)
			}
			continue
		case strings.HasPrefix(lower, "interface "):
			id, label := plantUseCaseName(line[len("interface "):])
			add(id, label, true)
			context = true
			if n := len(open); n > 0 {
				g.groups[open[n-1]].nodes = append(g.groups[open[n-1]].nodes, id)
			}
			continue
		case strings.HasPrefix(line, "()"):
			id, label := plantUseCaseName(strings.TrimSpace(strings.TrimPrefix(line, "()")))
			add(id, label, true)
			context = true
			continue
		case strings.HasPrefix(lower, "package ") || strings.HasPrefix(lower, "node "):
			title := strings.TrimSpace(line[strings.IndexByte(line, ' ')+1:])
			title = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(title), "{"))
			g.groups = append(g.groups, mermaidGroup{title: strings.Trim(title, `"`)})
			open = append(open, len(g.groups)-1)
			continue
		case line == "}":
			if n := len(open); n > 0 {
				open = open[:n-1]
			}
			continue
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			id := strings.TrimSuffix(strings.TrimPrefix(line, "["), "]")
			add(id, "", false)
			context = true
			continue
		}
		m := plantumlRelation.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		from, fromCircle := plantComponentEnd(m[1])
		to, toCircle := plantComponentEnd(m[3])
		if from == "" || to == "" {
			continue
		}
		f, t := add(from, "", fromCircle), add(to, "", toCircle)
		if f < 0 || t < 0 {
			continue
		}
		g.edges = append(g.edges, mermaidEdge{
			from: g.nodes[f].id, to: g.nodes[t].id, label: strings.TrimSpace(m[4]),
		})
		context = true
	}
	if !context || len(g.nodes) == 0 {
		return mermaidGraph{}
	}
	return g
}

// plantComponentEnd reads one end of a relation: `[名]` is a component, `(名)`
// an interface, and a bare name keeps whatever it was declared as.
func plantComponentEnd(end string) (id string, circle bool) {
	id = strings.TrimSpace(end)
	if inner, ok := strings.CutPrefix(id, "["); ok {
		return strings.TrimSuffix(inner, "]"), false
	}
	if inner, ok := strings.CutPrefix(id, "("); ok {
		return strings.TrimSuffix(inner, ")"), true
	}
	return id, false
}

// plantComponentChart is a fence's text as a component diagram, or nil.
func plantComponentChart(text string) *flowChart {
	if !looksLikePlantComponent(text) {
		return nil
	}
	g := plantComponentGraph(text)
	if len(g.nodes) == 0 {
		return nil
	}
	return layoutFlowChart(g)
}
