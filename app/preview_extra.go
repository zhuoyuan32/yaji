package main

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// lightboxImage is the picture 图片点击放大 shows, with the note's alternative
// text under it.
type lightboxImage struct {
	bitmap        *ui.Bitmap
	alt           string
	width, height int
}

// openLightbox shows one image as large as the window allows. The original uses
// lightense in its webview; this is a plain overlay of ours.
func (a *notebookApp) openLightbox(loaded previewImage, alt string) {
	if loaded.bitmap == nil {
		return
	}
	a.lightboxImage = lightboxImage{bitmap: loaded.bitmap, alt: alt, width: loaded.width, height: loaded.height}
	a.lightbox.Set(true)
}

// lightboxDialog is the reader's zoom: a dark backdrop, the picture, and its
// alternative text. A press outside it, or Escape, closes it.
func (a *notebookApp) lightboxDialog() {
	if a.lightbox == nil {
		return
	}
	ui.DialogBase(a.lightbox, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.8)), s.Align(s.Center), s.Justify(s.Center), s.Padding(28))
		panel.Style(s.Background(s.Transparent), s.Gap(10), s.Align(s.Center), s.MaxWidth(1280))
		img := a.lightboxImage
		if img.bitmap == nil {
			return
		}
		ratio := float32(1)
		if img.height > 0 && img.width > 0 {
			ratio = float32(img.width) / float32(img.height)
		}
		// Fit the window, enlarging a small picture too: this is a zoom.
		const boxW, boxH float32 = 1100, 700
		width := float32(img.width)
		if width <= 0 || width > boxW || ratio*width > boxH {
			width = boxW
			if ratio > 0 && boxW/ratio > boxH {
				width = boxH * ratio
			}
		}
		ui.Image(img.bitmap).Style(s.Width(width), s.MaxWidth(boxW), s.AspectRatio(ratio), s.Radius(10))
		if img.alt != "" {
			ui.Text(img.alt).Style(s.FontSize(12.5), s.TextColor(s.Hex("#EDEDED")))
		}
	})
}

// previewTaskLine is the note's line of a task the reading view reports, which
// numbers the lines of the block it shows. bodyLine is 1-based in the note's
// body, frontmatter excluded; the note's own lines include the frontmatter, so
// the prefix's lines come first.
func previewTaskLine(prefix string, bodyLine int) int {
	if bodyLine < 1 {
		return 0
	}
	return strings.Count(prefix, "\n") + bodyLine
}

// togglePreviewTask flips one task's box in the note and saves it, so a box
// ticked while reading lands in the Markdown, as the original's webview does.
// The editor's document is the note, so it is built again from the new text:
// as a rich document, or as source when the note opened in source mode.
func (a *notebookApp) togglePreviewTask(n *editorSession, bodyLine int, checked bool) {
	if n == nil || n.doc == nil {
		return
	}
	body := strings.TrimPrefix(n.body(), n.prefix)
	lines := strings.Split(body, "\n")
	index := bodyLine - 1
	if index < 0 || index >= len(lines) {
		return
	}
	toggled, ok := toggleTaskMarker(lines[index], checked)
	if !ok {
		return
	}
	lines[index] = toggled
	nextBody := strings.Join(lines, "\n")

	if n.source {
		n.doc = richtext.NewDocument(richtext.NewText(nextBody))
		sourceColor(n.doc)
	} else {
		n.doc = richtext.NewDocument(richtext.ParseMarkdown(nextBody))
	}
	n.doc.SetSelection(0, 0)
	// Make observe() see a change whatever version the new document reports.
	n.observed = n.doc.Version() + 1
	a.edited(n)
}

// toggleTaskMarker rewrites a list item's "[ ]"/"[x]" box. It only touches a
// task line; anything else is left alone and reported as not toggled.
func toggleTaskMarker(line string, checked bool) (string, bool) {
	indent := len(line) - len(strings.TrimLeft(line, " \t"))
	rest := line[indent:]
	if len(rest) < 5 {
		return line, false
	}
	bullet := rest[0]
	if bullet != '-' && bullet != '*' && bullet != '+' {
		return line, false
	}
	if rest[1] != ' ' || rest[2] != '[' || rest[4] != ']' {
		return line, false
	}
	mark := byte(' ')
	if checked {
		mark = 'x'
	}
	updated := line[:indent] + string(bullet) + " [" + string(mark) + "]" + rest[5:]
	return updated, true
}

// emojiRef matches a short code as GitHub's emoji plugin reads it.
var emojiRef = regexp.MustCompile(`:([a-z0-9_+-]+):`)

// emojiShortcodes replaces the short codes the original's emoji plugin knows.
// It runs on the text handed to the reading view, never on the note, and skips
// fenced code, where a short code is code.
func emojiShortcodes(body string) string {
	if !strings.Contains(body, ":") {
		return body
	}
	lines := strings.Split(body, "\n")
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
		lines[i] = emojiRef.ReplaceAllStringFunc(line, func(code string) string {
			if emoji, ok := emojiTable[code[1:len(code)-1]]; ok {
				return emoji
			}
			return code
		})
	}
	return strings.Join(lines, "\n")
}

// emojiTable holds the short codes GitHub's emoji set uses, as readers type
// them. It is deliberately the common ones: an unknown code stays as it is.
var emojiTable = map[string]string{
	"smile": "😄", "smiley": "😃", "grin": "😁", "laughing": "😆", "joy": "😂",
	"rofl": "🤣", "wink": "😉", "blush": "😊", "heart_eyes": "😍", "kissing_heart": "😘",
	"thinking": "🤔", "neutral_face": "😐", "expressionless": "😑", "no_mouth": "😶",
	"sweat_smile": "😅", "sob": "😭", "cry": "😢", "angry": "😠", "rage": "😡",
	"scream": "😱", "fearful": "😨", "sleeping": "😴", "yum": "😋", "sunglasses": "😎",
	"confused": "😕", "worried": "😟", "hugs": "🤗", "shrug": "🤷", "facepalm": "🤦",
	"thumbsup": "👍", "+1": "👍", "thumbsdown": "👎", "-1": "👎", "ok_hand": "👌",
	"clap": "👏", "pray": "🙏", "muscle": "💪", "wave": "👋", "point_right": "👉",
	"eyes": "👀", "heart": "❤️", "broken_heart": "💔", "sparkles": "✨", "star": "⭐",
	"star2": "🌟", "fire": "🔥", "boom": "💥", "zap": "⚡", "bulb": "💡",
	"rocket": "🚀", "tada": "🎉", "gift": "🎁", "trophy": "🏆", "medal": "🏅",
	"warning": "⚠️", "exclamation": "❗", "question": "❓", "no_entry": "⛔", "white_check_mark": "✅",
	"heavy_check_mark": "✔️", "x": "❌", "red_circle": "🔴", "green_circle": "🟢", "blue_circle": "🔵",
	"memo": "📝", "pencil2": "✏️", "pushpin": "📌", "paperclip": "📎", "calendar": "📅",
	"clock1": "🕐", "hourglass": "⌛", "coffee": "☕", "beer": "🍺", "cake": "🍰",
	"apple": "🍎", "sunny": "☀️", "cloud": "☁️", "umbrella": "☂️", "snowflake": "❄️",
	"cat": "🐱", "dog": "🐶", "panda_face": "🐼", "bug": "🐛", "seedling": "🌱",
	"book": "📖", "books": "📚", "computer": "💻", "phone": "☎️", "key": "🔑",
	"lock": "🔒", "unlock": "🔓", "link": "🔗", "mag": "🔍", "chart_with_upwards_trend": "📈",
	"100": "💯", "ok": "🆗", "new": "🆕", "top": "🔝", "soon": "🔜",
}
