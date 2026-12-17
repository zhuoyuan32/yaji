package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Preserve frontmatter byte-for-byte, including CRLF and the separator newline.
func splitFrontmatter(raw string) (string, string) {
	normal := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normal, "---\n") {
		return "", raw
	}
	offset := strings.Index(raw, "\n") + 1
	for offset < len(raw) {
		end := strings.Index(raw[offset:], "\n")
		if end < 0 {
			end = len(raw)
		} else {
			end += offset + 1
		}
		line := strings.TrimRight(raw[offset:end], "\r\n")
		if line == "---" || line == "..." {
			return raw[:end], raw[end:]
		}
		offset = end
	}
	return "", raw
}

type editorSession struct {
	path, revision, original, prefix string
	doc                              *richtext.Document
	// ed is the editor element the session shows, so commands can focus it;
	// edLive says it has been made at least once.
	ed             ui.Element
	edLive         bool
	source         bool
	dirty          bool
	focused        bool
	observed       uint64
	generation     uint64
	pending        *saveJob
	draftID        string
	recoveredDraft *draftRecord
	// plain is the text as observe() last saw it: a version that leaves it
	// as it was is the source view's own colouring, a repaint and not an edit.
	plain string
}

type saveJob struct {
	done       chan struct{}
	result     snapshot
	err        error
	generation uint64
	applied    bool
}

func newSession(path string, snap snapshot) *editorSession {
	prefix, body := splitFrontmatter(snap.Body)
	// Footnote definitions read at the foot of the note, as the reading view
	// shows them, wherever the note wrote them.
	body = hoistFootnotes(body)
	// A column layout is handed to the reader whole (columnsToFences), so the
	// note is compared with what was read, not with what the editor was given.
	written := body
	body = columnsToFences(body)
	parsed := richtext.ParseMarkdown(body)
	// Conservative: even unsupported HTML, link syntax and whitespace remain
	// in the source editor unless the user explicitly chooses rich text.
	source := strings.TrimSpace(parsed.Markdown()) != strings.TrimSpace(written)
	doc := richtext.NewDocument(parsed)
	if source {
		doc = richtext.NewDocument(richtext.NewText(snap.Body))
		// The source view shows the Markdown itself: it paints what the
		// Markdown means, as the original's editor does.
		sourceColor(doc)
	}
	doc.SetSelection(0, 0)
	return &editorSession{path: path, revision: snap.Revision, original: snap.Body, prefix: prefix, doc: doc, source: source, observed: doc.Version(), plain: doc.Text().PlainText()}
}

// noteTitleOf is the name a note shows: its file name without the extension.
func noteTitleOf(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func (n *editorSession) body() string {
	if !n.dirty {
		return n.original
	}
	body := n.doc.Text().PlainText()
	if !n.source {
		body = n.prefix + n.doc.Text().Markdown()
	}
	// A file that ended with a newline keeps one: an edit does not take the
	// last byte off a note.
	if strings.HasSuffix(n.original, "\n") && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return body
}

func (n *editorSession) observe() bool {
	v := n.doc.Version()
	if v == n.observed {
		return false
	}
	n.observed = v
	plain := n.doc.Text().PlainText()
	if n.source {
		if plain == n.plain {
			// The colouring changed the runs and not the text: the editor
			// repaints it, and nothing is written.
			return false
		}
		n.plain = plain
		sourceColor(n.doc)
		n.observed = n.doc.Version()
	} else {
		n.plain = plain
	}
	n.generation++
	n.dirty = true
	return true
}

func (n *editorSession) toggleMode() {
	raw := n.body()
	if n.source {
		n.prefix, raw = splitFrontmatter(raw)
		n.doc = richtext.NewDocument(richtext.ParseMarkdown(raw))
	} else {
		n.doc = richtext.NewDocument(richtext.NewText(raw))
	}
	n.source = !n.source
	if n.source {
		// Entering the source view: the Markdown is painted, not read.
		sourceColor(n.doc)
	}
	n.doc.SetSelection(0, 0)
	n.observed = n.doc.Version()
	n.plain = n.doc.Text().PlainText()
	// Mode changes alone do not rewrite disk. If a dirty buffer is converted,
	// the user has explicitly chosen the target editor and its Markdown codec.
}
