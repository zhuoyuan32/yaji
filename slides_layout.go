package main

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A slide may lay itself out in HTML, as the original's PPT guide shows with a
// flex row of two columns, and it may paint its own background with a gradient
// or a page. This file reads those three: the column layout, the gradient, and
// the address of the page.

// slideFlex is a block that is an HTML flex container: one entry per child,
// the gap between them, and what each child weighs.
type slideFlex struct {
	columns []string
	gap     float32
	weights []float32
}

// slideFlexOf reads a block that is an HTML flex container, as the PPT guide's
// 双栏布局 is — `<div style="display: flex; gap: 2rem;">` around a column per
// child. Reveal draws the columns beside each other, which an editor of one
// Markdown column cannot; the deck lays them out itself.
func slideFlexOf(text string) (slideFlex, bool) {
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "<div") || !strings.Contains(lower, "flex") {
		return slideFlex{}, false
	}
	tags := htmlTagsOf(text)
	root := -1
	for i, tag := range tags {
		if tag.closing || tag.name != "div" {
			continue
		}
		if hasFlex(tag.attrs) {
			root = i
			break
		}
	}
	if root < 0 {
		return slideFlex{}, false
	}
	flex := slideFlex{gap: 32}
	if gap, ok := cssLength(styleOf(tags[root].attrs)["gap"]); ok {
		flex.gap = gap
	}
	// Children of the root: their text is a column of their own.
	depth := 1
	start := -1
	var weight float32
	for _, tag := range tags[root+1:] {
		if tag.name != "div" {
			continue
		}
		switch {
		case !tag.closing && depth == 1:
			depth = 2
			start = tag.end
			weight = 0
			if w, ok := cssNumber(styleOf(tag.attrs)["flex"]); ok {
				weight = w
			}
		case !tag.closing:
			depth++
		case depth == 2:
			depth = 1
			if start >= 0 && start <= tag.start {
				column := strings.TrimSpace(text[start:tag.start])
				if strings.TrimSpace(stripHTMLTags(column)) != "" || strings.Contains(column, "![") {
					flex.columns = append(flex.columns, column)
					if weight <= 0 {
						weight = 1
					}
					flex.weights = append(flex.weights, weight)
				}
			}
			start = -1
		default:
			depth--
		}
	}
	if len(flex.columns) < 2 {
		return slideFlex{}, false
	}
	return flex, true
}

// htmlTagOf is one tag of a block: what it is, where it starts and ends, and its
// attributes as written.
type htmlTagOf struct {
	name    string
	closing bool
	start   int
	end     int
	attrs   string
}

// htmlTagsOf finds the `<div …>` and `</div>` tags of a block, in order.
func htmlTagsOf(text string) []htmlTagOf {
	var tags []htmlTagOf
	for at := 0; at < len(text); {
		lt := strings.IndexByte(text[at:], '<')
		if lt < 0 {
			break
		}
		lt += at
		gt := strings.IndexByte(text[lt:], '>')
		if gt < 0 {
			break
		}
		gt += lt
		inside := strings.TrimSpace(text[lt+1 : gt])
		closing := strings.HasPrefix(inside, "/")
		inside = strings.TrimPrefix(inside, "/")
		name := inside
		if sp := strings.IndexAny(name, " \t\r\n"); sp >= 0 {
			name = name[:sp]
		}
		// Only a div is a column: another tag is stepped over.
		if strings.EqualFold(name, "div") {
			tags = append(tags, htmlTagOf{name: "div", closing: closing, start: lt, end: gt + 1, attrs: inside[len(name):]})
		}
		at = gt + 1
	}
	return tags
}

// hasFlex reports whether a tag's style makes it a flex container.
func hasFlex(attrs string) bool {
	style := styleOf(attrs)
	display := strings.ToLower(strings.Join(strings.Fields(style["display"]), ""))
	return display == "flex" || display == "inline-flex"
}

// styleOf reads a tag's style attribute into its declarations.
func styleOf(attrs string) map[string]string {
	decls := map[string]string{}
	at := strings.Index(strings.ToLower(attrs), `style=`)
	if at < 0 {
		return decls
	}
	rest := strings.TrimSpace(attrs[at+len("style="):])
	if rest == "" {
		return decls
	}
	var value string
	if rest[0] == '"' || rest[0] == '\'' {
		quote := rest[0]
		if end := strings.IndexByte(rest[1:], quote); end >= 0 {
			value = rest[1 : 1+end]
		}
	} else if end := strings.IndexAny(rest, " \t\r\n"); end >= 0 {
		value = rest[:end]
	} else {
		value = rest
	}
	for _, part := range strings.Split(value, ";") {
		key, val, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		decls[strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(val)
	}
	return decls
}

// cssLength reads a CSS length as DIPs: a bare number and px are DIPs, rem and em
// are 16 of them, and a percentage has no length of its own.
func cssLength(value string) (float32, bool) {
	text := strings.ToLower(strings.TrimSpace(value))
	if text == "" || strings.HasSuffix(text, "%") {
		return 0, false
	}
	scale := float32(1)
	for _, unit := range []struct {
		suffix string
		scale  float32
	}{{"rem", 16}, {"em", 16}, {"px", 1}, {"pt", 4.0 / 3}} {
		if strings.HasSuffix(text, unit.suffix) {
			scale = unit.scale
			text = strings.TrimSuffix(text, unit.suffix)
			break
		}
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return 0, false
	}
	return float32(n) * scale, true
}

// cssNumber reads a bare number, as `flex: 1` gives.
func cssNumber(value string) (float32, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return 0, false
	}
	if fields := strings.Fields(text); len(fields) > 1 {
		// `flex: 1 1 0` names grow, shrink and basis.
		return cssNumber(fields[0])
	}
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return float32(n), true
}

// stripHTMLTags takes the tags out of a block, keeping its text: what a column
// reads when it is measured.
func stripHTMLTags(text string) string {
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '<' {
			b.WriteByte(text[i])
			continue
		}
		if end := strings.IndexByte(text[i:], '>'); end >= 0 {
			i += end
			continue
		}
		b.WriteByte(text[i])
	}
	return b.String()
}

// slideGradient reads the gradient a slide's `.slide:` directive names, as
// `data-background-gradient="linear-gradient(180deg, #F8CB9E, #FFF2DF)"`.
func slideGradient(slide string) (string, bool) {
	value := strings.TrimSpace(slideAttrs(slide)["data-background-gradient"])
	if value == "" {
		return "", false
	}
	return value, true
}

// gradientOf reads a CSS linear-gradient into the angle it runs at and the
// colours it runs through, in the order it names them.
func gradientOf(spec string) (angle float32, stops []color.RGBA, ok bool) {
	text := strings.TrimSpace(spec)
	lower := strings.ToLower(text)
	if !strings.HasPrefix(lower, "linear-gradient(") || !strings.HasSuffix(text, ")") {
		return 0, nil, false
	}
	body := text[len("linear-gradient(") : len(text)-1]
	parts := splitOutsideParens(body)
	if len(parts) < 2 {
		return 0, nil, false
	}
	angle = 180
	if a, isAngle := gradientAngle(parts[0]); isAngle {
		angle = a
		parts = parts[1:]
	}
	for _, part := range parts {
		c, isColour := gradientStop(part)
		if !isColour {
			continue
		}
		stops = append(stops, c)
	}
	if len(stops) < 2 {
		return 0, nil, false
	}
	return angle, stops, true
}

// gradientAngle reads the direction a gradient starts with: `180deg` (the
// default, top to bottom), `to bottom`, and the other turns and words.
func gradientAngle(part string) (float32, bool) {
	word := strings.ToLower(strings.TrimSpace(part))
	if value, found := strings.CutPrefix(word, "to "); found {
		switch strings.TrimSpace(value) {
		case "top":
			return 0, true
		case "right":
			return 90, true
		case "bottom":
			return 180, true
		case "left":
			return 270, true
		}
		return 0, false
	}
	if strings.HasSuffix(word, "deg") {
		if n, err := strconv.ParseFloat(strings.TrimSuffix(word, "deg"), 64); err == nil {
			return float32(n), true
		}
	}
	return 0, false
}

// gradientStop reads one colour of a gradient: a hex colour, and the rgb() and
// rgba() forms. A stop that also names a position keeps its colour.
func gradientStop(part string) (color.RGBA, bool) {
	text := strings.TrimSpace(part)
	if fields := strings.Fields(text); len(fields) > 1 {
		text = fields[0]
	}
	if strings.HasPrefix(text, "#") {
		hex := strings.TrimPrefix(text, "#")
		switch len(hex) {
		case 3, 4:
			full := make([]byte, 0, len(hex)*2)
			for i := 0; i < len(hex); i++ {
				full = append(full, hex[i], hex[i])
			}
			hex = string(full)
		case 6:
			hex += "ff"
		case 8:
		default:
			return color.RGBA{}, false
		}
		var channels [4]uint8
		for i := 0; i < 4; i++ {
			n, err := strconv.ParseUint(hex[i*2:i*2+2], 16, 8)
			if err != nil {
				return color.RGBA{}, false
			}
			channels[i] = uint8(n)
		}
		return color.RGBA{R: channels[0], G: channels[1], B: channels[2], A: channels[3]}, true
	}
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "rgb") {
		if open := strings.IndexByte(text, '('); open >= 0 {
			if close := strings.LastIndexByte(text, ')'); close > open {
				return rgbChannels(text[open+1 : close])
			}
		}
	}
	return gradientStopNamed(lower)
}

// rgbChannels reads the inside of an rgb() or rgba() colour: three channels of
// 0 to 255, and an alpha that may be a fraction of one.
func rgbChannels(body string) (color.RGBA, bool) {
	fields := strings.FieldsFunc(body, func(r rune) bool { return r == ',' || r == ' ' || r == '/' || r == '\t' })
	if len(fields) < 3 {
		return color.RGBA{}, false
	}
	channels := [3]uint8{}
	for i := 0; i < 3; i++ {
		n, err := strconv.ParseFloat(strings.TrimSuffix(fields[i], "%"), 64)
		if err != nil {
			return color.RGBA{}, false
		}
		if strings.HasSuffix(fields[i], "%") {
			n = n * 255 / 100
		}
		channels[i] = uint8(math.Max(0, math.Min(255, math.Round(n))))
	}
	alpha := uint8(255)
	if len(fields) > 3 {
		a, err := strconv.ParseFloat(strings.TrimSuffix(fields[3], "%"), 64)
		if err == nil {
			if a <= 1 && !strings.HasSuffix(fields[3], "%") {
				a *= 255
			}
			alpha = uint8(math.Max(0, math.Min(255, math.Round(a))))
		}
	}
	return color.RGBA{R: channels[0], G: channels[1], B: channels[2], A: alpha}, true
}

// gradientStopNamed reads the colour names a gradient may use, plain as CSS
// allows: the handful a slide is likely to name.
func gradientStopNamed(word string) (color.RGBA, bool) {
	named := map[string]color.RGBA{
		"white":       {255, 255, 255, 255},
		"black":       {0, 0, 0, 255},
		"red":         {255, 0, 0, 255},
		"green":       {0, 128, 0, 255},
		"blue":        {0, 0, 255, 255},
		"orange":      {255, 165, 0, 255},
		"pink":        {255, 192, 203, 255},
		"gray":        {128, 128, 128, 255},
		"grey":        {128, 128, 128, 255},
		"lightgray":   {211, 211, 211, 255},
		"lightgrey":   {211, 211, 211, 255},
		"transparent": {0, 0, 0, 0},
	}
	c, ok := named[word]
	return c, ok
}

// splitOutsideParens cuts a gradient's arguments at the commas that are not
// inside a colour function.
func splitOutsideParens(text string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(text[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(text[start:]))
	return parts
}

// gradientBitmap draws a linear gradient into a small picture the slide paints
// behind its blocks: one pixel along the gradient's run, 256 across it, which
// the painter then stretches over the slide.
func gradientBitmap(spec string) (*ui.Bitmap, bool) {
	angle, stops, ok := gradientOf(spec)
	if !ok {
		return nil, false
	}
	const steps = 256
	vertical := !(angle > 45 && angle < 135) && !(angle > 225 && angle < 315)
	horizontal := !vertical
	reverse := angle > 180
	width, height := 1, steps
	if horizontal {
		width, height = steps, 1
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps-1)
		if reverse {
			t = 1 - t
		}
		c := gradientAt(stops, t)
		if horizontal {
			img.Set(i, 0, c)
			continue
		}
		img.Set(0, i, c)
	}
	return ui.NewBitmap(img), true
}

// gradientAt mixes the stops at t, from 0 at the first to 1 at the last.
func gradientAt(stops []color.RGBA, t float64) color.RGBA {
	if len(stops) == 1 {
		return stops[0]
	}
	scaled := t * float64(len(stops)-1)
	index := int(math.Floor(scaled))
	if index >= len(stops)-1 {
		return stops[len(stops)-1]
	}
	part := scaled - float64(index)
	from, to := stops[index], stops[index+1]
	mix := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a) + (float64(b)-float64(a))*part))
	}
	return color.RGBA{R: mix(from.R, to.R), G: mix(from.G, to.G), B: mix(from.B, to.B), A: mix(from.A, to.A)}
}

// gradientInkIsDark reports whether a slide with this gradient needs the deck's
// light ink: the colour halfway along it decides, as a solid background's own
// colour does.
func gradientInkIsDark(spec string) (bool, bool) {
	_, stops, ok := gradientOf(spec)
	if !ok {
		return false, false
	}
	middle := gradientAt(stops, 0.5)
	return darkSlide(s.RGBA(middle.R, middle.G, middle.B, 1)), true
}
