package main

import (
	"testing"
)

// Bold is drawn as the same glyph twice, a hair apart, since the body face has
// one weight: the ink of a bold run must be heavier than the same words plain.
func TestBoldIsHeavierThanPlain(t *testing.T) {
	a, tt := newUITest(t)
	body := "# 粗体\n\n王子服游学期间偶遇佳人\n\n**王子服游学期间偶遇佳人**\n"
	put(t, a.lib, "粗体.md", body)
	a.open("粗体.md")
	settleIO(t, a, tt)
	tt.Frame()
	img := tt.Image()

	// The two lines of the note: find their bands of ink in the editor's area.
	b := img.Bounds()
	var bands [][2]int
	inRun := false
	start := 0
	for y := 0; y < b.Dy(); y++ {
		on := false
		for x := b.Dx() / 3; x < b.Dx(); x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if (r+g+bl)/3 < 0x8000 {
				on = true
				break
			}
		}
		if on && !inRun {
			start, inRun = y, true
		} else if !on && inRun {
			bands = append(bands, [2]int{start, y - 1})
			inRun = false
		}
	}
	if len(bands) < 3 {
		t.Fatalf("found %d lines of text, want 3: %v", len(bands), bands)
	}
	ink := func(band [2]int) int {
		n := 0
		for y := band[0]; y <= band[1]; y++ {
			for x := b.Dx() / 3; x < b.Dx(); x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				if (r+g+bl)/3 < 0x8000 {
					n++
				}
			}
		}
		return n
	}
	plain, bold := ink(bands[1]), ink(bands[2])
	if bold <= plain {
		t.Fatalf("the bold line has %d ink, the plain one %d: bold is not heavier", bold, plain)
	}
	t.Logf("plain %d ink, bold %d (%.0f%%)", plain, bold, 100*float64(bold)/float64(plain))
}
