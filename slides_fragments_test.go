package main

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
)

// A list whose items each say what they do is a list of steps, in the order
// data-fragment-index gives them — the original's PPT guide writes them with
// the last item first, and Reveal shows them by index, not by line.
func TestSlideBlocksReadFragmentIndexes(t *testing.T) {
	slide := "观察这些项目按顺序出现：\n\n" +
		"- 项目 3：第一个出现 <!-- .element: class=\"fragment\" data-fragment-index=\"1\" -->\n" +
		"- 项目 2：第二个出现 <!-- .element: class=\"fragment\" data-fragment-index=\"2\" -->\n" +
		"- 项目 1：最后出现 <!-- .element: class=\"fragment\" data-fragment-index=\"3\" -->\n" +
		"\n非常适合分步骤讲解"
	blocks := slideBlocks(slide)
	if len(blocks) != 5 {
		t.Fatalf("blocks = %d, want 5: %+v", len(blocks), blocks)
	}
	if blocks[0].kind != fragNone {
		t.Fatalf("the lead-in is a fragment: %+v", blocks[0])
	}
	// The three items carry steps 1, 2, 3 in the order their indexes say, so
	// the third line comes first and the first line last.
	want := []struct {
		text  string
		order int
	}{
		{"- 项目 3：第一个出现", 1},
		{"- 项目 2：第二个出现", 2},
		{"- 项目 1：最后出现", 3},
	}
	for i, w := range want {
		got := blocks[i+1]
		if got.text != w.text || got.kind != fragIn || got.order != w.order {
			t.Fatalf("item %d = %+v, want %q as step %d", i, got, w.text, w.order)
		}
	}
	if blocks[4].kind != fragNone {
		t.Fatalf("the closing line is a fragment: %+v", blocks[4])
	}
	if steps := slideSteps(blocks); steps != 3 {
		t.Fatalf("slideSteps = %d, want 3", steps)
	}
	// No directive text survives into what the deck draws.
	for _, b := range blocks {
		if contains(b.text, ".element") || contains(b.text, "<!--") {
			t.Fatalf("a directive stayed in the text: %q", b.text)
		}
	}
}

// An inline `<p class="fragment …">` is a block of its own with the effect its
// class names, as the guide's 视觉效果 page writes them.
func TestSlideBlocksReadParagraphFragments(t *testing.T) {
	slide := "<p class=\"fragment\">淡入效果</p>\n" +
		"<p class=\"fragment fade-up\">向上滑动淡入</p>\n" +
		"<p class=\"fragment grow\">放大效果</p>\n" +
		"<p class=\"fragment highlight-red\">红色高亮</p>"
	blocks := slideBlocks(slide)
	if len(blocks) != 4 {
		t.Fatalf("blocks = %d, want 4: %+v", len(blocks), blocks)
	}
	kinds := []fragmentKind{fragIn, fragUp, fragGrow, fragRed}
	texts := []string{"淡入效果", "向上滑动淡入", "放大效果", "红色高亮"}
	for i := range kinds {
		if blocks[i].kind != kinds[i] || blocks[i].text != texts[i] {
			t.Fatalf("block %d = %+v, want %q as kind %d", i, blocks[i], texts[i], kinds[i])
		}
		if blocks[i].order != i+1 {
			t.Fatalf("block %d has step %d, want %d", i, blocks[i].order, i+1)
		}
	}
}

// A slide without fragments is one step, and every block is there from the
// start: the deck must not swallow a heading behind a step.
func TestSlideBlocksWithoutFragmentsAreAllVisible(t *testing.T) {
	blocks := slideBlocks("# 标题\n\n正文一\n\n正文二")
	if len(blocks) != 3 {
		t.Fatalf("blocks = %d, want 3", len(blocks))
	}
	for _, b := range blocks {
		if b.kind != fragNone || b.order != 0 {
			t.Fatalf("a plain block became a fragment: %+v", b)
		}
	}
	if steps := slideSteps(blocks); steps != 0 {
		t.Fatalf("slideSteps = %d, want 0", steps)
	}
}

// The deck steps through a slide's fragments before it moves on, and back the
// way it came.
func TestDeckStepsWalkFragmentsThenSlides(t *testing.T) {
	first := "# 一\n\n仅此一页"
	second := "# 二\n\n- 甲 <!-- .element: class=\"fragment\" -->\n- 乙 <!-- .element: class=\"fragment\" -->"
	if steps := slideSteps(slideBlocks(first)); steps != 0 {
		t.Fatalf("first slide has %d steps", steps)
	}
	if steps := slideSteps(slideBlocks(second)); steps != 2 {
		t.Fatalf("second slide has %d steps, want 2", steps)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// Reveal's fragments look the way its stylesheet says at each step: the ones
// that bring an element in are off the slide until their step, the ones that
// take it away or colour it are there from the start, and "current" ones are
// only there at their own step.
func TestLookOfFollowsRevealStylesheet(t *testing.T) {
	block := func(kind fragmentKind) slideBlock { return slideBlock{kind: kind, order: 1} }
	cases := []struct {
		name  string
		block slideBlock
		step  int
		check func(t *testing.T, look fragmentLook)
	}{
		{"plain block", slideBlock{text: "x"}, 0, func(t *testing.T, l fragmentLook) {
			if !l.Shown || l.Fade != 1 || l.From != nil {
				t.Fatalf("plain = %+v", l)
			}
		}},
		{"fragment before its step", block(fragIn), 0, func(t *testing.T, l fragmentLook) {
			if l.Shown {
				t.Fatalf("fragIn at step 0 is shown")
			}
		}},
		{"fragment at its step", block(fragIn), 1, func(t *testing.T, l fragmentLook) {
			if !l.Shown || l.From == nil {
				t.Fatalf("fragIn at step 1 = %+v", l)
			}
		}},
		{"fade-up comes from below", block(fragUp), 1, func(t *testing.T, l fragmentLook) {
			if l.From == nil || l.From.Y != 40 {
				t.Fatalf("fade-up from %+v", l.From)
			}
		}},
		{"fade-down comes from above", block(fragDown), 1, func(t *testing.T, l fragmentLook) {
			if l.From == nil || l.From.Y != -40 {
				t.Fatalf("fade-down from %+v", l.From)
			}
		}},
		{"fade-left comes from the right", block(fragLeft), 1, func(t *testing.T, l fragmentLook) {
			if l.From == nil || l.From.X != 40 {
				t.Fatalf("fade-left from %+v", l.From)
			}
		}},
		{"zoom-in comes from a tenth", block(fragZoomIn), 1, func(t *testing.T, l fragmentLook) {
			if l.From == nil || l.From.Scale != 0.1 {
				t.Fatalf("zoom-in from %+v", l.From)
			}
		}},
		{"grow is there, then grows", block(fragGrow), 0, func(t *testing.T, l fragmentLook) {
			if !l.Shown || l.Size != 1 {
				t.Fatalf("grow at step 0 = %+v", l)
			}
		}},
		{"grow settles at 1.3", block(fragGrow), 1, func(t *testing.T, l fragmentLook) {
			if l.Size != 1.3 {
				t.Fatalf("grow at step 1 = %+v", l)
			}
		}},
		{"shrink settles at 0.7", block(fragShrink), 1, func(t *testing.T, l fragmentLook) {
			if l.Size != 0.7 {
				t.Fatalf("shrink at step 1 = %+v", l)
			}
		}},
		{"fade-out goes", block(fragOut), 1, func(t *testing.T, l fragmentLook) {
			if !l.Shown || l.Fade != 0 {
				t.Fatalf("fade-out at step 1 = %+v", l)
			}
		}},
		{"semi-fade-out halves", block(fragSemiOut), 1, func(t *testing.T, l fragmentLook) {
			if l.Fade != 0.5 {
				t.Fatalf("semi-fade-out at step 1 = %+v", l)
			}
		}},
		{"strike strikes", block(fragStrike), 1, func(t *testing.T, l fragmentLook) {
			if !l.Strike {
				t.Fatalf("strike at step 1 = %+v", l)
			}
		}},
		{"current-visible only at its step", block(fragCurrent), 2, func(t *testing.T, l fragmentLook) {
			if l.Shown {
				t.Fatalf("current-visible at step 2 is shown")
			}
		}},
		{"fade-in-then-semi-out stays at half", block(fragInThenSemiOut), 2, func(t *testing.T, l fragmentLook) {
			if !l.Shown || l.Fade != 0.5 {
				t.Fatalf("fade-in-then-semi-out at step 2 = %+v", l)
			}
		}},
		{"highlight-red colours from its step", block(fragRed), 1, func(t *testing.T, l fragmentLook) {
			if !l.HasInk || l.Ink != fragRedInk {
				t.Fatalf("highlight-red at step 1 = %+v", l)
			}
		}},
		{"highlight-current-red fades back", block(fragCurRed), 2, func(t *testing.T, l fragmentLook) {
			if l.HasInk {
				t.Fatalf("highlight-current-red at step 2 still coloured")
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.check(t, lookOf(c.block, c.step, false)) })
	}
}

// The deck's transitions are Reveal's: 0.8 seconds by default, 0.4 fast, 1.2
// slow, and the note's head comment chooses.
func TestDeckConfigReadsTheHeadComment(t *testing.T) {
	plain := deckConfigOf("# 标题\n\n正文")
	if plain.Transition != "slide" || plain.Speed != 800*time.Millisecond || !plain.Progress || !plain.Controls {
		t.Fatalf("default config = %+v", plain)
	}
	body := "<!--\ntransition: none\ntransitionSpeed: fast\nprogress: false\ncontrols: false\n-->\n# 标题"
	cfg := deckConfigOf(body)
	if cfg.Transition != "none" || cfg.Speed != 400*time.Millisecond || cfg.Progress || cfg.Controls {
		t.Fatalf("head comment config = %+v", cfg)
	}
	slow := deckConfigOf("<!--\ntransitionSpeed: slow\ntransition: fade\n-->")
	if slow.Speed != 1200*time.Millisecond || slow.Transition != "fade" {
		t.Fatalf("slow fade = %+v", slow)
	}
	// Front matter is not the head comment: the deck keeps Reveal's defaults.
	if got := deckConfigOf("---\ntitle: x\n---\n# 标题"); got.Transition != "slide" {
		t.Fatalf("front matter changed the deck: %+v", got)
	}
}

// A fence may ask to be walked through a group at a time, as the guide's
// ```swift [1|2-4|5-7|8]``` does: four steps, the lines of one group lit at
// each.
func TestCodeFenceGroupsAreSteps(t *testing.T) {
	groups := revealLineGroups("swift [1|2-4|5-7|8]")
	want := [][]int{{1}, {2, 3, 4}, {5, 6, 7}, {8}}
	if len(groups) != len(want) {
		t.Fatalf("groups = %v, want %v", groups, want)
	}
	for i := range want {
		if len(groups[i]) != len(want[i]) {
			t.Fatalf("group %d = %v, want %v", i, groups[i], want[i])
		}
		for j := range want[i] {
			if groups[i][j] != want[i][j] {
				t.Fatalf("group %d = %v, want %v", i, groups[i], want[i])
			}
		}
	}
	slide := "渐进式代码展示：\n\n```swift [1|2-4|5-7|8]\nimport SwiftUI\n\nstruct 雅记App {\n}\n```\n"
	blocks := slideBlocks(slide)
	if len(blocks) != 2 {
		t.Fatalf("blocks = %d, want 2 (a line and the fence): %+v", len(blocks), blocks)
	}
	code := blocks[1]
	if len(code.groups) != 4 {
		t.Fatalf("the fence holds %d groups", len(code.groups))
	}
	// A fence keeps its blank line, and the four groups are the slide's four
	// steps.
	if !strings.Contains(code.text, "\n\n") {
		t.Fatalf("the blank line inside the fence was cut: %q", code.text)
	}
	if steps := slideSteps(blocks); steps != 4 {
		t.Fatalf("slideSteps = %d, want 4", steps)
	}
	if code.order != 1 {
		t.Fatalf("the fence starts at step %d, want 1", code.order)
	}
	for step, wantGroup := range []int{0, 1, 2, 3, 4, 4} {
		if got := codeGroupAt(code, step); got != wantGroup {
			t.Fatalf("step %d lights group %d, want %d", step, got, wantGroup)
		}
	}
}

// A step walks one group; two fences are walked one after the other.
func TestCodeFencesAndFragmentsShareTheSteps(t *testing.T) {
	slide := "```go [1]\nfmt.Println(1)\n```\n\n- 甲 <!-- .element: class=\"fragment\" -->\n\n```go [1|2]\nfmt.Println(2)\nfmt.Println(3)\n```"
	blocks := slideBlocks(slide)
	if len(blocks) != 3 {
		t.Fatalf("blocks = %d, want 3: %+v", len(blocks), blocks)
	}
	if blocks[0].order != 1 || len(blocks[0].groups) != 1 {
		t.Fatalf("first fence = %+v", blocks[0])
	}
	if blocks[1].order != 2 || blocks[1].kind != fragIn {
		t.Fatalf("the fragment = %+v", blocks[1])
	}
	if blocks[2].order != 3 || len(blocks[2].groups) != 2 {
		t.Fatalf("second fence = %+v", blocks[2])
	}
	if steps := slideSteps(blocks); steps != 4 {
		t.Fatalf("slideSteps = %d, want 4", steps)
	}
}

// Reveal's other transitions: convex and concave turn the incoming slide about
// its own edge, fade only fades, zoom scales, and none jumps.
func TestGlideFromFollowsTheTransition(t *testing.T) {
	slide := glideFrom("slide", 1)
	if slide.XPercent != 150 || slide.RotateY != 0 {
		t.Fatalf("slide = %+v", slide)
	}
	if back := glideFrom("slide", -1); back.XPercent != -150 {
		t.Fatalf("backwards slide = %+v", back)
	}
	if fade := glideFrom("fade", 1); fade != (s.Transform{}) {
		t.Fatalf("fade = %+v", fade)
	}
	if zoom := glideFrom("zoom", 1); zoom.Scale != 0.7 {
		t.Fatalf("zoom = %+v", zoom)
	}
	convex := glideFrom("convex", 1)
	if convex.XPercent != 150 || convex.RotateY != 90 || convex.Perspective == 0 {
		t.Fatalf("convex = %+v", convex)
	}
	concave := glideFrom("concave", 1)
	if concave.RotateY != -90 {
		t.Fatalf("concave = %+v", concave)
	}
	if none := glideFrom("none", 1); none != (s.Transform{}) {
		t.Fatalf("none = %+v", none)
	}
}

// A slide may name its own transition and speed, and that is the one it arrives
// with.
func TestSlideAttrsOverrideTheDeck(t *testing.T) {
	base := defaultDeckConfig()
	slide := "<!-- .slide: data-background=\"#1E1D1B\" data-transition=\"fade\" data-transition-speed=\"slow\" -->\n## 深底"
	cfg := deckConfigFor(slide, base)
	if cfg.Transition != "fade" || cfg.Speed != 1200*time.Millisecond {
		t.Fatalf("slide config = %+v", cfg)
	}
	// A slide with no directive keeps the deck's own.
	if got := deckConfigFor("## 普通\n\n正文", base); got.Transition != "slide" {
		t.Fatalf("plain slide changed the deck: %+v", got)
	}
	// The head comment can name the new transitions too.
	if cfg := deckConfigOf("<!--\ntransition: convex\n-->"); cfg.Transition != "convex" {
		t.Fatalf("convex from the head comment = %+v", cfg)
	}
}

// A dark page keeps its highlights readable: the same kinds, lighter colours.
func TestHighlightsFollowThePage(t *testing.T) {
	light := lookOf(slideBlock{kind: fragRed, order: 1}, 1, false)
	dark := lookOf(slideBlock{kind: fragRed, order: 1}, 1, true)
	if !light.HasInk || !dark.HasInk {
		t.Fatalf("a highlight lost its colour: %+v / %+v", light, dark)
	}
	if light.Ink != fragRedInk || dark.Ink != fragRedOnDark {
		t.Fatalf("highlights = %v / %v", light.Ink, dark.Ink)
	}
	// A block that is not a highlight has none of its own.
	if plain := lookOf(slideBlock{text: "x"}, 0, true); plain.HasInk {
		t.Fatalf("a plain block took a colour: %+v", plain)
	}
}

// Reveal's data-auto-animate: a block on both slides comes in at the size it
// had, and a slide without the attribute ignores it.
func TestAutoAnimateCarriesTheSizeOver(t *testing.T) {
	slide := "<!-- .slide: data-auto-animate -->\n## 同一句"
	if !autoAnimate(slide) {
		t.Fatalf("data-auto-animate was not read")
	}
	if autoAnimate("## 同一句") {
		t.Fatalf("a plain slide asked for auto-animate")
	}
	previous := map[uint64]float32{blockID("## 同一句"): 60, blockID("## 别的"): 30}
	if scale, ok := autoScale(previous, "## 同一句", 30); !ok || scale != 2 {
		t.Fatalf("scale = %v (found %v), want 2", scale, ok)
	}
	// The same size is no motion, and a block the last slide did not have is
	// not animated at all.
	if _, ok := autoScale(previous, "## 同一句", 60); ok {
		t.Fatalf("equal sizes still animated")
	}
	if _, ok := autoScale(previous, "## 新的一句", 30); ok {
		t.Fatalf("an unmatched block animated")
	}
	// A heading's size is its level's, which is what the two slides compare.
	if got := blockSize("## 标题", 30); got != 48 {
		t.Fatalf("blockSize(##) = %v, want 48", got)
	}
	if got := blockSize("正文", 30); got != 30 {
		t.Fatalf("blockSize(text) = %v, want 30", got)
	}
}
