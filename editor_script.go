package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A note may write a subscript or a superscript in HTML, as the guide's water
// formula does: `H<sub>2</sub>O`, `16<sup>世纪</sup>`. The reading view is a
// browser and shows the tags as what they are; the editor's runs carry no
// baseline of their own, so the app draws the marked text itself — smaller,
// lowered or raised — as an attachment of the line (vendor patch 11: the
// richtext hooks).

func init() {
	richtext.InlineScript = scriptAttachment
}

// scriptAttachment is the box a `<sub>…</sub>` or `<sup>…</sup>` takes: as wide
// as its text measures at the size it is drawn, as high above the baseline as
// it rises, and as deep below it as it hangs.
func scriptAttachment(tag, text string) *richtext.Attachment {
	return scriptAttachmentInk(tag, text, bodyInk)
}

// scriptAttachmentInk is scriptAttachment in an ink of its own: a footnote's
// mark is a link to what it stands for, and reads as one.
func scriptAttachmentInk(tag, text string, ink s.Color) *richtext.Attachment {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	f := currentMathFace
	size := f.size * 0.75
	draw, w, h := ui.MeasureText(f.font, size, 400, false, text)
	above := h - size*0.22
	if above < 0 {
		above = h
	}
	below := h - above
	at := &richtext.Attachment{Name: tag + ":" + text, Width: w}
	if tag == "sup" {
		// The run's baseline is lifted: what it takes above the line is its own
		// rise plus its ascent, and the depth is whatever its descent leaves
		// under the line once it has risen.
		rise := f.size * 0.32
		at.Height = rise + above
		at.Depth = max(0, below-rise)
		// MeasureText's drawing puts the run's layout top at y, its baseline
		// its own ascent below that (ui.TextBaseline says the same): the top is
		// what is computed here, or the run would sit a line lower.
		at.Draw = func(p *ui.Painter, r ui.Rect) {
			draw(p, r.X, r.Y+at.Height-rise-above, ink)
		}
		return at
	}
	// A subscript is dropped below the baseline: its ascent is cut by the drop,
	// and its descent hangs that much further under the line.
	drop := f.size * 0.12
	at.Height = max(0, above-drop)
	at.Depth = drop + below
	at.Draw = func(p *ui.Painter, r ui.Rect) {
		draw(p, r.X, r.Y+at.Height+drop-above, ink)
	}
	return at
}
