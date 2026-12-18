package main

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// errPreviewImage is what the view is told when a file exists but cannot be
// decoded; it shows the image's description instead.
var errPreviewImage = errors.New("无法读取图片")

// The preview shows what the original's WKWebView shows. The original renders
// through markdown-it plus highlight/KaTeX/Mermaid plugins; this version uses
// MyGo's own Markdown view, which is CommonMark with GitHub's extensions
// (tables, task lists, autolinks, alerts), footnotes and TeX math — parsed in
// Go, painted by the GPU UI, with no web view in between.
//
// The editor beside it stays the rich-text document, and the note's bytes stay
// the source of truth: this view only reads the Markdown it is given.

// markdownOptions is how the preview draws: the same text face, size, line
// height and code face the settings give the reader, our palette, and every
// extension the parser has.
func (a *notebookApp) markdownOptions(notePath, face string, size float32, p preferences) *markdown.Options {
	code := ""
	if p.CodeFont != "" && p.CodeFont != "跟随正文" {
		code = p.CodeFont
	}
	lineHeight := float32(p.LineHeight)
	if lineHeight <= 0 {
		lineHeight = 1.3
	}
	theme := &markdown.Theme{
		Font: face, CodeFont: code, FontSize: size, LineHeight: lineHeight,
		Text: bodyInk, Muted: markerInk, Link: linkInk, Strong: goldInk,
		Code: goldInk, QuoteBar: quoteBarInk, QuoteText: inkQuiet,
		Mark: markFill, Checkbox: green,
	}
	// Headings carry the editor's title purple, as textTheme gives the
	// richtext editor, so the preview and the export read alike.
	for i := range theme.Headings {
		theme.Headings[i].Color = titleInk
	}
	return &markdown.Options{
		Theme: theme,
		// GitHub's Markdown and math, single dollars too: $x^2$ is a formula,
		// $5 and $6 stay money (ExtDollarMath's own guard).
		Extensions: parser.Default | parser.ExtDollarMath,
		// A fence may name lines to walk through; those show on a band.
		CodeBlock: a.codeBlock,
		// A display formula is laid out as TeX lays it out; a formula within
		// the text is an object of the line, with the depth a stacked fraction
		// hangs below the baseline.
		Math:       a.mathBlock,
		InlineMath: a.mathInline,
		// Diagrams the guides draw are drawn here, in Go; anything else the
		// language names falls back to the code block the view draws.
		Code: map[string]func(b *markdown.CodeBlockView){
			"mermaid":  a.mermaidDiagram,
			"markmap":  a.markmapDiagram,
			"plantuml": a.plantumlDiagram,
		},
		// The original's webview resolves an image against the note's folder
		// and the library root, and never fetches one from the network; so
		// does this, on the goroutine the view asks on.
		LoadImage: func(ref string) (ui.ImageSource, error) {
			// The original's webview fetches a picture a note links to; so does
			// this one, once, keeping it (see preview_net_images.go).
			if isRemoteImageRef(ref) {
				loaded := loadRemoteImage(ref)
				if loaded.bitmap == nil {
					return nil, errors.New(loaded.err)
				}
				return loaded.bitmap, nil
			}
			abs, err := a.resolvePreviewImagePath(notePath, ref)
			if err != nil {
				return nil, err
			}
			loaded := decodePreviewImage(abs)
			if loaded.bitmap == nil {
				return nil, errPreviewImage
			}
			return loaded.bitmap, nil
		},
	}
}

// previewNative draws one note with the app's own Go Markdown renderer, skipping
// the reading web view. Exports call it offscreen: a web view is a native view
// a tester's picture cannot hold.
func (a *notebookApp) previewNative(n *editorSession) {
	_, body := splitFrontmatter(n.body())
	p := a.workspace.prefs.Peek()
	a.markdownPreview(n, body, "笔记预览", previewFontOf(p), previewSizeOf(p), p, 0, 0, 0)
}

// markdownPreview draws one note's Markdown as the reading view. A line that is
// only an image reference is drawn as its own block, the way the original's
// webview shows it between paragraphs: the view loads images after its first
// layout, and a picture there would otherwise paint over the footnotes below it.
//
// A task ticked here is written into the note: the view reports the block's own
// line, and the block says where it starts, so the note's line follows.
func (a *notebookApp) markdownPreview(n *editorSession, body, label, face string, size float32, p preferences, padV, padH, capW float32) {
	maxWidth := previewWidthOf(p)
	blocks := splitPreviewBlocks(body)
	column := func(style ...s.Attr) {
		ui.Column().Style(style...).Children(func() {
			for _, block := range blocks {
				if block.ref != "" {
					a.previewImageBlock(n.path, block, maxWidth)
					continue
				}
				opts := a.markdownOptions(n.path, face, size, p)
				start, session := block.line, n
				opts.OnTask = func(line int, checked bool) {
					a.togglePreviewTask(session, start+line-1, checked)
				}
				markdown.View(displayFenceSpec(block.text), opts)
			}
		})
	}
	// No scroll bar stands in the reading view: it scrolls as it always does,
	// by wheel or trackpad, only the bar stays out of the margin.
	ui.ScrollView().Label(label).Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(12+padV, 32+padH)).Children(func() {
		if capW > 0 {
			// The reading column keeps the width the settings choose, centred
			// in the pane, as the web page does (render_mount.go): the scroll
			// container itself runs to the pane's edges, so its bar stands at
			// the pane's edge.
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
				column(s.Width(s.Fill), s.MaxWidth(capW), s.Gap(12))
			})
			return
		}
		column(s.Width(s.Fill), s.Gap(12))
	})
}

// displayFenceSpec is displayMarkdown for the reading view, where a fence keeps
// its line spec: the code block reads it to band the lines it names.
func displayFenceSpec(text string) string {
	// The reading view lays out <sub> and <sup> itself (MyGo's markdown spans
	// shift the baseline), so a script the font has no character for is kept
	// as markup rather than flattened.
	// A fence with no language whose text is a mermaid diagram is named, as the
	// editor names it: the reading view draws by the language.
	return nameBareMermaidFence(inlineMath(emojiShortcodes(htmlSubsetForView(stripHTMLComments(text)))))
}
