package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Mermaid's gantt chart, drawn in Go: the tasks down the left, a bar per task
// across a day grid, section headings over their own tasks, and the dates on the
// top edge.
//
// What it reads: `gantt`, `title 名字`, `dateFormat YYYY-MM-DD`, `section 名字`,
// and a task `名称 :[标签,] 开始, 时长` where 开始 is a date or `after 标签`, and
// 时长 is `5d`/`2w`/`1m`/`1y` (a day, a week, a month of 30 days, a year of 365).
// What it leaves out: `axisFormat`, `excludes`, `todayMarker`, milestones, and
// `until` — those lines are skipped rather than drawn wrong. A source whose
// tasks all lack a start and a length is not a chart here.

// ganttTask is one bar: its name, the section it was written under, and where it
// starts and how long it is.
type ganttTask struct {
	name    string
	tag     string
	section int
	start   int // days from the chart's first day
	days    int
}

// ganttLabel is a text placed over the grid.
type ganttLabel struct {
	text string
	x, y float32
	w, h float32
	// head marks a section heading, drawn without the bar's plate.
	head bool
}

// ganttChart is a gantt chart laid out.
type ganttChart struct {
	title string
	// axis is the layout the axis dates are written in: `axisFormat %m/%d` and
	// its like, or the chart's own date format when none is written.
	axis     string
	sections []string
	tasks    []ganttTask
	labels   []ganttLabel
	// bars are the painted plates: the task each one is, and its rect.
	bars   []ganttBar
	first  time.Time
	days   int
	width  float32
	height float32
}

// ganttBar is one task's bar on the grid.
type ganttBar struct {
	task int
	rect ui.Rect
	// shade is the section it belongs to, so the palette repeats per section.
	shade int
}

const (
	ganttRowH   = 26
	ganttSecH   = 24
	ganttAxisH  = 22
	ganttDayW   = 9
	ganttPad    = 12
	ganttFont   = 12
	ganttBarH   = 15
	ganttLabelG = 14
)

// ganttDuration matches `5d`, `2w`, `1m`, `1y`.
var ganttDuration = regexp.MustCompile(`^(\d+)([dwmy])$`)

// ganttChartOf is the fence of a note as a gantt chart, or nil.
func ganttChartOf(text string) *ganttChart {
	chart := parseGantt(text)
	if chart == nil {
		return nil
	}
	chart.layout()
	return chart
}

// parseGantt reads the `gantt` lines, or returns nil.
func parseGantt(src string) *ganttChart {
	chart := &ganttChart{}
	seen := false
	dateFormat := "2006-01-02"
	// raw tasks keep their written start and length until the chart's first day
	// is known: an `after` may name a task written later.
	type raw struct {
		name, tag, start string
		days             int
		section          int
	}
	var raws []raw
	section := -1
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "%%") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(strings.ReplaceAll(lower, " ", ""), "gantt"):
			seen = true
			continue
		case strings.HasPrefix(lower, "title "):
			chart.title = strings.TrimSpace(line[len("title "):])
			continue
		case strings.HasPrefix(lower, "dateformat "):
			switch strings.TrimSpace(line[len("dateformat "):]) {
			case "YYYY-MM-DD":
				dateFormat = "2006-01-02"
			case "YYYY/MM/DD":
				dateFormat = "2006/01/02"
			default:
				return nil
			}
			continue
		case strings.HasPrefix(lower, "axisformat"):
			// `%Y-%m-%d`, `%m/%d`, `%b %d` and `%d` are the ones the guides
			// write; anything else keeps the chart's own format.
			switch strings.TrimSpace(line[len("axisFormat"):]) {
			case "%Y-%m-%d":
				chart.axis = "2006-01-02"
			case "%m/%d":
				chart.axis = "01/02"
			case "%Y/%m/%d":
				chart.axis = "2006/01/02"
			case "%b %d":
				chart.axis = "Jan 02"
			case "%d":
				chart.axis = "02"
			}
			continue
		case strings.HasPrefix(lower, "excludes"),
			strings.HasPrefix(lower, "todaymarker"), strings.HasPrefix(lower, "weekday"):
			continue
		case strings.HasPrefix(lower, "section "):
			chart.sections = append(chart.sections, strings.TrimSpace(line[len("section "):]))
			section = len(chart.sections) - 1
			continue
		}
		at := strings.Index(line, ":")
		if at < 0 {
			continue
		}
		name := strings.TrimSpace(line[:at])
		fields := strings.Split(line[at+1:], ",")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		r := raw{name: name, section: section}
		for _, f := range fields {
			if f == "" {
				continue
			}
			if m := ganttDuration.FindStringSubmatch(f); m != nil {
				n, _ := strconv.Atoi(m[1])
				switch m[2] {
				case "d":
					r.days = n
				case "w":
					r.days = 7 * n
				case "m":
					r.days = 30 * n
				case "y":
					r.days = 365 * n
				}
				continue
			}
			if _, err := time.Parse(dateFormat, f); err == nil {
				r.start = f
				continue
			}
			if r.tag == "" {
				r.tag = f
			}
		}
		if r.days <= 0 {
			// A task with no length has no bar to draw.
			continue
		}
		raws = append(raws, r)
	}
	if !seen || len(raws) == 0 {
		return nil
	}
	// The earliest written date is the chart's first day.
	var first time.Time
	for _, r := range raws {
		if r.start == "" {
			continue
		}
		t, err := time.Parse(dateFormat, r.start)
		if err != nil {
			continue
		}
		if first.IsZero() || t.Before(first) {
			first = t
		}
	}
	if first.IsZero() {
		return nil
	}
	chart.first = first
	byTag := map[string]int{}
	var lastEnd int
	for _, r := range raws {
		start := 0
		if at := strings.TrimSpace(strings.TrimPrefix(r.start, "after ")); r.start != "" {
			if strings.HasPrefix(strings.ToLower(r.start), "after ") {
				if i, ok := byTag[strings.ToLower(at)]; ok {
					start = chart.tasks[i].start + chart.tasks[i].days
				}
			} else if t, err := time.Parse(dateFormat, r.start); err == nil {
				start = int(t.Sub(first).Hours() / 24)
			}
		} else {
			// No start written: follow the last task, as Mermaid does.
			start = lastEnd
		}
		chart.tasks = append(chart.tasks, ganttTask{name: r.name, tag: r.tag, section: r.section, start: start, days: r.days})
		if r.tag != "" {
			byTag[strings.ToLower(r.tag)] = len(chart.tasks) - 1
		}
		lastEnd = start + r.days
		if end := start + r.days; end > chart.days {
			chart.days = end
		}
	}
	if len(chart.tasks) == 0 || chart.days <= 0 {
		return nil
	}
	return chart
}

// layout places the headings, the labels and the bars on the grid.
func (c *ganttChart) layout() {
	var labelW float32 = 90
	for _, t := range c.tasks {
		labelW = max(labelW, flowTextWidth(t.name, ganttFont)+ganttLabelG)
	}
	for _, s := range c.sections {
		labelW = max(labelW, flowTextWidth(s, ganttFont-0.5)+ganttLabelG)
	}
	gridX := ganttPad + labelW
	y := float32(ganttPad)
	if c.title != "" {
		c.labels = append(c.labels, ganttLabel{
			text: c.title, x: ganttPad, y: y, w: labelW + float32(c.days)*ganttDayW, h: ganttFont * 1.6,
		})
		y += ganttFont*1.6 + 6
	}
	// The axis: the first and the last day of the chart.
	axisY := y
	y += ganttAxisH
	axis := c.axis
	if axis == "" {
		axis = "2006-01-02"
	}
	c.labels = append(c.labels,
		ganttLabel{
			text: c.first.Format(axis), x: gridX, y: axisY, w: 90, h: ganttAxisH,
			head: true,
		},
		ganttLabel{
			text: c.first.AddDate(0, 0, c.days).Format(axis),
			x:    gridX + float32(c.days)*ganttDayW - 90, y: axisY, w: 90, h: ganttAxisH, head: true,
		})
	lastSection := -2
	for i, t := range c.tasks {
		if t.section != lastSection && t.section >= 0 {
			c.labels = append(c.labels, ganttLabel{
				text: c.sections[t.section], x: ganttPad, y: y, w: labelW, h: ganttSecH, head: true,
			})
			y += ganttSecH
			lastSection = t.section
		}
		c.labels = append(c.labels, ganttLabel{
			text: t.name, x: ganttPad + 8, y: y + (ganttRowH-ganttFont*1.4)/2, w: labelW - 8, h: ganttFont * 1.4,
			head: true,
		})
		c.bars = append(c.bars, ganttBar{
			task: i,
			rect: ui.Rect{
				X: gridX + float32(t.start)*ganttDayW,
				Y: y + (ganttRowH-ganttBarH)/2,
				W: float32(t.days) * ganttDayW,
				H: ganttBarH,
			},
			shade: max(t.section, 0),
		})
		y += ganttRowH
	}
	c.width = gridX + float32(c.days)*ganttDayW + ganttPad
	c.height = y + ganttPad
}

// ganttPalette is the colour of each section's bars, in the app's own greens,
// ambers and blues: a gantt never needs more than a handful.
var ganttPalette = []struct{ bar, ink s.Color }{
	{s.LightDark(s.Hex("#DCEBDF"), s.Hex("#2A3B31")), s.Hex("#3E8E5A")},
	{s.LightDark(s.Hex("#F6E7C8"), s.Hex("#3B3324")), s.Hex("#B07A2A")},
	{s.LightDark(s.Hex("#DCE6F5"), s.Hex("#28313D")), s.Hex("#3E6FA8")},
	{s.LightDark(s.Hex("#EFDEE8"), s.Hex("#3A2A34")), s.Hex("#96557C")},
}

// paint draws the grid and the bars; the labels are elements over them.
func (c *ganttChart) paint(p *ui.Painter, box ui.Rect) {
	ox, oy := box.X, box.Y
	gridX := ganttPad + c.labelWidth()
	// The day grid: a light line every seven days, and the rows' rules.
	for d := 0; d <= c.days; d += 7 {
		x := gridX + float32(d)*ganttDayW
		var path ui.Path
		path.MoveTo(ox+x, oy+ganttPad)
		path.LineTo(ox+x, oy+c.height-ganttPad)
		p.StrokePath(&path, 1, flowGroupLine)
	}
	for _, b := range c.bars {
		r := ui.Rect{X: ox + b.rect.X, Y: oy + b.rect.Y, W: b.rect.W, H: b.rect.H}
		shade := ganttPalette[b.shade%len(ganttPalette)]
		p.Fill(r, shade.bar, 4)
		p.Border(r, shade.ink, 1, 4)
	}
}

// labelWidth is the room the names take on the left.
func (c *ganttChart) labelWidth() float32 {
	var w float32 = 90
	for _, t := range c.tasks {
		w = max(w, flowTextWidth(t.name, ganttFont)+ganttLabelG)
	}
	for _, s := range c.sections {
		w = max(w, flowTextWidth(s, ganttFont-0.5)+ganttLabelG)
	}
	return w
}

// ganttLabels draws the names, the sections and the dates.
func ganttLabels(c *ganttChart) {
	for _, l := range c.labels {
		size := float32(ganttFont)
		if l.head && strings.Contains(l.text, "-") {
			size = ganttFont - 2
		}
		ui.Text(l.text).Style(
			s.Position(s.Absolute), s.Left(l.x), s.Top(l.y), s.Width(l.w), s.Height(l.h),
			s.FontSize(size), s.TextColor(bodyInk), s.Padding(0, 0))
	}
}

// ganttBlockElement draws the chart for the editor.
func ganttBlockElement(c *ganttChart) func(float32) ui.Element {
	return func(float32) ui.Element {
		return ui.Box().Style(s.Width(c.width), s.Height(c.height), s.MinWidth(c.width), s.NoShrink(true)).
			Draw(func(p *ui.Painter, r ui.Rect) { c.paint(p, r) }).
			Children(func() { ganttLabels(c) })
	}
}

// ganttBlock draws the chart in the reading view, with its caption.
func (a *notebookApp) ganttBlock(b *markdown.CodeBlockView) bool {
	c := ganttChartOf(b.Code())
	if c == nil {
		return false
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 0)).Children(func() {
		ui.Text(tr("甘特图")).Style(s.FontSize(11), s.TextColor(settingsNoteColor))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(c.width), s.Height(c.height), s.MinWidth(c.width), s.NoShrink(true)).
				Draw(func(p *ui.Painter, r ui.Rect) { c.paint(p, r) }).
				Children(func() { ganttLabels(c) })
		})
	})
	return true
}
