package ui

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// MeasureTextBaseline is MeasureText, and where its draw puts the line's
// baseline: the ascent the text stack gave the run at that size, rounded to the
// pixel grid as it draws. A box that sets its glyphs on a fraction of the
// face's ascent lands them a hair off on some sizes and not on others, and two
// runs of one formula then sit at two different heights.
func MeasureTextBaseline(family string, size float32, weight int, italic bool, s string) (draw func(p *Painter, x, baseline float32, c style.Color), w, h, baseline float32) {
	draw, w, h = MeasureText(family, size, weight, italic, s)
	baseline = h
	if s == "" || size <= 0 {
		return draw, w, h, baseline
	}
	l := text.Shared().Layout(text.Params{
		Text: s,
		Style: text.Style{
			Family: family,
			Size:   size,
			Weight: weight,
			Italic: italic,
		},
		NoWrap:     true,
		KeepSpaces: true,
	})
	if len(l.Lines) > 0 {
		baseline = l.Lines[0].Baseline
	}
	return draw, w, h, baseline
}

// MeasureText returns how s measures, drawn in family at size, in weight and
// italic, and a function painting it on a baseline: the numbers and the
// drawing an app sizes a box of its own with, as the box an inline widget of
// its takes in a text.
//
// The draw paints s at x, on the baseline y, in c, as a Text of the window
// would; it may be kept and called again, and it holds its layout, so calling
// it is cheap.
//
//	draw, w, h := ui.MeasureText("TsangerJinKai02", 16, 400, true, "αβγ")
//	ui.Box().Style(s.Width(w), s.Height(h)).Draw(func(p *ui.Painter, r ui.Rect) {
//		draw(p, r.X, r.Y+ui.TextBaseline(size, h), bodyInk)
//	})
func MeasureText(family string, size float32, weight int, italic bool, s string) (draw func(p *Painter, x, baseline float32, c style.Color), w, h float32) {
	if s == "" || size <= 0 {
		return func(*Painter, float32, float32, style.Color) {}, 0, 0
	}
	l := text.Shared().Layout(text.Params{
		Text: s,
		Style: text.Style{
			Family: family,
			Size:   size,
			Weight: weight,
			Italic: italic,
		},
		NoWrap:     true,
		KeepSpaces: true,
	})
	draw = func(p *Painter, x, baseline float32, c style.Color) {
		if p == nil {
			return
		}
		p.Text(l, x, baseline, c)
	}
	return draw, l.Width, l.Height
}

// TextBaseline is the y to draw a line of text of the size in a box h high
// at, its bottom on the baseline of the text around it: the descent of the
// glyphs above the box's floor.
func TextBaseline(size, h float32) float32 {
	return h - size*0.22
}

// TextSize is how s measures, drawn in family at size, in weight and italic:
// the width and height in DIPs, on one line.
func TextSize(family string, size float32, weight int, italic bool, s string) (w, h float32) {
	_, w, h = MeasureText(family, size, weight, italic, s)
	return w, h
}
