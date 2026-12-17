package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The editor's placeholder is brand green, not the original's grey (the user's
// call, 2026-12-08), in both appearances: the mark is a white silhouette tinted
// with the same token the 雅记 wordmark uses.
func TestEditorPlaceholderIsBrandGreen(t *testing.T) {
	light := ui.LightTheme().Resolve(green)
	if got := hexOf(light); got != "28785A" {
		t.Fatalf("placeholder green in light = %s, want the brand's #28785A", got)
	}
	dark := ui.DarkTheme().Resolve(green)
	if got := hexOf(dark); got != "54C59F" {
		t.Fatalf("placeholder green in dark = %s, want Theme.brand's lifted #54C59F", got)
	}
	if brandWhite == nil {
		t.Fatal("brand-white.png did not load, so the mark cannot take the tint")
	}
	ww, wh := brandWhite.Size()
	bw, bh := brand.Size()
	if ww == 0 || ww != bw || wh != bh {
		t.Fatalf("brand-white is %dx%d, want the mark's %dx%d", ww, wh, bw, bh)
	}
}

// hexOf writes a colour as the CSS hex the docs quote.
func hexOf(c s.Color) string {
	r, g, b := c.R, c.G, c.B
	const digits = "0123456789ABCDEF"
	out := make([]byte, 0, 6)
	for _, v := range []uint32{uint32(r), uint32(g), uint32(b)} {
		out = append(out, digits[v>>4], digits[v&0xf])
	}
	return string(out)
}
