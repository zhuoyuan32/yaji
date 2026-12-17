package main

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// KaTeX typesets TeX in the original's webview. This version has no TeX engine,
// so it reads the TeX the syntax guide and the deck guide use and lays it out
// with the glyphs a font has: fractions become a quotient, a root its radical,
// scripts their Unicode forms, and the commands people write most become their
// symbols. It is a reader's formula, not KaTeX's typesetting.

// mathScale is how much larger a formula is set than the text around it. The
// KaTeX faces this app draws formulas from have a smaller x-height than the
// text face beside them: the same `eeee` measures 15 pixels at the text's own
// size where the text sets it 18, so a formula read a fifth small — and one
// within a line as much as a display.
const mathScale = 1.21

// texSymbols are the commands the guide writes, as the glyph they mean.
var texSymbols = map[string]string{
	// TeX sets `\phi` as the straight ϕ and `\varphi` as the curly φ, as KaTeX
	// does: the guide writes the first, and a look-alike φ read wrong beside
	// the original's page.
	"pi": "π", "phi": "ϕ", "varphi": "φ", "alpha": "α", "beta": "β", "gamma": "γ",
	"delta": "δ", "epsilon": "ε", "varepsilon": "ε", "theta": "θ", "lambda": "λ",
	"mu": "μ", "nu": "ν", "rho": "ρ", "sigma": "σ", "tau": "τ", "omega": "ω",
	"Omega": "Ω", "Sigma": "Σ", "Delta": "Δ", "Gamma": "Γ", "Pi": "Π", "Theta": "Θ",
	"sum": "∑", "prod": "∏", "int": "∫", "iint": "∬", "oint": "∮",
	"infty": "∞", "partial": "∂", "nabla": "∇", "approx": "≈", "neq": "≠",
	"ne": "≠", "leq": "≤", "le": "≤", "geq": "≥", "ge": "≥", "ll": "≪", "gg": "≫",
	"times": "×", "div": "÷", "cdot": "·", "pm": "±", "mp": "∓",
	"to": "→", "rightarrow": "→", "leftarrow": "←", "Rightarrow": "⇒",
	"leftrightarrow": "↔", "in": "∈", "notin": "∉", "subset": "⊂", "cup": "∪",
	"cap": "∩", "forall": "∀", "exists": "∃", "emptyset": "∅", "angle": "∠",
	"degree": "°", "prime": "′", "ldots": "…", "dots": "…", "cdots": "⋯",
	"quad": " ", "qquad": "  ", "left": "", "right": "", "displaystyle": "",
	"limits": "", "text": "", "mathrm": "", "mathbf": "", "mathit": "",
	"frac": "", "sqrt": "", "overline": "", "underline": "",
}

// texScripts are superscript and subscript digits and letters a font carries.
var texSup = map[rune]rune{
	'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴', '5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹',
	'+': '⁺', '-': '⁻', '=': '⁼', '(': '⁽', ')': '⁾', 'n': 'ⁿ', 'i': 'ⁱ', 'x': 'ˣ', 'k': 'ᵏ',
}

var texSub = map[rune]rune{
	'0': '₀', '1': '₁', '2': '₂', '3': '₃', '4': '₄', '5': '₅', '6': '₆', '7': '₇', '8': '₈', '9': '₉',
	'+': '₊', '-': '₋', '=': '₌', '(': '₍', ')': '₎', 'i': 'ᵢ', 'j': 'ⱼ', 'n': 'ₙ', 'k': 'ₖ', 'x': 'ₓ',
}

// texGroup reads the braced group at the start of s, or its first character
// where there is no brace. It returns the group and what follows it.
func texGroup(s string) (string, string) {
	s = strings.TrimLeft(s, " ")
	if s == "" {
		return "", ""
	}
	if s[0] != '{' {
		return s[:1], s[1:]
	}
	depth := 0
	for i, r := range s {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[1:i], s[i+1:]
			}
		}
	}
	return s[1:], ""
}

// texToUnicode lays TeX out with the characters a font has.
func texToUnicode(tex string) string {
	tex = strings.TrimSpace(tex)
	tex = strings.TrimPrefix(tex, "$$")
	tex = strings.TrimSuffix(tex, "$$")
	tex = strings.TrimSpace(tex)
	return strings.TrimSpace(texRender(tex))
}

// texOperators are the multi-letter operators whose script reads better after
// the name than beside it: lim_{time \to \infty} is lim(time → ∞), not
// limtime → ∞.
var texOperators = map[string]bool{
	"lim": true, "max": true, "min": true, "sup": true, "inf": true, "det": true,
	"log": true, "ln": true, "sin": true, "cos": true, "tan": true, "exp": true,
	"gcd": true, "mod": true, "arg": true,
}

func texRender(s string) string {
	var b strings.Builder
	afterOp := false
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\':
			j := i + 1
			for j < len(s) && isTeXLetter(s[j]) {
				j++
			}
			name := s[i+1 : j]
			rest := s[j:]
			if name == "" {
				// An escaped character is that character: \_ is the underscore
				// of inner\_beauty, not a subscript. A thin space is a space.
				if j < len(s) {
					switch s[j] {
					case ',', ';', ':', '!', ' ':
						b.WriteString(" ")
					default:
						b.WriteByte(s[j])
					}
					i = j + 1
				} else {
					i = j
				}
				afterOp = false
				continue
			}
			afterOp = false
			switch name {
			case "frac", "tfrac", "dfrac":
				num, afterNum := texGroup(rest)
				den, afterDen := texGroup(afterNum)
				b.WriteString(texFence(texRender(num)) + "/" + texFence(texRender(den)))
				i = len(s) - len(afterDen)
				continue
			case "sqrt":
				body, after := texGroup(rest)
				b.WriteString("√" + texFence(texRender(body)))
				i = len(s) - len(after)
				continue
			case "text", "mathrm", "mathbf", "mathit":
				body, after := texGroup(rest)
				b.WriteString(body)
				i = len(s) - len(after)
				continue
			case "overline", "underline":
				body, after := texGroup(rest)
				b.WriteString(texRender(body))
				i = len(s) - len(after)
				continue
			}
			if glyph, ok := texSymbols[name]; ok {
				b.WriteString(glyph)
			} else {
				b.WriteString(name)
				afterOp = texOperators[name]
			}
			i = j
		case c == '^' || c == '_':
			body, after := texGroup(s[i+1:])
			script := texRender(body)
			switch {
			case afterOp && c == '_':
				b.WriteString("(" + script + ")")
			case afterOp:
				b.WriteString("^(" + script + ")")
			default:
				b.WriteString(texRaise(script, c == '^'))
			}
			afterOp = false
			i = len(s) - len(after)
		case c == '{':
			body, after := texGroup(s[i:])
			b.WriteString(texRender(body))
			afterOp = false
			i = len(s) - len(after)
		case c == '}':
			i++
		case c == ' ':
			b.WriteString(" ")
			afterOp = false
			i++
		default:
			b.WriteByte(c)
			afterOp = false
			i++
		}
	}
	return b.String()
}

func isTeXLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// texFence keeps a compound operand readable inside a quotient: a sum or a
// difference at its top level gets parentheses, a product does not.
func texFence(s string) string {
	depth := 0
	for _, r := range s {
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case '+', '-', '=', '<', '>':
			if depth == 0 {
				return "(" + s + ")"
			}
		}
	}
	return s
}

// texRaise turns a script into the Unicode form where one exists, and leaves it
// as a caret or underscore form where the font has none.
func texRaise(body string, sup bool) string {
	table := texSub
	mark := byte('_')
	if sup {
		table, mark = texSup, '^'
	}
	var b strings.Builder
	plain := true
	for _, r := range body {
		if mapped, ok := table[r]; ok {
			b.WriteRune(mapped)
			continue
		}
		plain = false
		b.WriteRune(r)
	}
	if plain {
		return b.String()
	}
	if sup {
		return string(mark) + "(" + body + ")"
	}
	return body
}

// mathBlock draws a formula as the reading view shows it: centred on the reading
// paper, laid out as TeX lays it out — a fraction stacked over its rule, a root
// over its body, a sum's limits over and under it (mathlayout.go) — and read as
// glyphs only where the layout has nothing to show.
func (a *notebookApp) mathBlock(tex string) {
	p := a.workspace.prefs.Peek()
	size := previewSizeOf(p)
	font := previewFontOf(p)
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 0)).Children(func() {
		if b := laidOutTex(tex, font, size*mathScale, true); b != nil {
			b.element(bodyInk)
			return
		}
		ui.Text(texToUnicode(tex)).Style(
			s.Font(font), s.FontSize(size*mathScale), s.Italic(true),
			s.TextColor(bodyInk), s.TextAlign(s.Center))
	})
}

// inlineMathRef matches inline TeX between single dollars, on one line.
var inlineMathRef = regexp.MustCompile(`\$([^$\n]+)\$`)

// mathInline draws a formula within a line of the reading view: laid out as TeX
// lays it out, as a box of the line's own size, with the depth a stacked
// fraction hangs below the baseline (ui/markdown's InlineObject).
func (a *notebookApp) mathInline(tex string, size float32) (markdown.InlineObject, bool) {
	p := a.workspace.prefs.Peek()
	if size <= 0 {
		size = previewSizeOf(p)
	}
	b := laidOutTex(tex, previewFontOf(p), size*mathScale, false)
	if b == nil {
		return markdown.InlineObject{}, false
	}
	return markdown.InlineObject{
		Width:  b.w,
		Height: b.h,
		Depth:  b.d,
		Draw: func(p *ui.Painter, r ui.Rect) {
			b.paint(p, r.X, r.Y+b.h, bodyInk)
		},
	}, true
}

// inlineMath lays out the inline TeX of the text the reading view shows, and
// leaves fenced code alone: there a dollar sign is a dollar sign.
func inlineMath(text string) string {
	if !strings.Contains(text, "$") {
		return text
	}
	lines := strings.Split(text, "\n")
	fence := ""
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			marker := trimmed[:3]
			if fence == "" {
				fence = marker
			} else if marker == fence {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		lines[i] = inlineMathOnly(line)
	}
	return strings.Join(lines, "\n")
}

// inlineMathOnly lays out the TeX a line of text carries in dollars. A line
// that is a display formula on its own is left whole, for the math block.
func inlineMathOnly(line string) string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "$$") && strings.HasSuffix(trimmed, "$$") && len(trimmed) > 4 {
		return line
	}
	// The dollars stay: ui/markdown asks InlineMath for what is between them and
	// draws it as an object of the line, so a fraction in a line is stacked as
	// the display ones are, and the line grows by its depth.
	return line
}

// texBlockRef matches display TeX between double dollars, on one line.
var texBlockRef = regexp.MustCompile(`\$\$[^$]+\$\$`)
