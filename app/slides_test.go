package main

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A note is cut into slides at the lines of three dashes, as Reveal reads them,
// and its front matter is not one of them.
func TestNoteSlidesSplitAtDashes(t *testing.T) {
	body := "---\ntitle: 元数据\n---\n# 第一张\n\n正文一\n\n---\n\n## 第二张\n\n正文二\n\n---\n---\n第三张\n"
	slides := noteSlides(body)
	want := []string{"# 第一张\n\n正文一", "## 第二张\n\n正文二", "第三张"}
	if len(slides) != len(want) {
		t.Fatalf("slides = %q, want %q", slides, want)
	}
	for i := range want {
		if slides[i] != want[i] {
			t.Fatalf("slide %d = %q, want %q", i+1, slides[i], want[i])
		}
	}
	// A note without a separator is one slide; an empty note still has one page.
	if got := noteSlides("# 只有一张\n\n正文\n"); len(got) != 1 {
		t.Fatalf("a note without dashes came out as %d slides", len(got))
	}
	if got := noteSlides(""); len(got) != 1 {
		t.Fatalf("an empty note came out as %d slides", len(got))
	}
}

// The deck PDF puts one slide on each page, landscape A4.
func TestDeckPDFHasAPagePerSlide(t *testing.T) {
	pages := make([]image.Image, 3)
	for i := range pages {
		img := image.NewRGBA(image.Rect(0, 0, 400, 300))
		for y := 0; y < 300; y++ {
			for x := 0; x < 400; x++ {
				img.Set(x, y, color.RGBA{uint8(30 + i*60), 120, 90, 255})
			}
		}
		pages[i] = img
	}
	data, err := pdfFromImages(pages, pdfDeckWidth, pdfDeckHeight, pdfMargin)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "/Count 3") {
		t.Fatalf("the deck is not three pages: %s", firstPagesLine(data))
	}
	if !strings.Contains(text, "/MediaBox [0 0 841.890 595.276]") {
		t.Fatal("a deck page is not A4 landscape")
	}
	if got := strings.Count(text, "/Type /Page "); got != 3 {
		t.Fatalf("the deck holds %d page objects", got)
	}
	// Each page draws its own picture.
	if got := strings.Count(text, "/Subtype /Image"); got != 3 {
		t.Fatalf("the deck holds %d pictures", got)
	}
}

// A deck of one slide is one page, and an empty deck is refused rather than
// written as a file nobody can open.
func TestDeckPDFEdgeCases(t *testing.T) {
	one := []image.Image{colorImage(color.RGBA{10, 20, 30, 255})}
	if data, err := pdfFromImages(one, pdfDeckWidth, pdfDeckHeight, pdfMargin); err != nil || !strings.Contains(string(data), "/Count 1") {
		t.Fatalf("a one-slide deck: %v", err)
	}
	if _, err := pdfFromImages(nil, pdfDeckWidth, pdfDeckHeight, pdfMargin); err == nil {
		t.Fatal("an empty deck was written")
	}
}

// colorImage is a small picture of one colour.
func colorImage(c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

// A deck draws its text larger than the note does, as the original's Reveal
// canvas does, and never smaller than 16pt whatever the settings say.
func TestDeckTextIsLargerThanTheNote(t *testing.T) {
	if got := deckTextSize(24); got != 30 {
		t.Fatalf("deckTextSize(24) = %v, want 30", got)
	}
	if got := deckTextSize(0); got != 20 {
		t.Fatalf("deckTextSize(0) = %v, want 20 (16pt floor)", got)
	}
}

// A slide with no background of its own shows the app's paper, and that colour
// is a colour of the theme: it carries no RGB channels, so measuring its
// luminance read it as black and put cream ink on a white page — the deck's
// first slide was unreadable in light appearance. The window's appearance
// decides for that case, and a slide that names a background is still measured.
func TestSlideWithoutBackgroundFollowsTheAppearance(t *testing.T) {
	if _, dark := slideCanvas("", false); dark {
		t.Fatal("a slide on the app's light paper asked for light ink")
	}
	if _, dark := slideCanvas("", true); !dark {
		t.Fatal("a slide on the app's dark paper asked for dark ink")
	}
	if _, dark := slideCanvas("#1E1D1B", false); !dark {
		t.Fatal("a slide with a dark data-background asked for dark ink")
	}
	if _, dark := slideCanvas("#FFFFFF", true); dark {
		t.Fatal("a slide with a white data-background asked for light ink")
	}
}

// A slide's `data-background-image` is drawn as its page: the picture is found
// beside the note (or in the library) and covers the slide, and a slide without
// one keeps its colour.
func TestASlideFindsItsBackgroundImage(t *testing.T) {
	a, _ := newUITest(t)
	writePreviewPNG(t, a.lib.root+"/封面.png", 60, 40)
	put(t, a.lib, "幻灯片.md", "# 幻灯片\n")

	slide := "<!-- .slide: data-background-image=\"封面.png\" -->\n# 第一页\n"
	src, fit := a.slideBackgroundImage("幻灯片.md", slide)
	if src == nil {
		t.Fatal("the slide's background picture was not found")
	}
	if fit != ui.Cover {
		t.Fatalf("a background picture fits its slide as %v, not cover", fit)
	}

	contain := "<!-- .slide: data-background-image=\"封面.png\" data-background-size=\"contain\" -->\n# 第一页\n"
	if _, fit := a.slideBackgroundImage("幻灯片.md", contain); fit != ui.Contain {
		t.Fatalf("data-background-size=contain fits as %v", fit)
	}

	// A slide that names no picture, one whose picture is gone, and one that
	// names a picture off the network keep the colour they were given.
	for _, s := range []string{
		"# 第一页\n",
		"<!-- .slide: data-background-image=\"不存在.png\" -->\n# 第一页\n",
		"<!-- .slide: data-background-image=\"https://example.com/a.png\" -->\n# 第一页\n",
	} {
		if src, _ := a.slideBackgroundImage("幻灯片.md", s); src != nil {
			t.Fatalf("a slide took a picture it should not have: %q", s)
		}
	}
}
