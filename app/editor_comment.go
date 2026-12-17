package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A comment in a note is nothing a reader sees: the original's webview draws
// none of them, and a deck's directives — `<!-- .slide: data-background="…" -->`,
// `<!-- .element: class="fragment" -->` — are comments too. The editor drew
// them as the text they are written with, which put their markup in the middle
// of a bullet; it draws them at no width at all instead, and Markdown writes
// them back, so the note keeps its bytes and its deck keeps its directives.
func init() {
	richtext.InlineComment = commentAttachment
}

// isCommentBlock reports whether a block of raw HTML is nothing but a comment:
// a note's `<!-- .slide: … -->` stands on a line of its own, and the reader
// hands a block to HTMLBlock before it cuts it into paragraphs.
func isCommentBlock(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, "<!--") && strings.HasSuffix(t, "-->")
}

// commentAttachment is a comment as the editor holds it: nothing to draw, and
// the comment itself to write back.
func commentAttachment(text string) *richtext.Attachment {
	at := &richtext.Attachment{Name: "comment", Data: &richtext.CommentText{Text: text}}
	at.Element = func(width float32) ui.Element {
		return ui.Box().Style(s.Width(0), s.Height(0), s.MinWidth(0))
	}
	return at
}
