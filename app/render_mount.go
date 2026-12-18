package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The reading view is the original's web view: the note becomes HTML, and KaTeX
// and Mermaid in that page draw its formulas and diagrams. This file mounts it,
// and leaves the app drawing the note itself wherever the page cannot be made.

// renderReady makes the reading web view once, on first use.
func (a *notebookApp) renderReady() bool {
	a.renderOnce.Do(func() {
		a.renderView, a.renderErr = newRenderView(a.win)
	})
	return a.renderErr == nil && a.renderView != nil
}

// webPreview shows the note in the reading web view, and reports whether it
// did. It is false when the page could not be made, and the caller then draws
// the note itself.
func (a *notebookApp) webPreview(n *editorSession, body string, presentation bool, padV, padH, capW float32) bool {
	if !a.renderReady() {
		return false
	}
	el, ok := a.renderView.element()
	if !ok {
		return false
	}
	// The window's appearance decides the page's palette, not the system's: a
	// window set to 浅色 is white even on a dark Mac, and ctx.Theme() reports the
	// system there.
	theme := "light"
	if a.darkSurface() {
		theme = "dark"
	}
	switch a.workspace.prefs.Get().Appearance {
	case "浅色":
		theme = "light"
	case "深色":
		theme = "dark"
	}
	a.renderMu.Lock()
	a.renderSession = n
	a.renderMu.Unlock()
	a.startRenderPoll()
	// A checkbox the page reported is applied here, on the draw's thread, so the
	// editor is never changed from the polling goroutine.
	if line, ok := a.takeTaskClick(); ok {
		if checked, found := taskCheckedAt(body, line); found {
			a.togglePreviewTask(n, line, !checked)
		}
	}
	// A presentation is the same page with the presentation size and the full
	// width, as the original's HtmlManager does for UserDefaultsManagement
	// .presentation (its magicPPT mode is the Reveal deck, ppt.html).
	// The page picks its palette from prefers-color-scheme, which a web view takes
	// from the system, not from this window: a light window on a dark Mac would
	// read black. These variables are written last, so they win over the page's
	// own media query and the document follows the app's appearance.
	// The page paints no paper of its own: the notebook's colour shows through,
	// so the reading view and the editor share one background. Its ink follows
	// the appearance, and so do the colours the text itself carries (the
	// editor's palette, theme.go): on a dark Mac the page's own media query
	// would give a light window the dark ones, a teal too pale to read on
	// white.
	css := pageInkCSS(theme == "dark") + "html,body{background:transparent!important}"
	// The page takes its faces from --text-font and --code-text-font, as the
	// original's HtmlManager feeds them; without them the reading view fell back
	// to the stylesheet's own stack instead of the font the settings name.
	// The page's own theme machinery follows the system appearance and repaints
	// itself after we set anything, so the reader's own colours are pinned here:
	// code blocks and diagram frames take the light palette whatever the page
	// thinks its theme is.
	if theme != "dark" {
		css += "pre,pre code,.hljs{background:#F5F4ED!important;color:#24292F!important}" +
			"pre.mermaid,.mermaid,pre.plantuml,pre.markmap{background:transparent!important}" +
			".mermaid svg{background:transparent!important}"
	}
	css += pageFontCSS(a.workspace.prefs.Get())
	if !presentation {
		// The view fills the pane to its edges; the margin the pane used to
		// give the view is given to the page instead, where the page's own
		// padding already lies (#write: 0 28px 80px, typography.css). A reading
		// column the settings cap is capped on the page too, centred, as the
		// original caps it with #write's max-width.
		rule := fmt.Sprintf("padding:%.0fpx %.0fpx %.0fpx", padV, 28+padH, 80+padV)
		if capW > 0 {
			css += fmt.Sprintf("#write{max-width:%.0fpx;margin:0 auto;%s}", capW, rule)
		} else {
			css += "#write{" + rule + "}"
		}
		// The reading view shows no scroll bar: the wheel and the trackpad
		// still scroll the note, as the original's web view does with the
		// system's bars hidden, but no bar stands in the margin while reading.
		css += readingNoScrollbar
	}
	if presentation {
		size := a.workspace.prefs.Get().SlideSize
		if size <= 0 {
			size = 24
		}
		css += fmt.Sprintf("html{font-size:%dpx} #write{max-width:100%%}", size)
	}
	// The paper the page shows under it is the window's own: a skin's page is not
	// the white the page's stylesheet names, and the reading column would read as
	// a slab of another color beside it.
	a.pushRender(markdownPage(body), theme, css, paperCSS(a.pageFill(), theme == "dark"))
	el.Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
	return true
}

// paperCSS is the paper the reading page shows under it, as CSS: the window's
// own, which a skin moves off the page's white (#FFFFFF in light, #1E1D1B in
// dark), so that the reading column is the notebook's page and not a slab of
// another color beside it.
func paperCSS(c s.Color, dark bool) string {
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	c = t.Resolve(c).SRGB()
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// readingNoScrollbar hides the reading page's scroll bars, in WebKit's own way
// and in the standard one: scrolling is unaffected, only the bar goes.
const readingNoScrollbar = "::-webkit-scrollbar{width:0;height:0;display:none}html,body{scrollbar-width:none}"

// renderPayload is the last note given to the page, kept so the poll can hand it
// over again when the page had not finished loading the first time.
type renderPayload struct{ html, theme, css, paper string }

// pushRender hands the page a note's HTML when it differs from what the page
// shows. Rendering happens off the draw, so a note that takes KaTeX and Mermaid
// a moment to draw never holds up the window.
func (a *notebookApp) pushRender(html, theme, css, paper string) {
	// The paper is part of what the page shows under it: a skin changed under
	// the reading view has to reach it, and only a new key means a new push.
	sum := sha256.Sum256([]byte(theme + "\x00" + css + "\x00" + paper + "\x00" + html))
	key := hex.EncodeToString(sum[:8])
	a.renderMu.Lock()
	if a.renderKey == key {
		a.renderMu.Unlock()
		return
	}
	a.renderKey = key
	a.renderLast = renderPayload{html: html, theme: theme, css: css, paper: paper}
	v := a.renderView
	a.renderMu.Unlock()
	if v == nil {
		return
	}
	go func() {
		shown, err := v.setHTML(html, theme, css, paper)
		a.renderMu.Lock()
		a.renderShown = err == nil && shown
		a.renderMu.Unlock()
		if err != nil || !shown {
			a.renderMu.Lock()
			if a.renderKey == key {
				a.renderKey = ""
			}
			a.renderMu.Unlock()
		}
	}()
}

// startRenderPoll starts the one goroutine that listens to the page. It only
// queues what the page posted; the note is changed on the draw's own thread
// (webPreview), never from here.
func (a *notebookApp) startRenderPoll() {
	a.renderMu.Lock()
	if a.renderPolling {
		a.renderMu.Unlock()
		return
	}
	a.renderPolling = true
	v := a.renderView
	a.renderMu.Unlock()
	if v == nil {
		return
	}
	go func() {
		for {
			time.Sleep(250 * time.Millisecond)
			messages, err := v.drainMessages()
			if err != nil {
				continue
			}
			a.renderMu.Lock()
			shown, last, v := a.renderShown, a.renderLast, a.renderView
			a.renderMu.Unlock()
			if !shown && last.html != "" && v != nil {
				if ok, err := v.setHTML(last.html, last.theme, last.css, last.paper); err == nil && ok {
					// 分栏: the page reports where it scrolls, so the editor can
					// follow it as it follows the editor.
					v.eval(splitScrollScript())
					a.renderMu.Lock()
					a.renderShown = true
					a.renderMu.Unlock()
				}
			}
			for _, m := range messages {
				if m.Name == "editorscroll" {
					if f, ok := splitScrollFractionOf(m.Message); ok {
						// The page is the side that scrolled, so the editor
						// follows it here: moving the editor is the draw's own
						// work, and this goroutine only listens.
						if a.ctx != nil {
							a.ctx.Post(func() { a.splitScrollFromPage(a.current.Peek(), f) })
						}
					}
					continue
				}
				if m.Name != "checkbox" {
					continue
				}
				text, ok := m.Message.(string)
				if !ok {
					continue
				}
				line, ok := checkboxLine(text)
				if !ok {
					continue
				}
				a.renderMu.Lock()
				a.renderTaskClick = line
				a.renderMu.Unlock()
			}
		}
	}()
}

// takeTaskClick takes the line of the task the page reported, if any.
func (a *notebookApp) takeTaskClick() (int, bool) {
	a.renderMu.Lock()
	defer a.renderMu.Unlock()
	line := a.renderTaskClick
	a.renderTaskClick = 0
	return line, line > 0
}

// taskCheckedAt reads whether the task item on a body line is checked, and
// reports false when the line holds no task.
func taskCheckedAt(body string, line int) (checked, ok bool) {
	lines := strings.Split(body, "\n")
	if line < 1 || line > len(lines) {
		return false, false
	}
	text := lines[line-1]
	switch {
	case strings.Contains(text, "[x]"), strings.Contains(text, "[X]"):
		return true, true
	case strings.Contains(text, "[ ]"):
		return false, true
	}
	return false, false
}

// pageFontCSS is the page's faces, from the preview font (or the editor's when
// none is set) and the code font.
func pageFontCSS(p preferences) string {
	text := strings.TrimSpace(p.PreviewFont)
	if text == "" {
		text = strings.TrimSpace(p.Font)
	}
	if text == "" {
		return ""
	}
	stack := `"` + text + `", -apple-system, "PingFang SC", "Songti SC", serif`
	code := strings.TrimSpace(p.CodeFont)
	if code == "" || code == "跟随正文" {
		code = text
	}
	codeStack := `"` + code + `", ui-monospace, SFMono-Regular, Menlo, monospace`
	return ":root{--text-font:" + stack + "!important;--code-text-font:" + codeStack + "!important}"
}

// pageInkCSS pins a page's inks to the window's appearance: its text, the
// paper its code sits on, and the colours the text itself carries (theme.go's
// titleInk, linkInk, goldInk, markerInk, quoteBarInk). The page's own media
// query follows the system, not this window: a light window on a dark Mac
// would take the dark ones, a teal too pale to read on white.
func pageInkCSS(dark bool) string {
	ink := "--text-color:#262626;--code-bg:#F5F4ED;--link-color:#24837B;--title-ink:#5E3DB3;" +
		"--gold-ink:#9A7400;--strong-ink:#9A7400;--code-ink:#9A7400;--marker-color:#7A7872;--quote-bar:#DDD9CD;"
	scheme := "light"
	if dark {
		ink = "--text-color:#D6D1C6;--code-bg:#282724;--link-color:#58D8AD;--title-ink:#8E6AD9;" +
			"--gold-ink:#DAAE76;--strong-ink:#DAAE76;--code-ink:#DAAE76;--marker-color:#8E8B83;--quote-bar:#4A4843;"
		scheme = "dark"
	}
	var b strings.Builder
	b.WriteString(":root{")
	for _, pair := range strings.Split(strings.TrimSuffix(ink, ";"), ";") {
		name, value, _ := strings.Cut(pair, ":")
		fmt.Fprintf(&b, "%s:%s!important;", name, value)
	}
	b.WriteString("color-scheme:" + scheme + "}")
	return b.String()
}
