package main

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// The original draws Mermaid, PlantUML and markmap with JavaScript. This version
// reads the subset the two guides write and draws it with the UI's own boxes:
// a flow chart's nodes by rank, a mind map's branches by depth, a class
// diagram's classes as cards. Anything outside the subset stays a code block,
// so nothing is lost and nothing is pretended.

// mermaidGraph is the parsed subset of a Mermaid flow chart.
type mermaidGraph struct {
	right bool // flowchart LR runs left to right
	nodes []mermaidNode
	edges []mermaidEdge
	// styles are the `classDef` classes, by name.
	styles map[string]mermaidStyle
	// groups are the subgraphs a chart drew: a box around the nodes inside
	// it, with its title, as Mermaid draws one.
	groups []mermaidGroup
	// edgeInk is `linkStyle <n> stroke:#hex`, by the arrow's index; edgeWidth
	// is its `stroke-width`, and edgeInkAll/edgeWidthAll are what a
	// `linkStyle default …` gives every arrow.
	edgeInk      map[int]string
	edgeWidth    map[int]string
	edgeInkAll   string
	edgeWidthAll string
}

// mermaidGroup is a subgraph: its title and the nodes it holds, nested ones
// included.
type mermaidGroup struct {
	title string
	nodes []string
}

type mermaidNode struct {
	id, label string
	diamond   bool
	round     bool // (text): a rounded box
	circle    bool // ((text)): a circle
	// dot is a state diagram's `[*]`: a small filled mark, not a circle drawn
	// around a label.
	dot bool
	// component is a component diagram's box: a rectangle with the two tabs
	// PlantUML draws on its left edge.
	component bool
	// class is the style class the note gave the node, its fill and its ink:
	// `classDef warn fill:#FCE8C8,stroke:#B07A2A` with `class A,B warn`.
	styleClass string
}

// mermaidStyle is a class's fill and ink, as its `classDef` line writes them.
type mermaidStyle struct {
	fill, stroke string
	// text is the `color` a class gives its label, width the `stroke-width` of
	// its outline; both empty when the class does not write them.
	text  string
	width string
}

type mermaidEdge struct {
	from, to, label string
}

// parseMermaid reads `graph TD`/`flowchart LR` lines of `A[text] --> B{text}`
// edges. It returns a graph with no nodes when the source is not a flow chart.
func parseMermaid(src string) mermaidGraph {
	g := mermaidGraph{
		styles:    map[string]mermaidStyle{},
		edgeInk:   map[int]string{},
		edgeWidth: map[int]string{},
	}
	chart := false
	known := map[string]int{}
	var open []int // the subgraphs still open, by index into g.groups
	addNode := func(id, label string, shape mermaidNode) string {
		id = strings.TrimSpace(id)
		if id == "" {
			return ""
		}
		if i, ok := known[id]; ok {
			if label != "" {
				shape.id, shape.label = id, label
				g.nodes[i] = shape
			}
			for _, gi := range open {
				g.groups[gi].nodes = appendUnique(g.groups[gi].nodes, id)
			}
			return id
		}
		if label == "" {
			shape.label = id
		}
		shape.id = id
		known[id] = len(g.nodes)
		g.nodes = append(g.nodes, shape)
		for _, gi := range open {
			g.groups[gi].nodes = appendUnique(g.groups[gi].nodes, id)
		}
		return id
	}
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "%%") {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "graph ") || strings.HasPrefix(lower, "flowchart ") {
			chart = true
			g.right = strings.Contains(lower, " lr") || strings.Contains(lower, " rl")
			continue
		}
		if !chart {
			// Before the header there is no chart: a code block that merely
			// mentions an identifier is not one.
			continue
		}
		if strings.HasPrefix(lower, "subgraph") {
			g.groups = append(g.groups, mermaidGroup{title: subgraphTitle(line)})
			open = append(open, len(g.groups)-1)
			continue
		}
		if lower == "end" || strings.HasPrefix(lower, "end ") {
			if n := len(open); n > 0 {
				open = open[:n-1]
			}
			continue
		}
		if strings.HasPrefix(lower, "classdef") {
			if name, st, ok := mermaidClassDef(line); ok {
				g.styles[name] = st
			}
			continue
		}
		if strings.HasPrefix(lower, "class ") {
			// `class A,B warn` puts the nodes into a class.
			fields := strings.Fields(strings.TrimSpace(line[len("class "):]))
			if len(fields) >= 2 {
				name := fields[len(fields)-1]
				for _, id := range strings.Split(strings.Join(fields[:len(fields)-1], " "), ",") {
					if i, ok := known[strings.TrimSpace(id)]; ok {
						g.nodes[i].styleClass = name
					}
				}
			}
			continue
		}
		if strings.HasPrefix(lower, "linkstyle") {
			at, ink, width := mermaidLinkStyle(line)
			if at == "" && ink == "" && width == "" {
				continue
			}
			if strings.EqualFold(at, "default") {
				if ink != "" {
					g.edgeInkAll = ink
				}
				if width != "" {
					g.edgeWidthAll = width
				}
				continue
			}
			for _, f := range strings.Split(at, ",") {
				n, err := strconv.Atoi(strings.TrimSpace(f))
				if err != nil {
					continue
				}
				if ink != "" {
					g.edgeInk[n] = ink
				}
				if width != "" {
					g.edgeWidth[n] = width
				}
			}
			continue
		}
		if strings.HasPrefix(lower, "style ") || strings.HasPrefix(lower, "click ") ||
			strings.HasPrefix(lower, "direction ") {
			continue
		}
		arrowAt := strings.Index(line, "-->")
		if arrowAt < 0 {
			arrowAt = strings.Index(line, "---")
			if arrowAt < 0 {
				// A bare node declaration.
				if n, ok := mermaidNodeDecl(line); ok {
					addNode(n.id, n.label, n)
				}
				continue
			}
		}
		arrow := line[arrowAt : arrowAt+3]
		left := strings.TrimSpace(line[:arrowAt])
		rest := strings.TrimSpace(line[arrowAt+len(arrow):])
		edgeLabel := ""
		if strings.HasPrefix(rest, "|") {
			if end := strings.Index(rest[1:], "|"); end >= 0 {
				edgeLabel = strings.TrimSpace(rest[1 : 1+end])
				rest = strings.TrimSpace(rest[1+end+1:])
			}
		}
		fromDecl, _ := mermaidNodeDecl(left)
		toDecl, _ := mermaidNodeDecl(rest)
		from := addNode(fromDecl.id, fromDecl.label, fromDecl)
		to := addNode(toDecl.id, toDecl.label, toDecl)
		if from == "" || to == "" {
			continue
		}
		g.edges = append(g.edges, mermaidEdge{from: from, to: to, label: edgeLabel})
		_ = arrow
	}
	return g
}

// subgraphTitle is the name a subgraph line gives its box: `subgraph one`,
// `subgraph one [Title]` or `subgraph Title`.
func subgraphTitle(line string) string {
	rest := strings.TrimSpace(line[len("subgraph"):])
	if open := strings.Index(rest, "["); open >= 0 {
		if closeAt := strings.LastIndex(rest, "]"); closeAt > open {
			return plainLabel(strings.TrimSpace(rest[open+1 : closeAt]))
		}
	}
	return plainLabel(rest)
}

// appendUnique adds s to list when it is not there yet.
func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// mermaidClassDef reads `classDef warn fill:#FCE8C8,stroke:#B07A2A`.
func mermaidClassDef(line string) (string, mermaidStyle, bool) {
	rest := strings.TrimSpace(line[len("classDef"):])
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return "", mermaidStyle{}, false
	}
	st := mermaidStyle{}
	for _, part := range strings.Split(strings.TrimSuffix(strings.Join(fields[1:], " "), ";"), ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "fill":
			st.fill = strings.TrimSpace(value)
		case "stroke":
			st.stroke = strings.TrimSpace(value)
		case "color":
			if strings.HasPrefix(strings.TrimSpace(value), "#") {
				st.text = strings.TrimSpace(value)
			}
		case "stroke-width":
			if _, err := strconv.ParseFloat(strings.TrimSpace(value), 32); err == nil {
				st.width = strings.TrimSpace(value)
			}
		}
	}
	if st.fill == "" && st.stroke == "" && st.text == "" && st.width == "" {
		return "", st, false
	}
	return fields[0], st, true
}

// mermaidNodeDecl reads `A`, `A[text]`, `A(text)`, `A((text))` or `A{text}`.
func mermaidNodeDecl(s string) (mermaidNode, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return mermaidNode{}, false
	}
	open := strings.IndexAny(s, "[({")
	if open < 0 {
		return mermaidNode{id: s}, true
	}
	closeAt := strings.LastIndexAny(s, "])}")
	if closeAt < open {
		return mermaidNode{id: s}, true
	}
	node := mermaidNode{id: strings.TrimSpace(s[:open])}
	inner := strings.TrimSpace(s[open+1 : closeAt])
	switch {
	case strings.HasPrefix(s[open:], "{"):
		node.diamond = true
		node.label = plainLabel(inner)
	case strings.HasPrefix(s[open:], "(("):
		node.circle = true
		node.label = plainLabel(strings.TrimSuffix(strings.TrimPrefix(inner, "("), ")"))
	case strings.HasPrefix(s[open:], "("):
		node.round = true
		node.label = plainLabel(inner)
	default:
		node.label = plainLabel(inner)
	}
	return node, node.id != ""
}

// markmapNode is one branch of a mind map.
type markmapNode struct {
	text     string
	level    int
	children []*markmapNode
}

// parseMarkmap reads a Markdown outline, as ```markmap holds, into a tree.
func parseMarkmap(src string) *markmapNode {
	root := &markmapNode{}
	stack := []*markmapNode{root}
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimLeft(line, " ")
		if strings.TrimSpace(trimmed) == "" {
			continue
		}
		level := (len(line) - len(trimmed)) / 2
		text := trimmed
		if strings.HasPrefix(text, "#") {
			level = 0
			text = strings.TrimSpace(strings.TrimLeft(text, "#"))
		} else if strings.HasPrefix(text, "- ") || strings.HasPrefix(text, "* ") {
			text = strings.TrimSpace(text[2:])
		}
		node := &markmapNode{text: plainLabel(text), level: level}
		for len(stack) > 1 && stack[len(stack)-1].level >= level {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1]
		parent.children = append(parent.children, node)
		stack = append(stack, node)
	}
	return root
}

// markmapDiagram draws a mind map as an indented tree, the branches joined by a
// line, which is how the outline reads.
func (a *notebookApp) markmapDiagram(b *markdown.CodeBlockView) {
	root := parseMarkmap(b.Code())
	if len(root.children) == 0 {
		markdown.DefaultCodeBlock(b)
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 0)).Children(func() {
		ui.Text(tr("思维导图")).Style(s.FontSize(11), s.TextColor(settingsNoteColor))
		// The original draws the map with JavaScript; this lays it out as one:
		// a root on the left, branches fanning right along curved lengths.
		a.markmapDiagramMap(root)
	})
}

// plantumlClass is one class of a PlantUML class diagram.
type plantumlClass struct {
	name    string
	members []string
}

// parsePlantUML reads `class X { ... }` blocks and their associations.
func parsePlantUML(src string) (classes []plantumlClass, links []string) {
	inside := false
	var current *plantumlClass
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "@") || strings.HasPrefix(line, "'") {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "class ") {
			name := strings.TrimSpace(strings.TrimPrefix(line, line[:len("class ")]))
			name = strings.TrimSuffix(name, "{")
			name = strings.TrimSpace(name)
			classes = append(classes, plantumlClass{name: name})
			current = &classes[len(classes)-1]
			inside = strings.Contains(line, "{")
			continue
		}
		if inside {
			if line == "}" {
				inside = false
				current = nil
				continue
			}
			if current != nil {
				current.members = append(current.members, line)
			}
			continue
		}
		if strings.Contains(line, "-->") || strings.Contains(line, "<--") || strings.Contains(line, "..>") {
			links = append(links, strings.ReplaceAll(strings.ReplaceAll(line, "-->", "→"), "<--", "←"))
		}
	}
	return classes, links
}

// plainLabel drops the Markdown emphasis a node or a label may carry, so a
// diagram shows its words rather than its syntax.
func plainLabel(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	return strings.TrimSpace(s)
}

// mermaidLinkStyle reads `linkStyle 1 stroke:#E0644A`, `linkStyle 0,2 …`, and
// `linkStyle default stroke-width:3`. It reports what it found: the colour as
// `#hex`, the width as a number, or both.
func mermaidLinkStyle(line string) (at, ink, width string) {
	rest := strings.TrimSpace(line[len("linkstyle"):])
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return "", "", ""
	}
	at = fields[0]
	for _, part := range strings.Split(strings.TrimSuffix(strings.Join(fields[1:], " "), ";"), ",") {
		key, value, cut := strings.Cut(strings.TrimSpace(part), ":")
		if !cut {
			continue
		}
		value = strings.TrimSpace(value)
		switch {
		case strings.EqualFold(strings.TrimSpace(key), "stroke") && strings.HasPrefix(value, "#"):
			ink = value
		case strings.EqualFold(strings.TrimSpace(key), "stroke-width"):
			if w, err := strconv.ParseFloat(value, 32); err == nil && w > 0 {
				width = value
			}
		}
	}
	return at, ink, width
}
