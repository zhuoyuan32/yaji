package main

import (
	"strconv"
	"strings"
	"time"
)

// 分栏模式 sides scroll together: the editor and the reading view keep the same
// place in the note, whichever of them the reader drags. The sync goes by the
// fraction of the way through each side, which needs no matching of paragraphs
// to the page's blocks — a note is the same note in both, so the same fraction
// of it is the same place.

// splitScrollFromEditor puts the reading view where the editor is, when the
// editor is the one that scrolled. A side is the one that scrolled only when it
// moved since the last look: a side the sync set is already level, and reading
// it as a scroll would drag the other side back to it.
func (a *notebookApp) splitScrollFromEditor(n *editorSession) {
	if n == nil || n.doc == nil || !a.splitMode.Peek() || a.presenting.Peek() {
		return
	}
	y, content, view, ok := n.doc.ScrollY()
	if !ok || a.renderView == nil {
		return
	}
	if a.splitSeen && absFloat(y-a.splitSeenY) < 0.5 {
		return
	}
	a.splitSeen, a.splitSeenY = true, y
	span := content - view
	if span <= 1 {
		return
	}
	frac := clampFloat(y/span, 0, 1)
	if a.splitPlaced && absFloat(frac-a.splitPageFrac) <= 0.002 {
		// The page stands there already: the editor moved by rounding.
		return
	}
	a.splitPageFrac, a.splitPlaced = frac, true
	a.renderView.eval("window.__yajiSplit&&window.__yajiSplit.to(" + strconv.FormatFloat(float64(frac), 'f', 4, 64) + ")")
}

// splitScrollFromPage puts the editor where the reading view is, when the
// reading view is the one that scrolled.
func (a *notebookApp) splitScrollFromPage(n *editorSession, frac float32) {
	if n == nil || n.doc == nil || !a.splitMode.Peek() {
		return
	}
	frac = clampFloat(frac, 0, 1)
	if a.splitPlaced && absFloat(frac-a.splitPageFrac) <= 0.005 {
		return
	}
	a.splitPageFrac, a.splitPlaced = frac, true
	_, content, view, ok := n.doc.ScrollY()
	if !ok {
		return
	}
	span := content - view
	if span <= 1 {
		return
	}
	y := clampFloat(frac, 0, 1) * span
	n.doc.SetScrollY(y)
	// The editor is where the page put it now, so its next reading is no scroll
	// of its own.
	a.splitSeen, a.splitSeenY = true, y
}

// splitScrollReset forgets where the sides were, as a note is laid out anew:
// the first scroll of either side is then a scroll of its own.
func (a *notebookApp) splitScrollReset() {
	a.splitSeen, a.splitSeenY = false, 0
	a.splitPlaced, a.splitPageFrac = false, 0
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func clampFloat(v, lo, hi float32) float32 {
	return min(max(v, lo), hi)
}

// splitScrollScript is what the reading page runs to report its own scrolling:
// the fractions it posts name the handler the app drains, as the page's
// checkbox clicks do.
func splitScrollScript() string {
	return `(function(){
  if (window.__yajiSplitScroll) return;
  window.__yajiSplitScroll = true;
  var last = 0;
  var report = function () {
    var now = Date.now();
    if (now - last < 60) return;
    last = now;
    var f = window.__yajiSplit ? window.__yajiSplit.fraction() : 0;
    f = Math.max(0, Math.min(1, f));
    if (window.__yajiPost) { window.__yajiPost('editorscroll', { f: f }); return; }
    var h = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.editorscroll;
    if (h) h.postMessage({ f: f });
  };
  document.addEventListener('scroll', report, { passive: true, capture: true });
  var sc = window.__yajiSplit && window.__yajiSplit.find();
  if (sc && sc !== document.documentElement && sc !== document.body) {
    sc.addEventListener('scroll', report, { passive: true });
  }
})()`
}

// splitScrollFractionOf reads the fraction a page reported.
func splitScrollFractionOf(message any) (float32, bool) {
	m, ok := message.(map[string]any)
	if !ok {
		return 0, false
	}
	v, ok := m["f"]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return float32(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 32)
		if err != nil {
			return 0, false
		}
		return float32(f), true
	}
	return 0, false
}

// splitTicker keeps the sides level while 分栏 shows: the editor scrolls inside
// its own widget without saying so (its wheel goes to the view's scroll
// properties, not to the rows the list knows), so its place is read a few times
// a second and the reading view follows it.
func (a *notebookApp) startSplitTicker() {
	if a.splitTick != nil {
		return
	}
	stop := make(chan struct{})
	a.splitTick = stop
	go func() {
		t := time.NewTicker(120 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if a.ctx == nil {
					continue
				}
				a.ctx.Post(func() { a.splitScrollFromEditor(a.current.Peek()) })
			}
		}
	}()
}

// stopSplitTicker stops the polling as 分栏 closes.
func (a *notebookApp) stopSplitTicker() {
	if a.splitTick != nil {
		close(a.splitTick)
		a.splitTick = nil
	}
}
