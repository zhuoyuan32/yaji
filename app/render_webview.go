package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// hostShim stands in for the two things the original's WKWebView gives its page
// and this host does not: window.webkit.messageHandlers, which the page posts a
// checkbox click or an image probe through, and window.__miaoyanSync, which it
// calls to rebuild its scroll mapping after a note is patched in. Messages land
// in __yajiOutbox, which drainMessages asks for. revealBackgroundColor is how
// the presentation page (ppt.html) asks for the slide's own background.
const hostShim = `(function () {
  // The page posts through window.webkit.messageHandlers, as it does in the
  // original's WKWebView, and those handlers put what they carry in an outbox
  // this app drains. WebKit hands the page a messageHandlers object of its own
  // as the document loads, which replaces this one: installing is therefore its
  // own step, run again before the outbox is read, so a handler is there when
  // the page comes to post.
  window.__yajiOutbox = window.__yajiOutbox || [];
  window.__yajiPost = function (name, message) { window.__yajiOutbox.push({ name: name, message: message }); };
  window.__yajiHandlers = function () {
    window.webkit = window.webkit || {};
    window.webkit.messageHandlers = window.webkit.messageHandlers || {};
    var handlers = window.webkit.messageHandlers;
    ['checkbox', 'imageSize', 'imageProbe', 'revealBackgroundColor', 'wysiwyg', 'blocksize', 'editorscroll'].forEach(function (name) {
      if (handlers[name] && handlers[name].__yaji) return;
      handlers[name] = {
        __yaji: true,
        postMessage: function (message) { window.__yajiPost(name, message); }
      };
    });
  };
  window.__yajiHandlers();
  // A block drawn in the overlay has no height of its own until the page has
  // laid it out, and a diagram's height depends on the container's width. The
  // page reports what it measured, so the overlay can be sized to fit.
  // Observed once #write exists: a shim that ran while the page was still
  // loading would otherwise mark it observed and never report a height.
  if (window.ResizeObserver && !window.__yajiSizeObserved) {
    var write = document.getElementById('write');
    if (write) {
      window.__yajiSizeObserved = true;
      new ResizeObserver(function () {
        window.__yajiPost('blocksize', { h: Math.ceil(write.scrollHeight), w: Math.ceil(write.scrollWidth) });
      }).observe(write);
    }
  }
  // The reading page scrolls more than one thing: the document itself, or a
  // panel inside it, depending on the note. find is whichever of them can.
  window.__yajiSplit = {
    find: function () {
      var best = null, max = 0;
      var seen = [document.scrollingElement, document.documentElement, document.body, document.getElementById('write')];
      for (var i = 0; i < seen.length; i++) {
        var el = seen[i];
        if (!el) continue;
        var m = el.scrollHeight - el.clientHeight;
        if (m > max) { max = m; best = el; }
      }
      if (best) return best;
      var all = document.querySelectorAll('div, main, section, article');
      for (var k = 0; k < all.length; k++) {
        var d = all[k];
        var m = d.scrollHeight - d.clientHeight;
        if (m > max && /(auto|scroll)/.test(getComputedStyle(d).overflowY)) { max = m; best = d; }
      }
      return best;
    },
    to: function (f) {
      var el = window.__yajiSplit.find();
      if (!el) return;
      var m = el.scrollHeight - el.clientHeight;
      if (m > 0) el.scrollTop = f * m;
    },
    fraction: function () {
      var el = window.__yajiSplit.find();
      if (!el) return 0;
      var m = el.scrollHeight - el.clientHeight;
      return m > 0 ? el.scrollTop / m : 0;
    }
  };
  window.__miaoyanSync = window.__miaoyanSync || {
    rebuild: function () {},
    scrollToLine: function (line) {
      var el = document.querySelector('[data-sourcepos^="' + line + ':"]');
      if (el) el.scrollIntoView({ block: 'start' });
    }
  };
})();`

// drained is one message the page posted: the handler it went to and what it
// carried.
type drained struct {
	Name    string `json:"name"`
	Message any    `json:"message"`
}

// errNoRenderPage means the page could not be unpacked,
// so the reader falls back to this app's own drawing.
var errNoRenderPage = errors.New("render: no page")

// renderView is the web view the original renders notes in: Markdown is turned
// into HTML here, and the page's KaTeX and Mermaid turn its formulas and
// diagrams into what the reader sees.
//
// Make one per window, keep it, and show it with element. A view whose element
// is not in the window hides and keeps its document.
type renderView struct {
	mu    sync.Mutex
	v     *mygo.WebView
	html  string
	theme string
	css   string
	page  string
}

// newRenderView makes the web view of win and loads the render page into it. It
// returns errNoRenderPage where the page cannot be unpacked, and the caller
// then keeps drawing notes itself.
func newRenderView(win *mygo.Window) (*renderView, error) {
	path := renderPagePath()
	if path == "" {
		return nil, errNoRenderPage
	}
	if win == nil {
		return nil, errNoRenderPage
	}
	v, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: "#00000000",
		Transparent:     true,
	})
	if err != nil {
		return nil, err
	}
	if err := v.Page().LoadFile(path); err != nil {
		v.Destroy()
		return nil, err
	}
	return &renderView{v: v, theme: "light"}, nil
}

// element places the web view in the layout, in the space layout gives it. ok is
// false where the view could not be made, which keeps the caller's own drawing
// in place.
func (r *renderView) element() (el ui.Element, ok bool) {
	if r == nil || r.v == nil {
		return el, false
	}
	return ui.WebView(r.v), true
}

// eval runs JS in the page, for the app's own small jobs: keeping the reading
// view's place in step with the editor's in split mode.
func (r *renderView) eval(script string) bool {
	if r == nil || r.v == nil {
		return false
	}
	_, err := r.v.Page().Eval(script)
	return err == nil
}

// setHTML gives the page a note's HTML and has it render the formulas and
// diagrams in it. A page that has not finished loading answers with an error,
// and the caller then asks again.
func (r *renderView) setHTML(html, theme, css, paper string) (bool, error) {
	if r == nil || r.v == nil {
		return false, errNoRenderPage
	}
	r.mu.Lock()
	r.html, r.theme, r.css = html, theme, css
	v := r.v
	r.mu.Unlock()
	if v == nil {
		return false, errNoRenderPage
	}
	payload, err := json.Marshal(html)
	if err != nil {
		return false, err
	}
	extra, err := json.Marshal(css)
	if err != nil {
		return false, err
	}
	dark := "false"
	if theme == "dark" {
		dark = "true"
	}
	// The page is transparent, so the view paints the notebook's own paper under
	// it: the window's, which a skin moves off the page's white (see paperCSS),
	// or the reading column reads as a slab of another color under it.
	_ = v.SetBackgroundColor(paper)
	// The page's own entry point: MiaoYanCommon.showNote patches the note into
	// #write and has the page render its formulas, diagrams, code and table of
	// contents (see js/common.js).
	if _, err := v.Page().Eval(hostShim); err != nil {
		return false, err
	}
	// showNote scrolls the page to its top; the reader keeps their place, as the
	// original does when a note is patched in under them.
	out, err := v.Page().Eval(fmt.Sprintf(
		"(function(){var y=window.scrollY;"+
			// The page decides its code colours (.darkmode) and its diagram themes
			// (DiagramHandler reads ThemeConfig) from JavaScript, not from the CSS
			// variables: pin the same appearance here, or a light window keeps
			// black code blocks and black diagrams.
			"var dark=%s;"+
			"document.documentElement.classList.toggle('darkmode', dark);"+
			"window.ThemeConfig=window.ThemeConfig||{};"+
			"window.ThemeConfig.isDarkMode=function(){return dark;};"+
			// applyTheme is the page's own switch: it sets the colours and calls
			// DiagramHandler.retheme(), which redraws every diagram for the theme.
			"if(window.ThemeConfig&&window.ThemeConfig.applyTheme){try{window.ThemeConfig.applyTheme(dark);}catch(e){}}"+
			"var st=document.getElementById('yaji-page-style');"+
			"if(!st){st=document.createElement('style');st.id='yaji-page-style';document.head.appendChild(st);}"+
			"st.textContent=%s;"+
			"var shown=false;"+
			"try{shown = window.MiaoYanCommon && window.MiaoYanCommon.showNote ? window.MiaoYanCommon.showNote(%s)===true : false;}"+
			"catch(e){window.__yajiError=String(e&&e.message||e);}"+
			// The page's live patch can throw on a structure it does not know.
			// The reader still gets the note: the column is written directly.
			// index.html ships placeholder words that showNote replaces; a page
			// written directly keeps them unless they go too.
			// index.html carries DOWN_META as a bare text node in its head, which
			// the parser moves into the body: elements alone cannot remove it.
			"Array.prototype.slice.call(document.body.childNodes).forEach(function(n){"+
			"if(n.nodeType===3&&/^(DOWN_META|DOWN_HTML)$/.test(n.textContent.trim()))n.remove();});"+
			"Array.prototype.forEach.call(document.querySelectorAll('div,p,span'),function(n){"+
			"if(!n.children.length&&/^(DOWN_META|DOWN_HTML)$/.test(n.textContent.trim()))n.remove();});"+
			"if(!shown){var w=document.getElementById('write');if(w){w.innerHTML=%s;shown=true;}"+
			"if(window.MiaoYanCommon&&window.MiaoYanCommon.renderPage){try{window.MiaoYanCommon.renderPage();}catch(e){}}}"+
			"window.scrollTo(0, y);return shown;})()",
		dark, string(extra), payload, payload))
	if err != nil {
		return false, err
	}
	// The page answers false until its scripts have run: the note was not shown,
	// and the caller has to ask again rather than keep the placeholder.
	shown, _ := out.(bool)
	return shown, nil
}

// destroy closes the web view. The window closes it too, when it goes.
func (r *renderView) destroy() {
	if r == nil || r.v == nil {
		return
	}
	r.v.Destroy()
	r.mu.Lock()
	r.v = nil
	r.mu.Unlock()
}

// newEditorView makes the original's editor page (wysiwyg.html) in its own web
// view: the same renderers as the reading view, so 所见即所得 and 阅读 match.
func newEditorView(win *mygo.Window) (*renderView, error) {
	path := renderPageNamed("wysiwyg.html")
	if path == "" || win == nil {
		return nil, errNoRenderPage
	}
	v, err := win.NewWebView(mygo.WebViewOptions{BackgroundColor: "#00000000", Transparent: true})
	if err != nil {
		return nil, err
	}
	if err := v.Page().LoadFile(path); err != nil {
		v.Destroy()
		return nil, err
	}
	return &renderView{v: v, theme: "light", page: "editor"}, nil
}

// setNoteText hands the editor page a note's Markdown and, on first use, mounts
// it. The page posts its edits back as {type:"change", text} through the shim.
func (r *renderView) setNoteText(text string) (bool, error) {
	if r == nil || r.v == nil {
		return false, errNoRenderPage
	}
	payload, err := json.Marshal(text)
	if err != nil {
		return false, err
	}
	if _, err := r.v.Page().Eval(hostShim); err != nil {
		return false, err
	}
	out, err := r.v.Page().Eval("(function(){var w=window.MiaoYanWysiwyg;" +
		"if(!w) return false; if(!w.__yajiMounted){w.mount();w.__yajiMounted=true;}" +
		"if(w.setText) w.setText(" + string(payload) + "); return true;})()")
	if err != nil {
		return false, err
	}
	shown, _ := out.(bool)
	return shown, nil
}

// drainMessages hands over what the page posted since the last call: a checkbox
// click as "line:<n>", an image probe's size, the reading view's place in 分栏.
// The page queues them in __yajiOutbox (hostShim), since this host cannot be
// called from JavaScript. The handlers are installed again first: WebKit hands
// the page a messageHandlers object of its own as it loads, which replaces the
// ones the shim put there.
func (r *renderView) drainMessages() ([]drained, error) {
	if r == nil || r.v == nil {
		return nil, errNoRenderPage
	}
	out, err := r.v.Page().Eval("(function(){if(window.__yajiHandlers)window.__yajiHandlers();return JSON.stringify(window.__yajiOutbox ? window.__yajiOutbox.splice(0) : [])})()")
	if err != nil {
		return nil, err
	}
	text, _ := out.(string)
	if text == "" || text == "[]" {
		return nil, nil
	}
	var messages []drained
	if err := json.Unmarshal([]byte(text), &messages); err != nil {
		return nil, err
	}
	return messages, nil
}

// checkboxLine reads a checkbox message as the note's line, and reports whether
// it named one.
func checkboxLine(text string) (int, bool) {
	const prefix = "line:"
	if !strings.HasPrefix(text, prefix) {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(text, prefix)))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
