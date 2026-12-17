package main

import (
	"regexp"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
)

// Reveal shows a slide's blocks one at a time where the note marks them as
// fragments: a `<!-- .element: class="fragment" -->` after a block, or an
// inline `<p class="fragment …">` as the original's PPT guide writes them. The
// deck here reads the same two forms and, as Reveal's deck does, keeps a step
// per slide: the arrows first walk the fragments, then the slides.
//
// The effects are Reveal's own, read off the reveal.css the original ships:
// everything but grow, shrink, strike, fade-out, semi-fade-out and the
// highlights starts hidden and comes in over 0.2 seconds.

// fragmentKind is what a block does when its step comes.
type fragmentKind int

const (
	// fragNone is a block that is always there.
	fragNone fragmentKind = iota
	// fragIn fades in; the four fades slide a little as they come.
	fragIn
	fragUp
	fragDown
	fragRight
	fragLeft
	// fragZoomIn comes in from a tenth of its size.
	fragZoomIn
	// fragGrow and fragShrink are there from the start and change size when
	// their step comes.
	fragGrow
	fragShrink
	// fragOut goes when its step comes, and fragSemiOut fades to half.
	fragOut
	fragSemiOut
	// fragStrike draws a line through itself on its step.
	fragStrike
	// fragInThenOut and fragCurrent are on the slide only at their own step,
	// and fragInThenSemiOut stays on at half afterwards.
	fragInThenOut
	fragInThenSemiOut
	fragCurrent
	// fragRed, fragGreen and fragBlue colour the block from their step on;
	// the fragCur forms only while their own step is the current one.
	fragRed
	fragGreen
	fragBlue
	fragCurRed
	fragCurGreen
	fragCurBlue
)

// slideBlock is one block of a slide: its Markdown, what it does when its step
// comes, and where it sits in the order.
type slideBlock struct {
	text string
	kind fragmentKind
	// order is the step this block starts at, 0 where it never steps.
	order int
	// groups are the line groups of a fenced code block that asks to be
	// walked through, as Reveal's ```swift [1|2-4]``` does: one group a step.
	groups [][]int
}

// span is how many steps the block takes: one for a fragment, one a group for a
// fence that walks through its lines, none for a block that never changes.
func (b slideBlock) span() int {
	if len(b.groups) > 0 {
		return len(b.groups)
	}
	if b.kind != fragNone {
		return 1
	}
	return 0
}

// fragmentDirective is Reveal's `.element` comment, which follows the block it
// applies to.
var fragmentDirective = regexp.MustCompile(`<!--\s*\.element:\s*([^>]*?)-->`)

// classAttr is the class of a directive or of an inline `<p>`.
var classAttr = regexp.MustCompile(`class\s*=\s*"([^"]*)"`)

// indexAttr is Reveal's data-fragment-index.
var indexAttr = regexp.MustCompile(`data-fragment-index\s*=\s*"(\d+)"`)

// paragraphFragment matches an inline `<p class="fragment …">…</p>`, which the
// original's guide uses beside the comment form.
var paragraphFragment = regexp.MustCompile(`(?is)<p\s+class\s*=\s*"([^"]*)"\s*>(.*?)</p>`)

// slideBlocks cuts a slide into the blocks Reveal would step through. A blank
// line or a fragment directive ends a block, so each item of a list marked with
// its own directive is a step of its own, as Reveal's Markdown plugin makes
// them.
func slideBlocks(slide string) []slideBlock {
	var blocks []slideBlock
	var current []string
	inFence := false
	// An HTML container is one block: its blank lines are inside it, as the
	// guide's flex row of two columns has them, and a deck that cut it at a
	// blank line could not lay its columns out.
	htmlDepth := 0
	flush := func() {
		text := strings.Trim(strings.Join(current, "\n"), "\n")
		current = nil
		if strings.TrimSpace(text) == "" {
			return
		}
		blocks = append(blocks, slideBlock{text: text})
	}
	for _, line := range strings.Split(slide, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") && htmlDepth == 0 {
			// A fence keeps its blank lines: they belong to the code, not to
			// the slide's blocks.
			inFence = !inFence
			current = append(current, line)
			continue
		}
		if inFence {
			current = append(current, line)
			continue
		}
		// An open or a closed div moves the count; the line belongs to the
		// container either way.
		if depth := divDepthOf(trimmed); depth != 0 || htmlDepth > 0 {
			htmlDepth = max(0, htmlDepth+depth)
			current = append(current, line)
			continue
		}
		directive, rest, found := splitFragmentDirective(trimmed)
		switch {
		case found && rest == "":
			// A line that is only a directive says what the block before it
			// does: it is not text, and it starts no block.
			if n := len(blocks); n > 0 {
				blocks[n-1].kind = fragmentOf(directive.classes, blocks[n-1].kind)
				if directive.order > 0 {
					blocks[n-1].order = directive.order
				}
			}
		case trimmed == "":
			flush()
		case paragraphFragment.MatchString(trimmed):
			// An inline `<p class="fragment …">` is a block of its own.
			m := paragraphFragment.FindStringSubmatch(trimmed)
			if !strings.Contains(m[1], "fragment") {
				current = append(current, line)
				continue
			}
			flush()
			blocks = append(blocks, slideBlock{text: strings.TrimSpace(m[2]), kind: fragmentOf(splitClasses(m[1]), fragIn)})
		case found:
			// A line that carries its directive, a list item usually, ends its
			// own block, so every marked item is a step.
			flush()
			blocks = append(blocks, slideBlock{text: rest, kind: fragmentOf(directive.classes, fragNone)})
			if directive.order > 0 {
				blocks[len(blocks)-1].order = directive.order
			}
		default:
			current = append(current, line)
		}
	}
	flush()
	for i := range blocks {
		blocks[i].groups = codeLineGroups(blocks[i].text)
	}
	numberFragments(blocks)
	return blocks
}

// divDepthOf counts the div tags a line opens and closes: how far an HTML
// container has moved in it. A line outside any div answers 0, and one that
// opens and closes its own div answers 0 too — the block it makes is done.
func divDepthOf(line string) int {
	depth := 0
	lower := strings.ToLower(line)
	for at := 0; at < len(lower); {
		open := strings.Index(lower[at:], "<div")
		close := strings.Index(lower[at:], "</div")
		switch {
		case open < 0 && close < 0:
			return depth
		case close < 0 || (open >= 0 && open < close):
			depth++
			at += open + len("<div")
		default:
			depth--
			at += close + len("</div")
		}
	}
	return depth
}

// codeLineGroups is the line groups of a block that is nothing but one fenced
// code block, where the fence names them; nil otherwise.
func codeLineGroups(text string) [][]int {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "```") {
		return nil
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) < 2 || !strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "```") {
		return nil
	}
	return revealLineGroups(lines[0])
}

// fragmentInfo is a directive: its classes and its place in the order.
type fragmentInfo struct {
	classes []string
	order   int
}

// splitFragmentDirective takes an `.element` comment out of a line, returning
// what it says, what is left of the line, and whether there was one.
func splitFragmentDirective(line string) (fragmentInfo, string, bool) {
	var info fragmentInfo
	if !strings.Contains(line, ".element") {
		return info, line, false
	}
	loc := fragmentDirective.FindStringSubmatchIndex(line)
	if loc == nil {
		return info, line, false
	}
	body := line[loc[2]:loc[3]]
	if m := classAttr.FindStringSubmatch(body); m != nil {
		info.classes = splitClasses(m[1])
	}
	if m := indexAttr.FindStringSubmatch(body); m != nil {
		info.order = atoiOr(m[1], 0)
	}
	rest := strings.TrimSpace(line[:loc[0]] + line[loc[1]:])
	return info, rest, true
}

func splitClasses(s string) []string {
	return strings.Fields(s)
}

// atoiOr is the number in s, or def where s is not one.
func atoiOr(s string, def int) int {
	n := 0
	if s == "" {
		return def
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return def
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// fragmentClasses maps the classes of Reveal's fragments to what they do, in
// the order the stylesheet lists them.
var fragmentClasses = []struct {
	class string
	kind  fragmentKind
}{
	{"fade-up", fragUp},
	{"fade-down", fragDown},
	{"fade-right", fragRight},
	{"fade-left", fragLeft},
	{"zoom-in", fragZoomIn},
	{"grow", fragGrow},
	{"shrink", fragShrink},
	{"fade-out", fragOut},
	{"semi-fade-out", fragSemiOut},
	{"strike", fragStrike},
	{"current-visible", fragCurrent},
	{"fade-in-then-out", fragInThenOut},
	{"fade-in-then-semi-out", fragInThenSemiOut},
	{"highlight-current-red", fragCurRed},
	{"highlight-current-green", fragCurGreen},
	{"highlight-current-blue", fragCurBlue},
	{"highlight-red", fragRed},
	{"highlight-green", fragGreen},
	{"highlight-blue", fragBlue},
	{"fade-in", fragIn},
}

// fragmentOf names the fragment of a class list. The guide gives each element
// one effect; where a list names several, the last one Reveal would apply wins.
func fragmentOf(classes []string, fallback fragmentKind) fragmentKind {
	kind := fragmentKind(-1)
	for _, class := range classes {
		for _, known := range fragmentClasses {
			if class == known.class {
				kind = known.kind
			}
		}
	}
	if kind >= 0 {
		return kind
	}
	for _, class := range classes {
		if class == "fragment" {
			if fallback == fragNone {
				return fragIn
			}
			return fallback
		}
	}
	return fallback
}

// numberFragments puts the fragments in the order their steps come: Reveal's
// data-fragment-index first where it is set, then the order they are written.
func numberFragments(blocks []slideBlock) {
	type placed struct{ at, order int }
	var marked []placed
	for i, b := range blocks {
		if b.span() > 0 {
			marked = append(marked, placed{at: i, order: b.order})
		}
	}
	sort.SliceStable(marked, func(i, j int) bool {
		oi, oj := marked[i].order, marked[j].order
		switch {
		case oi > 0 && oj > 0:
			return oi < oj
		case oi > 0 || oj > 0:
			return oi > 0
		}
		return false
	})
	step := 1
	for _, p := range marked {
		blocks[p.at].order = step
		step += blocks[p.at].span()
	}
}

// slideSteps is how many steps a slide has to walk: its fragments.
func slideSteps(blocks []slideBlock) int {
	steps := 0
	for _, b := range blocks {
		if span := b.span(); span > 0 && b.order+span-1 > steps {
			steps = b.order + span - 1
		}
	}
	return steps
}

// codeGroupAt is which of a fenced block's line groups is lit at a step: 0
// before its first step, 1 for the first group, and so on.
func codeGroupAt(block slideBlock, step int) int {
	if len(block.groups) == 0 || block.order == 0 {
		return 0
	}
	group := step - block.order + 1
	if group < 0 {
		return 0
	}
	if group > len(block.groups) {
		return len(block.groups)
	}
	return group
}

// fragmentLook is how a block of a slide looks at one step.
type fragmentLook struct {
	// Shown is whether the block is drawn at all.
	Shown bool
	// From is where it comes from as it appears, nil where it does not move.
	From *s.Transform
	// To is where it settles, nil for its own place: grow and shrink end at
	// another size.
	To *s.Transform
	// Fade is the opacity it is drawn at: 1 where the look says nothing.
	Fade float32
	// Ink is the colour of its text, where HasInk says it has one of its own.
	Ink    s.Color
	HasInk bool
	// Strike draws a line through it.
	Strike bool
	// Size multiplies the size its text is drawn at: Reveal's grow and shrink
	// change an element's scale, and a block of text is the same thing.
	Size float32
}

// fragColours are Reveal's highlight colours, from its stylesheet, and the
// lighter ones a dark page needs to stay readable.
var (
	fragRedInk   = s.Hex("#FF2C2D")
	fragGreenInk = s.Hex("#17FF2E")
	fragBlueInk  = s.Hex("#1B91FF")

	fragRedOnDark   = s.Hex("#FF8A8C")
	fragGreenOnDark = s.Hex("#7BFF8B")
	fragBlueOnDark  = s.Hex("#79C0FF")
)

// highlightInk is Reveal's colour of a highlight on a page that dark: the
// stylesheet's own colours are made for a white page.
func highlightInk(kind fragmentKind, dark bool) s.Color {
	if dark {
		switch kind {
		case fragRed, fragCurRed:
			return fragRedOnDark
		case fragGreen, fragCurGreen:
			return fragGreenOnDark
		case fragBlue, fragCurBlue:
			return fragBlueOnDark
		}
		return s.Color{}
	}
	switch kind {
	case fragRed, fragCurRed:
		return fragRedInk
	case fragGreen, fragCurGreen:
		return fragGreenInk
	case fragBlue, fragCurBlue:
		return fragBlueInk
	}
	return s.Color{}
}

// lookOf is how a block looks at a step: what Reveal's stylesheet makes of its
// classes, given the step that has come.
func lookOf(block slideBlock, step int, dark bool) fragmentLook {
	look := fragmentLook{Shown: true, Fade: 1, Size: 1}
	come := block.order > 0 && step >= block.order
	current := block.order > 0 && step == block.order
	switch block.kind {
	case fragNone:
	case fragIn:
		if !come {
			return fragmentLook{Fade: 1}
		}
		look.From = &s.Transform{}
	case fragUp:
		if !come {
			return fragmentLook{Fade: 1}
		}
		look.From = &s.Transform{Y: 40}
	case fragDown:
		if !come {
			return fragmentLook{Fade: 1}
		}
		look.From = &s.Transform{Y: -40}
	case fragRight:
		if !come {
			return fragmentLook{Fade: 1}
		}
		look.From = &s.Transform{X: -40}
	case fragLeft:
		if !come {
			return fragmentLook{Fade: 1}
		}
		look.From = &s.Transform{X: 40}
	case fragZoomIn:
		if !come {
			return fragmentLook{Fade: 1}
		}
		look.From = &s.Transform{Scale: 0.1}
	case fragGrow:
		if come {
			look.Size = 1.3
		}
	case fragShrink:
		if come {
			look.Size = 0.7
		}
	case fragOut:
		if come {
			look.Fade = 0
		}
	case fragSemiOut:
		if come {
			look.Fade = 0.5
		}
	case fragStrike:
		look.Strike = come
	case fragInThenOut, fragCurrent:
		look.Shown = current
	case fragInThenSemiOut:
		look.Shown = come
		if !current && come {
			look.Fade = 0.5
		}
	case fragRed:
		if come {
			look.Ink, look.HasInk = highlightInk(block.kind, dark), true
		}
	case fragGreen:
		if come {
			look.Ink, look.HasInk = highlightInk(block.kind, dark), true
		}
	case fragBlue:
		if come {
			look.Ink, look.HasInk = highlightInk(block.kind, dark), true
		}
	case fragCurRed:
		if current {
			look.Ink, look.HasInk = highlightInk(block.kind, dark), true
		}
	case fragCurGreen:
		if current {
			look.Ink, look.HasInk = highlightInk(block.kind, dark), true
		}
	case fragCurBlue:
		if current {
			look.Ink, look.HasInk = highlightInk(block.kind, dark), true
		}
	}
	return look
}

// hiddenUntilOwnStep reports whether the block is absent before its step, which
// is what makes it appear with motion rather than only change.
func hiddenUntilOwnStep(kind fragmentKind) bool {
	switch kind {
	case fragIn, fragUp, fragDown, fragRight, fragLeft, fragZoomIn, fragInThenOut, fragInThenSemiOut, fragCurrent:
		return true
	}
	return false
}

// blockID is a block's stable name, its text: Reveal matches elements of two
// auto-animated slides by data-id, and by what they say where none is given.
func blockID(text string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(text); i++ {
		h ^= uint64(text[i])
		h *= 1099511628211
	}
	return h
}

// autoAnimate reports whether a slide asks Reveal to morph its matching
// elements from the slide before it.
func autoAnimate(slide string) bool {
	_, ok := slideAttrs(slide)["data-auto-animate"]
	return ok
}

// autoScale is how a block of an auto-animated slide comes in: at the size it
// had on the slide before, where the two slides share the block, and at its
// own size otherwise.
func autoScale(previous map[uint64]float32, text string, size float32) (float32, bool) {
	if previous == nil || size <= 0 {
		return 1, false
	}
	was, ok := previous[blockID(text)]
	if !ok || was <= 0 || was == size {
		return 1, false
	}
	return was / size, true
}

// slideStack predicts where each block of a slide starts, from the heights the
// blocks were measured at the last time they were drawn: a column puts them one
// under another, a gap apart. ok is false while any block's height is still
// unknown — a block that has never been drawn cannot be placed by arithmetic,
// and guessing would slide it in from the wrong place.
func slideStack(blocks []slideBlock, heights map[uint64]float32, top, gap float32) (map[uint64]float32, bool) {
	tops := make(map[uint64]float32, len(blocks))
	y, ok := top, true
	for _, block := range blocks {
		id := blockID(block.text)
		tops[id] = y
		h, known := heights[id]
		if !known {
			// A block of a fence's own steps keeps one height; anything else
			// unknown stops the prediction here.
			ok = false
			continue
		}
		y += h + gap
	}
	return tops, ok
}

// autoShift is how far each block has to move to start where it stood on the
// slide before: Reveal's auto-animate puts the element at its old place and lets
// it settle at the new one. A block the slide before did not draw, or one the
// prediction could not place, gets no shift.
func autoShift(prev map[uint64]slideRect, tops map[uint64]float32) map[uint64]float32 {
	shift := map[uint64]float32{}
	for id, y := range tops {
		p, ok := prev[id]
		if !ok {
			continue
		}
		shift[id] = p.Y - y
	}
	return shift
}
