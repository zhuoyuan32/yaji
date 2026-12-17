package main

import (
	"encoding/json"
	"html"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// The editor draws formulas and diagrams with this app's own renderer, which can
// never match KaTeX and Mermaid exactly. This is the other way: one block of the
// note is rendered by the original's reading page in a small web view laid over
// the block's rectangle, so what the writer sees is what the reader gets.
//
// Only the block under the caret is overlaid: one view, its height measured by
// the page and reported back through blocksize.
type overlayView struct {
	mu sync.Mutex
	v  *mygo.WebView
	// ready says the page has drawn block, the block last drawn; want is the
	// block the frame last asked for, which the page may not have drawn yet.
	ready bool
	// height is the block's height as the page measured it, in DIPs; 0 until
	// the page reports one, which is one block's, never another's.
	height int
	// width is the width the block was last placed at: a diagram lays out again
	// at another one, and the page reports the height it takes there.
	width float32
	block string
	want  string
	// dark and css pin the page's palette to the window's appearance, as the
	// reading view's pages are pinned.
	dark  bool
	css   string
	paper string
	// tries counts the captures that failed: a page that cannot be captured is
	// left drawing the block itself, and the frame stops asking.
	tries int
	// looks counts the renders the page was not ready for, so a page that never
	// gets ready stops being retried.
	looks int
	// hold keeps the block from being kept as a picture: the block the caret is
	// in is being edited, and a picture of it would be remade on every keystroke.
	hold bool
}

// newOverlayView makes the web view the block is rendered in.
func newOverlayView(win *mygo.Window) (*overlayView, error) {
	path := renderPageNamed("index.html")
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
	return &overlayView{v: v}, nil
}

// setAppearance pins the page's inks and faces to the window's, before the block
// is handed over. The page takes its palette from prefers-color-scheme, which a
// web view reads from the system rather than from this window: a light window on
// a dark Mac would draw a dark formula on the editor's white paper.
func (o *overlayView) setAppearance(dark bool, css, paper string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.dark, o.css, o.paper = dark, css, paper
	v := o.v
	o.mu.Unlock()
	// The page is transparent, so the view paints the paper under it: a capture
	// of a transparent page is a transparent picture, and a block that keeps it
	// would show the glyphs over nothing — or over black, where the picture's
	// alpha is dropped.
	if v != nil && paper != "" {
		_ = v.SetBackgroundColor(paper)
	}
}

// request has the page draw one block of the note — the HTML overlayBlockHTML
// gives for a display formula or a diagram fence — and reports whether it has
// drawn it already: the frame places the overlay only then, and the poll draws
// the block off the frame.
//
// It is not an Eval, and that is the point: an Eval from the frame makes the
// main thread wait on the page, which answers nothing until its scripts have
// run, and the window freezes while it waits (an earlier version of this file
// did exactly that, and hung the whole app).
func (o *overlayView) request(block string) bool {
	if o == nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.v == nil {
		return false
	}
	o.want = block
	return o.ready && o.block == block
}

// render draws the block the frame last asked for, when the page has not drawn
// it: the poll runs this, and the frame is woken once it has. A page still
// loading answers false, and the next poll asks again.
func (o *overlayView) render() (bool, error) {
	if o == nil {
		return false, nil
	}
	o.mu.Lock()
	v, block, want := o.v, o.block, o.want
	dark, css := o.dark, o.css
	o.mu.Unlock()
	if v == nil || want == "" || (o.ready && block == want) {
		return false, nil
	}
	if _, err := v.Page().Eval(hostShim); err != nil {
		return false, err
	}
	payload, err := json.Marshal(want)
	if err != nil {
		return false, err
	}
	style, err := json.Marshal(css)
	if err != nil {
		return false, err
	}
	isDark := "false"
	if dark {
		isDark = "true"
	}
	// The page may still be loading its stylesheets and faces: laying a block out
	// before they are in draws it in the fallback font, which is not what the
	// reader sees and not what a picture of it should keep.
	if ready, err := v.Page().Eval("document.readyState==='complete' && (!document.fonts || document.fonts.status==='loaded')"); err == nil {
		if ok, _ := ready.(bool); !ok {
			o.mu.Lock()
			o.looks++
			o.mu.Unlock()
			return false, nil
		}
	}
	out, err := v.Page().Eval("(function(){var dark=" + isDark + ";" +
		// The page decides its diagram themes from JavaScript as well as from
		// the CSS variables: pin the appearance here too, as the reading view
		// does, or the same formula is dark in one place and light in the other.
		"document.documentElement.classList.toggle('darkmode', dark);" +
		"window.ThemeConfig=window.ThemeConfig||{};" +
		"window.ThemeConfig.isDarkMode=function(){return dark;};" +
		"if(window.ThemeConfig.applyTheme){try{window.ThemeConfig.applyTheme(dark);}catch(e){}}" +
		"var st=document.getElementById('yaji-overlay-style');" +
		"if(!st){st=document.createElement('style');st.id='yaji-overlay-style';document.head.appendChild(st);}" +
		"st.textContent=" + string(style) + ";" +
		"var w=document.getElementById('write');" +
		"if(!w||!window.MiaoYanCommon) return false;" +
		"w.innerHTML=" + string(payload) + ";" +
		// The page is one block tall and never scrolls: a wheel over the
		// overlay is the page's, and a page scrolled by one would draw the
		// block off its own top.
		"window.scrollTo(0,0);document.documentElement.scrollTop=0;document.body.scrollTop=0;" +
		"try{if(window.MiaoYanCommon.renderPage) window.MiaoYanCommon.renderPage();}catch(e){window.__yajiError=String(e);}" +
		// The page renders formulas on an idle callback, after renderPage
		// returns (js/common.js), and lays them out in the faces its stylesheets
		// and fonts give it: answering now would capture the block before KaTeX
		// drew it, in the fallback font. Answer once the faces are in, the page
		// has been idle, and two frames after.
		"var faces=document.fonts&&document.fonts.ready?document.fonts.ready:Promise.resolve();" +
		"return faces.then(function(){return new Promise(function(resolve){var settle=function(){" +
		"window.requestAnimationFrame(function(){window.requestAnimationFrame(function(){resolve(true);});});};" +
		"if(window.requestIdleCallback){window.requestIdleCallback(settle,{timeout:400});}else{setTimeout(settle,80);}});});" +
		"})()")
	if err != nil {
		return false, err
	}
	shown, _ := out.(bool)
	if !shown {
		return false, nil
	}
	o.mu.Lock()
	if o.block != want {
		// The height the page reported was the block before this one's: the
		// frame falls back to the block's own height until this one has been
		// measured.
		o.height = 0
	}
	o.ready, o.block = true, want
	o.mu.Unlock()
	return true, nil
}

// pictured reports whether a picture of the block the page drew is kept.
func (o *overlayView) pictured() bool {
	if o == nil {
		return false
	}
	o.mu.Lock()
	markup, css, width := o.block, o.css, o.width
	o.mu.Unlock()
	if markup == "" || css == "" || width <= 0 {
		return false
	}
	_, ok := blockPictureOf(blockPictureKey(markup, css), width)
	return ok
}

// stalled reports whether the page has failed to give a picture too often: the
// block keeps its page, which draws it as the reader sees it anyway.
func (o *overlayView) stalled() bool {
	if o == nil {
		return true
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.tries >= overlayCaptureTries || o.looks >= overlayRenderTries
}

// holdCapture says whether the block is the one being edited: a block the caret
// is in is not kept as a picture, or every keystroke would remake it and the text
// under it would jump with each one.
func (o *overlayView) holdCapture(hold bool) {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.hold = hold
	o.mu.Unlock()
}

// capture keeps what the page painted for the block it drew, once, when the block
// has been drawn and measured: the block draws that picture from then on, and no
// page is kept for it. It reports whether a picture was kept.
func (o *overlayView) capture() (kept, again bool) {
	if o == nil || !blockPicturesOn {
		return false, false
	}
	o.mu.Lock()
	v, markup, css, width, height, held := o.v, o.block, o.css, o.width, o.height, o.hold
	drawn := o.ready && o.block == o.want
	o.mu.Unlock()
	if v == nil || !drawn || held || markup == "" || css == "" {
		return false, false
	}
	// What the page holds now is what its picture would be: the height is read
	// here rather than waited for, since the page's own report comes from a
	// ResizeObserver that may run after the worker's last look. A block whose page
	// grew (a formula drawn after renderPage returned) is measured again, and
	// captured on the look after this one, when the frame has placed it at that
	// height.
	if probe, err := v.Page().Eval("(function(){var w=document.getElementById('write');" +
		"return w?Math.ceil(w.scrollHeight):0;})()"); err == nil {
		if h, ok := probe.(float64); ok && h > 0 && abs32(float32(h)-float32(height)) > 1 {
			o.setMeasured(int(h))
			// Placed at the height the page holds, it is captured on the look
			// after this one: the frame has to place it there first.
			return false, true
		}
	}
	if width <= 0 || height <= 0 {
		return false, false
	}
	key := blockPictureKey(markup, css)
	if _, ok := blockPictureOf(key, width); ok {
		return false, false
	}
	pngBytes, err := v.CapturePage()
	if err != nil || len(pngBytes) == 0 {
		o.mu.Lock()
		o.tries++
		o.mu.Unlock()
		return false, false
	}
	if !putBlockPicture(key, pngBytes, width, float32(height)) {
		o.mu.Lock()
		o.tries++
		o.mu.Unlock()
		return false, false
	}
	return true, false
}

// reset forgets what the page drew, so another note's block is drawn before the
// overlay shows again: a page kept from the note before would show its block
// over this note's.
func (o *overlayView) reset() {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.ready, o.block, o.want, o.height = false, "", "", 0
	o.mu.Unlock()
}

// measuredHeight is the height the page reported for the block it drew, and
// whether one has been reported since the last block.
func (o *overlayView) measuredHeight() (int, bool) {
	if o == nil {
		return 0, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.height, o.height > 0
}

// setMeasured records what the page reported through blocksize, and reports
// whether that is a height the overlay has not been placed at yet.
func (o *overlayView) setMeasured(h int) bool {
	if o == nil || h <= 0 {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.height == h {
		return false
	}
	o.height = h
	return true
}

// idle reports whether the page has nothing of the note's to draw: its block left
// the view. Such a page may be closed when too many blocks have pages.
func (o *overlayView) idle() bool {
	if o == nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.want == ""
}

// destroy closes the web view: its block is no longer in view, and a page kept
// for it would hold a WebKit view of its own.
func (o *overlayView) destroy() {
	if o == nil {
		return
	}
	o.mu.Lock()
	v := o.v
	o.v = nil
	o.ready, o.block, o.want, o.height = false, "", "", 0
	o.mu.Unlock()
	if v != nil {
		v.Destroy()
	}
}

// noteWidth records the width the block was placed at, and reports whether it
// changed since the last placement: the height the page reported was for the
// width before it.
func (o *overlayView) noteWidth(w float32) bool {
	if o == nil || w <= 0 {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.width == w {
		return false
	}
	o.width, o.height = w, 0
	return true
}

// owed reports whether the page still owes the overlay something: it has not
// drawn the block the frame asked for, or the block it drew has no height yet.
// A page that owes nothing is left alone until the frame asks again.
func (o *overlayView) owed() bool {
	if o == nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.v == nil || o.want == "" {
		return false
	}
	if !o.ready || o.block != o.want {
		return true
	}
	return o.height == 0
}

// poll hears the page: it draws the block the frame asked for, and reads what
// the page measured for it. It reports whether the overlay has to be placed
// again. Everything the page is asked happens here, off the frame.
func (o *overlayView) poll() (bool, error) {
	if o == nil {
		return false, nil
	}
	o.mu.Lock()
	v, want := o.v, o.want
	o.mu.Unlock()
	if v == nil || want == "" {
		// Nothing of this note's is drawn there: the page has no block of ours
		// to measure, and asking it on every tick would be work for nothing.
		return false, nil
	}
	if drawn, err := o.render(); err != nil {
		return false, err
	} else if drawn {
		// The height of this block comes back after it is drawn.
		return true, nil
	}
	changed := false
	out, err := v.Page().Eval("JSON.stringify(window.__yajiOutbox ? window.__yajiOutbox.splice(0) : [])")
	if err != nil {
		return false, err
	}
	if text, ok := out.(string); ok && text != "" && text != "[]" {
		var messages []drained
		if json.Unmarshal([]byte(text), &messages) == nil {
			for _, m := range messages {
				if m.Name != "blocksize" {
					continue
				}
				h, ok := blocksizeHeight(m.Message)
				if !ok {
					continue
				}
				if o.setMeasured(h) {
					changed = true
				}
			}
		}
	}
	return changed, nil
}

// element places the web view in the layout, in the room layout gives it. ok is
// false where the view could not be made or has gone.
func (o *overlayView) element() (el ui.Element, ok bool) {
	if o == nil {
		return el, false
	}
	o.mu.Lock()
	v := o.v
	o.mu.Unlock()
	if v == nil {
		return el, false
	}
	return ui.WebView(v), true
}

// overlayPollInterval is how long the overlay's worker waits between looks at
// the page while it owes the overlay something: the page answers nothing until
// its scripts have run, and a diagram's height comes after it is drawn.
const overlayPollInterval = 120 * time.Millisecond

// overlayCaptureTries is how many failed captures leave the block drawn by its
// page rather than by a picture: a page that cannot be captured still draws the
// block as the reader sees it.
const overlayCaptureTries = 12

// overlayRenderTries is how many looks a page gets to finish loading: a page that
// never does leaves its block drawn by the app, which is what it showed before.
const overlayRenderTries = 60

// overlayLooks is how many times the worker looks after one request: the first
// looks draw the block once the page is ready, and the rest pick up what the page
// measured for it.
const overlayLooks = 8

// overlayViews is how many pages are kept at once. A page is a WebKit view of its
// own, and a block keeps one only until its picture is painted (see
// editor_block_image.go): the rest of a page's life is the few frames it takes to
// draw a block, so only a burst of new blocks holds more than one.
const overlayViews = 4

// overlayState is the app's block overlays: a page for each block of the note
// that is in view, the note they were made for, and the signal their reports wake
// so the frame places them again at the heights their pages measured.
type overlayState struct {
	mu sync.Mutex
	// views holds a block's page by the rune its paragraph starts at.
	views map[int]*overlayView
	note  *editorSession
	// ticks wakes the worker: the frame pokes it when a page has a block to
	// draw, and the worker looks at the pages off the frame.
	ticks chan struct{}
	// waking says a frame is asked for once the editor has laid the note out.
	waking bool
	epoch  *ui.Signal[int]
}

// overlayFor returns the page drawing the block n's paragraph key names, making
// it when the block comes into view. budget is how many pages this frame may
// make: a page is a WebKit view that loads the original's whole page, so they are
// made one frame at a time rather than all at once. A page made for another note
// is closed: its blocks are not this note's.
func (a *notebookApp) overlayFor(n *editorSession, key int, budget *int) *overlayView {
	o := &a.overlay
	o.mu.Lock()
	if o.note != n {
		// Another note: its blocks' pages are not this note's, and a block's
		// page would draw the note before it over this one.
		old := o.views
		o.views, o.note = map[int]*overlayView{}, n
		o.mu.Unlock()
		for _, v := range old {
			v.destroy()
		}
		o.mu.Lock()
	}
	if o.views == nil {
		o.views = map[int]*overlayView{}
	}
	v := o.views[key]
	if v != nil || *budget <= 0 {
		o.mu.Unlock()
		return v
	}
	o.mu.Unlock()
	fresh, err := newOverlayView(a.win)
	if err != nil || fresh == nil {
		return nil
	}
	*budget--
	o.mu.Lock()
	if o.note != n {
		o.mu.Unlock()
		fresh.destroy()
		return nil
	}
	if o.views == nil {
		o.views = map[int]*overlayView{}
	}
	o.views[key] = fresh
	drop := a.overlayDropped(o.views)
	o.mu.Unlock()
	for _, v := range drop {
		v.destroy()
	}
	a.overlayPoke()
	return fresh
}

// overlayDropped takes the pages of blocks scrolled away once there are more than
// overlayViews of them: each is a WebKit view, and a note of many formulas would
// hold them all. It is called with the state's lock held.
func (a *notebookApp) overlayDropped(views map[int]*overlayView) []*overlayView {
	if len(views) <= overlayViews {
		return nil
	}
	var drop []*overlayView
	for key, v := range views {
		if len(views)-len(drop) <= overlayViews {
			break
		}
		if v.idle() {
			delete(views, key)
			drop = append(drop, v)
		}
	}
	return drop
}

// startOverlayWorker starts the one goroutine that looks at the overlays' pages,
// off the frame. It is started by main, on the goroutine that starts the app, and
// it waits on a channel rather than on a timer of its own.
func (a *notebookApp) startOverlayWorker() {
	o := &a.overlay
	o.mu.Lock()
	if o.ticks != nil {
		o.mu.Unlock()
		return
	}
	ticks := make(chan struct{}, 1)
	o.ticks = ticks
	o.mu.Unlock()
	go func() {
		for range ticks {
			a.lookOverlay()
		}
	}()
}

// overlayPoke has the worker look at the pages, unless it already has a look
// waiting: pokes come from frames, and a frame must not wait on a page.
func (a *notebookApp) overlayPoke() {
	o := &a.overlay
	o.mu.Lock()
	ticks := o.ticks
	o.mu.Unlock()
	if ticks == nil {
		return
	}
	select {
	case ticks <- struct{}{}:
	default:
	}
}

// lookOverlay looks at every page: it draws the block each was asked for, reads
// what each measured, a few times, and wakes the frame wherever something
// changed. A page that owes nothing is left alone.
func (a *notebookApp) lookOverlay() {
	o := &a.overlay
	o.mu.Lock()
	views := make([]*overlayView, 0, len(o.views))
	for _, v := range o.views {
		views = append(views, v)
	}
	o.mu.Unlock()
	woke := false
	for range overlayLooks {
		owed := false
		for _, v := range views {
			woken, err := v.poll()
			if err == nil && woken {
				woke = true
			}
			owed = owed || v.owed()
		}
		if !owed {
			break
		}
		time.Sleep(overlayPollInterval)
	}
	for _, v := range views {
		if v.owed() && !v.stalled() {
			// The page had not drawn the block within these looks: the frame is
			// woken so that it asks again, a few seconds of a page still loading.
			woke = true
		}
		kept, again := v.capture()
		if kept || again {
			// The block draws the picture from here on, so the frame has to
			// make it again and let its page go — or place it at the height the
			// page holds, so that the look after this one captures it whole.
			woke = true
		}
	}
	if woke {
		a.blockPictured()
		a.wakeOverlay()
	}
}

// overlayQuiet tells the pages whose blocks left the view that they have nothing
// of the note's to draw, so they stop being asked and stop waking the frame.
func (a *notebookApp) overlayQuiet(seen map[int]bool) {
	o := &a.overlay
	o.mu.Lock()
	quiet := make([]*overlayView, 0, len(o.views))
	for key, v := range o.views {
		if !seen[key] {
			quiet = append(quiet, v)
		}
	}
	o.mu.Unlock()
	for _, v := range quiet {
		v.request("")
	}
}

// blockPictured has the blocks make themselves again from the pictures the page
// painted, and the overlays let go of the pages they no longer need.
func (a *notebookApp) blockPictured() {
	tick := func() { blockPictureEpoch.Update(func(v int) int { return v + 1 }) }
	if ctx := a.ctx; ctx != nil {
		ctx.Post(tick)
		return
	}
	tick()
}

// wakeOverlay has the frame place the overlay again: the page has measured the
// block, or drawn one it had not taken when the draw asked.
func (a *notebookApp) wakeOverlay() {
	epoch := a.overlay.epoch
	if epoch == nil {
		return
	}
	wake := func() {
		epoch.Update(func(v int) int { return v + 1 })
	}
	ctx := a.ctx
	if ctx == nil {
		wake()
		return
	}
	ctx.Post(wake)
}

// overlayWakeSoon asks for a frame shortly after this one, once: the editor lays
// a note out in the frame that shows it, which is the frame after the one that
// made its element, and nothing else tells this one to look again.
func (a *notebookApp) overlayWakeSoon() {
	o := &a.overlay
	o.mu.Lock()
	if o.waking {
		o.mu.Unlock()
		return
	}
	o.waking = true
	o.mu.Unlock()
	ctx := a.ctx
	if ctx == nil {
		o.mu.Lock()
		o.waking = false
		o.mu.Unlock()
		return
	}
	ctx.After(60*time.Millisecond, func() {
		o := &a.overlay
		o.mu.Lock()
		o.waking = false
		o.mu.Unlock()
		a.wakeOverlay()
	})
}

// overlayOn says whether the editor lays a page over the formula or diagram the
// caret is in. Off: as of 0.9.71 the overlay made the editor look wrong — a page
// per visible block, and the pictures that were to replace them are laid out in
// the fallback font in this host (see editor_block_image.go) — so the editor draws
// its blocks itself again, which is what 0.9.70 shipped. The work is kept, behind
// this switch, for a deliberate retry: see docs/next-editor-overlay.md.
const overlayOn = false

// editorOverlays lays the reading page over every block of the note that is in
// view — a display formula or a diagram fence — so the writer sees what the reader
// gets, block by block, without moving the caret into each one. Anything else
// keeps the editor's own drawing, and a block that leaves the view has its page
// told so and its element taken away, which is what hides it.
func (a *notebookApp) editorOverlays(n *editorSession) {
	if !overlayOn || n == nil || n.doc == nil {
		return
	}
	// What the blocks are follows the caret and the text under them, and where
	// they stand follows the layout: both are the document's, so its version is
	// read here to have this frame run again when either changes. The epoch is
	// the pages' own reports, which wake it from the worker.
	n.doc.Version()
	if a.overlay.epoch != nil {
		a.overlay.epoch.Get()
	}
	blockPictureEpoch.Get()
	boxes := n.doc.VisibleParagraphs()
	if len(boxes) == 0 {
		// This frame ran before the editor knew where the note's paragraphs
		// stand (a note just opened): ask for one once it has, or the blocks
		// would only show when something else happened to run a frame.
		a.overlayWakeSoon()
		return
	}
	caret, hasCaret := n.doc.CaretRect()
	// The caret's block, and only it: a page per block of the note costs a WebKit
	// view for each one, and the pictures that would replace them are laid out in
	// the fallback font in this host (see editor_block_image.go). The rest of the
	// note keeps the editor's own drawing.
	var blocks []overlayBlock
	// A note written as source, or a fence this app draws as code, is the text it
	// is: the caret's own paragraph is read as one.
	if hasCaret {
		if box, ok := paragraphAt(boxes, caret.Y+caret.H/2); ok {
			if markup, ok := attachmentMarkup(n, box); ok {
				blocks = append(blocks, overlayBlock{start: box.Start, markup: markup, box: box})
			} else if markup, ok := textMarkup(n, boxes, caret.Y); ok {
				blocks = append(blocks, overlayBlock{start: box.Start, markup: markup, box: box})
			}
		}
	}
	dark := a.pageIsDark()
	paper := paperCSS(a.pageFill(), dark)
	css := overlayPageCSS(a.workspace.prefs.Peek(), dark, paper)
	width := n.ed.Bounds().W
	caretBlock := -1
	if hasCaret {
		if box, ok := paragraphAt(boxes, caret.Y+caret.H/2); ok {
			caretBlock = box.Start
		}
	}
	seen := make(map[int]bool, len(blocks))
	// One page a frame: each is a WebKit view of the original's whole page, and
	// making them all in one frame would hold the window while they load.
	budget := 1
	for _, block := range blocks {
		box := block.box
		// A block the page has painted a picture of draws that picture itself: it
		// needs no page of its own. The block the caret is in is being edited, and
		// keeps its page, or every keystroke would remake its picture.
		if blockPicturesOn && block.start != caretBlock {
			if _, painted := blockPictureOf(blockPictureKey(block.markup, css), width); painted {
				continue
			}
		}
		seen[block.start] = true
		v := a.overlayFor(n, block.start, &budget)
		if v == nil {
			continue
		}
		v.setAppearance(dark, css, paper)
		v.holdCapture(block.start == caretBlock)
		// The frame never waits on a page: it asks for the block and pokes the
		// worker, which draws it off the frame and wakes it once the page has.
		// Until then the editor's own drawing of the block shows.
		drawn := v.request(block.markup)
		// A block whose page has not measured it, or has not given a picture of
		// it yet, is looked at again: the worker stops after a few looks, and a
		// block left unpictured would keep a page of its own for ever.
		if !drawn || blockPicturesOn && !v.pictured() && !v.stalled() {
			a.overlayPoke()
		}
		if !drawn {
			continue
		}
		// A narrower editor lays a diagram out again, and the page measures the
		// height it takes there: ask it for the new one rather than keeping the
		// old one.
		if v.noteWidth(n.ed.Bounds().W) {
			a.overlayPoke()
		}
		el, ok := v.element()
		if !ok {
			continue
		}
		// The height is the page's own report, which a diagram's depends on the
		// width for: until one arrives the block's own height stands, and every
		// later report re-places the overlay rather than holding the first.
		height := box.Height
		if measured, reported := v.measuredHeight(); reported {
			height = float32(measured)
		}
		// Absolute, inside the box the editor fills: the paragraphs' boxes are
		// measured from the editor's own element, so the two share an origin.
		//
		// PassThrough: a press on a block is the editor's, not its page's. The
		// block the writer aims at is where they type, and a page that kept the
		// click both swallowed it and wanted the keyboard after it.
		el.Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(box.Top), s.Height(height)).
			PassThrough(true)
	}
	a.overlayQuiet(seen)
}

// overlayBlock is one block of the note the reading page draws: what it draws for
// it, the rune its paragraph starts at, and the paragraph's box in the editor.
type overlayBlock struct {
	start  int
	markup string
	box    richtext.ParagraphBox
}

// overlayBlockAt returns the block whose paragraph starts at start.
func overlayBlockAt(blocks []overlayBlock, start int) (overlayBlock, bool) {
	for _, b := range blocks {
		if b.start == start {
			return b, true
		}
	}
	return overlayBlock{}, false
}

// blocksInView returns the blocks of the note that are in view, in the order the
// editor lays them out: the paragraphs that are a display formula or a fence this
// app draws, each one an attachment whose own Markdown is the block's source.
func blocksInView(n *editorSession) []overlayBlock {
	if n == nil || n.doc == nil {
		return nil
	}
	var blocks []overlayBlock
	for _, box := range n.doc.VisibleParagraphs() {
		markup, ok := attachmentMarkup(n, box)
		if !ok {
			continue
		}
		blocks = append(blocks, overlayBlock{start: box.Start, markup: markup, box: box})
	}
	return blocks
}

// overlayBlockUnder returns what the reading page draws for the block the caret
// is in, and the block's box in the editor: a display formula or a diagram fence.
// Code fences, formulas within a line and prose keep the editor's own drawing.
func overlayBlockUnder(n *editorSession) (string, richtext.ParagraphBox, bool) {
	caret, ok := n.doc.CaretRect()
	if !ok {
		return "", richtext.ParagraphBox{}, false
	}
	boxes := n.doc.VisibleParagraphs()
	box, ok := paragraphAt(boxes, caret.Y+caret.H/2)
	if !ok {
		return "", richtext.ParagraphBox{}, false
	}
	if markup, ok := attachmentMarkup(n, box); ok {
		return markup, box, true
	}
	markup, ok := textMarkup(n, boxes, caret.Y)
	if !ok {
		return "", richtext.ParagraphBox{}, false
	}
	return markup, box, true
}

// attachmentMarkup is what the page draws for a paragraph that is one block: a
// formula and a fence this app draws are one paragraph, the block alone, an
// attachment whose own Markdown is the block's source. The document's text has a
// single rune where the block is, so slicing it would name other lines than the
// note wrote.
func attachmentMarkup(n *editorSession, box richtext.ParagraphBox) (string, bool) {
	source, ok := attachmentSource(n, box)
	if !ok {
		return "", false
	}
	return overlayBlockHTML(source)
}

// textMarkup is what the page draws for the block the caret's y is in, written as
// its text: the paragraph's start to the next one's. Only a note that has no
// attachment there — source mode, or a fence this app draws as code — takes this
// path, and only for the caret's paragraph: reading the whole note's Markdown for
// every block would cost more than the overlay is worth.
func textMarkup(n *editorSession, boxes []richtext.ParagraphBox, caretY float32) (string, bool) {
	box, ok := paragraphAt(boxes, caretY)
	if !ok || !blockLeadIn(n, box) {
		return "", false
	}
	source, _, ok := paragraphUnder(docSource(n), boxes, caretY)
	if !ok {
		return "", false
	}
	return overlayBlockHTML(source)
}

// attachmentSource is the source of the block the paragraph is, when the block
// is what the attachment holds: a display formula's TeX, or a fence's own text,
// each written back as the note wrote it. A formula within a line, or anything
// else the page is not to draw on its own, reports false.
func attachmentSource(n *editorSession, box richtext.ParagraphBox) (string, bool) {
	text := n.doc.Text()
	if box.Start < 0 || box.Start >= text.Len() {
		return "", false
	}
	at := text.AttributesAt(box.Start).Attachment
	if at == nil {
		return "", false
	}
	switch data := at.Data.(type) {
	case *richtext.MathText:
		if !data.Display {
			return "", false
		}
		return data.Markdown(), true
	case *richtext.FenceText:
		return data.Markdown(), true
	}
	return "", false
}

// blockLeadIn reports whether the paragraph begins as one of the two blocks the
// page draws on its own: a display formula's dollars, or a fence. It reads three
// runes, not the note, and is what keeps a note of prose from paying for the
// overlay on every caret move.
func blockLeadIn(n *editorSession, box richtext.ParagraphBox) bool {
	text := n.doc.Text()
	start := box.Start
	if start < 0 || start >= text.Len() {
		return false
	}
	lead := text.Slice(start, min(start+3, text.Len())).PlainText()
	return strings.HasPrefix(lead, "$$") || strings.HasPrefix(lead, "```")
}

// docSource is the text the paragraphs' boxes index: the document's own, without
// the frontmatter body() puts in front of it, whose runes would name other lines
// than the boxes do.
func docSource(n *editorSession) string {
	if n.source {
		return n.doc.Text().PlainText()
	}
	return n.doc.Text().Markdown()
}

// pageIsDark is whether the reading page draws in the dark palette: the window's
// appearance decides it, not the system's, as it does for the reading view (see
// webPreview).
func (a *notebookApp) pageIsDark() bool {
	dark := a.darkSurface()
	switch a.workspace.prefs.Peek().Appearance {
	case "浅色":
		dark = false
	case "深色":
		dark = true
	}
	return dark
}

// overlayPageCSS pins the overlay's page to the window's appearance: the inks the
// reading view is given, the faces the settings name, and no paper of its own,
// which would be a rectangle of another colour over the editor's.
func overlayPageCSS(p preferences, dark bool, paper string) string {
	css := pageInkCSS(dark)
	// The page paints the paper itself, not transparency: a capture of a
	// transparent page is a transparent picture (97% transparent, measured), and
	// a block that keeps it shows its glyphs over whatever the platform makes of
	// the alpha. With the paper in the page, the picture is opaque and is drawn
	// over the same paper the editor shows.
	css += "html,body{background:" + paper + "!important;overflow:hidden!important}"
	// The block is the whole page here: the reader's margins around it would be
	// painted into the picture the block draws, and would push it off its box.
	css += "#write{padding:0!important;margin:0!important;max-width:none!important}"
	if dark {
		css += "pre,pre code,.hljs{background:#282724!important}"
	} else {
		css += "pre,pre code,.hljs{background:#F5F4ED!important;color:#24292F!important}" +
			"pre.mermaid,.mermaid,pre.plantuml,pre.markmap{background:transparent!important}" +
			".mermaid svg{background:transparent!important}"
	}
	return css + pageFontCSS(p)
}

// blocksizeHeight reads the height out of a blocksize message: {h, w}, as the
// page's ResizeObserver posts it.
func blocksizeHeight(message any) (int, bool) {
	m, ok := message.(map[string]any)
	if !ok {
		return 0, false
	}
	if h, ok := m["h"].(float64); ok && h > 0 {
		return int(math.Ceil(h)), true
	}
	return 0, false
}

// overlayBlockHTML is the HTML the reading page gets for one block of the editor:
// a display formula as its $$…$$ source, a diagram fence as its own fenced code.
// It reports false for anything else, so code fences and prose keep the native
// editor's own drawing.
func overlayBlockHTML(block string) (string, bool) {
	text := strings.TrimSpace(block)
	if text == "" {
		return "", false
	}
	if strings.HasPrefix(text, "$$") && strings.HasSuffix(text, "$$") && len(text) >= 4 {
		return "<p>" + html.EscapeString(text) + "</p>", true
	}
	if lang, body, ok := diagramFence(text); ok {
		return "<pre><code class=\"language-" + lang + "\">" + html.EscapeString(body) + "</code></pre>", true
	}
	return "", false
}

// diagramFence splits a fenced diagram block into its language and its source.
func diagramFence(text string) (lang, body string, ok bool) {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return "", "", false
	}
	open := strings.TrimSpace(lines[0])
	if !strings.HasPrefix(open, "```") {
		return "", "", false
	}
	switch strings.TrimSpace(strings.TrimPrefix(open, "```")) {
	case "mermaid", "plantuml", "markmap":
	default:
		return "", "", false
	}
	closed := strings.TrimSpace(lines[len(lines)-1])
	if !strings.HasPrefix(closed, "```") || len(lines)-1 == 0 {
		return "", "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(open, "```")), strings.Join(lines[1:len(lines)-1], "\n"), true
}

// paragraphAt picks the paragraph whose lines a caret's y falls in, and reports
// false when it is outside every paragraph in view: which is what keeps the
// overlay off while nothing of interest is under the caret.
func paragraphAt(boxes []richtext.ParagraphBox, caretY float32) (richtext.ParagraphBox, bool) {
	for _, b := range boxes {
		if caretY >= b.Top && caretY < b.Top+b.Height {
			return b, true
		}
	}
	return richtext.ParagraphBox{}, false
}

// paragraphUnder picks the paragraph a caret's y falls in, and its source text:
// the runes from its start up to the next paragraph's.
func paragraphUnder(body string, boxes []richtext.ParagraphBox, caretY float32) (string, richtext.ParagraphBox, bool) {
	if body == "" || len(boxes) == 0 {
		return "", richtext.ParagraphBox{}, false
	}
	runes := []rune(body)
	hit, ok := paragraphAt(boxes, caretY)
	if !ok {
		return "", richtext.ParagraphBox{}, false
	}
	start := hit.Start
	if start < 0 || start > len(runes) {
		return "", richtext.ParagraphBox{}, false
	}
	end := len(runes)
	for i := range boxes {
		if boxes[i].Start > start && boxes[i].Start < end {
			end = boxes[i].Start
		}
	}
	return strings.TrimSpace(string(runes[start:end])), hit, true
}
