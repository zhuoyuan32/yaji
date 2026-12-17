package main

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A note's Reveal column layout — `<div style="display: flex; gap: 2rem">`
// around a div per column — is HTML the editor showed as the text it is
// written with. It is laid out as the columns it means, as the reading view and
// the deck lay it out, and Markdown writes the block back as it was written.

// columnsFence is the language a column layout is given while the editor holds
// it: Markdown writes the block back as the HTML the note wrote, so the fence
// is never in the note's bytes.
const columnsFence = "yaji-columns"

func init() {
	richtext.HTMLBlock = htmlBlockAttachment
}

// columnsToFences hands the editor a flex container whole: the reader cuts an
// HTML block at a blank line, and the columns of the guide's layout are apart by
// blank lines, so the block would reach the editor in pieces. As a fence of its
// own it arrives whole, and writes back as the HTML it was.
func columnsToFences(body string) string {
	if !strings.Contains(body, "flex") || !strings.Contains(body, "<div") {
		return body
	}
	lines := strings.Split(body, "\n")
	var out []string
	for i := 0; i < len(lines); {
		if start, end, ok := flexBlockSpan(lines, i); ok {
			if _, isFlex := slideFlexOf(strings.Join(lines[start:end], "\n")); isFlex {
				out = append(out, "```"+columnsFence)
				out = append(out, lines[start:end]...)
				out = append(out, "```")
				i = end
				continue
			}
		}
		out = append(out, lines[i])
		i++
	}
	if len(out) == len(lines) {
		return body
	}
	return strings.Join(out, "\n")
}

// columnFenceAttachment draws a fence that holds a column layout: the row of
// columns, written back as the HTML the note wrote.
func columnFenceAttachment(text string) *richtext.Attachment {
	flex, ok := slideFlexOf(text)
	if !ok {
		return nil
	}
	at := &richtext.Attachment{Name: "columns", Data: &richtext.RawHTMLText{Text: text}}
	at.Element = func(width float32) ui.Element {
		return editorColumns(flex)
	}
	return at
}

// htmlBlockAttachment lays out a block of raw HTML the app draws itself: a flex
// row of columns becomes that row. nil leaves any other block to the reader.
func htmlBlockAttachment(text string) *richtext.Attachment {
	if at := paragraphBlockAttachment(text); at != nil {
		return at
	}
	if isCommentBlock(text) {
		// The block's own last character is its line's ending, which the
		// comment already carries: written back with it, the note gained a
		// blank line after every directive.
		return commentAttachment(strings.TrimRight(text, "\n"))
	}
	flex, ok := slideFlexOf(text)
	if !ok {
		return nil
	}
	at := &richtext.Attachment{Name: "columns", Data: &richtext.RawHTMLText{Text: text}}
	at.Element = func(width float32) ui.Element {
		return editorColumns(flex)
	}
	return at
}

// editorColumns draws a flex row in the editor: a column per child, its weight
// as the container asks, each column's Markdown drawn as the reading view draws
// it, at the size the editor's text has.
func editorColumns(flex slideFlex) ui.Element {
	size := currentMathFace.size
	if size <= 0 {
		size = 16
	}
	row := ui.Row().Style(s.Width(s.Fill), s.Gap(flex.gap), s.Align(s.Start))
	row.Children(func() {
		for i, column := range flex.columns {
			weight := float32(1)
			if i < len(flex.weights) && flex.weights[i] > 0 {
				weight = flex.weights[i]
			}
			ui.Column().Style(s.Grow(weight), s.MinWidth(0), s.Gap(8)).Children(func() {
				for _, block := range slideBlocks(column) {
					text := strings.TrimSpace(displayMarkdown(block.text))
					if text == "" {
						continue
					}
					doc := richtext.NewDocument(richtext.ParseMarkdown(text))
					richtext.EditorBase(doc, richtext.EditorOptions{
						ReadOnly: true, Font: currentMathFace.font, FontSize: size, LineHeight: 1.3,
						Theme: textTheme(richtext.Theme{Text: bodyInk, Link: linkInk, Checkbox: green, Highlight: markFill}),
					}).Style(s.Grow(0), s.Width(s.Fill), s.Height(s.Auto), s.MinHeight(0), s.Background(s.Transparent))
				}
			})
		}
	})
	return row
}

// htmlParagraph matches one `<p …>…</p>` line, as a slide's fragments are
// written: the guide marks each line of a slide with its own paragraph.
var htmlParagraph = regexp.MustCompile(`(?is)^\s*<p\b[^>]*>(.*)</p>\s*$`)

// paragraphBlockAttachment draws a block of `<p …>…</p>` lines as the paragraphs
// they hold, without the tags: the reading view shows their text too, and the
// note keeps the tags that make them fragments.
func paragraphBlockAttachment(text string) *richtext.Attachment {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	inner := make([]string, 0, len(lines))
	for _, line := range lines {
		m := htmlParagraph.FindStringSubmatch(line)
		if m == nil {
			return nil
		}
		inner = append(inner, strings.TrimSpace(m[1]))
	}
	if len(inner) == 0 {
		return nil
	}
	at := &richtext.Attachment{Name: "paragraphs", Data: &richtext.RawHTMLText{Text: strings.TrimRight(text, "\n")}}
	at.Element = func(width float32) ui.Element {
		size := currentMathFace.size
		if size <= 0 {
			size = 16
		}
		column := ui.Column().Style(s.Width(s.Fill), s.Gap(6))
		column.Children(func() {
			for _, line := range inner {
				text := displayMarkdown(line)
				if strings.TrimSpace(text) == "" {
					continue
				}
				doc := richtext.NewDocument(richtext.ParseMarkdown(text))
				richtext.EditorBase(doc, richtext.EditorOptions{
					ReadOnly: true, Font: currentMathFace.font, FontSize: size, LineHeight: 1.3,
					Theme: textTheme(richtext.Theme{Text: bodyInk, Link: linkInk, Checkbox: green, Highlight: markFill}),
				}).Style(s.Grow(0), s.Width(s.Fill), s.Height(s.Auto), s.MinHeight(0), s.Background(s.Transparent))
			}
		})
		return column
	}
	return at
}
