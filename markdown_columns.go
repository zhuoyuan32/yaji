package main

import (
	"strconv"
	"strings"
)

// A slide's 高级布局 is a Reveal column layout: a flex container with a div per
// column, written as HTML in the note. The reading page is a browser, so its own
// flexbox lays the columns out — as the original's webview does — once the block
// is passed through as the block it is rather than escaped as text.

// flexBlockSpan finds the flex container that starts at line i of a note: the
// line it opens on, the line after its last, and whether there was one.
func flexBlockSpan(lines []string, i int) (start, end int, ok bool) {
	if i >= len(lines) {
		return 0, 0, false
	}
	open := strings.ToLower(strings.TrimSpace(lines[i]))
	if !strings.HasPrefix(open, "<div") || !strings.Contains(open, "flex") {
		return 0, 0, false
	}
	if !hasFlex(open[strings.Index(open, "<div")+1:]) {
		return 0, 0, false
	}
	depth := divDepthOf(open)
	for j := i + 1; j < len(lines); j++ {
		depth += divDepthOf(lines[j])
		if depth <= 0 {
			return i, j + 1, true
		}
	}
	return 0, 0, false
}

// columnsHTML is a flex block as the page draws it: one nested div per column,
// each holding the column's own Markdown rendered as usual.
func columnsHTML(flex slideFlex, block string, base int) string {
	var b strings.Builder
	b.WriteString(`<div class="yaji-columns" style="display:flex;align-items:flex-start;gap:` +
		strconv.Itoa(int(flex.gap+0.5)) + `px">` + "\n")
	at := 0
	for i, column := range flex.columns {
		weight := float32(1)
		if i < len(flex.weights) && flex.weights[i] > 0 {
			weight = flex.weights[i]
		}
		style := "flex:" + strconv.FormatFloat(float64(weight), 'f', -1, 32) + ";min-width:0"
		b.WriteString(`<div style="` + style + `">` + "\n")
		// The column's own line in the note, so a click in it maps back.
		line := base
		if found := strings.Index(block[at:], column); found >= 0 {
			line = base + strings.Count(block[:at+found], "\n")
			at += found
		}
		var inner strings.Builder
		blockAt(&inner, strings.Split(column, "\n"), line)
		b.WriteString(inner.String())
		b.WriteString("</div>\n")
	}
	b.WriteString("</div>\n")
	return b.String()
}
