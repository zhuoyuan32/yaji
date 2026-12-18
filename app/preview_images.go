package main

import (
	"bufio"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// The original previews a note in a WKWebView, so `![](...)` shows its image
// inline. Native draws no HTML: the preview keeps the text in the editor and
// shows each image reference as its own block between the paragraphs.

var previewImageRef = regexp.MustCompile(`^!\[([^\]]*)\]\(\s*<?([^)>]+)>?\s*\)$`)

// previewInlineRef is an image reference inside a line of text: the original's
// webview shows it there, so a paragraph like `照片：![](i/a.png) 结尾` is cut
// into its text, the picture and the rest.
var previewInlineRef = regexp.MustCompile(`!\[([^\]]*)\]\(\s*<?([^)>]+)>?\s*\)`)

// htmlImageTag matches one image tag on a line of its own.
var htmlImageTag = regexp.MustCompile(`(?is)<img\b[^>]*>`)

// previewBlock is one piece of the preview: a run of Markdown, or an image.
// line is where the run starts in the body, from 1, so a task ticked in the
// reading view can be traced back to the note's own line.
type previewBlock struct {
	text string
	ref  string
	alt  string
	// width is what an `<img width="…">` asks for, in DIPs; zero for a
	// picture that asks for no width of its own.
	width int
	line  int
}

// htmlImageLine reads a line that is only an `<img>` tag: its source and its
// alternative text, the way the reading view shows it.
func htmlImageLine(line string) (previewBlock, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(strings.ToLower(trimmed), "<img") || !strings.HasSuffix(trimmed, ">") {
		return previewBlock{}, false
	}
	if htmlImageTag.FindString(trimmed) != trimmed {
		return previewBlock{}, false
	}
	var b previewBlock
	if m := htmlAttrSrc.FindStringSubmatch(trimmed); m != nil {
		b.ref = strings.TrimSpace(m[1])
	}
	if m := htmlAttrAlt.FindStringSubmatch(trimmed); m != nil {
		b.alt = strings.TrimSpace(m[1])
	}
	// An image tag with no alternative text has no caption: the original's
	// webview shows the picture alone. Its width is the one it asks for.
	if m := htmlAttrWidth.FindStringSubmatch(trimmed); m != nil {
		b.width = atoiOr0(strings.TrimSuffix(strings.TrimSpace(m[1]), "px"))
	}
	if b.ref == "" {
		return previewBlock{}, false
	}
	return b, true
}

// atoiOr0 reads a width the way a webview does: digits, or 0 for anything else.
func atoiOr0(text string) int {
	n := 0
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return 0
		}
		n = n*10 + int(text[i]-'0')
		if n > 100000 {
			return 0
		}
	}
	return n
}

// splitPreviewBlocks cuts the body at lines that are only an image reference.
// Everything else stays in text runs, so the editor renders it as before.
func splitPreviewBlocks(body string) []previewBlock {
	var blocks []previewBlock
	var run []string
	runLine := 0
	flush := func() {
		text := strings.Trim(strings.Join(run, "\n"), "\n")
		if strings.TrimSpace(text) != "" {
			blocks = append(blocks, previewBlock{text: text, line: runLine})
		}
		run = nil
		runLine = 0
	}
	scanner := bufio.NewScanner(strings.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	number := 0
	for scanner.Scan() {
		number++
		line := scanner.Text()
		if m := previewImageRef.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			flush()
			blocks = append(blocks, previewBlock{ref: strings.TrimSpace(m[2]), alt: m[1], line: number})
			continue
		}
		// A line that is only an `<img>` tag is a picture of its own too, as the
		// original's webview shows it: the tag would otherwise reach the view
		// inside a paragraph, where a picture loaded after the first layout
		// paints over the text below it.
		if img, ok := htmlImageLine(line); ok {
			flush()
			img.line = number
			blocks = append(blocks, img)
			continue
		}
		// A picture inside a line of text is drawn where it stands: the text
		// before it, the picture, then the text after it, which goes on with
		// the lines below. Both Markdown image refs and raw <img> tags count;
		// a list item, quote or table row is left as written so its structure
		// is not broken apart by the split.
		if !structuredPreviewLine(line) {
			if parts := splitInlineImages(line); len(parts) > 0 {
				flush()
				for i, part := range parts {
					// The text after the last image continues with the lines
					// below instead of standing as a paragraph of its own.
					if i == len(parts)-1 && part.ref == "" {
						run = append(run, part.text)
						if runLine == 0 {
							runLine = number
						}
						continue
					}
					if part.ref == "" && strings.TrimSpace(part.text) == "" {
						continue
					}
					part.line = number
					blocks = append(blocks, part)
				}
				continue
			}
		}
		if runLine == 0 && strings.TrimSpace(line) != "" {
			runLine = number
		}
		run = append(run, line)
	}
	flush()
	return blocks
}

// structuredPreviewLine reports whether a line is a list item, a quote or a
// table row: those keep their Markdown whole instead of being cut at an
// inline image.
func structuredPreviewLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "|") || strings.HasPrefix(trimmed, ">") {
		return true
	}
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
		return true
	}
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	return i > 0 && i < len(trimmed) && (trimmed[i] == '.' || trimmed[i] == ')') && i+1 < len(trimmed) && trimmed[i+1] == ' '
}

// splitInlineImages cuts a line at its inline images, Markdown refs and raw
// <img> tags alike, in the order they stand. A text piece is a paragraph of
// its own; an image piece carries its ref, alt and asked width.
func splitInlineImages(line string) []previewBlock {
	type match struct {
		start, end int
		block      previewBlock
	}
	var matches []match
	for _, m := range previewInlineRef.FindAllStringSubmatchIndex(line, -1) {
		matches = append(matches, match{start: m[0], end: m[1], block: previewBlock{
			ref: strings.TrimSpace(line[m[4]:m[5]]), alt: line[m[2]:m[3]],
		}})
	}
	for _, loc := range htmlImageTag.FindAllStringIndex(line, -1) {
		tag := line[loc[0]:loc[1]]
		var b previewBlock
		if m := htmlAttrSrc.FindStringSubmatch(tag); m != nil {
			b.ref = strings.TrimSpace(m[1])
		}
		if m := htmlAttrAlt.FindStringSubmatch(tag); m != nil {
			b.alt = strings.TrimSpace(m[1])
		}
		if m := htmlAttrWidth.FindStringSubmatch(tag); m != nil {
			b.width = atoiOr0(strings.TrimSuffix(strings.TrimSpace(m[1]), "px"))
		}
		if b.ref != "" {
			matches = append(matches, match{start: loc[0], end: loc[1], block: b})
		}
	}
	if len(matches) == 0 {
		return nil
	}
	for i := 1; i < len(matches); i++ {
		for j := i; j > 0 && matches[j].start < matches[j-1].start; j-- {
			matches[j], matches[j-1] = matches[j-1], matches[j]
		}
	}
	var parts []previewBlock
	cursor := 0
	for _, m := range matches {
		if before := strings.TrimSpace(line[cursor:m.start]); before != "" {
			parts = append(parts, previewBlock{text: before})
		}
		parts = append(parts, m.block)
		cursor = m.end
	}
	if after := strings.TrimSpace(line[cursor:]); after != "" {
		parts = append(parts, previewBlock{text: after})
	}
	return parts
}

// previewImage is a decoded image kept between frames.
type previewImage struct {
	bitmap *ui.Bitmap
	width  int
	height int
	err    string
	// bytes is what a fetched picture arrived as, so that it can be kept in
	// the disk cache; a picture read from a file leaves it nil.
	bytes []byte
}

// resolvePreviewImagePath finds the file an image reference names. A note names
// its images the way the original's webview does: /i/x.png is the library
// root's i/, ../i/x.png is the folder above this note's. Remote references and
// paths outside the library are refused, as the original never fetches one.
func (a *notebookApp) resolvePreviewImagePath(notePath, ref string) (string, error) {
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return "", errors.New("不显示网络图片：" + ref)
	}
	ref = strings.TrimPrefix(ref, "/")
	candidates := []string{ref}
	if base := filepath.Dir(notePath); base != "." {
		candidates = append([]string{filepath.Join(base, ref)}, candidates...)
	}
	for _, candidate := range candidates {
		rel := filepath.Clean(strings.TrimPrefix(candidate, "./"))
		abs, err := a.lib.path(rel)
		if err != nil {
			continue
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			continue
		}
		return abs, nil
	}
	return "", errors.New("找不到图片：" + ref)
}

// decodePreviewImage reads and decodes one file.
func decodePreviewImage(abs string) previewImage {
	f, err := os.Open(abs)
	if err != nil {
		return previewImage{err: "无法读取图片：" + filepath.Base(abs)}
	}
	defer f.Close()
	img, _, decodeErr := image.Decode(f)
	if decodeErr != nil {
		return previewImage{err: "无法读取图片：" + filepath.Base(abs)}
	}
	return previewImage{bitmap: ui.NewBitmap(img), width: img.Bounds().Dx(), height: img.Bounds().Dy()}
}

// loadPreviewImage resolves an image reference and decodes it once, keeping the
// bitmap between frames.
func (a *notebookApp) loadPreviewImage(notePath, ref string) previewImage {
	// A picture on the network is read the way the original's webview reads it.
	if isRemoteImageRef(ref) {
		return loadRemoteImage(ref)
	}
	abs, err := a.resolvePreviewImagePath(notePath, ref)
	if err != nil {
		return previewImage{err: err.Error()}
	}
	info, statErr := os.Stat(abs)
	if statErr != nil {
		return previewImage{err: "找不到图片：" + ref}
	}
	key := abs + "|" + info.ModTime().String() + "|" + itoa(int(info.Size()))
	if cached, ok := a.previewImages[key]; ok {
		return cached
	}
	loaded := decodePreviewImage(abs)
	if loaded.bitmap == nil {
		return loaded
	}
	a.previewImages[key] = loaded
	return loaded
}

// previewText renders one run of Markdown in the read-only editor.
func (a *notebookApp) previewTextWith(text, label, face string, size float32, p preferences) {
	body := text
	doc := richtext.NewDocument(richtext.ParseMarkdown(body))
	// Code follows the text face unless the settings name another one.
	code := ""
	if p.CodeFont != "" && p.CodeFont != "跟随正文" {
		code = p.CodeFont
	}
	richtext.EditorBase(doc, richtext.EditorOptions{
		Label: label, ReadOnly: true, NoScrollbar: true, Font: face, FontSize: size, LineHeight: float32(p.LineHeight),
		Theme: textTheme(richtext.Theme{Text: bodyInk, Link: linkInk, Checkbox: green, Highlight: markFill, CodeFont: code, ParagraphSpacing: .65}),
	}).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(white), s.TextColor(bodyInk))
}

// previewImageBlock draws one image, capped to the preview width and keeping
// its own proportions, with its alternative text under it.
func (a *notebookApp) previewImageBlock(notePath string, block previewBlock, maxWidth float32) {
	loaded := a.loadPreviewImage(notePath, block.ref)
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Start)).Children(func() {
		if loaded.bitmap == nil {
			ui.Text(loaded.err).Style(s.FontSize(12), s.TextColor(settingsNoteColor), s.Width(s.Fill))
			return
		}
		width := float32(loaded.width)
		if block.width > 0 {
			// The tag asked for a width, as the original's webview honours.
			width = min(float32(block.width), maxWidth)
		} else if width > maxWidth || width == 0 {
			width = maxWidth
		}
		// A press zooms the picture, as the original's lightense does.
		ui.Image(loaded.bitmap).OnClick(func() { a.openLightbox(loaded, block.alt) }).Style(
			s.Width(width), s.MaxWidth(maxWidth), s.Radius(6), s.AspectRatio(float32(loaded.width)/float32(loaded.height)), s.Cursor(s.CursorPointer))
		if block.alt != "" {
			ui.Text(block.alt).Style(s.FontSize(12), s.TextColor(settingsNoteColor))
		}
	})
}

// previewWithImages lays the runs and images out in one scrolling column.
func (a *notebookApp) previewWithImages(notePath string, blocks []previewBlock, label, face string, size float32, p preferences, maxWidth float32) {
	ui.ScrollView().Label(label).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(12, 32), s.Gap(10)).Children(func() {
		for _, block := range blocks {
			if block.ref != "" {
				a.previewImageBlock(notePath, block, maxWidth)
				continue
			}
			a.previewTextWith(block.text, label, face, size, p)
		}
	})
}
