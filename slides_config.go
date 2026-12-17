package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
)

// deckConfig is what a note asks of its deck in the comment at its head, as the
// original's ppt.html reads it: `<!-- transition: none, transitionSpeed: fast,
// controls: false -->`, one `key: value` a line, nested keys with dots.
//
// Reveal's defaults, from the reveal.css the original ships: slide transitions
// take 0.8 seconds (fast 0.4, slow 1.2) and a slide travels 150% of its width.
type deckConfig struct {
	// Transition is slide (the default), fade, zoom, or none.
	Transition string
	// Speed is how long a transition takes.
	Speed time.Duration
	// Progress and Controls are Reveal's own switches: a note may hide the
	// bar or the arrows.
	Progress bool
	Controls bool
	// SlideNumber is how the deck numbers its slides (Reveal's own): "" for
	// none, "c/t" as 3/12, "h/v" as the column and row of a vertical stack.
	SlideNumber string
	// LineNumbers shows the line numbers of a code block, as Reveal's
	// highlight plugin does when `highlight.lineNumbers` is on.
	LineNumbers bool
	// BackgroundTransition is how a slide's new background arrives: none
	// shows it at once, otherwise it fades in over the transition's time.
	BackgroundTransition string
}

// defaultDeckConfig is the deck as the original's Reveal runs with it. Its
// ppt.html names these itself: slide transitions of 0.8 seconds, the progress
// bar and the controls shown, backgrounds that change at once
// (backgroundTransition: 'none'), line numbers in code (highlight.lineNumbers:
// true) and no slide number (slideNumber: false).
func defaultDeckConfig() deckConfig {
	return deckConfig{
		Transition:           "slide",
		Speed:                800 * time.Millisecond,
		Progress:             true,
		Controls:             true,
		BackgroundTransition: "none",
		LineNumbers:          true,
	}
}

// slideTransitionSpeeds is Reveal's transitionSpeed: default, fast, slow.
var slideTransitionSpeeds = map[string]time.Duration{
	"default": 800 * time.Millisecond,
	"fast":    400 * time.Millisecond,
	"slow":    1200 * time.Millisecond,
}

// deckTransitions are the transitions Reveal names, which a note may ask for
// and a single slide may override.
var deckTransitions = map[string]bool{
	"slide": true, "fade": true, "zoom": true, "convex": true, "concave": true, "cube": true, "page": true, "none": true,
}

// deckOptions reads the head comment of a note as Reveal reads the
// configuration it is handed: one `key: value` a line, a nested key written with
// dots (`highlight.lineNumbers`), and each value typed as JavaScript reads it —
// `true` and `false` as switches, a number, `null`, a list in brackets, and
// anything else a string.
func deckOptions(body string) map[string]any {
	opts := map[string]any{}
	head := headComment(body)
	if head == "" {
		return opts
	}
	for _, line := range strings.Split(head, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, ":") {
			continue
		}
		key, value, _ := strings.Cut(line, ":")
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		opts[strings.ToLower(key)] = deckValueOf(value)
	}
	return opts
}

// deckValueOf types one value of the head comment.
func deckValueOf(text string) any {
	value := strings.TrimSpace(text)
	switch strings.ToLower(value) {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	}
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		inner := strings.TrimSpace(value[1 : len(value)-1])
		items := []any{}
		if inner != "" {
			for _, part := range strings.Split(inner, ",") {
				items = append(items, deckValueOf(part))
			}
		}
		return items
	}
	if n, err := strconv.ParseFloat(value, 64); err == nil {
		return n
	}
	return strings.Trim(value, `"'`)
}

// deckString is a value read as a word: a string as written, a switch or a
// number as its text, and nothing for null and for a list.
func deckString(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case bool:
		if value {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	return ""
}

// deckBool is a value read as a switch: Reveal's `true` and `false`, and the
// words for them a note may write instead.
func deckBool(v any, def bool) bool {
	switch value := v.(type) {
	case bool:
		return value
	case string:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "yes", "on":
			return true
		case "false", "no", "off":
			return false
		}
	case float64:
		return value != 0
	}
	return def
}

// deckConfigOf reads the head comment of a note: the block that opens the body
// with `<!--` and closes with `-->`.
func deckConfigOf(body string) deckConfig {
	cfg := defaultDeckConfig()
	opts := deckOptions(body)
	if len(opts) == 0 {
		return cfg
	}
	if word := strings.ToLower(strings.TrimSpace(deckString(opts["transition"]))); deckTransitions[word] {
		cfg.Transition = word
	}
	if speed, ok := slideTransitionSpeeds[strings.ToLower(strings.TrimSpace(deckString(opts["transitionspeed"])))]; ok {
		cfg.Speed = speed
	}
	cfg.Progress = deckBool(opts["progress"], cfg.Progress)
	cfg.Controls = deckBool(opts["controls"], cfg.Controls)
	cfg.LineNumbers = deckBool(opts["highlight.linenumbers"], cfg.LineNumbers)
	cfg.SlideNumber = slideNumberSetting(opts["slidenumber"])
	if word := strings.ToLower(strings.TrimSpace(deckString(opts["backgroundtransition"]))); word != "" {
		cfg.BackgroundTransition = word
	}
	return cfg
}

// slideNumberSetting reads Reveal's slideNumber: a switch shows the count as
// `3/12`, and a format string names how it reads — `c/t` for the current slide
// of the whole deck, `h/v` for its column and row.
func slideNumberSetting(v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case bool:
		if value {
			return "c/t"
		}
		return ""
	}
	word := strings.ToLower(strings.TrimSpace(deckString(v)))
	switch word {
	case "", "false", "none", "off":
		return ""
	case "true", "on":
		return "c/t"
	case "c/t", "h/v":
		return word
	}
	return ""
}

// headComment is the comment a note body starts with, or "" where it starts
// with something else. Front matter is not a comment: splitFrontmatter takes it
// off before this reads.
func headComment(body string) string {
	trimmed := strings.TrimLeft(body, " \t\r\n")
	if !strings.HasPrefix(trimmed, "<!--") {
		return ""
	}
	end := strings.Index(trimmed[4:], "-->")
	if end < 0 {
		return ""
	}
	return trimmed[4 : 4+end]
}

// glideKind is the transition this deck draws: Reveal's slide, fade, zoom or
// none, which the deck's config chooses.
func (c deckConfig) glideKind() string {
	if c.Transition == "" {
		return "slide"
	}
	return c.Transition
}

// backgroundMotion is how long a slide's new background takes to arrive, as
// Reveal's backgroundTransition asks.
func (c deckConfig) backgroundMotion() time.Duration {
	if strings.EqualFold(c.BackgroundTransition, "none") {
		return 0
	}
	return c.Speed
}

// slideAttribute is one `name="value"` of a `.slide:` or `.element:` directive.
// The value may hold spaces — a gradient, a size, a list of transitions — so the
// directive is read by its quotes rather than by splitting at the spaces.
var slideAttribute = regexp.MustCompile(`([A-Za-z0-9_.-]+)\s*=\s*"([^"]*)"`)

// bareAttribute is a directive's word without a value, as data-auto-animate is:
// it says itself.
var bareAttribute = regexp.MustCompile(`(?:^|\s)(data-[A-Za-z0-9_.-]+)(?:\s|$)`)

// slideAttrs reads the attributes of a slide's own `<!-- .slide: … -->`
// directive, as Reveal's Markdown plugin applies them to that section.
func slideAttrs(slide string) map[string]string {
	attrs := map[string]string{}
	for _, line := range strings.Split(slide, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "<!--") || !strings.Contains(trimmed, ".slide:") {
			continue
		}
		body := trimmed
		if at := strings.Index(body, ".slide:"); at >= 0 {
			body = body[at+len(".slide:"):]
		}
		body = strings.TrimSuffix(strings.TrimSpace(body), "-->")
		for _, m := range slideAttribute.FindAllStringSubmatch(body, -1) {
			attrs[strings.ToLower(m[1])] = m[2]
		}
		rest := slideAttribute.ReplaceAllString(body, " ")
		for _, m := range bareAttribute.FindAllStringSubmatch(rest, -1) {
			if _, named := attrs[strings.ToLower(m[1])]; named {
				continue
			}
			attrs[strings.ToLower(m[1])] = ""
		}
	}
	return attrs
}

// deckConfigFor is the deck's config with a slide's own overrides applied:
// Reveal lets a section name its `data-transition` and
// `data-transition-speed`, and that section's own transition is the one it
// arrives with.
func deckConfigFor(slide string, base deckConfig) deckConfig {
	attrs := slideAttrs(slide)
	if kind, ok := attrs["data-transition"]; ok {
		if word := strings.ToLower(strings.TrimSpace(kind)); deckTransitions[word] {
			base.Transition = word
		}
	}
	if speed, ok := attrs["data-transition-speed"]; ok {
		if d, known := slideTransitionSpeeds[strings.ToLower(speed)]; known {
			base.Speed = d
		}
	}
	return base
}

// glideFrom is where the incoming slide starts, as Reveal's stylesheet puts the
// future slide of each transition: a slide travels 150% of its width, convex
// and concave turn it 90 degrees about its own edge as well.
func glideFrom(kind string, direction int) s.Transform {
	dir := float32(direction)
	switch kind {
	case "none":
		return s.Transform{}
	case "fade":
		return s.Transform{}
	case "zoom":
		return s.Transform{Scale: 0.7}
	case "convex":
		return s.Transform{XPercent: dir * 150, RotateY: dir * 90, Perspective: 1400}
	case "concave":
		return s.Transform{XPercent: dir * 150, RotateY: -dir * 90, Perspective: 1400}
	}
	// slide, and the ones this deck draws as a slide.
	return s.Transform{XPercent: dir * 150}
}
