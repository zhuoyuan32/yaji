package main

import (
	"fmt"
	"regexp"
	"strings"
)

// PlantUML's activity diagram, drawn on the flow chart's own layers: an action
// is a rounded box, an `if` is the diamond its condition is written in, and
// `start`/`stop` are the small filled marks. Branch labels (`then (是)`,
// `else (否)`) ride on the arrows, and the branches join again at the first
// action after `endif` — no merge node is invented where PlantUML draws none.
//
// What it reads: `start`, `stop`/`end`, `:动作;` (also over several lines until
// the `;`), `if (条件) then (标签)`, `elseif (条件) then (标签)`, `else (标签)`,
// `endif`. What it leaves out: `while`/`repeat`/`fork`/`split` and their ends,
// `partition`, and `|泳道|`. A source with none of the read lines is not an
// activity diagram and is left to the other readers.

// plantActivityIf matches `if (条件) then (标签)`.
var plantActivityIf = regexp.MustCompile(`(?i)^if\s*\((.*?)\)\s*(?:then)?\s*(?:\((.*)\))?$`)

// plantActivityElse matches `else (标签)` and `elseif (条件) then (标签)`.
var plantActivityBranch = regexp.MustCompile(`(?i)^(?:else|elseif)\b\s*(?:\(([^)]*)\))?\s*(?:then)?\s*(?:\((.*)\))?$`)

// looksLikePlantActivity reports whether a PlantUML source is an activity
// diagram: it starts with `start`, or writes an action `:…;` or an `if`.
func looksLikePlantActivity(src string) bool {
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case lower == "start" || lower == "stop" || lower == "end":
			return true
		case strings.HasPrefix(line, ":") && strings.Contains(line, ";"):
			return true
		case plantActivityIf.MatchString(line):
			return true
		}
	}
	return false
}

// plantActivityGraph reads an activity diagram into the flow chart's graph.
func plantActivityGraph(src string) mermaidGraph {
	g := mermaidGraph{}
	made := 0
	add := func(label string, dot, diamond bool) string {
		made++
		id := fmt.Sprintf("n%d", made)
		g.nodes = append(g.nodes, mermaidNode{
			id: id, label: label,
			round:   !dot && !diamond,
			circle:  dot,
			dot:     dot,
			diamond: diamond,
		})
		return id
	}
	var cur []string
	// label is what the next arrows say, until an action is reached.
	label := ""
	link := func(from, to, text string) {
		if from == "" || to == "" || from == to {
			return
		}
		g.edges = append(g.edges, mermaidEdge{from: from, to: to, label: text})
	}
	reach := func(to string) {
		for _, from := range cur {
			link(from, to, label)
		}
		label = ""
	}
	// frame is an `if` waiting for its `endif`: its diamond, and the tails of
	// the branches already finished.
	type frame struct {
		dec  string
		ends []string
	}
	var stack []frame
	context := false
	var pending string
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if pending != "" {
			// An action written over several lines, until its `;`.
			pending += "\n" + line
			if strings.Contains(line, ";") {
				text := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(pending, ":")), ";")
				node := add(strings.TrimSpace(text), false, false)
				reach(node)
				cur = []string{node}
				pending = ""
			}
			continue
		}
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "skinparam"), strings.HasPrefix(lower, "title "),
			strings.HasPrefix(lower, "scale "), strings.HasPrefix(lower, "hide "):
			continue
		case lower == "start":
			node := add("", true, false)
			reach(node)
			cur = []string{node}
			context = true
		case lower == "stop" || lower == "end":
			node := add("", true, false)
			reach(node)
			cur = nil
			context = true
		case plantActivityIf.MatchString(line):
			m := plantActivityIf.FindStringSubmatch(line)
			dec := add(strings.TrimSpace(m[1]), false, true)
			reach(dec)
			label = strings.TrimSpace(m[2])
			cur = []string{dec}
			stack = append(stack, frame{dec: dec})
			context = true
		case plantActivityBranch.MatchString(lower):
			m := plantActivityBranch.FindStringSubmatch(line)
			if n := len(stack); n > 0 {
				f := &stack[n-1]
				f.ends = append(f.ends, cur...)
				cur = []string{f.dec}
				label = strings.TrimSpace(m[1])
				if m[2] != "" {
					label = strings.TrimSpace(m[2])
				}
				// A second branch's own condition is drawn as its label.
				if strings.HasPrefix(lower, "elseif") && m[1] != "" && m[2] == "" {
					label = strings.TrimSpace(m[1])
				}
				context = true
			}
		case lower == "endif":
			if n := len(stack); n > 0 {
				f := stack[n-1]
				stack = stack[:n-1]
				cur = append(f.ends, cur...)
				label = ""
				context = true
			}
		case strings.HasPrefix(line, ":"):
			text := strings.TrimSpace(line[1:])
			if strings.Contains(text, ";") {
				text = strings.TrimSuffix(strings.TrimSpace(text[:strings.Index(text, ";")]), ";")
				node := add(strings.TrimSpace(text), false, false)
				reach(node)
				cur = []string{node}
			} else {
				pending = line
			}
			context = true
		default:
			// `while`, `repeat`, `fork`, `partition` and the rest stay out.
			continue
		}
	}
	if !context || len(g.nodes) == 0 {
		return mermaidGraph{}
	}
	return g
}

// plantActivityChart is a fence's text as an activity diagram, or nil.
func plantActivityChart(text string) *flowChart {
	if !looksLikePlantActivity(text) {
		return nil
	}
	g := plantActivityGraph(text)
	if len(g.nodes) == 0 {
		return nil
	}
	return layoutFlowChart(g)
}
