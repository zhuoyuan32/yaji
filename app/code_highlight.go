package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/egoist/mygo/ui/syntax"
)

// Code in the deck is coloured the way the reading view colours it: MyGo's
// lexer, which knows the languages a fence can name, and GitHub's colours of
// code. The reading view gets those from its own markdown theme; a slide draws
// its lines here, so it carries the same table.

// codeInk is the colour of a kind of token, as markdown.DefaultCodeColors gives
// it on a light page: a zero colour means the text's own.
func codeInk(kind syntax.TokenKind) s.Color {
	switch kind {
	case syntax.TokenKeyword, syntax.TokenOperator:
		return s.Hex("#CF222E")
	case syntax.TokenType:
		return s.Hex("#953800")
	case syntax.TokenFunction, syntax.TokenMeta:
		return s.Hex("#8250DF")
	case syntax.TokenProperty, syntax.TokenConstant, syntax.TokenNumber,
		syntax.TokenAttribute, syntax.TokenEscape, syntax.TokenHeading, syntax.TokenLink, syntax.TokenCode:
		return s.Hex("#0550AE")
	case syntax.TokenString:
		return s.Hex("#0A3069")
	case syntax.TokenRegexp, syntax.TokenTag, syntax.TokenInserted:
		return s.Hex("#116329")
	case syntax.TokenComment:
		return s.Hex("#6E7781")
	case syntax.TokenDeleted:
		return s.Hex("#82071E")
	case syntax.TokenInvalid:
		return s.Hex("#D1242F")
	}
	return s.Color{}
}

// codeDarkInk is the same table on a dark page, as markdown.DefaultCodeColors
// gives it: a slide whose data-background is dark keeps its code readable.
func codeDarkInk(kind syntax.TokenKind) s.Color {
	switch kind {
	case syntax.TokenKeyword, syntax.TokenOperator:
		return s.Hex("#FF7B72")
	case syntax.TokenType:
		return s.Hex("#FFA657")
	case syntax.TokenFunction, syntax.TokenMeta:
		return s.Hex("#D2A8FF")
	case syntax.TokenProperty, syntax.TokenConstant, syntax.TokenNumber,
		syntax.TokenAttribute, syntax.TokenEscape, syntax.TokenHeading, syntax.TokenLink, syntax.TokenCode:
		return s.Hex("#79C0FF")
	case syntax.TokenString:
		return s.Hex("#A5D6FF")
	case syntax.TokenRegexp, syntax.TokenTag, syntax.TokenInserted:
		return s.Hex("#7EE787")
	case syntax.TokenComment:
		return s.Hex("#8B949E")
	case syntax.TokenDeleted:
		return s.Hex("#FFA198")
	case syntax.TokenInvalid:
		return s.Hex("#F85149")
	}
	return s.Color{}
}

// darkSlide reports whether a slide's colour asks for the dark table: Reveal's
// own test is a luminance under a half.
func darkSlide(colour s.Color) bool {
	return (299*float64(colour.R)+587*float64(colour.G)+114*float64(colour.B))/1000 < 128
}

// codeSpan is a run of a line of code and the colour it is drawn in.
type codeSpan struct {
	text string
	ink  s.Color
}

// codeSpansOf splits the lines of a fence into coloured runs. A language the
// lexer does not know, or none named, leaves each line one plain run.
func codeSpansOf(lines []string, lang string, dark bool) [][]codeSpan {
	out := make([][]codeSpan, len(lines))
	language := syntax.LanguageNamed(lang)
	if language == nil || language.Tokenizer == nil {
		for i, line := range lines {
			out[i] = []codeSpan{{text: line}}
		}
		return out
	}
	var state uint64
	var tokens []syntax.Token
	for i, line := range lines {
		tokens = tokens[:0]
		tokens, state = language.Tokenizer.Tokenize(line, state, tokens)
		if len(tokens) == 0 {
			out[i] = []codeSpan{{text: line}}
			continue
		}
		var spans []codeSpan
		start := 0
		for _, tok := range tokens {
			end := tok.End
			if end > len(line) {
				end = len(line)
			}
			if end <= start {
				continue
			}
			ink := codeInk(tok.Kind)
			if dark {
				ink = codeDarkInk(tok.Kind)
			}
			spans = append(spans, codeSpan{text: line[start:end], ink: ink})
			start = end
		}
		if start < len(line) {
			spans = append(spans, codeSpan{text: line[start:]})
		}
		out[i] = spans
	}
	return out
}

// nbsp keeps the spaces of code: a run of text draws with its own edges
// trimmed, and code that lost its indentation reads wrong.
func nbsp(s string) string {
	return strings.ReplaceAll(s, " ", "\u00a0")
}

// fenceLanguage is the language a fence's info string names, without the line
// groups Reveal writes after it.
func fenceLanguage(info string) string {
	lang := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(info), "```"))
	if open := strings.IndexByte(lang, '['); open >= 0 {
		lang = strings.TrimSpace(lang[:open])
	}
	return lang
}

// codeSpans colours the runs of a fence in the editor, as the reading view
// colours its code: EditorOptions.Spans is given each paragraph's runs, and a
// paragraph of a fence names the language it came from. A tokenizer keeps its
// state across the lines of a block, and the hook is given one paragraph at a
// time, so each line is read on its own: a string or a comment spanning lines
// is coloured from its own line's start.
func (a *notebookApp) codeSpans(_ int, st richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
	if !st.CodeBlock || len(spans) == 0 {
		return spans
	}
	// A dark page takes the dark colours, which the reading view draws: the
	// GitHub colours are for a light one, and a keyword near-black on a
	// near-black page reads as no colour at all.
	if a.workspace != nil && a.pageIsDark() {
		return spans
	}
	lang := fenceLanguage(st.CodeInfo)
	language := syntax.LanguageNamed(lang)
	if language == nil || language.Tokenizer == nil {
		return spans
	}
	var text strings.Builder
	for _, sp := range spans {
		text.WriteString(sp.Text)
	}
	line := text.String()
	var tokens []syntax.Token
	tokens, _ = language.Tokenizer.Tokenize(line, 0, tokens)
	if len(tokens) == 0 {
		return spans
	}
	// A token holds where it ends; it starts where the one before it did.
	out := make([]ui.Span, 0, len(tokens)+1)
	at := 0
	add := func(from, to int, kind syntax.TokenKind, ink bool) {
		if to <= from || from >= len(line) {
			return
		}
		sp := ui.Span{Text: line[from:min(to, len(line))]}
		if i := spanAt(spans, from); i >= 0 {
			sp.Style = spans[i].Style
		}
		if ink {
			if c := codeInk(kind); c.IsSet() {
				sp.Style = s.Of(sp.Style, s.TextColor(c))
			}
		}
		out = append(out, sp)
	}
	for _, tok := range tokens {
		end := min(tok.End, len(line))
		if end <= at {
			continue
		}
		add(at, end, tok.Kind, true)
		at = end
	}
	if at < len(line) {
		add(at, len(line), 0, false)
	}
	return out
}

// spanAt is the index of the run holding the byte at offset of a paragraph's
// text.
func spanAt(spans []ui.Span, offset int) int {
	at := 0
	for i, sp := range spans {
		at += len(sp.Text)
		if offset < at {
			return i
		}
	}
	return -1
}
