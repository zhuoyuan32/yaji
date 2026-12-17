package main

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Mermaid's pie chart: a title, the slices a `pie` block names with their values,
// and a legend beside it with each slice's share. Mermaid's colours are its own;
// this draws them in the app's greens, ambers and greys, which read on paper and
// on the dark surface alike.

// pieSlice is one named value of the chart.
type pieSlice struct {
	label string
	value float64
	share float64
	from  float64 // the angle it starts at, in radians from twelve o'clock
	to    float64
}

// pieChart is a pie chart, laid out.
type pieChart struct {
	title  string
	slices []pieSlice
	total  float64
	// radius is the circle's, and x, y its middle; legend at legendX.
	radius, x, y float32
	legendX      float32
	width        float32
	height       float32
}

// pieColours are the slices' fills, in the order they are drawn.
var pieColours = []s.Color{
	s.LightDark(s.Hex("#3E8E5A"), s.Hex("#54C59F")),
	s.LightDark(s.Hex("#C79A3E"), s.Hex("#E2B25C")),
	s.LightDark(s.Hex("#5C7FA3"), s.Hex("#7FA6D0")),
	s.LightDark(s.Hex("#A65C6E"), s.Hex("#D28296")),
	s.LightDark(s.Hex("#7A6FA8"), s.Hex("#A79FD8")),
	s.LightDark(s.Hex("#6E8B74"), s.Hex("#93B39A")),
}

const (
	pieRadius   = 96
	pieLegendW  = 150
	pieTitleH   = 22
	pieLegendH  = 20
	pieMarginXY = 10
)

// parsePie reads a `pie` block, or returns nil when the source is not one.
func parsePie(src string) *pieChart {
	chart := &pieChart{}
	pie := false
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "%%") {
			continue
		}
		lower := strings.ToLower(line)
		if !pie {
			if strings.HasPrefix(strings.ReplaceAll(lower, " ", ""), "pie") {
				pie = true
				// `pie title 各渠道占比` and `pie showData title …` both name it.
				if at := strings.Index(lower, "title "); at >= 0 && line[at:at+len("title ")] != "" {
					chart.title = strings.TrimSpace(line[at+len("title "):])
				}
			}
			continue
		}
		// A slice is `"名字" : 40`, or `名字 : 40`.
		at := strings.LastIndex(line, ":")
		if at < 0 {
			continue
		}
		label := strings.TrimSpace(line[:at])
		label = strings.Trim(label, `"`)
		value, err := strconv.ParseFloat(strings.TrimSpace(line[at+1:]), 64)
		if err != nil || value <= 0 {
			continue
		}
		chart.slices = append(chart.slices, pieSlice{label: plainLabel(label), value: value})
		chart.total += value
	}
	if !pie || len(chart.slices) == 0 || chart.total <= 0 {
		return nil
	}
	angle := -math.Pi / 2
	for i := range chart.slices {
		slice := &chart.slices[i]
		slice.share = slice.value / chart.total
		slice.from = angle
		slice.to = angle + slice.share*2*math.Pi
		angle = slice.to
	}
	return chart
}

// layout sizes the circle, the legend beside it and the title over both.
func (c *pieChart) layout() {
	legend := float32(0)
	for _, slice := range c.slices {
		legend = max(legend, flowTextWidth(slice.label, seqTextSize)+72)
	}
	legend = max(legend, pieLegendW)
	c.radius = pieRadius
	c.x = pieMarginXY + c.radius
	c.y = pieMarginXY + pieTitleH + c.radius
	c.legendX = c.x + c.radius + 24
	c.width = c.legendX + legend + pieMarginXY
	c.height = max(c.y+c.radius+pieMarginXY, c.y-c.radius+float32(len(c.slices))*pieLegendH+pieMarginXY)
}

// paint draws the slices and their outlines; the title and the legend are text,
// drawn beside it.
func (c *pieChart) paint(p *ui.Painter, box ui.Rect) {
	ox, oy := box.X, box.Y
	for i, slice := range c.slices {
		// A wedge is a fan of small steps: ui.Path has lines and curves, and a
		// step short enough is not seen on a circle this size.
		var path ui.Path
		path.MoveTo(ox+c.x, oy+c.y)
		steps := max(int((slice.to-slice.from)/(math.Pi/48)), 2)
		for k := 0; k <= steps; k++ {
			a := slice.from + (slice.to-slice.from)*float64(k)/float64(steps)
			path.LineTo(ox+c.x+float32(math.Cos(a))*c.radius, oy+c.y+float32(math.Sin(a))*c.radius)
		}
		path.Close()
		p.FillPath(&path, pieColours[i%len(pieColours)])
	}
}

// children makes the title and the legend, each where the chart puts it.
func (c *pieChart) children() {
	if c.title != "" {
		ui.Text(c.title).Style(
			s.Position(s.Absolute), s.Left(0), s.Top(pieMarginXY-4),
			s.Width(c.width), s.Height(pieTitleH),
			s.FontSize(seqFontSize), s.TextColor(bodyInk), s.TextAlign(s.Center),
		)
	}
	for i, slice := range c.slices {
		y := c.y - c.radius + float32(i)*pieLegendH
		ui.Row().Style(
			s.Position(s.Absolute), s.Left(c.legendX), s.Top(y),
			s.Width(c.width-c.legendX-pieMarginXY), s.Height(pieLegendH), s.Gap(7), s.Align(s.Center),
		).Children(func() {
			ui.Box().Style(s.Width(10), s.Height(10), s.Radius(3), s.NoShrink(true),
				s.Background(pieColours[i%len(pieColours)]))
			ui.Text(slice.label).Style(s.FontSize(seqTextSize), s.TextColor(bodyInk), s.MaxLines(1))
			ui.Text(shareText(slice.share)).Style(s.FontSize(seqTextSize), s.TextColor(settingsNoteColor))
		})
	}
}

// shareText is a slice's share of the whole, as the legend writes it.
func shareText(share float64) string {
	percent := share * 100
	if percent >= 9.95 {
		return strconv.Itoa(int(math.Round(percent))) + "%"
	}
	return strconv.FormatFloat(percent, 'f', 1, 64) + "%"
}

// pieElement draws the chart in a block of the reading view.
func (a *notebookApp) pieElement(chart *pieChart) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 0)).Children(func() {
		ui.Text(tr("饼图")).Style(s.FontSize(11), s.TextColor(settingsNoteColor))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(chart.width), s.Height(chart.height), s.MinWidth(chart.width), s.NoShrink(true)).
				Draw(func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }).
				Children(chart.children)
		})
	})
}

// pieBlock is a fence drawn as a pie chart in the reading view, or false when it
// is not one.
func (a *notebookApp) pieBlock(b *markdown.CodeBlockView) bool {
	chart := parsePie(b.Code())
	if chart == nil {
		return false
	}
	chart.layout()
	a.pieElement(chart)
	return true
}

// pieChartOf is the fence of a note as a pie chart, or nil.
func pieChartOf(text string) *pieChart {
	chart := parsePie(text)
	if chart == nil {
		return nil
	}
	chart.layout()
	return chart
}

// pieBlockElement draws the chart for the editor.
func pieBlockElement(chart *pieChart) func(float32) ui.Element {
	return func(float32) ui.Element {
		return ui.Box().Style(s.Width(chart.width), s.Height(chart.height), s.MinWidth(chart.width), s.NoShrink(true)).
			Draw(func(p *ui.Painter, r ui.Rect) { chart.paint(p, r) }).
			Children(chart.children)
	}
}
