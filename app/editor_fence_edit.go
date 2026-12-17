package main

import (
	"strings"

	"github.com/egoist/mygo/ui/richtext"
)

// editFence writes text into the fence of a drawing and lays the note out
// again: the block is drawn from the new source, and the note saves the fence
// as it now reads.
//
// The fence is replaced in the note's own text, not rebuilt from its document:
// a document's Markdown normalises what the note wrote by hand (a list's
// indentation, a table's rule), and editing one drawing must not rewrite the
// rest of the file.
func (a *notebookApp) editFence(f *richtext.FenceText, text string) bool {
	n := a.current.Peek()
	if f == nil || n == nil || n.source || n.doc == nil {
		return false
	}
	text = strings.TrimRight(text, "\n")
	if text == f.Text {
		return true
	}
	ordinal := fenceOrdinal(n.doc.Text(), f)
	old := f.Markdown()
	f.Text = text
	fresh := f.Markdown()
	body := n.body()
	if next, ok := replaceOccurrence(body, old, fresh, ordinal); ok {
		body = next
	} else {
		// The note's text is not what its document writes (it was edited but
		// not saved yet): write the whole note back instead.
		body = n.doc.Text().Markdown()
		if strings.HasSuffix(n.original, "\n") && !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
	}
	n.doc = richtext.NewDocument(richtext.ParseMarkdown(body))
	// A note that ended with a newline keeps it: the parser drops the empty
	// paragraph at the end.
	if strings.HasSuffix(body, "\n") && !strings.HasSuffix(n.doc.Text().PlainText(), "\n") {
		end := n.doc.Text().Len()
		n.doc.SetSelection(end, end)
		n.doc.InsertText("\n")
	}
	n.observed = n.doc.Version() + 1
	a.edited(n)
	a.epoch.Update(func(v int) int { return v + 1 })
	return true
}

// fenceOrdinal is which of the document's fences, among those written the same
// way, f is: the first the note's text holds is 0.
func fenceOrdinal(t richtext.Text, f *richtext.FenceText) int {
	old := f.Markdown()
	n := 0
	for _, p := range t.Paragraphs() {
		at := paragraphAttachment(p)
		if at == nil {
			continue
		}
		if at.Data == any(f) {
			return n
		}
		if g, ok := at.Data.(*richtext.FenceText); ok && g.Markdown() == old {
			n++
		}
	}
	return n
}

// replaceOccurrence replaces the nth occurrence of old in s, from 0, and
// reports whether s had it.
func replaceOccurrence(s, old, fresh string, n int) (string, bool) {
	if old == "" || n < 0 {
		return s, false
	}
	from := 0
	for i := 0; ; i++ {
		at := strings.Index(s[from:], old)
		if at < 0 {
			return s, false
		}
		at += from
		if i == n {
			return s[:at] + fresh + s[at+len(old):], true
		}
		from = at + len(old)
	}
}
