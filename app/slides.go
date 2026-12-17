package main

import (
	"bufio"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Slides are the sections of a note separated by a line of three dashes, as
// Reveal.js — the original's ppt.html — reads them. The front matter is not a
// slide, and an empty section adds none.

// slideBodies cuts a note body into its slides. A note without a separator is one
// slide: the whole body.
func slideBodies(body string) []string {
	var slides []string
	var current []string
	flush := func() {
		text := strings.Trim(strings.Join(current, "\n"), "\n")
		if strings.TrimSpace(text) != "" {
			slides = append(slides, text)
		}
		current = nil
	}
	scanner := bufio.NewScanner(strings.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "---" {
			flush()
			continue
		}
		current = append(current, line)
	}
	flush()
	if len(slides) == 0 {
		// An empty note is one empty slide rather than none: the deck still has
		// a page, as the original's does.
		slides = append(slides, "")
	}
	return slides
}

// isDeckNote reports whether a note is a deck: the original splits one into
// slides on a line of three dashes, and refuses to present a note without one.
func isDeckNote(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimSpace(line) == "---" {
			return true
		}
	}
	return false
}

// noteSlides is the slides of a note: its front matter is metadata, not a slide.
func noteSlides(noteBody string) []string {
	_, body := splitFrontmatter(noteBody)
	return slideBodies(body)
}

// slideDeck is the presentation: one slide at a time, with the arrows that page
// through the note's sections and the count, as the original's Reveal deck shows.
func (a *notebookApp) slideDeck(n *editorSession) {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Height(s.Fill), s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			slides := noteSlides(n.body())
			index := a.presentSlide.Get()
			if index >= len(slides) {
				index = len(slides) - 1
			}
			if index < 0 {
				index = 0
			}
			// The slide fills the screen and moves the way the note asks — a
			// slide, a fade, a zoom, or nothing — over the time Reveal gives it;
			// the arrows and the progress bar float over it.
			cfg := deckConfigFor(slides[index], deckConfigOf(n.body()))
			ui.Box().Style(
				s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Clip),
				// Only the pose animates: sinking the whole slide's opacity put
				// the text on screen at whatever the last frame's alpha was, and
				// a slide must never be unreadable mid-transition.
				ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: cfg.Speed, Ease: ui.EaseOut}}),
				s.Pose(func() s.Transform { return a.deckShift.Get() }),
			).Children(func() {
				a.slideBody(n, slides[index], deckTextSize(a.slideSize()), a.presentStep.Get(), cfg)
			})
			// Reveal's progress bar and arrows float above the slide rather
			// than moving with it, and the note may hide either.
			a.deckChrome(index, len(slides), cfg, a.slideIsDark(slides[index]))
			// B blacks the deck out, and nothing else of it shows.
			if a.deckPaused != nil && a.deckPaused.Get() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(30),
					s.Background(s.Hex("#000000"))).Children(func() {})
				return
			}
			// The outline is drawn over the slide, inside the window: a dialog
			// window would land off the deck's full-screen Space.
			a.slideOutline(index, slides)
		})
	})
}

// deckChrome draws what floats over the slide, as the original's Reveal page
// draws it: Reveal's progress bar along the bottom edge, its two chevrons in
// the bottom right corner, and the editor's 演示 button — the one button the
// original keeps while presenting — in the top right corner, which ends the
// deck.
func (a *notebookApp) deckChrome(index, total int, cfg deckConfig, dark bool) {
	// Reveal's .progress: three points tall on the bottom edge, the part read
	// so far in the theme's link colour, no track behind it — and it slides to
	// its new length over the transition's time, as Reveal's scaleX does.
	if cfg.Progress {
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(3), s.NoShrink(true)).Children(func() {
			ui.Box().Style(
				s.Width(func() s.Length { return s.Percent(a.deckProgress.Get() * 100) }), s.Height(3), s.Background(green),
				ui.Animate(&ui.Transition{Width: true, Animation: ui.Animation{Duration: cfg.Speed, Ease: ui.EaseOut}}),
			)
		})
	}
	// Reveal's .controls: two chevrons in the corner, the one that leads
	// nowhere as quiet as its disabled class leaves it. A chevron first walks
	// the slide's fragments, as Reveal's do, and moves on when they are all
	// shown.
	if cfg.Controls {
		back := index > 0 || a.presentStep.Peek() > 0
		forward := index < total-1 || a.presentStep.Peek() < slideSteps(slideBlocks(a.presentSlideText()))
		ui.Row().Style(s.Position(s.Absolute), s.Right(20), s.Bottom(8), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			a.slideArrow("‹", back, func() { a.deckPage(-1) })
			a.slideArrow("›", forward, func() { a.deckPage(1) })
		})
	}
	// Reveal's .slide-number, as the original styles it in ppt.html: a pill in
	// the bottom left corner, 24 points in, its count in the page's own ink on
	// a little of the other colour behind it.
	if cfg.SlideNumber != "" {
		count := strconv.Itoa(index+1) + "/" + strconv.Itoa(total)
		if cfg.SlideNumber == "h/v" {
			// This deck has no vertical stacks: every slide is its own column.
			count = strconv.Itoa(index+1) + "/1"
		}
		pill, ink := s.RGBA(0, 0, 0, 0.08), s.Hex("#000000")
		if dark {
			// On a dark slide the original's black on black would vanish: the
			// pill turns to a little white and the count to the slide's ink.
			pill, ink = s.RGBA(255, 255, 255, 0.16), slideInk(true)
		}
		ui.Text(count).Style(s.Position(s.Absolute), s.Left(24), s.Bottom(24), s.NoShrink(true),
			s.FontSize(15), s.TextColor(ink), s.Background(pill), s.Radius(999), s.Padding(4, 12))
	}
	// The original hides the format, preview, list and split buttons while
	// presenting and keeps the presentation one, which is how a deck is left
	// without the keyboard.
	ui.Row().Style(s.Position(s.Absolute), s.Right(22), s.Top(16), s.NoShrink(true)).Children(func() {
		iconButtonActive("presentation", tr("切换演示"), true, a.togglePresentation)
	})
}

// presentSlideText is the slide on screen: what the chrome counts the steps of.
func (a *notebookApp) presentSlideText() string {
	n := a.current.Peek()
	if n == nil {
		return ""
	}
	slides := noteSlides(n.body())
	if len(slides) == 0 {
		return ""
	}
	return slides[clampIndex(a.presentSlide.Peek(), len(slides))]
}

// slideArrow is one of the deck's two chevrons: the brand green while there is
// a slide that way, as light as Reveal's disabled control when there is not.
func (a *notebookApp) slideArrow(glyph string, enabled bool, fn func()) {
	colour := green
	if !enabled {
		colour = s.RGBA(0, 0, 0, 0.18)
	}
	// Reveal's controls are two em of the deck's 42px canvas, which is a
	// chevron about this big; the box is larger still, so the corner is easy
	// to hit.
	b := ui.Button(glyph).OnClick(fn).Style(
		s.Width(52), s.Height(46), s.Radius(6), s.FontSize(40), s.FontWeight(s.Light),
		s.Background(s.Transparent), s.BorderWidth(0), s.TextColor(colour),
		s.Hover(s.TextColor(s.RGBA(40, 120, 90, 0.72))),
	)
	if !enabled {
		b.Disabled(true)
	}
}

// slideSize is the 演示字号 the settings choose.
func (a *notebookApp) slideSize() int {
	size := a.workspace.prefs.Peek().SlideSize
	if size <= 0 {
		return 24
	}
	return size
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// previewText draws one run of Markdown at the presentation's size.
func (a *notebookApp) previewText(text, label string, size float32) {
	p := a.workspace.prefs.Peek()
	a.previewTextWith(text, label, previewFontOf(p), size, p)
}

// The deck moves by Reveal's timing: a slide glides across in 0.32 seconds and
// a fragment comes in over 0.2, both easing out.

// darkSurface reports whether the window is painting dark, which is what the
// deck's own paper follows when a slide asks for no background of its own.
func (a *notebookApp) darkSurface() bool {
	if a.ctx == nil {
		return false
	}
	t := a.ctx.Theme()
	return t != nil && t.Dark
}

// slideCanvas is a slide's paper and whether it needs the deck's light ink. A
// slide that names a `data-background` is measured from that colour; one that
// does not shows the app's own paper, and that colour is a colour of the theme,
// which carries no channels of its own to measure — passing it to darkSlide
// read its empty channels as black and put cream ink on a white page. The
// window's appearance decides for it instead.
func slideCanvas(hex string, windowDark bool) (s.Color, bool) {
	if hex != "" {
		background := s.Hex(hex)
		return background, darkSlide(background)
	}
	return white, windowDark
}

// deckFrameView is the page a slide names as its background, as
// `<!-- .slide: data-background-iframe="https://…" -->` asks: Reveal puts an
// iframe behind the slide, and this deck keeps one web view and points it at
// the address each slide names.
//
// deckFrameView is the web view showing url, made on first use and pointed at
// another address as a slide names one. It is nil where the window cannot make
// one, and the slide keeps its own background.
func (a *notebookApp) deckFrameView(url string) (*mygo.WebView, bool) {
	if a.win == nil || url == "" {
		return nil, false
	}
	if a.deckFrame != nil && a.deckFrameURL == url {
		return a.deckFrame, true
	}
	if a.deckFrame == nil {
		v, err := a.win.NewWebView(mygo.WebViewOptions{BackgroundColor: "#FFFFFF"})
		if err != nil {
			return nil, false
		}
		a.deckFrame = v
	}
	a.deckFrameURL = url
	if err := a.deckFrame.Page().LoadURL(url); err != nil {
		return nil, false
	}
	return a.deckFrame, true
}

// closeDeckFrame puts the deck's background page away as the deck ends, so a
// presentation does not leave a page running behind it.
func (a *notebookApp) closeDeckFrame() {
	if a.deckFrame != nil {
		a.deckFrame.Destroy()
		a.deckFrame = nil
	}
	a.deckFrameURL = ""
}

// slideIsDark reports whether a slide's own paper needs the light ink: its
// background colour, or the middle of its gradient, decides, and a slide that
// names neither follows the window's appearance.
func (a *notebookApp) slideIsDark(slide string) bool {
	dark := a.darkSurface()
	if hex := slideBackground(slide); hex != "" {
		dark = darkSlide(s.Hex(hex))
	}
	if spec, ok := slideGradient(slide); ok {
		if inkIsDark, known := gradientInkIsDark(spec); known {
			dark = inkIsDark
		}
	}
	return dark
}

// slideBody draws one slide on the colour its
// `<!-- .slide: data-background="#..." -->` asks for, one block at a time: a
// block marked as a fragment is there only once its step has come, and appears
// with Reveal's own motion.
// slidePadTop and slideGap are the page column's own: it pads its top, and its
// blocks sit a gap apart. The prediction of where a block starts uses them, so
// they have to be the numbers the style is given.
const (
	slidePadTop = 28
	slideGap    = 14
)

func (a *notebookApp) slideBody(n *editorSession, slide string, size float32, step int, cfg deckConfig) {
	// Read so this page re-renders when it asks the blocks to settle.
	_ = a.slideStepback.Get()
	notePath := ""
	if n != nil {
		notePath = n.path
	}
	background, _ := slideCanvas(slideBackground(slide), a.darkSurface())
	dark := a.slideIsDark(slide)
	blocks := slideBlocks(slide)
	// Reveal's data-auto-animate: what the slide before drew each block at.
	previous := a.autoSizes
	sizes := make(map[uint64]float32, len(blocks))
	auto := autoAnimate(slide)
	back, fit := a.slideBackgroundImage(notePath, slide)
	var gradient ui.ImageSource
	if spec, ok := slideGradient(slide); ok {
		if pic, drawn := gradientBitmap(spec); drawn {
			gradient = pic
		}
	}
	style := []s.Attr{s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(slidePadTop, 56), s.Gap(slideGap)}
	if back != nil || gradient != nil {
		// The picture or the gradient is the page: the colour stays behind it,
		// and the blocks are drawn over both.
		style = append(style, s.Background(s.Transparent))
	} else {
		style = append(style, s.Background(background))
	}
	page := ui.Column().Style(style...)
	// Reveal's data-background-iframe: a page behind the slide, the blocks
	// drawn over it.
	frameURL := strings.TrimSpace(slideAttrs(slide)["data-background-iframe"])
	var frame *mygo.WebView
	if frameURL != "" {
		frame, _ = a.deckFrameView(frameURL)
	}
	var handles []slideHandle
	var pageEl ui.Element
	// The page paints its picture (when it has one) and measures its blocks:
	// Draw runs after the layout, which is the first moment the boxes exist —
	// an effect runs before that, and saw nothing (0.9.30–0.9.32).
	page = page.Draw(func(p *ui.Painter, r ui.Rect) {
		if gradient != nil {
			// A gradient is one pixel wide along its run: it has to stretch to
			// the slide, not cover it, or only a sliver of it shows.
			p.Fill(r, background, 0)
			p.Image(gradient, r, ui.FillBox)
		}
		if back != nil {
			p.Fill(r, background, 0)
			p.Image(back, r, fit)
		}
		if !a.measuringSlide {
			a.measuringSlide = true
			a.rememberSlide(pageEl, handles, slide, r.W, r.H)
			a.measuringSlide = false
		}
		// Nothing to settle while the entrance is off; the fields stay for the
		// next attempt, and the page repaints only for a real change.
		_ = a.slideShifts
	})
	page.Children(func() {
		if frame != nil {
			ui.WebView(frame).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
		}
		// A slide taller than the screen scrolls, as the original's ppt.html
		// gives such a section `overflow-y: auto` (.section-option); one that
		// fits has nothing to scroll.
		a.deckSlideScroll = ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(slideGap), s.Align(s.Start)).Children(func() {
				// Where each block starts, from the heights the last slide measured: an
				// auto-animated slide begins its blocks where the one before them stood
				// and lets them settle here, as Reveal does.
				tops, placed := slideStack(blocks, a.slideHeights, slidePadTop, slideGap)
				shift := map[uint64]float32{}
				if auto && placed && a.slideKey != "" && a.slideKey != slide {
					shift = autoShift(a.slideRects, tops)
				}
				// The entrance is not applied: the two-phase attempt settled at the same
				// position as no entrance at all (the A/B below), and a static pose that
				// never clears would leave the slide drawn shifted.
				_ = shift
				for _, block := range blocks {
					// The size a block is compared at is what it is drawn at: a heading
					// scales the slide's size by its level, as Reveal's stylesheet does.
					effective := blockSize(block.text, size)
					var from float32
					if auto {
						if scale, ok := autoScale(previous, block.text, effective); ok {
							from = scale
						}
					}
					id := blockID(block.text)
					sizes[id] = effective
					els := a.slideBlockView(block, step, size, dark, from, notePath, shift[id], cfg)
					if len(els) > 0 {
						handles = append(handles, slideHandle{id: id, el: els[0]})
					}
				}
			})
		})
	})
	pageEl = page
	a.autoSizes = sizes
}

// slideBackgroundImage is the picture a slide's
// `<!-- .slide: data-background-image="…" -->` names, as Reveal draws it behind
// the slide's text: the note's own folder first, then the library, as the
// reading view resolves one, and never anything but a file that is there. A
// slide without one, or one whose picture cannot be read, keeps its colour.
// `data-background-size="contain"` fits the whole picture in; the default,
// cover, fills the slide with it.
func (a *notebookApp) slideBackgroundImage(notePath, slide string) (ui.ImageSource, ui.Fit) {
	ref := strings.TrimSpace(slideAttrs(slide)["data-background-image"])
	if ref == "" {
		return nil, ui.Cover
	}
	img := a.loadPreviewImage(notePath, ref)
	if img.bitmap == nil {
		return nil, ui.Cover
	}
	fit := ui.Cover
	if strings.EqualFold(strings.TrimSpace(slideAttrs(slide)["data-background-size"]), "contain") {
		fit = ui.Contain
	}
	return img.bitmap, fit
}

// slideBlockView draws one block of a slide, quite as Reveal's stylesheet would
// have it at this step: absent, drawn plainly, coloured, struck through, faded,
// or coming in with the motion its class names.
// blockSize is the size a block's text is drawn at: a heading's level scales
// the slide's own size, as Reveal's stylesheet does.
func blockSize(text string, size float32) float32 {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	switch level {
	case 1:
		return size * 2.5
	case 2:
		return size * 1.6
	case 3:
		return size * 1.3
	}
	return size
}

func (a *notebookApp) slideBlockView(block slideBlock, step int, size float32, dark bool, autoFrom float32, notePath string, shift float32, cfg deckConfig) []ui.Element {
	if len(block.groups) > 0 {
		// A fence that walks through its lines is a step of its own for each
		// group, as Reveal's highlight plugin does it.
		return a.slideCodeBlock(block, codeGroupAt(block, step), size, dark, shift, cfg)
	}
	// A block that is an HTML flex container is laid out as Reveal lays it out:
	// its columns beside each other, which one Markdown column cannot show.
	if flex, ok := slideFlexOf(block.text); ok {
		// A flex row keeps its place before its step, as any other fragment
		// does: it is drawn transparent rather than left out.
		if look := lookOf(block, step, dark); !look.Shown {
			return []ui.Element{ui.Box().Style(s.Opacity(0), s.Width(s.Fill), s.Height(s.Auto)).Children(func() {
				a.slideFlexBlock(flex, size, slideInk(dark))
			})}
		}
		return []ui.Element{a.slideFlexBlock(flex, size, slideInk(dark))}
	}
	// A slide shows its pictures as the original's Reveal page does: the text
	// before one, the picture, then the text after it.
	if pieces := splitPreviewBlocks(block.text); hasPreviewImage(pieces) {
		var els []ui.Element
		for _, piece := range pieces {
			if piece.ref != "" {
				els = append(els, a.slidePicture(notePath, piece, size, dark))
				continue
			}
			els = append(els, a.slideTextBlock(piece.text, size, slideInk(dark)))
		}
		return els
	}
	look := lookOf(block, step, dark)
	if !look.Shown {
		// Reveal hides a fragment that has not come yet with visibility:
		// hidden, which keeps its place: the lines after it stand where they
		// will be, and nothing jumps as the steps come. The deck draws it
		// transparent in its own place for the same reason.
		look = fragmentLook{Shown: true, Fade: 0, Size: 1}
	}
	colour := slideInk(dark)
	if look.HasInk {
		colour = look.Ink
	}
	text := block.text
	if look.Strike {
		// A struck fragment is the same text with a line through it: Markdown
		// has no other way to say that here.
		text = "~~" + strings.ReplaceAll(text, "\n", "~~\n~~") + "~~"
	}
	var attrs []s.Attr
	// Reveal's auto-animate: the block comes in at the size and the place it had
	// on the slide before, and settles at its own.
	from := s.Transform{}
	animate := false
	if autoFrom > 0 && autoFrom != 1 {
		from.Scale = autoFrom
		animate = true
	}
	if shift != 0 {
		from.Y = shift
		animate = true
	}
	if animate {
		// Off until the settle is proven: a pose that does not clear draws the
		// slide shifted, which is worse than no motion at all.
		_ = from
	}
	if look.Fade < 1 {
		attrs = append(attrs, s.Opacity(look.Fade))
	}
	if look.From != nil {
		enter := []s.Attr{s.Enter(s.Opacity(0), s.Pose(*look.From))}
		if look.To != nil {
			enter = append(enter, s.Pose(*look.To))
		}
		attrs = append(attrs, enter...)
	}
	return []ui.Element{a.slideTextBlock(text, size*look.Size, colour, attrs...)}
}

// hasPreviewImage reports whether a block of a slide holds a picture, which the
// deck draws itself rather than as Markdown.
func hasPreviewImage(pieces []previewBlock) bool {
	for _, piece := range pieces {
		if piece.ref != "" {
			return true
		}
	}
	return false
}

// slideImage draws one of a slide's pictures, capped to the slide's width and
// keeping its proportions, with its alternative text under it.
func (a *notebookApp) slidePicture(notePath string, piece previewBlock, size float32, dark bool) ui.Element {
	loaded := a.loadPreviewImage(notePath, piece.ref)
	return ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Start)).Children(func() {
		if loaded.bitmap == nil {
			ui.Text(loaded.err).Style(s.FontSize(12), s.TextColor(slideInk(dark)))
			return
		}
		width := float32(loaded.width)
		maxWidth := size * 28
		if piece.width > 0 {
			width = min(float32(piece.width), maxWidth)
		} else if width > maxWidth || width == 0 {
			width = maxWidth
		}
		ui.Image(loaded.bitmap).OnClick(func() { a.openLightbox(loaded, piece.alt) }).Style(
			s.Width(width), s.MaxWidth(maxWidth), s.Radius(6),
			s.AspectRatio(float32(loaded.width)/float32(loaded.height)), s.Cursor(s.CursorPointer))
		if piece.alt != "" {
			ui.Text(piece.alt).Style(s.FontSize(12), s.TextColor(slideInk(dark)))
		}
	})
}

// slideInk is the colour a slide's text takes: the page's own ink on a light
// background, and light ink on a dark one — Reveal's white theme on a
// data-background of a dark colour is unreadable without it.
func slideInk(dark bool) s.Color {
	// Concrete colours, not the appearance pair `ink` carries: a slide is painted
	// on its own background, and a pair resolved the window's way put near-white
	// text on a white slide.
	if dark {
		return s.Hex("#EDEAE3")
	}
	return s.Hex("#363433")
}

// slideCodeBlock draws a fenced block on the deck, the lines of the group the
// step has reached on a soft band, as Reveal's highlight plugin lights them.
func (a *notebookApp) slideCodeBlock(block slideBlock, group int, size float32, dark bool, shift float32, cfg deckConfig) []ui.Element {
	lines := strings.Split(strings.TrimSpace(block.text), "\n")
	if len(lines) < 2 {
		return []ui.Element{a.slideTextBlock(block.text, size, slideInk(dark))}
	}
	fence := strings.TrimSpace(lines[0])
	lang := fenceLanguage(fence)
	code := lines[1 : len(lines)-1]
	spans := codeSpansOf(code, lang, dark)
	lit := map[int]bool{}
	if group > 0 && group <= len(block.groups) {
		for _, n := range block.groups[group-1] {
			lit[n] = true
		}
	}
	face := codeFaceOf(a.workspace.prefs.Peek())
	panel := settingsFillColor
	body := slideInk(dark)
	if dark {
		panel = s.RGBA(255, 255, 255, 0.08)
	}
	el := ui.Column().Style(s.Background(panel), s.Radius(10), s.Padding(12, 0), s.Width(s.Fill),
		s.Gap(0), s.Overflow(s.Clip)).Children(func() {
		// The label is the language, not the line groups Reveal writes after it.
		if lang != "" {
			ui.Text(lang).Style(s.FontSize(11), s.TextColor(settingsNoteColor), s.Padding(0, 16, 4, 16))
		}
		for i := range code {
			background := s.Transparent
			if lit[i+1] {
				background = s.RGBA(40, 120, 90, 0.12)
			}
			ui.Row().Style(s.Width(s.Fill), s.Background(background), s.Padding(2, 16), s.Gap(10)).Children(func() {
				// Reveal's line numbers stand in their own quiet column, as
				// highlight.lineNumbers draws them.
				if cfg.LineNumbers {
					ui.Text(strconv.Itoa(i+1)).Style(s.Font(face), s.FontSize(size*0.62), s.TextColor(settingsNoteColor), s.NoWrap(true), s.Width(size*1.6), s.TextAlign(s.End))
				}
				// Each run of the line keeps the colour its kind of token has, as
				// the reading view colours code.
				for _, span := range spans[i] {
					colour := body
					if span.ink.IsSet() {
						colour = span.ink
					}
					ui.Text(nbsp(span.text)).Style(s.Font(face), s.FontSize(size*0.62), s.TextColor(colour), s.NoWrap(true))
				}
			})
		}
	})
	return []ui.Element{el}
}

// slideFlexBlock draws a block that is an HTML flex container: a column per
// child, their weights as the container asks, and the gap it names. Reveal
// lays these out with the browser's own flexbox; the deck lays them out here.
func (a *notebookApp) slideFlexBlock(flex slideFlex, size float32, colour s.Color) ui.Element {
	row := ui.Row().Style(s.Width(s.Fill), s.Gap(flex.gap), s.Align(s.Start))
	row.Children(func() {
		for i, column := range flex.columns {
			weight := float32(1)
			if i < len(flex.weights) && flex.weights[i] > 0 {
				weight = flex.weights[i]
			}
			// A column is Markdown of its own: each is a block of the slide.
			a.slideFlexColumn(column, size, colour, weight)
		}
	})
	return row
}

// slideFlexColumn draws one column of a flex container: its blocks stacked, the
// column taking the weight the container gives it.
func (a *notebookApp) slideFlexColumn(column string, size float32, colour s.Color, weight float32) {
	grow := float64(weight)
	ui.Column().Style(s.Grow(float32(grow)), s.MinWidth(0), s.Gap(slideGap)).Children(func() {
		for _, block := range slideBlocks(column) {
			if text := strings.TrimSpace(displayMarkdown(block.text)); text != "" {
				a.slideTextBlock(text, size, colour)
			}
		}
	})
}

// slideOutline is the deck's table of contents: Enter, or ⌘⇧O, lists the slides
// by their first heading or line while presenting, and a press goes to that
// slide. It is drawn inside the window rather than as a dialog: in full screen
// macOS keeps a dialog window off the Space the deck is on, so a sheet-style
// outline never showed.
func (a *notebookApp) slideOutline(current int, slides []string) {
	if a.outlineOpen == nil || !a.outlineOpen.Get() {
		return
	}
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(20),
		s.Background(s.RGBA(0, 0, 0, 0.55)), s.Align(s.Center), s.Justify(s.Center), s.Padding(40)).Children(func() {
		ui.Column().Style(s.Background(white), s.Radius(14), s.Padding(18), s.Gap(6), s.MinWidth(360), s.MaxWidth(520),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: s.RGBA(0, 0, 0, 0.22)})).Children(func() {
			ui.Text(tr("幻灯片大纲")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(ink))
			ui.ScrollView().Style(s.MaxHeight(420), s.Width(s.Fill), s.Gap(2)).Children(func() {
				for i, slide := range slides {
					index, title := i, slideTitle(slide)
					fill := s.Transparent
					if index == current {
						fill = settingsFillColor
					}
					ui.Button(func() string { return itoa(index+1) + ". " + title }).OnClick(func() {
						// A jump glides the same way an arrow does, from whichever
						// side the chosen slide lies on.
						direction := 1
						if index < current {
							direction = -1
						}
						a.goToSlide(index, direction)
						a.outlineOpen.Set(false)
					}).Style(s.Width(s.Fill), s.MinHeight(28), s.Radius(7), s.Background(fill), s.BorderWidth(0),
						s.TextColor(ink), s.FontSize(13), s.Justify(s.Start), s.Align(s.Center), s.Padding(4, 10), s.Hover(s.Background(settingsFillColor)))
				}
			})
		})
	})
}

// slideTitle is the first heading of a slide, or its first line of text: what a
// table of contents shows for it.
func slideTitle(slide string) string {
	for _, line := range strings.Split(stripHTMLComments(slide), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		trimmed := strings.TrimLeft(line, "#")
		if len(trimmed) < len(line) {
			line = strings.TrimSpace(trimmed)
		}
		if line == "" {
			continue
		}
		if len([]rune(line)) > 28 {
			line = string([]rune(line)[:28]) + "…"
		}
		return line
	}
	return tr("（空页）")
}

// deckTextSize is the size a slide's body text is drawn at: Reveal sets its
// canvas to 42px whatever the note is set to, and the original feeds 演示字号
// into that canvas, so the deck reads about a quarter larger than the note.
func deckTextSize(slideSize int) float32 {
	return float32(maxInt(slideSize, 16)) * 1.25
}

// deckPage walks the deck one step on, or back: a slide's fragments first, then
// the slide after it, as Reveal's arrows do.
func (a *notebookApp) deckPage(delta int) {
	n := a.current.Peek()
	if !a.presenting.Peek() || n == nil {
		return
	}
	// A blacked-out deck comes back on a navigation key rather than moving:
	// Reveal resumes before it pages.
	if a.deckPaused != nil && a.deckPaused.Peek() {
		a.deckPaused.Set(false)
		return
	}
	slides := noteSlides(n.body())
	index := clampIndex(a.presentSlide.Peek(), len(slides))
	step := a.presentStep.Peek()
	steps := slideSteps(slideBlocks(slides[index]))
	switch {
	case delta > 0 && step < steps:
		a.presentStep.Set(step + 1)
	case delta > 0 && index < len(slides)-1:
		a.goToSlide(index+1, 1)
	case delta < 0 && step > 0:
		a.presentStep.Set(step - 1)
	case delta < 0 && index > 0:
		// Coming back shows the slide as it last stood: all its fragments.
		a.goToSlide(index-1, -1)
		a.presentStep.Set(slideSteps(slideBlocks(slides[index-1])))
	}
}

// deckEdge jumps to the first or the last slide, as Reveal's Home, End and
// Shift with an arrow do.
func (a *notebookApp) deckEdge(last bool) {
	n := a.current.Peek()
	if !a.presenting.Peek() || n == nil {
		return
	}
	if a.deckPaused != nil && a.deckPaused.Peek() {
		a.deckPaused.Set(false)
		return
	}
	slides := noteSlides(n.body())
	index := clampIndex(a.presentSlide.Peek(), len(slides))
	target := 0
	if last {
		target = len(slides) - 1
	}
	if target == index {
		return
	}
	direction := 1
	if target < index {
		direction = -1
	}
	a.goToSlide(target, direction)
	if last {
		a.presentStep.Set(slideSteps(slideBlocks(slides[target])))
	}
}

// deckSlide moves a whole slide, past its fragments, as Reveal's Alt with an
// arrow does.
func (a *notebookApp) deckSlide(next bool) {
	n := a.current.Peek()
	if !a.presenting.Peek() || n == nil {
		return
	}
	if a.deckPaused != nil && a.deckPaused.Peek() {
		a.deckPaused.Set(false)
		return
	}
	slides := noteSlides(n.body())
	index := clampIndex(a.presentSlide.Peek(), len(slides))
	if next {
		if index < len(slides)-1 {
			a.goToSlide(index+1, 1)
		}
		return
	}
	if index > 0 {
		a.goToSlide(index-1, -1)
		a.presentStep.Set(slideSteps(slideBlocks(slides[index-1])))
	}
}

// goToSlide shows a slide and glides it in from the side the move came from.
func (a *notebookApp) goToSlide(index, direction int) {
	a.presentStep.Set(0)
	// A slide opens at its top, as Reveal shows a section from its start: a
	// deck that was scrolled away down a tall slide does not open the next one
	// halfway down.
	a.deckSlideScroll.ScrollTo(0, 0)
	a.presentSlide.Set(index)
	a.glideSlide(direction)
}

// glideSlide is Reveal's slide transition: the new slide starts off to one
// side, faded, and settles where it belongs over slideMotion.
// glideSlide moves the deck the way the note asked: Reveal's slide sends the
// new page in from the side the arrows came from, 150% of the way out; fade
// only fades; zoom also scales; none jumps. The time is Reveal's transition
// speed, 0.8 seconds unless the note says fast or slow.
func (a *notebookApp) glideSlide(direction int) {
	if a.deckShift == nil || a.deckAlpha == nil {
		return
	}
	cfg := deckConfigFor(a.presentSlideText(), a.deckCfg())
	a.noteProgress()
	if cfg.glideKind() == "none" {
		a.deckShift.Set(s.Transform{})
		a.deckAlpha.Set(1)
		return
	}
	a.deckShift.Set(glideFrom(cfg.glideKind(), direction))
	a.deckAlpha.Set(1)
	settle := func() {
		a.deckShift.Set(s.Transform{})
	}
	if a.ctx != nil {
		a.ctx.Post(settle)
		return
	}
	settle()
}

// deckCfg is what the note on screen asks of its deck.
func (a *notebookApp) deckCfg() deckConfig {
	n := a.current.Peek()
	if n == nil {
		return defaultDeckConfig()
	}
	return deckConfigOf(n.body())
}

// noteProgress sets how far the progress bar has to go for the slide on screen.
func (a *notebookApp) noteProgress() {
	if a.deckProgress == nil {
		return
	}
	n := a.current.Peek()
	if n == nil {
		a.deckProgress.Set(0)
		return
	}
	slides := noteSlides(n.body())
	if len(slides) == 0 {
		a.deckProgress.Set(0)
		return
	}
	index := clampIndex(a.presentSlide.Peek(), len(slides))
	a.deckProgress.Set(float32(index+1) / float32(len(slides)))
}

// clampIndex keeps a slide index inside the deck.
func clampIndex(index, total int) int {
	if index >= total {
		return maxInt(total-1, 0)
	}
	if index < 0 {
		return 0
	}
	return index
}

// slideHandle is one block's element, kept so its laid-out box can be read back
// after the frame: the framework lays the column out, and only then is there a
// box to measure.
type slideHandle struct {
	id uint64
	el ui.Element
}

// rememberSlide stores where this slide's blocks landed, for the next slide's
// auto-animate to slide in from. A block whose box could not be read is left
// out, and the heights of blocks this slide did not draw are kept: a block that
// comes back later still knows how tall it is.
func (a *notebookApp) rememberSlide(page ui.Element, handles []slideHandle, key string, w, h float32) bool {
	// A page repaints many times; its boxes are measured once per slide and
	// size, and the sizes keep the recording honest when the window changes.
	if a.slideKey == key && a.slideMeasuredW == w && a.slideMeasuredH == h {
		return true
	}
	// The blocks are recorded against the page, not the window: a window that
	// changes size between two slides must not turn into a shift.
	origin := page.LayoutBounds()
	rects := make(map[uint64]slideRect, len(handles))
	heights := make(map[uint64]float32, len(handles))
	for _, h := range handles {
		b := h.el.LayoutBounds()
		if b.W <= 0 || b.H <= 0 {
			continue
		}
		rects[h.id] = slideRect{X: b.X - origin.X, Y: b.Y - origin.Y, W: b.W, H: b.H}
		heights[h.id] = b.H
	}
	if len(rects) == 0 {
		return false
	}
	for id, height := range a.slideHeights {
		if _, ok := heights[id]; !ok {
			heights[id] = height
		}
	}
	a.slideRects, a.slideHeights, a.slideKey = rects, heights, key
	a.slideMeasuredW, a.slideMeasuredH = w, h
	return true
}

// slideRect is where a block of a slide was laid out: the window's own
// coordinates, before any pose moved it, so two slides can be compared.
type slideRect struct {
	X, Y, W, H float32
}

// slideTextBlock draws one block of a slide's text on the slide itself: the
// editor keeps its own paper colour, so here it is transparent and the slide's
// background shows through, as Reveal paints a whole slide. extra carries the
// motion the block appears with.
func (a *notebookApp) slideTextBlock(text string, size float32, colour s.Color, extra ...s.Attr) ui.Element {
	p := a.workspace.prefs.Peek()
	code := ""
	if p.CodeFont != "" && p.CodeFont != "跟随正文" {
		code = p.CodeFont
	}
	// Reveal's white theme: headings from 2.5 times the text, in the block's
	// colour.
	headings := [6]richtext.HeadingStyle{
		{Size: 2.5, Weight: 700, Color: colour},
		{Size: 1.6, Weight: 700, Color: colour},
		{Size: 1.3, Weight: 700, Color: colour},
		{Size: 1.1, Weight: 700, Color: colour},
		{Size: 1, Weight: 700, Color: colour},
		{Size: .9, Weight: 700, Color: colour},
	}
	var doc *richtext.Document
	mathAt(previewFontOf(p), size, true, func() {
		doc = richtext.NewDocument(richtext.ParseMarkdown(displayMarkdown(text)))
	})
	attrs := []s.Attr{
		// The editor grows by itself (baseEditorStyle has Grow(1)); a slide is a
		// stack of blocks, so each takes the height of its own text instead.
		s.Grow(0), s.Width(s.Fill), s.Height(s.Auto), s.MinHeight(0),
		s.Background(s.Transparent), s.TextColor(colour),
	}
	// The entrance (a fragment's motion, a block's own pose) comes before the
	// transition that arms it: with the pair the other way round the block
	// arrived already settled, and nothing moved.
	attrs = append(attrs, extra...)
	attrs = append(attrs, ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: fragmentMotion, Ease: ui.EaseOut}}))
	return richtext.EditorBase(doc, richtext.EditorOptions{
		Label: "演示正文", ReadOnly: true, Font: previewFontOf(p), FontSize: size, LineHeight: float32(p.LineHeight),
		Theme: textTheme(richtext.Theme{Text: colour, Link: linkInk, Checkbox: green, Highlight: markFill, CodeFont: code, ParagraphSpacing: .65, Headings: headings}),
	}).Style(attrs...)
}

// fragmentMotion is Reveal's own fragment transition: 0.2 seconds of ease,
// whatever the deck's transition speed. Slide transitions take the note's
// speed instead (see deckConfig).
const fragmentMotion = 200 * time.Millisecond

// fragmentEnter is where a fragment comes from as its step brings it in.
func fragmentEnter(from s.Transform) []s.Attr {
	return []s.Attr{s.Enter(s.Opacity(0), s.Pose(from))}
}

// fragmentFade takes a fragment away on its step, keeping the room it took as
// Reveal's fade-out fragment does.
func fragmentFade() []s.Attr {
	return []s.Attr{s.Opacity(0)}
}
