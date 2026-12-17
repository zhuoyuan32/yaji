package main

import (
	"strings"
	"testing"
)

// The head comment is Reveal's configuration, read as JavaScript reads it: a
// switch is a switch, a number a number, a null nothing, a list of items, and a
// nested key written with dots. The PPT guide writes exactly these.
func TestTheDeckReadsARevealsConfiguration(t *testing.T) {
	body := "<!--\n" +
		"transition: none\n" +
		"backgroundTransition: none\n" +
		"transitionSpeed: fast\n" +
		"controls: false\n" +
		"progress: false\n" +
		"slideNumber: c/t\n" +
		"highlight.lineNumbers: true\n" +
		"autoSlide: 5000\n" +
		"loop: null\n" +
		"fragments: [highlight-red, grow]\n" +
		"-->\n\n# 第一张\n"
	cfg := deckConfigOf(body)
	if cfg.Transition != "none" {
		t.Fatalf("transition = %q, want none", cfg.Transition)
	}
	if cfg.BackgroundTransition != "none" {
		t.Fatalf("backgroundTransition = %q, want none", cfg.BackgroundTransition)
	}
	if cfg.Speed != 400*1000*1000 {
		t.Fatalf("transitionSpeed fast came out as %v", cfg.Speed)
	}
	if cfg.Controls || cfg.Progress {
		t.Fatalf("controls = %v, progress = %v, want both false", cfg.Controls, cfg.Progress)
	}
	if cfg.SlideNumber != "c/t" {
		t.Fatalf("slideNumber = %q, want c/t", cfg.SlideNumber)
	}
	if !cfg.LineNumbers {
		t.Fatal("highlight.lineNumbers did not reach the deck")
	}
	opts := deckOptions(body)
	if got, ok := opts["autoslide"].(float64); !ok || got != 5000 {
		t.Fatalf("autoSlide = %#v, want the number 5000", opts["autoslide"])
	}
	if got, present := opts["loop"]; !present || got != nil {
		t.Fatalf("loop = %#v, want null", got)
	}
	if list, ok := opts["fragments"].([]any); !ok || len(list) != 2 || list[1] != "grow" {
		t.Fatalf("fragments = %#v, want two items", opts["fragments"])
	}
	// A deck that asks for nothing keeps Reveal's own settings.
	plain := defaultDeckConfig()
	if got := deckConfigOf("# 没有配置\n"); got != plain {
		t.Fatalf("a note without a head comment read as %#v, want %#v", got, plain)
	}
	// slideNumber's switch form is the count of the whole deck.
	if got := deckConfigOf("<!--\nslideNumber: true\n-->\n").SlideNumber; got != "c/t" {
		t.Fatalf("slideNumber true = %q, want c/t", got)
	}
	if got := deckConfigOf("<!--\nslideNumber: false\n-->\n").SlideNumber; got != "" {
		t.Fatalf("slideNumber false = %q, want none", got)
	}
}

// A `.slide:` directive's values hold spaces — a gradient, a size — so they are
// read by their quotes, and a bare word still says itself.
func TestASlideDirectiveKeepsItsValuesWhole(t *testing.T) {
	slide := "<!-- .slide: data-background-gradient=\"linear-gradient(180deg, #F8CB9E, #FFF2DF)\" data-auto-animate -->\n## 渐变\n"
	attrs := slideAttrs(slide)
	if got := attrs["data-background-gradient"]; got != "linear-gradient(180deg, #F8CB9E, #FFF2DF)" {
		t.Fatalf("gradient = %q", got)
	}
	if _, present := attrs["data-auto-animate"]; !present {
		t.Fatal("the bare data-auto-animate was not read")
	}
}

// The guide's 双栏布局 is an HTML flex row: its columns sit beside each other,
// and one Markdown column cannot show that — so the deck lays them out.
func TestAFlexRowBecomesColumns(t *testing.T) {
	slide := "### 双栏布局\n\n" +
		"<div style=\"display: flex; gap: 2rem;\">\n" +
		"<div style=\"flex: 1;\">\n\n**左栏**\n\n- 功能 1\n- 功能 2\n\n</div>\n" +
		"<div style=\"flex: 2;\">\n\n**右栏**\n\n- 优势 A\n\n</div>\n" +
		"</div>\n"
	blocks := slideBlocks(slide)
	var flex slideFlex
	found := false
	for _, block := range blocks {
		if layout, ok := slideFlexOf(block.text); ok {
			flex, found = layout, true
			break
		}
	}
	if !found {
		t.Fatalf("no flex row was read out of the %d blocks of the slide", len(blocks))
	}
	if len(flex.columns) != 2 {
		t.Fatalf("the row came out with %d columns: %q", len(flex.columns), flex.columns)
	}
	if !strings.Contains(flex.columns[0], "功能 1") || !strings.Contains(flex.columns[1], "优势 A") {
		t.Fatalf("the columns are %q", flex.columns)
	}
	if flex.gap != 32 {
		t.Fatalf("gap 2rem = %v, want 32", flex.gap)
	}
	if flex.weights[1] != 2 {
		t.Fatalf("weights = %v, want the second column twice the first", flex.weights)
	}
	// A block that is not a flex row is left to Markdown.
	if _, ok := slideFlexOf("**左栏**\n\n- 功能 1\n"); ok {
		t.Fatal("plain Markdown was read as a flex row")
	}
}

// A gradient background is drawn from the stops it names, the way CSS runs them.
func TestASlideCanPaintAGradient(t *testing.T) {
	angle, stops, ok := gradientOf("linear-gradient(180deg, #F8CB9E, #FFF2DF)")
	if !ok || angle != 180 || len(stops) != 2 {
		t.Fatalf("gradient read as angle %v, %d stops, ok %v", angle, len(stops), ok)
	}
	if stops[0].R != 0xF8 || stops[0].G != 0xCB || stops[0].B != 0x9E || stops[0].A != 0xFF {
		t.Fatalf("first stop = %#v", stops[0])
	}
	middle := gradientAt(stops, 0.5)
	if middle.R < 0xF8 || middle.R > 0xFF {
		t.Fatalf("the middle of the gradient is %#v", middle)
	}
	if _, _, ok := gradientOf("conic-gradient(red, blue)"); ok {
		t.Fatal("a conic gradient was read as a linear one")
	}
	if _, ok := gradientBitmap("linear-gradient(to right, #000000, #FFFFFF)"); !ok {
		t.Fatal("a gradient bitmap could not be made")
	}
	// A dark gradient takes the deck's light ink, a light one its dark ink.
	if dark, known := gradientInkIsDark("linear-gradient(180deg, #101010, #202020)"); !known || !dark {
		t.Fatalf("a dark gradient read as dark = %v, known = %v", dark, known)
	}
	if dark, known := gradientInkIsDark("linear-gradient(180deg, #F8CB9E, #FFF2DF)"); !known || dark {
		t.Fatalf("a light gradient read as dark = %v, known = %v", dark, known)
	}
}
