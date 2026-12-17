package richtext

import "strings"

// FenceBlock, when set, turns a fence whose info and text it answers for into
// one block instead of a block of code: the fence's paragraphs become a
// paragraph holding the block alone, whose Attachment the app fills in
// (Element draws it, Data holds the FenceText it was made of). Such a
// paragraph is a block, as blockAttachment says, so the editor draws the
// element as wide as the text is and as high as the element is, one
// character the caret steps over and the app's to draw.
//
// Markdown writes the fence back as it was, so a note an app shows as a
// drawing keeps its bytes. Set it before parsing a note; nil keeps the
// framework's own blocks of code, editable line by line.
var FenceBlock func(info, text string) *Attachment

// FenceText is the data of the attachment of a block a fence was made into:
// the fence's info and its text, Markdown's to write back and the app's to
// draw from. A nil attachment is what FenceBlock returns for a fence it does
// not draw, which stays a block of code.
type FenceText struct {
	// Info is the fence's info, after the three backticks: its language,
	// as mermaid or plantuml.
	Info string
	// Text is the fence's lines, joined by newlines, without the last one.
	Text string
}

// Markdown returns the fence as Markdown wrote it.
func (f *FenceText) Markdown() string {
	var b strings.Builder
	b.WriteString("```")
	b.WriteString(f.Info)
	b.WriteByte('\n')
	if f.Text != "" {
		b.WriteString(f.Text)
		b.WriteByte('\n')
	}
	b.WriteString("```")
	return b.String()
}

// MathInline, when set, makes TeX an attachment of the app's instead of the
// run of text it is: the block an inline widget shows, as a formula drawn or
// a glyph the editor lays out at the width it measured. The attachment's Data
// is the MathText it was made of, which Markdown writes back as the dollars it
// was written with, so a note keeps its bytes.
//
// The app sizes an inline attachment itself (Width and Height), as ui.TextSize
// measures the text it draws; a display formula, on its own lines, may give an
// Element instead, and the editor draws it as wide as the text and as high as
// the element.
var MathInline func(tex string, display bool) *Attachment

// InlineScript, when set, makes an HTML sub- or superscript an attachment of
// the app's: `<sub>2</sub>`, as the guide's water formula writes it. The
// editor's runs carry no baseline of their own, so a run lowered or raised
// below the line cannot be one of them; the app draws the marked text as an
// inline object at the size and the rise it needs. The attachment's Data is
// the ScriptText it was made of, which Markdown writes back as the tags it
// was written with, so a note keeps its bytes.
var InlineScript func(tag, text string) *Attachment

// ScriptText is the data of the attachment a sub- or superscript was made
// into: the tag, `sub` or `sup`, and what stood between the tags.
type ScriptText struct {
	Tag  string
	Text string
}

// Markdown returns the text as the tags it was written with.
func (s *ScriptText) Markdown() string {
	return "<" + s.Tag + ">" + s.Text + "</" + s.Tag + ">"
}

// InlineFootnote, when set, makes a footnote reference `[^label]` an attachment
// of the app's, as InlineScript does for a sub- or superscript: the mark is
// small and raised, and a run of the editor's carries no baseline to raise. The
// attachment's Data is the FootnoteText it was made of, which Markdown writes
// back as the reference the note wrote.
var InlineFootnote func(label string) *Attachment

// FootnoteText is the data of the attachment a footnote reference was made
// into: the label between the brackets.
type FootnoteText struct {
	Label string
}

// Markdown returns the reference as it was written.
func (f *FootnoteText) Markdown() string {
	return "[^" + f.Label + "]"
}

// InlineComment, when set, makes an HTML comment `<!-- … -->` an attachment of
// the app's: a browser shows a comment as nothing, and the editor showed the
// note's Reveal directives (`<!-- .element: … -->`) as the text they are. The
// attachment's Data is the CommentText it was made of, which Markdown writes
// back as the comment the note wrote.
var InlineComment func(text string) *Attachment

// CommentText is the data of the attachment an HTML comment was made into: the
// comment with the markers it was written with, and whether the note went on
// without a blank line after it — a directive written right above the slide it
// applies to is.
type CommentText struct {
	Text  string
	Tight bool
}

// Markdown returns the comment as it was written.
func (c *CommentText) Markdown() string { return c.Text }

// HTMLBlock, when set, hands a block of raw HTML to the app before the reader's
// own pass over it: a block the app lays out itself — a Reveal flex row of
// columns, say — becomes the attachment it returns, and nil leaves the block to
// the reader.
var HTMLBlock func(text string) *Attachment

// RawHTMLText is the data of an attachment an HTML block was made into: the
// block as it was written, which Markdown writes back.
type RawHTMLText struct {
	Text string
}

// Markdown returns the block as it was written.
func (r *RawHTMLText) Markdown() string { return r.Text }

// MathText is the data of the attachment a formula was made into: its TeX and
// whether it was written between $$ (or \[ \]) on its own lines.
type MathText struct {
	TeX     string
	Display bool
	// OwnLines keeps a display formula whose dollars stand on lines of their
	// own — "$$" over the TeX, "$$" under it — as the note wrote it, rather
	// than pulling it onto one line: a note keeps its bytes, and a note that
	// wrote its formula across lines still opens in the editor.
	OwnLines bool
}

// Markdown returns the TeX as it was written.
func (m *MathText) Markdown() string {
	if m.Display && m.OwnLines {
		return "$$\n" + m.TeX + "\n$$"
	}
	if m.Display {
		return "$$" + m.TeX + "$$"
	}
	return "$" + m.TeX + "$"
}
