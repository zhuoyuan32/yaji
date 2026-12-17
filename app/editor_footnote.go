package main

import (
	"strings"

	"github.com/egoist/mygo/ui/richtext"
)

// A note may write a footnote, as the guide's last paragraph does:
// `[^1]`. The reading view is a browser and shows the mark as a superscript
// number with the definitions gathered under a rule at the end of the note; the
// editor's runs carry no baseline, so the app draws the mark itself — smaller
// and raised, like the superscript of an HTML note (vendor patch 15).

func init() {
	richtext.InlineFootnote = footnoteAttachment
}

// footnoteAttachment is the box a `[^label]` takes: the label set as a
// superscript, in the same box a `<sup>…</sup>` takes.
func footnoteAttachment(label string) *richtext.Attachment {
	if strings.TrimSpace(label) == "" {
		return nil
	}
	return scriptAttachmentInk("sup", strings.TrimSpace(label), green)
}
