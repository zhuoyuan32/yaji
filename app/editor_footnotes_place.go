package main

import (
	"strings"
)

// A note may write its footnote definitions where it likes; the reading view
// gathers them under a rule at the foot of the note, as a reader expects to
// find them. The editor shows them there too — definitions are global in
// Markdown, so where they sit in the file says nothing about the text — by
// moving them to the end of the body it parses.

// isFootnoteDef reports whether a line starts a footnote definition: `[^1]: `.
func isFootnoteDef(line string) bool {
	s := strings.TrimLeft(line, " ")
	if len(s) < 4 || s[0] != '[' || s[1] != '^' {
		return false
	}
	end := strings.Index(s, "]:")
	return end > 2
}

// hoistFootnotes moves a body's footnote definitions to its end, each block
// with the indented lines that belong to it, and returns the body.
func hoistFootnotes(body string) string {
	lines := strings.Split(body, "\n")
	var kept, defs []string
	for i := 0; i < len(lines); i++ {
		if !isFootnoteDef(lines[i]) {
			kept = append(kept, lines[i])
			continue
		}
		defs = append(defs, lines[i])
		// A definition's text may run on over indented lines.
		for i+1 < len(lines) {
			next := lines[i+1]
			if strings.TrimSpace(next) == "" || !strings.HasPrefix(next, " ") && !strings.HasPrefix(next, "\t") {
				break
			}
			i++
			defs = append(defs, lines[i])
		}
		// The blank line that closed the definition goes with it, or two would
		// meet where it stood.
		if i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "" &&
			len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
			i++
		}
	}
	if len(defs) == 0 {
		return body
	}
	// The definitions keep their order, under a blank line of their own.
	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}
	out := strings.Join(kept, "\n")
	if out != "" {
		out += "\n\n"
	}
	out += strings.Join(defs, "\n")
	if strings.HasSuffix(body, "\n") {
		out += "\n"
	}
	return out
}
