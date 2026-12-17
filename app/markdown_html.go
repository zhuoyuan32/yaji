package main

import (
	"regexp"
	"strings"
)

// The original renders notes in a webview, so its syntax guide uses a little raw
// HTML and Reveal's own comments. This file reads that subset for the reading
// view and the deck: the tags it can show, the tags it drops while keeping the
// text, and Reveal's directives, which never reach the reader as text.

// htmlComment matches an HTML comment, which Reveal puts its directives in and
// which never shows.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// stripHTMLComments removes comments, and with them Reveal's `.slide:` and
// `.element:` directives: the original's webview never shows them either.
func stripHTMLComments(text string) string {
	if !strings.Contains(text, "<!--") {
		return text
	}
	// A comment inside a code fence is code: a note may show one as an example.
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
		lines[i] = htmlComment.ReplaceAllString(line, "")
	}
	return strings.Join(lines, "\n")
}

// fenceSpec matches a code fence's language followed by Reveal's line highlight
// spec, as in ```swift [1|2-4]```: the spec highlights lines, not the language.
var fenceSpec = regexp.MustCompile("(?m)^([ \\t]*)(`{3,}|~{3,})[ \\t]*([A-Za-z0-9_+#.-]*)[ \\t]*\\[[0-9|,-]+\\][ \\t]*$")

// stripFenceSpec drops the line highlight spec from a fence line, so the code
// block shows its language and its code, as the original's viewer does.
func stripFenceSpec(text string) string {
	if !strings.Contains(text, "[") {
		return text
	}
	return fenceSpec.ReplaceAllString(text, "$1$2$3")
}

// subscript and superscript map the characters Unicode has for them. A
// character without one keeps its plain form: Chinese has no superscript, and
// "16世纪" is what the guide expects to read.
var subscript = map[rune]rune{
	'0': '₀', '1': '₁', '2': '₂', '3': '₃', '4': '₄', '5': '₅', '6': '₆', '7': '₇', '8': '₈', '9': '₉',
	'+': '₊', '-': '₋', '=': '₌', '(': '₍', ')': '₎',
	'a': 'ₐ', 'e': 'ₑ', 'h': 'ₕ', 'i': 'ᵢ', 'j': 'ⱼ', 'k': 'ₖ', 'l': 'ₗ', 'm': 'ₘ', 'n': 'ₙ',
	'o': 'ₒ', 'p': 'ₚ', 'r': 'ᵣ', 's': 'ₛ', 't': 'ₜ', 'u': 'ᵤ', 'v': 'ᵥ', 'x': 'ₓ',
}

var superscript = map[rune]rune{
	'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴', '5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹',
	'+': '⁺', '-': '⁻', '=': '⁼', '(': '⁽', ')': '⁾',
	'a': 'ᵃ', 'b': 'ᵇ', 'c': 'ᶜ', 'd': 'ᵈ', 'e': 'ᵉ', 'f': 'ᶠ', 'g': 'ᵍ', 'h': 'ʰ', 'i': 'ⁱ',
	'j': 'ʲ', 'k': 'ᵏ', 'l': 'ˡ', 'm': 'ᵐ', 'n': 'ⁿ', 'o': 'ᵒ', 'p': 'ᵖ', 'r': 'ʳ', 's': 'ˢ',
	't': 'ᵗ', 'u': 'ᵘ', 'v': 'ᵛ', 'w': 'ʷ', 'x': 'ˣ', 'y': 'ʸ', 'z': 'ᶻ',
}

// mapRunesAll rewrites the characters a table covers, and reports false when
// one of them is not in it: a script the font has a character for is written
// that way, one it has not is left as the markup that lays it out.
func mapRunesAll(text string, table map[rune]rune) (string, bool) {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		mapped, ok := table[r]
		if !ok {
			return "", false
		}
		b.WriteRune(mapped)
	}
	return b.String(), true
}

// mapRunes rewrites the characters a table covers and leaves the rest as they
// are.
func mapRunes(text string, table map[rune]rune) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if mapped, ok := table[r]; ok {
			b.WriteRune(mapped)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

var (
	// htmlSub matches <sub>text</sub> in either letter case.
	htmlSub = regexp.MustCompile(`(?is)<sub>(.*?)</sub>`)
	// htmlSup matches <sup>text</sup>.
	htmlSup = regexp.MustCompile(`(?is)<sup>(.*?)</sup>`)
	// htmlBR matches a line break.
	htmlBR = regexp.MustCompile(`(?i)<br\s*/?>`)
	// htmlImg matches an image tag and keeps what a Markdown image keeps: its
	// source and its alternative text. The width is the webview's, and this
	// version caps images to the reading width instead.
	htmlImg = regexp.MustCompile(`(?is)<img\b([^>]*)>`)
	// htmlAttrSrc and htmlAttrAlt read an attribute out of a tag.
	htmlAttrSrc = regexp.MustCompile(`(?is)\bsrc\s*=\s*["']([^"']*)["']`)
	// htmlAttrWidth reads the width a tag asks for.
	htmlAttrWidth = regexp.MustCompile(`(?is)\bwidth\s*=\s*["']?([0-9]+\.?[0-9]*)`)
	htmlAttrAlt   = regexp.MustCompile(`(?is)\balt\s*=\s*["']([^"']*)["']`)
	// htmlScriptTag matches the tags a view lays out itself.
	htmlScriptTag = regexp.MustCompile(`(?is)^</?(sub|sup)>$`)
	// htmlTag matches any other tag: the text it wraps stays, the tag goes.
	htmlTag = regexp.MustCompile(`(?is)</?[A-Za-z][^>]*>`)
)

// htmlSubset makes the HTML the syntax guide uses readable without a web view:
// sub and sup become Unicode where it exists, an image becomes a Markdown image,
// a break becomes a newline, and every other tag is dropped with its text kept
// (a flex layout cannot be, so its columns read one after the other).
func htmlSubset(text string) string { return htmlSubsetKeepingScripts(text, false) }

// htmlSubsetForView is htmlSubset for a view that lays out `<sub>` and `<sup>`
// itself: the script is kept as a tag when the font has no character for every
// one of its letters, so 16<sup>世纪</sup> is raised rather than dropped.
func htmlSubsetForView(text string) string { return htmlSubsetKeepingScripts(text, true) }

func htmlSubsetKeepingScripts(text string, keepScripts bool) string {
	if !strings.Contains(text, "<") {
		return text
	}
	text = htmlSub.ReplaceAllStringFunc(text, func(tag string) string {
		inner := htmlTag.ReplaceAllString(htmlSub.FindStringSubmatch(tag)[1], "")
		if mapped, ok := mapRunesAll(inner, subscript); ok {
			return mapped
		}
		if keepScripts {
			return "<sub>" + inner + "</sub>"
		}
		return inner
	})
	text = htmlSup.ReplaceAllStringFunc(text, func(tag string) string {
		inner := htmlTag.ReplaceAllString(htmlSup.FindStringSubmatch(tag)[1], "")
		if mapped, ok := mapRunesAll(inner, superscript); ok {
			return mapped
		}
		if keepScripts {
			return "<sup>" + inner + "</sup>"
		}
		return inner
	})
	text = htmlBR.ReplaceAllString(text, "\n")
	text = htmlImg.ReplaceAllStringFunc(text, func(tag string) string {
		src, alt := "", ""
		if m := htmlAttrSrc.FindStringSubmatch(tag); m != nil {
			src = strings.TrimSpace(m[1])
		}
		if m := htmlAttrAlt.FindStringSubmatch(tag); m != nil {
			alt = strings.TrimSpace(m[1])
		}
		if src == "" {
			return alt
		}
		if alt == "" {
			alt = "图片"
		}
		return "![" + alt + "](" + src + ")"
	})
	if keepScripts {
		// Every tag but the scripts goes, which the view lays out itself.
		return htmlTag.ReplaceAllStringFunc(text, func(tag string) string {
			if htmlScriptTag.MatchString(tag) {
				return tag
			}
			return ""
		})
	}
	return htmlTag.ReplaceAllString(text, "")
}

// displayMarkdown is what the reading view and the deck show for a run of the
// note: comments and Reveal's line specs gone, the HTML subset shown, and short
// codes as their emoji. The note itself is never touched.
func displayMarkdown(text string) string {
	return emojiShortcodes(htmlSubset(stripFenceSpec(stripHTMLComments(text))))
}

// slideBackground reads the colour a slide's `.slide:` directive names, as
// `<!-- .slide: data-background="#F8CB9E" -->`. Anything else (an image, an
// iframe, an interactive background) is reported as empty: this version paints
// colours.
func slideBackground(slide string) string {
	open := strings.Index(slide, "<!--")
	if open < 0 {
		return ""
	}
	comment := slide[open:]
	if end := strings.Index(comment, "-->"); end >= 0 {
		comment = comment[:end]
	}
	if !strings.Contains(comment, ".slide:") {
		return ""
	}
	for _, key := range []string{"data-background-color=", "data-background="} {
		at := strings.Index(comment, key)
		if at < 0 {
			continue
		}
		rest := strings.TrimSpace(comment[at+len(key):])
		rest = strings.Trim(rest, `"'`)
		if !strings.HasPrefix(rest, "#") || len(rest) < 4 {
			continue
		}
		value := rest[1:]
		for i, r := range value {
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) || i >= 8 {
				value = value[:i]
				break
			}
		}
		switch len(value) {
		case 3, 4, 6, 8:
			return "#" + value
		}
	}
	return ""
}

// nameBareMermaidFence names a fence written without a language whose text is a
// mermaid diagram: a view draws the diagrams it is told the language of, and the
// guide puts mermaid's header under a bare ```. A fence that already names a
// language, or whose text is anything else, is left as it is.
func nameBareMermaidFence(text string) string {
	lines := strings.Split(text, "\n")
	for open := 0; open < len(lines); open++ {
		mark := strings.TrimSpace(lines[open])
		if mark != "```" && mark != "~~~" {
			continue
		}
		for close := open + 1; close < len(lines); close++ {
			if line := strings.TrimSpace(lines[close]); line != "```" && line != "~~~" {
				continue
			}
			if looksLikeMermaid(strings.Join(lines[open+1:close], "\n")) {
				lines[open] = strings.TrimRight(lines[open], " \t") + "mermaid"
				return strings.Join(lines, "\n")
			}
			open = close
			break
		}
	}
	return text
}
