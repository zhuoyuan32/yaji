package main

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// KaTeX's own math faces, converted from the woff2 files the original's web view
// ships (SIL Open Font License 1.1, see resources/fonts/LICENSE-KaTeX.txt). The
// original renders formulas with KaTeX in a web view; this app has no JavaScript
// engine, so the fonts are what it can share with it: the same glyphs, at the
// same sizes, measured by the same rules.
//
//go:embed resources/fonts/KaTeX_Main-Regular.ttf
var katexMainRegular []byte

//go:embed resources/fonts/KaTeX_Main-Italic.ttf
var katexMainItalic []byte

//go:embed resources/fonts/KaTeX_Math-Italic.ttf
var katexMathItalic []byte

//go:embed resources/fonts/KaTeX_Size1-Regular.ttf
var katexSize1 []byte

//go:embed resources/fonts/KaTeX_Size2-Regular.ttf
var katexSize2 []byte

// The families the fonts are registered under: a formula asks for these first.
const (
	katexMathFamily = "KaTeX_Math"
	katexMainFamily = "KaTeX_Main"
	katexSizeFamily = "KaTeX_Size1"
	// katexSize2Family is KaTeX's display-size face: `\sum` drawn from it is
	// a size and a half tall, as the original's page draws a display sum.
	katexSize2Family = "KaTeX_Size2"
)

// katexOK says the embedded faces registered. A radical is taken from
// KaTeX_Main when they did: it is the one of the formula's own faces that has
// a surd in it, and the text engine measures a glyph a face lacks with another
// face's — so asking KaTeX_Math, which has none, got a tick without the arm a
// roof joins, and that is how a formula's root read.
var katexOK bool

// mathRunFace is the face a run of a formula is set in, as KaTeX sets one:
// KaTeX_Math for a variable — italic, and wider than a text face's letters —
// and KaTeX_Main for what stands upright, its digits, operators and operator
// names. It returns "" when the faces did not register, and the run takes the
// body's face instead.
func mathRunFace(italic bool) string {
	if !katexOK {
		return ""
	}
	if italic {
		return katexMathFamily
	}
	return katexMainFamily
}

// registerMathFonts hands the faces to the text engine, so a formula is measured
// and drawn in KaTeX's own glyphs. A face that fails to register is simply
// absent: mathSetFace falls back to a system math face, then to the body's.
func registerMathFonts() {
	ok := true
	for _, f := range []struct {
		data   []byte
		family string
	}{
		{katexMainRegular, katexMainFamily},
		{katexMainItalic, katexMainFamily},
		{katexMathItalic, katexMathFamily},
		{katexSize1, katexSizeFamily},
		{katexSize2, katexSize2Family},
	} {
		if err := ui.RegisterFont(f.data, f.family); err != nil {
			ok = false
		}
	}
	katexOK = ok
}
