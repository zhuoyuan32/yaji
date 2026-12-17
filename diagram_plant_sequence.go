package main

import (
	"strconv"
	"strings"
)

// PlantUML's sequence diagrams, read into the chart Mermaid's are drawn from:
// the same participants across the top, the same arrows down the chart, the same
// notes and blocks — so one layout and one painter serve both languages.
//
// What it reads: `participant X as Y` and `participant "名字" as X` (and
// `actor`), `A -> B : text` with the dashed and crossed forms, `A -> A` for a
// message to oneself, `note over/left of/right of`, and `alt` (with `else`),
// `loop`, `opt`, `par`, `group`, `critical` and `break`, closed by `end`.
// `skinparam`, `title`, `autonumber`, `activate`, `hide footbox` and `@startuml`
// lines are skipped.

// plantUMLSequence reads a PlantUML source as a sequence diagram, or returns nil
// when it is not one: a source with no arrow and no participant is something
// else, a class diagram perhaps.
func plantUMLSequence(src string) *seqChart {
	chart := &seqChart{header: seqHeader}
	index := map[string]int{}
	label := map[string]string{}
	var order []string
	add := func(id string) int {
		id = strings.TrimSpace(strings.Trim(id, `"`))
		if id == "" {
			return -1
		}
		if i, ok := index[id]; ok {
			return i
		}
		index[id] = len(order)
		order = append(order, id)
		return index[id]
	}
	var open []int
	// active holds, per participant, the message count each `activate` opened.
	active := map[int][]int{}
	autoNum, numAt, numStep := false, 1, 1
	number := func(text string) string {
		if !autoNum {
			return text
		}
		label := strconv.Itoa(numAt)
		if text != "" {
			label += ". " + text
		}
		numAt += numStep
		return label
	}
	arrows := 0
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "autonumber"):
			autoNum, numAt, numStep = true, 1, 1
			if fields := strings.Fields(line); len(fields) > 1 {
				if n, err := strconv.Atoi(fields[1]); err == nil {
					numAt = n
				}
				if len(fields) > 2 {
					if n, err := strconv.Atoi(fields[2]); err == nil && n > 0 {
						numStep = n
					}
				}
			}
			continue
		case strings.HasPrefix(lower, "title "):
			chart.title = strings.TrimSpace(line[len("title "):])
			continue
		case strings.HasPrefix(lower, "activate ") || strings.HasPrefix(lower, "deactivate "):
			// The bars PlantUML draws on a lifeline: the same seqActivation the
			// Mermaid reader fills, so both charts are drawn by one painter.
			verb, id := "activate", strings.TrimSpace(line[len("activate "):])
			if strings.HasPrefix(lower, "deactivate ") {
				verb = "deactivate"
				id = strings.TrimSpace(line[len("deactivate "):])
			}
			id = strings.Trim(strings.Trim(id, `"`), " ")
			if i, ok := index[id]; ok {
				if verb == "activate" {
					active[i] = append(active[i], len(chart.messages))
				} else if n := len(active[i]); n > 0 {
					chart.activations = append(chart.activations, seqActivation{
						participant: i, from: active[i][n-1], to: len(chart.messages),
					})
					active[i] = active[i][:n-1]
				}
			}
			continue
		case strings.HasPrefix(lower, "skinparam"),
			strings.HasPrefix(lower, "hide "),
			strings.HasPrefix(lower, "together"), strings.HasPrefix(lower, "!"),
			strings.HasPrefix(lower, "header "), strings.HasPrefix(lower, "footer "):
			continue
		case strings.HasPrefix(lower, "participant ") || strings.HasPrefix(lower, "actor "):
			id, name := plantParticipant(line[strings.IndexByte(line, ' ')+1:])
			add(id)
			label[id] = plainLabel(name)
			continue
		case strings.HasPrefix(lower, "note "):
			if n, ok := plantNoteOf(line, add); ok {
				n.before = len(chart.messages)
				chart.notes = append(chart.notes, n)
			}
			continue
		case seqFrameStart(lower) || strings.HasPrefix(lower, "group "):
			chart.frames = append(chart.frames, seqFrame{label: plantBlockLabel(line), from: len(chart.messages), to: len(chart.messages) - 1, depth: len(open)})
			open = append(open, len(chart.frames)-1)
			continue
		case strings.HasPrefix(lower, "else"):
			if n := len(open); n > 0 {
				f := &chart.frames[open[n-1]]
				f.dividers = append(f.dividers, seqDivider{label: plantBlockLabel(line), at: len(chart.messages)})
			}
			continue
		case lower == "end" || strings.HasPrefix(lower, "end "):
			if n := len(open); n > 0 {
				chart.frames[open[n-1]].to = len(chart.messages) - 1
				open = open[:n-1]
			}
			continue
		}
		from, to, arrow, ok := plantArrowOf(line)
		if !ok {
			continue
		}
		arrows++
		text := ""
		if at := strings.Index(to, ":"); at >= 0 {
			text, to = strings.TrimSpace(to[at+1:]), strings.TrimSpace(to[:at])
		} else if at := strings.Index(from, ":"); at >= 0 {
			text, from = strings.TrimSpace(from[at+1:]), strings.TrimSpace(from[:at])
		}
		f, t := add(from), add(to)
		if f < 0 || t < 0 {
			continue
		}
		chart.messages = append(chart.messages, seqMessage{from: f, to: t, text: number(plainLabel(text)), arrow: arrow})
	}
	if arrows == 0 && len(order) == 0 {
		return nil
	}
	for _, id := range order {
		name := label[id]
		if name == "" {
			name = id
		}
		chart.participants = append(chart.participants, seqParticipant{id: id, label: name})
	}
	return chart
}

// plantParticipant reads the name and the label of a participant's line: PlantUML
// writes either `名字 as 别名` — the label first — or `别名 as 名字`, and a
// name of several words in quotes.
func plantParticipant(rest string) (id, name string) {
	rest = strings.TrimSpace(rest)
	if at := findPlantAs(rest); at >= 0 {
		left := strings.TrimSpace(rest[:at])
		right := strings.TrimSpace(rest[at+len(" as "):])
		// participant "顾客端" as C: the label first, the alias after it.
		return strings.Trim(right, `"`), strings.Trim(left, `"`)
	}
	name = strings.Trim(rest, `"`)
	return name, name
}

// findPlantAs finds the " as " that separates a participant's name and label.
func findPlantAs(s string) int {
	lower := strings.ToLower(s)
	for i := 0; i+len(" as ") <= len(s); i++ {
		if lower[i:i+len(" as ")] == " as " {
			return i
		}
	}
	return -1
}

// plantBlockLabel is a block's line with its keyword's case kept as written.
func plantBlockLabel(line string) string {
	return strings.TrimSpace(line)
}

// plantArrowOf finds a PlantUML arrow: `->`, `-->`, `->>`, `-->>`, `-x`, `--x`,
// `-\` and `-/`, the dashed ones drawn as dashes.
func plantArrowOf(line string) (from, to string, arrow seqArrow, ok bool) {
	for _, v := range []struct {
		mark  string
		arrow seqArrow
	}{
		{"-->>", seqDashed}, {"-->", seqDashed}, {"--x", seqCross}, {"--\\", seqDashed},
		{"--/", seqDashed}, {"->>", seqSolid}, {"->", seqSolid}, {"-x", seqCross},
		{"\\-", seqSolid}, {"/-", seqSolid},
	} {
		if at := strings.Index(line, v.mark); at >= 0 {
			return strings.TrimSpace(line[:at]), strings.TrimSpace(line[at+len(v.mark):]), v.arrow, true
		}
	}
	return "", "", seqSolid, false
}

// plantNoteOf reads a note's line: `note over A, B : text`, or beside one
// participant.
func plantNoteOf(line string, add func(string) int) (seqNote, bool) {
	var n seqNote
	rest := strings.TrimSpace(line[len("note"):])
	switch lower := strings.ToLower(rest); {
	case strings.HasPrefix(lower, "over "):
		n.over = true
		rest = strings.TrimSpace(rest[len("over "):])
	case strings.HasPrefix(lower, "left of "):
		n.left = true
		rest = strings.TrimSpace(rest[len("left of "):])
	case strings.HasPrefix(lower, "right of "):
		rest = strings.TrimSpace(rest[len("right of "):])
	default:
		return n, false
	}
	text := ""
	if at := strings.Index(rest, ":"); at >= 0 {
		text, rest = strings.TrimSpace(rest[at+1:]), strings.TrimSpace(rest[:at])
	}
	names := splitSeqNames(rest)
	if len(names) == 0 {
		return n, false
	}
	n.text = plainLabel(strings.Trim(text, `"`))
	n.a = add(names[0])
	n.b = n.a
	if len(names) > 1 {
		n.b = add(names[len(names)-1])
	}
	if n.a < 0 || n.b < 0 {
		return n, false
	}
	if n.a > n.b {
		n.a, n.b = n.b, n.a
	}
	return n, true
}

// looksLikePlantSequence reports whether a PlantUML source is a sequence diagram
// rather than a class diagram: it declares participants, or writes a message
// with its text — `A -> B : 下单` — which a class relation never does.
func looksLikePlantSequence(src string) bool {
	// A source that declares classes is a class diagram: its relations carry
	// labels after a colon too, which read like messages.
	if looksLikePlantClass(src) {
		return false
	}
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "@") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "participant "), strings.HasPrefix(lower, "actor "),
			strings.HasPrefix(lower, "note "), strings.HasPrefix(lower, "autonumber"),
			strings.HasPrefix(lower, "activate "), strings.HasPrefix(lower, "deactivate "):
			return true
		}
		if _, _, _, ok := plantArrowOf(line); ok {
			if at := strings.Index(line, ":"); at >= 0 {
				return true
			}
		}
	}
	return false
}

// plantSequenceChart is the fence of a note as a PlantUML sequence diagram, or
// nil when it is not one.
func plantSequenceChart(text string) *seqChart {
	chart := plantUMLSequence(text)
	if chart == nil {
		return nil
	}
	chart.layout()
	return chart
}
